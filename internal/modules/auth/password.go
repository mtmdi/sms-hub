package auth

import (
	"bufio"
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/mail"
	"os"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/mtmdi/sms-hub/internal/platform/db/sqlcgen"
	"github.com/mtmdi/sms-hub/internal/platform/httpx"
	"github.com/mtmdi/sms-hub/internal/ports"
	"golang.org/x/crypto/argon2"
)

const phcPrefix = "$argon2id$v=19$m=65536,t=2,p=1$"
const maxPassword = 1024

var raw64 = base64.RawStdEncoding.Strict()

func derive(password string, salt []byte) []byte {
	return argon2.IDKey([]byte(password), salt, 2, 64*1024, 1, 32)
}
func passwordHash(password string) (string, error) {
	if !utf8.ValidString(password) || utf8.RuneCountInString(password) < 12 || utf8.RuneCountInString(password) > maxPassword {
		return "", ErrInvalidToken
	}
	salt := randomBytes(16)
	return phcPrefix + raw64.EncodeToString(salt) + "$" + raw64.EncodeToString(derive(password, salt)), nil
}

// Reject unsupported PHC costs before allocating. Missing and malformed hashes
// take the same Argon2 pass as an enrolled account.
func matches(password, phc string) bool {
	tail, ok := strings.CutPrefix(phc, phcPrefix)
	a, b, split := strings.Cut(tail, "$")
	salt, e := raw64.DecodeString(a)
	expected, e2 := raw64.DecodeString(b)
	valid := ok && split && e == nil && e2 == nil && len(salt) == 16 && len(expected) == 32
	if !valid {
		salt = make([]byte, 16)
		expected = make([]byte, 32)
	}
	equal := subtle.ConstantTimeCompare(derive(password, salt), expected)
	return valid && equal == 1
}
func address(v string) string {
	v = strings.ToLower(strings.TrimSpace(v))
	a, e := mail.ParseAddress(v)
	if e != nil || a.Address != v || len(v) > 254 {
		return ""
	}
	return v
}
func logAction(ctx context.Context, q *sqlcgen.Queries, id, verb string) error {
	event := ports.NewEventID()
	op := sha256.Sum256([]byte(event))
	return q.LogPasswordAction(ctx, sqlcgen.LogPasswordActionParams{EventID: event, Actor: id, Verb: verb, Op: op[:]})
}

// Bound concurrent Argon2 memory independently of the pool and OTP dispatch.
type passwords struct {
	pool  *pgxpool.Pool
	slots chan struct{}
}
type credentials struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

func (p *passwords) check(ctx context.Context, in credentials, user, next string) (Identity, int64, error) {
	select {
	case p.slots <- struct{}{}:
		defer func() { <-p.slots }()
	default:
		return Identity{}, 0, errBusy
	}
	tx, e := p.pool.Begin(ctx)
	if e != nil {
		return Identity{}, 0, e
	}
	defer tx.Rollback(ctx)
	q := sqlcgen.New(tx)
	email := address(in.Email)
	if user != "" {
		if e = tx.QueryRow(ctx, "SELECT coalesce(email,'') FROM admin_users WHERE admin_user_id=$1", user).Scan(&email); e != nil && !errors.Is(e, pgx.ErrNoRows) {
			return Identity{}, 0, e
		}
	}
	row, e := q.LockPasswordAccount(ctx, email)
	if e != nil && !errors.Is(e, pgx.ErrNoRows) {
		return Identity{}, 0, e
	}
	correct := matches(in.Password, row.Phc)
	if e != nil || email == "" || !row.Active.Bool || row.Locked || user != "" && row.AdminUserID != user {
		return Identity{}, 0, ErrInvalidToken
	}
	if !correct {
		if row.Phc != "" {
			if e = q.RecordPasswordFailure(ctx, row.AdminUserID); e != nil {
				return Identity{}, 0, e
			}
			if e = tx.Commit(ctx); e != nil {
				return Identity{}, 0, e
			}
		}
		return Identity{}, 0, ErrInvalidToken
	}
	action := "AUTH_LOGIN_PASSWORD"
	if user != "" {
		action = "AUTH_PASSWORD_CHANGED"
		encoded, err := passwordHash(next)
		if err != nil {
			return Identity{}, 0, err
		}
		e = q.UpdateAdminPassword(ctx, sqlcgen.UpdateAdminPasswordParams{UserID: user, Phc: encoded})
	} else {
		e = q.ResetPasswordFailures(ctx, row.AdminUserID)
	}
	if e != nil {
		return Identity{}, 0, e
	}
	if e = logAction(ctx, q, row.AdminUserID, action); e != nil {
		return Identity{}, 0, e
	}
	return Identity{row.IdentityIssuer, row.IdentitySubject}, row.Generation, tx.Commit(ctx)
}

var errBusy = errors.New("password verifier busy")

func passwordProblem(w http.ResponseWriter, r *http.Request, e error) {
	if w.Header().Get("X-Request-Id") == "" {
		w.Header().Set("X-Request-Id", ports.NewEventID())
	}
	status, code := 401, "ERR-AUTH-001"
	if errors.Is(e, errBusy) {
		status, code = 429, "ERR-SYS-008"
		w.Header().Set("Retry-After", "2")
	} else if !errors.Is(e, ErrInvalidToken) {
		status, code = 503, "ERR-SYS-010"
	}
	if errors.Is(e, errPolicy) {
		status, code = 422, "ERR-SYS-006"
	}
	httpx.WriteProblem(w, r, httpx.ProblemDetails{Status: status, Title: http.StatusText(status), Type: "urn:crm:problem:" + strings.ToLower(strings.ReplaceAll(code[4:], "-", ":")), Detail: "Request rejected", ErrorCode: code, TraceID: w.Header().Get("X-Request-Id")})
}

var errPolicy = errors.New("password policy")

func (p *passwords) change(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Request-Id", ports.NewEventID())
	c, ok := AdminFromContext(r.Context())
	var data struct {
		Current string `json:"current_password"`
		Next    string `json:"new_password"`
	}
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16384))
	dec.DisallowUnknownFields()
	if !ok || c.UserID == "" || dec.Decode(&data) != nil || dec.Decode(new(any)) != io.EOF || data.Current == "" || data.Current == data.Next || utf8.RuneCountInString(data.Next) < 12 || utf8.RuneCountInString(data.Next) > maxPassword {
		passwordProblem(w, r, errPolicy)
		return
	}
	if _, _, e := p.check(r.Context(), credentials{Password: data.Current}, c.UserID, data.Next); e != nil {
		passwordProblem(w, r, e)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// SetPassword accepts a single protected input line. The caller owns terminal
// echo control. Explicit creation never infers an email from an OIDC subject.
func SetPassword(args []string, stdin io.Reader, stdout io.Writer) error {
	flags := flag.NewFlagSet("set-password", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	email := flags.String("email", "", "")
	role := flags.String("role", "", "")
	name := flags.String("full-name", "", "")
	create := flags.Bool("create", false, "")
	if flags.Parse(args) != nil || flags.NArg() != 0 || address(*email) == "" {
		return ErrInvalidToken
	}
	*email = address(*email)
	roles := map[string]string{"PLATFORM_ADMIN": RolePlatformAdmin, "MARKETING_OPERATOR": RoleCampaignManager, "ANALYST_VIEWER": RoleAnalyst}
	if *role != "" && roles[*role] == "" {
		return ErrInvalidToken
	}
	line, err := bufio.NewReaderSize(io.LimitReader(stdin, 4098), 8192).ReadString('\n')
	if err != nil && err != io.EOF || len(line) > 4096 {
		return ErrInvalidToken
	}
	hash, err := passwordHash(strings.TrimSpace(line))
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	dsn := os.Getenv("SMSHUB_DB_APP_URL")
	if dsn == "" {
		return ErrInvalidToken
	}
	pool, e := pgxpool.New(ctx, dsn)
	if e != nil {
		return e
	}
	defer pool.Close()
	tx, e := pool.Begin(ctx)
	if e != nil {
		return e
	}
	defer tx.Rollback(ctx)
	q := sqlcgen.New(tx)
	row, e := q.LockPasswordAccount(ctx, *email)
	id := row.AdminUserID
	if errors.Is(e, pgx.ErrNoRows) && *create {
		if *role == "" {
			*role = "ANALYST_VIEWER"
		}
		id = ports.NewEventID()
		e = q.CreateLocalAdmin(ctx, sqlcgen.CreateLocalAdminParams{UserID: id, Address: *email, Label: strings.TrimSpace(*name), RoleName: roles[*role], Phc: hash})
	} else if e == nil {
		if !row.Active.Bool {
			return ErrInvalidToken
		}
		requestedRole := roles[*role]
		if *role == "" {
			*role = strings.Join(row.Roles, ",")
		}
		e = q.UpdateAdminPassword(ctx, sqlcgen.UpdateAdminPasswordParams{UserID: id, Phc: hash})
		if e == nil {
			_, e = tx.Exec(ctx, "UPDATE admin_users SET roles=CASE WHEN $2::text='' THEN roles ELSE ARRAY[$2::text] END, display_name=coalesce(nullif($3::text,''),display_name) WHERE admin_user_id=$1", id, requestedRole, strings.TrimSpace(*name))
		}
	}
	if e != nil {
		return e
	}
	if e = logAction(ctx, q, id, "AUTH_PASSWORD_SET"); e != nil {
		return e
	}
	if e = tx.Commit(ctx); e != nil {
		return e
	}
	_, e = fmt.Fprintf(stdout, "OK admin password updated for %s (role=%s)\n", *email, *role)
	return e
}
