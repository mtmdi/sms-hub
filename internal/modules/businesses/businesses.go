package businesses

import (
	"context"
	"crypto/sha256"
	"crypto/tls"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/mtmdi/sms-hub/internal/modules/auth"
	"github.com/mtmdi/sms-hub/internal/platform/httpx"
	"io"
	"net"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"
)

type DomainVerifier interface {
	Verify(context.Context, string) (bool, error)
}
type NetworkVerifier struct{}

var label = regexp.MustCompile("^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$")

func validHost(h string) bool {
	if len(h) > 253 || !strings.Contains(h, ".") || net.ParseIP(h) != nil {
		return false
	}
	for _, part := range strings.Split(h, ".") {
		if !label.MatchString(part) {
			return false
		}
	}
	return !regexp.MustCompile("[.](local|internal|localhost|lan|home|arpa|[0-9]+)$").MatchString(h)
}
func (NetworkVerifier) Verify(ctx context.Context, h string) (bool, error) {
	if !validHost(h) {
		return false, invalid
	}
	ctx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	ips, e := net.DefaultResolver.LookupNetIP(ctx, "ip", h)
	if e != nil || len(ips) == 0 {
		return false, invalid
	}
	for _, ip := range ips {
		ip = ip.Unmap()
		if !ip.IsGlobalUnicast() || ip.IsPrivate() || ip.IsLoopback() || ip.IsLinkLocalUnicast() || ip.Is4() && ip.As4()[0] == 100 && ip.As4()[1]&192 == 64 {
			return false, invalid
		}
	}
	d := tls.Dialer{Config: &tls.Config{ServerName: h, MinVersion: tls.VersionTLS12}}
	c, e := d.DialContext(ctx, "tcp", net.JoinHostPort(ips[0].String(), "443"))
	if e != nil {
		return false, nil
	}
	c.Close()
	return true, nil
}

var invalid = errors.New("ERR-BIZ-003")
var badLine = errors.New("ERR-BIZ-004")
var conflict = errors.New("ERR-SYS-002")
var endpoints = []string{"GET ", "POST ", "GET /{business_id}", "PATCH /{business_id}", "GET /{business_id}/domains", "POST /{business_id}/domains", "PATCH /{business_id}/domains/{domain_id}", "DELETE /{business_id}/domains/{domain_id}", "POST /{business_id}/domains/{domain_id}/verify", "PUT /{business_id}/sender-lines"}

func RegisterRoutes(r chi.Router, p *pgxpool.Pool, bearer func(http.Handler) http.Handler, v DomainVerifier) {
	register(r, bearer, v, func(ctx context.Context, fn func(pgx.Tx) error) error { return pgx.BeginFunc(ctx, p, fn) })
}

func register(r chi.Router, bearer func(http.Handler) http.Handler, v DomainVerifier, run func(context.Context, func(pgx.Tx) error) error) {
	for i, s := range endpoints {
		method, path, _ := strings.Cut(s, " ")
		roles := []string{auth.RolePlatformAdmin}
		if method == http.MethodGet {
			roles = auth.BusinessReaders()
		}
		r.With(bearer, auth.RequireRoles(roles...)).MethodFunc(method, "/api/v1/businesses"+path, func(w http.ResponseWriter, r *http.Request) {
			id, d := chi.URLParam(r, "business_id"), chi.URLParam(r, "domain_id")
			key := r.Header.Get("Idempotency-Key")
			if id != "" && !httpx.IsUUID(id) || d != "" && !httpx.IsUUID(d) || method == "POST" && (!httpx.IsUUID(key) || key[14] != '4') {
				problem(w, r, invalid)
				return
			}
			m := map[string]any{}
			if method == "PATCH" || method == "PUT" || method == "POST" && i != 8 {
				dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 65536))
				if dec.Decode(&m) != nil || len(m) == 0 || dec.Decode(new(any)) != io.EOF || !validate(i+1, m) {
					problem(w, r, invalid)
					return
				}
			}
			ctx := r.Context()
			actor, _ := auth.AdminFromContext(ctx)
			var out []byte
			err := run(ctx, func(tx pgx.Tx) error {
				body, _ := json.Marshal(m)
				if method == "GET" {
					return execute(ctx, tx, v, i+1, id, d, r, body, &out)
				}
				if method != "POST" {
					key = fmt.Sprint(time.Now().UnixNano())
				}
				op := sha256.Sum256([]byte(actor.UserID + method + r.URL.Path + key))
				fp := fmt.Sprintf("%x", sha256.Sum256(body))
				if method == "POST" {
					if _, e := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtextextended($1,0))", fmt.Sprintf("%x", op)); e != nil {
						return e
					}
					var old string
					e := tx.QueryRow(ctx, "SELECT safe_details->>'hash',safe_details->'response' FROM audit_logs WHERE operation_key=$1", op[:]).Scan(&old, &out)
					if e == nil {
						if old != fp {
							return conflict
						}
						return nil
					}
					if !errors.Is(e, pgx.ErrNoRows) {
						return e
					}
				}
				if e := execute(ctx, tx, v, i+1, id, d, r, body, &out); e != nil {
					return e
				}
				_, e := tx.Exec(ctx, "INSERT INTO audit_logs(audit_log_id,actor_user_id,action,resource_type,operation_key,outcome,safe_details) VALUES(gen_random_uuid(),$1,$2,'BUSINESS',$3,'SUCCEEDED',jsonb_build_object('hash',$4::text,'response',$5::jsonb))", actor.UserID, fmt.Sprintf("API-BIZ-%02d", i+1), op[:], fp, out)
				return e
			})
			if err != nil {
				problem(w, r, err)
				return
			}
			if i == 7 {
				w.WriteHeader(204)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			if i == 1 || i == 5 {
				w.WriteHeader(201)
			}
			w.Write(out)
		})
	}
}
func problem(w http.ResponseWriter, r *http.Request, e error) {
	status, code := 500, "ERR-SYS-009"
	var pg *pgconn.PgError
	switch {
	case errors.Is(e, pgx.ErrNoRows):
		status, code = 404, "ERR-BIZ-001"
	case errors.Is(e, invalid), errors.Is(e, badLine):
		status, code = 422, e.Error()
	case errors.Is(e, conflict):
		status, code = 409, conflict.Error()
	case errors.As(e, &pg) && pg.Code == "23505":
		status, code = 409, "ERR-BIZ-002"
	}
	httpx.WriteProblem(w, r, httpx.ProblemDetails{Status: status, ErrorCode: code, Type: "urn:crm:problem:" + strings.ToLower(strings.ReplaceAll(code[4:], "-", ":")), Title: http.StatusText(status), Detail: http.StatusText(status), TraceID: r.Header.Get("X-Request-Id")})
}
func validate(n int, m map[string]any) bool {
	allowed := map[int]string{2: "code name_fa status matomo_site_id default_utm_source is_default matomo_token_ref", 4: "name_fa status matomo_site_id default_utm_source is_default matomo_token_ref", 6: "hostname domain_role is_primary matomo_site_id_override", 7: "status is_primary matomo_site_id_override", 10: "sender_lines"}
	for k, x := range m {
		if !strings.Contains(" "+allowed[n]+" ", " "+k+" ") || strings.Contains(k, " ") {
			return false
		}
		s, _ := x.(string)
		switch k {
		case "code":
			if !regexp.MustCompile("^[a-z][a-z0-9_]{1,47}$").MatchString(s) {
				return false
			}
		case "name_fa":
			if strings.TrimSpace(s) == "" || len([]rune(s)) > 120 {
				return false
			}
		case "status":
			if s != "ACTIVE" && s != "SUSPENDED" && (n == 7 || s != "ARCHIVED") {
				return false
			}
		case "matomo_site_id", "matomo_site_id_override":
			if x != nil {
				f, ok := x.(float64)
				if !ok || f < 1 || f > 2147483647 || float64(int(f)) != f {
					return false
				}
			}
		case "default_utm_source":
			if !regexp.MustCompile("^[a-z0-9_-]{1,40}$").MatchString(s) {
				return false
			}
		case "matomo_token_ref":
			if x != nil && !regexp.MustCompile("^[a-zA-Z][a-zA-Z0-9_./-]{0,127}$").MatchString(s) {
				return false
			}
		case "hostname":
			m[k] = strings.ToLower(strings.TrimSpace(s))
			if !validHost(m[k].(string)) {
				return false
			}
		case "domain_role":
			if s != "SHORT_LINK" && s != "FIRST_PARTY_DESTINATION" && s != "MATOMO_TRACKER" {
				return false
			}
		case "is_default", "is_primary":
			if _, ok := x.(bool); !ok {
				return false
			}
		case "sender_lines":
			a, ok := x.([]any)
			if !ok || len(a) > 500 {
				return false
			}
		}
	}
	return (n != 2 || m["code"] != nil && m["name_fa"] != nil) && (n != 6 || m["hostname"] != nil && m["domain_role"] != nil)
}

func execute(ctx context.Context, t pgx.Tx, v DomainVerifier, n int, id, d string, r *http.Request, body []byte, out *[]byte) error {
	var m map[string]any
	json.Unmarshal(body, &m)
	one := func(sql string, args ...any) error { return t.QueryRow(ctx, sql, args...).Scan(out) }
	if n == 1 {
		q := r.URL.Query()
		limit := 20
		if q.Has("limit") {
			limit, _ = strconv.Atoi(q.Get("limit"))
		}
		cursor, e := base64.RawURLEncoding.DecodeString(q.Get("cursor"))
		if e != nil || len(cursor) > 0 && !httpx.IsUUID(string(cursor)) || limit < 1 || limit > 100 || q.Has("status") && !validate(4, map[string]any{"status": q.Get("status")}) {
			return invalid
		}
		rows, e := t.Query(ctx, "SELECT business_id::text,to_jsonb(b)-'matomo_token_ref' FROM businesses b WHERE ($1::text='' OR status=$1) AND business_id>coalesce(nullif($2::text,'')::uuid,'00000000-0000-0000-0000-000000000000') ORDER BY business_id LIMIT $3", q.Get("status"), string(cursor), limit+1)
		if e != nil {
			return e
		}
		defer rows.Close()
		a := []json.RawMessage{}
		var last string
		var next any
		for rows.Next() {
			if len(a) == limit {
				next = base64.RawURLEncoding.EncodeToString([]byte(last))
				break
			}
			var b []byte
			if e = rows.Scan(&last, &b); e != nil {
				return e
			}
			a = append(a, b)
		}
		*out, _ = json.Marshal(map[string]any{"items": a, "meta": map[string]any{"next_cursor": next, "has_more": next != nil}})
		return rows.Err()
	}
	if n == 2 {
		return one("INSERT INTO businesses AS b(business_id,code,name_fa,status,matomo_site_id,default_utm_source,is_default,matomo_token_ref) SELECT gen_random_uuid(),x.code,x.name_fa,coalesce(x.status,'ACTIVE'),x.matomo_site_id,coalesce(x.default_utm_source,'sms'),coalesce(x.is_default,false),x.matomo_token_ref FROM jsonb_populate_record(NULL::businesses,$1) x RETURNING to_jsonb(b)-'matomo_token_ref'", body)
	}
	lock := ""
	if r.Method != "GET" {
		lock = " FOR UPDATE"
	}
	if e := t.QueryRow(ctx, "SELECT business_id::text FROM businesses WHERE business_id=$1"+lock, id).Scan(&id); e != nil {
		return e
	}
	const domains = "coalesce((SELECT jsonb_agg(d ORDER BY domain_id) FROM business_domains d WHERE business_id=$1),'[]')"
	switch n {
	case 3:
		return one("SELECT jsonb_build_object('business',to_jsonb(b)-'matomo_token_ref','domains',"+domains+",'sender_lines',coalesce((SELECT jsonb_agg(jsonb_build_object('sender_line_id',sender_line_id,'is_default',is_default) ORDER BY sender_line_id) FROM business_sender_lines WHERE business_id=$1),'[]')) FROM businesses b WHERE business_id=$1", id)
	case 4:
		return one("UPDATE businesses b SET (name_fa,status,matomo_site_id,default_utm_source,is_default,matomo_token_ref,updated_at)=(SELECT x.name_fa,x.status,x.matomo_site_id,x.default_utm_source,x.is_default,x.matomo_token_ref,now() FROM jsonb_populate_record(b,$2) x) WHERE business_id=$1 RETURNING to_jsonb(b)-'matomo_token_ref'", id, body)
	case 5:
		return one("SELECT jsonb_build_object('items',"+domains+")", id)
	case 6:
		return one("INSERT INTO business_domains AS d(domain_id,business_id,hostname,domain_role,is_primary,matomo_site_id_override) SELECT gen_random_uuid(),$1,x.hostname,x.domain_role,coalesce(x.is_primary,false),x.matomo_site_id_override FROM jsonb_populate_record(NULL::business_domains,$2) x RETURNING to_jsonb(d)", id, body)
	case 10:
		if _, e := t.Exec(ctx, "DELETE FROM business_sender_lines WHERE business_id=$1", id); e != nil {
			return e
		}
		seen := map[string]bool{}
		def := false
		for _, raw := range m["sender_lines"].([]any) {
			item, _ := raw.(map[string]any)
			line, _ := item["sender_line_id"].(string)
			line = strings.ToLower(line)
			b, ok := item["is_default"].(bool)
			if len(item) != 2 || !httpx.IsUUID(line) || seen[line] || !ok || b && def {
				return badLine
			}
			seen[line] = true
			def = def || b
			tag, e := t.Exec(ctx, "INSERT INTO business_sender_lines(business_id,sender_line_id,is_default) SELECT $1,line_id,$3 FROM sms_sender_lines WHERE line_id=$2 AND is_active AND line_type='PROMOTIONAL'", id, line, b)
			if e != nil {
				return e
			}
			if tag.RowsAffected() != 1 {
				return badLine
			}
		}
		*out = body
		return nil
	}
	var host, role, status, tlsState string
	var primary bool
	if e := t.QueryRow(ctx, "SELECT hostname,domain_role,status,tls_status,is_primary FROM business_domains WHERE business_id=$1 AND domain_id=$2 FOR UPDATE", id, d).Scan(&host, &role, &status, &tlsState, &primary); e != nil {
		return e
	}
	if n == 9 {
		ok, e := v.Verify(ctx, host)
		if e != nil {
			return invalid
		}
		status, tlsState = "DNS_VERIFIED", "ERROR"
		if ok {
			status, tlsState = "ACTIVE", "ACTIVE"
		}
	} else if n == 8 {
		status = "SUSPENDED"
		primary = false
	} else {
		if s, ok := m["status"].(string); ok {
			if s == "ACTIVE" && tlsState != "ACTIVE" {
				return invalid
			}
			status = s
		}
		if b, ok := m["is_primary"].(bool); ok {
			primary = b
		}
	}
	if status == "SUSPENDED" {
		var used bool
		if e := t.QueryRow(ctx, "SELECT EXISTS(SELECT FROM campaigns WHERE short_domain_id=$1 AND status NOT IN ('COMPLETED','FAILED','CANCELLED'))", d).Scan(&used); e != nil {
			return e
		}
		if used {
			return conflict
		}
	}
	if primary && role == "SHORT_LINK" && status == "ACTIVE" {
		if _, e := t.Exec(ctx, "UPDATE business_domains SET is_primary=false,updated_at=now() WHERE business_id=$1 AND domain_role='SHORT_LINK' AND is_primary AND domain_id<>$2", id, d); e != nil {
			return e
		}
	}
	return one("UPDATE business_domains AS x SET status=$2,tls_status=$3,is_primary=$4,verified_at=CASE WHEN $5 THEN now() ELSE verified_at END,updated_at=now(),matomo_site_id_override=CASE WHEN $6::jsonb ? 'matomo_site_id_override' THEN ($6->>'matomo_site_id_override')::int ELSE matomo_site_id_override END WHERE domain_id=$1 RETURNING to_jsonb(x)", d, status, tlsState, primary, n == 9, body)
}
