package auth

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/mtmdi/sms-hub/internal/platform/httpx"
)

// BusinessReaders includes UI aliases and the persisted admin_users roles.
func BusinessReaders() []string {
	return []string{RolePlatformAdmin, RoleCampaignManager, RoleAnalyst, RoleCRMOcrOperator, "MARKETING_OPERATOR", "ANALYST_VIEWER"}
}

type Login struct {
	Code     string `json:"code"`
	Verifier string `json:"code_verifier"`
	Redirect string `json:"redirect_uri"`
}
type Identity struct{ Issuer, Subject string }
type Verifier interface {
	Exchange(context.Context, Login) (Identity, error)
}
type Lookup func(context.Context, Identity) (AdminClaims, error)

func ActiveAdmin(pool *pgxpool.Pool) Lookup {
	return func(ctx context.Context, id Identity) (AdminClaims, error) {
		c := AdminClaims{Subject: id.Subject}
		err := pool.QueryRow(ctx, `SELECT admin_user_id::text,coalesce(display_name,''),roles FROM admin_users
 WHERE identity_issuer=$1 AND identity_subject=$2 AND is_active AND disabled_at IS NULL AND cardinality(roles)>0`, id.Issuer, id.Subject).Scan(&c.UserID, &c.DisplayName, &c.Roles)
		return c, err
	}
}

const refreshCookie = "__Host-admin_refresh"
const csrfCookie = "__Host-admin_csrf"

var pkce = regexp.MustCompile("^[A-Za-z0-9._~-]{43,128}$")

type session struct {
	id      Identity
	csrf    [32]byte
	expires time.Time
}

func randomBytes(n int) []byte {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		panic("random source unavailable")
	}
	return b
}
func randomValue() string {
	return base64.RawURLEncoding.EncodeToString(randomBytes(32))
}

type receipt struct {
	deadline, expires time.Time
	encrypted         []byte
	current           [32]byte
}

type response struct {
	Token, CSRF, JWT string
	Claims           AdminClaims
	Expires          time.Time
}

func (out response) write(w http.ResponseWriter) {
	token, csrf, jwt, c := out.Token, out.CSRF, out.JWT, out.Claims
	for name, value := range map[string]string{refreshCookie: token, csrfCookie: csrf} {
		http.SetCookie(w, &http.Cookie{Name: name, Value: value, Secure: true, HttpOnly: name == refreshCookie, SameSite: http.SameSiteStrictMode, Path: "/", Expires: out.Expires})
	}
	httpx.WriteJSON(w, 200, map[string]any{"access_token": jwt, "expires_in": 900, "token_type": "Bearer", "user": map[string]any{"admin_user_id": c.UserID, "display_name": c.DisplayName, "roles": c.Roles, "is_active": true}})
}

// Single API process. A restart requires login. Receipts are sealed under
// a per-process key and bound to the original credential and transaction.

func RegisterSessions(r chi.Router, secret []byte, redirect string, v Verifier, lookup Lookup) {
	u, err := url.Parse(redirect)
	if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil || u.Fragment != "" {
		u = &url.URL{}
	}
	origin := "https://" + u.Host
	var mu sync.Mutex
	sessions := map[[32]byte]session{}
	used := map[string]receipt{}
	block, err := aes.NewCipher(randomBytes(32))
	if err != nil {
		panic(err)
	}
	seal, err := cipher.NewGCM(block)
	if err != nil {
		panic(err)
	}
	keyPattern := regexp.MustCompile("^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$")
	var sweep time.Time
	handle := func(refresh bool) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Cache-Control", "no-store")
			trace := r.Header.Get("X-Request-Id")
			if !httpx.IsUUID(trace) {
				var b [16]byte
				if _, err := rand.Read(b[:]); err != nil {
					http.Error(w, "Unavailable", 503)
					return
				}
				b[6] = (b[6] & 15) | 64
				b[8] = (b[8] & 63) | 128
				trace = fmt.Sprintf("%x-%x-%x-%x-%x", b[:4], b[4:6], b[6:8], b[8:10], b[10:])
			}
			w.Header().Set("X-Request-Id", trace)
			reject := func() {
				httpx.WriteProblem(w, r, httpx.ProblemDetails{Status: 401, Title: "Unauthorized", Detail: "Session rejected", ErrorCode: "ERR-AUTH-001", Type: "urn:crm:problem:auth:001", TraceID: trace})
			}
			key := r.Header.Get("Idempotency-Key")
			if u.Host == "" || r.Header.Get("Origin") != origin || !keyPattern.MatchString(key) {
				reject()
				return
			}
			now := time.Now()
			var in Login
			var old, digest [32]byte
			if refresh {
				cookie, e := r.Cookie(refreshCookie)
				csrf, e2 := r.Cookie(csrfCookie)
				if e != nil || e2 != nil || csrf.Value != r.Header.Get("X-CSRF-Token") || len(csrf.Value) < 32 {
					reject()
					return
				}
				old = sha256.Sum256([]byte(cookie.Value))
				digest = sha256.Sum256([]byte(csrf.Value))
			} else {
				dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16384))
				dec.DisallowUnknownFields()
				if dec.Decode(&in) != nil || dec.Decode(new(any)) != io.EOF || strings.TrimSpace(in.Code) == "" || len(in.Code) > 2048 || !pkce.MatchString(in.Verifier) || in.Redirect != redirect {
					reject()
					return
				}
			}
			fingerprint := hmac.New(sha256.New, secret)
			json.NewEncoder(fingerprint).Encode([]any{key, origin, refresh, in, old, digest})
			aad := fingerprint.Sum(nil)
			mu.Lock()
			if !now.Before(sweep) {
				for k, s := range sessions {
					if !now.Before(s.expires) {
						delete(sessions, k)
					}
				}
				for k, t := range used {
					if !now.Before(t.expires) {
						delete(used, k)
					} else if !now.Before(t.deadline) && t.encrypted != nil {
						t.encrypted = nil
						used[k] = t
					}
				}
				sweep = now.Add(time.Minute)
			}
			saved, duplicate := used[key]
			current, valid := sessions[saved.current]
			prior := sessions[old]
			mu.Unlock()
			if duplicate {
				if !valid || !now.Before(saved.deadline) || !now.Before(current.expires) {
					reject()
					return
				}
				n := seal.NonceSize()
				plain, err := seal.Open(nil, saved.encrypted[:n], saved.encrypted[n:], aad)
				var replay response
				if err != nil || json.Unmarshal(plain, &replay) != nil {
					reject()
					return
				}
				active, err := lookup(r.Context(), current.id)
				if err != nil || active.UserID != replay.Claims.UserID || !slices.Equal(active.Roles, replay.Claims.Roles) {
					reject()
					return
				}
				replay.write(w)
				return
			}
			s := session{expires: now.Add(8 * time.Hour)}
			if refresh {
				s = prior
				if !now.Before(s.expires) || subtle.ConstantTimeCompare(digest[:], s.csrf[:]) != 1 {
					reject()
					return
				}
			} else {
				id, e := v.Exchange(r.Context(), in)
				if e != nil || id.Subject == "" || id.Issuer == "" {
					reject()
					return
				}
				s.id = id
			}
			c, e := lookup(r.Context(), s.id)
			if e != nil || c.UserID == "" || c.Subject != s.id.Subject || len(c.Roles) == 0 {
				reject()
				return
			}
			c.ExpiresAt = now.Add(900 * time.Second).Unix()
			c.TokenID = randomValue()
			jwt, e := SignAdminJWT(c, secret)
			if e != nil {
				reject()
				return
			}
			token, csrf := randomValue(), randomValue()
			s.csrf = sha256.Sum256([]byte(csrf))
			mu.Lock()
			_, valid = sessions[old]
			_, duplicate = used[key]
			if duplicate || refresh && !valid || !time.Now().Before(s.expires) {
				mu.Unlock()
				reject()
				return
			}
			if refresh {
				delete(sessions, old)
			}
			sessions[sha256.Sum256([]byte(token))] = s
			out := response{token, csrf, jwt, c, s.expires}
			plain, _ := json.Marshal(out)
			nonce := randomBytes(seal.NonceSize())
			used[key] = receipt{now.Add(time.Minute), now.Add(24 * time.Hour), seal.Seal(nonce, nonce, plain, aad), sha256.Sum256([]byte(token))}
			mu.Unlock()
			out.write(w)
		}
	}
	r.Post("/api/v1/auth/login", handle(false))
	r.Post("/api/v1/auth/refresh", handle(true))
}
