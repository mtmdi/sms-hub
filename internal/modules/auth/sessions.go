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
		err := pool.QueryRow(ctx, `SELECT admin_user_id::text,coalesce(display_name,''),roles,coalesce(extract(epoch from password_updated_at)*1000000,0)::bigint FROM admin_users
 WHERE identity_issuer=$1 AND identity_subject=$2 AND is_active AND disabled_at IS NULL AND cardinality(roles)>0`, id.Issuer, id.Subject).Scan(&c.UserID, &c.DisplayName, &c.Roles, &c.Generation)
		return c, err
	}
}

const refreshCookie = "__Host-admin_refresh"
const csrfCookie = "__Host-admin_csrf"

var pkce = regexp.MustCompile("^[A-Za-z0-9._~-]{43,128}$")

type session struct {
	Generation int64
	ID         Identity
	CSRF       [32]byte
	Expires    time.Time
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
	Deadline, Expires time.Time
	Encrypted         []byte
	Current           [32]byte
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

func RegisterSessions(r chi.Router, secret []byte, redirect string, v Verifier, lookup Lookup, store RefreshSessionStore, local ...*pgxpool.Pool) {
	var passwordsDB *passwords
	if len(local) > 0 && local[0] != nil {
		passwordsDB = &passwords{local[0], make(chan struct{}, 2)}
		r.With(BearerAuthMiddleware(secret, time.Now)).Post("/api/v1/auth/change-password", passwordsDB.change)
	}
	u, err := url.Parse(redirect)
	if err != nil || (u.Scheme != "https" && !(u.Scheme == "http" && (u.Hostname() == "localhost" || u.Hostname() == "127.0.0.1" || u.Hostname() == "::1"))) || u.Host == "" || u.User != nil || u.Fragment != "" {
		u = &url.URL{}
	}
	origin := u.Scheme + "://" + u.Host
	keyMaterial := hmac.New(sha256.New, secret)
	keyMaterial.Write([]byte("auth:refresh:receipt:v1"))
	block, err := aes.NewCipher(keyMaterial.Sum(nil))
	if err != nil {
		panic(err)
	}
	seal, err := cipher.NewGCM(block)
	if err != nil {
		panic(err)
	}
	keyPattern := regexp.MustCompile("^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$")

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
			w.Header().Set("Cache-Control", "no-store")
			// With OIDC disabled, accept only an exact same-host browser origin.
			requestOrigin := origin
			if redirect == "" && passwordsDB != nil {
				requestOrigin = "https://" + r.Host
				if candidate, err := url.Parse("http://" + r.Host); err == nil && candidate.Host == r.Host && candidate.User == nil && (candidate.Hostname() == "localhost" || candidate.Hostname() == "127.0.0.1" || candidate.Hostname() == "::1") && r.TLS == nil {
					requestOrigin = "http://" + r.Host
				}
			}
			if requestOrigin == "://" || r.Header.Get("Origin") != requestOrigin || !keyPattern.MatchString(key) {
				reject()
				return
			}
			now := time.Now()
			var in Login
			var localLogin *credentials
			logout := r.URL.Path == "/api/v1/auth/logout"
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
				var payload json.RawMessage
				if dec.Decode(&payload) != nil || dec.Decode(new(any)) != io.EOF {
					reject()
					return
				}
				var keys map[string]json.RawMessage
				if json.Unmarshal(payload, &keys) != nil {
					reject()
					return
				}
				if keys["email"] != nil || keys["password"] != nil {
					localLogin = &credentials{}
					if passwordsDB == nil || len(keys) != 2 || json.Unmarshal(payload, localLogin) != nil || localLogin.Password == "" || len(localLogin.Password) > 4096 {
						reject()
						return
					}
				} else if redirect == "" || len(keys) != 3 || json.Unmarshal(payload, &in) != nil || strings.TrimSpace(in.Code) == "" || len(in.Code) > 2048 || !pkce.MatchString(in.Verifier) || in.Redirect != redirect {
					reject()
					return
				}
			}
			fingerprint := hmac.New(sha256.New, secret)
			json.NewEncoder(fingerprint).Encode([]any{key, requestOrigin, refresh, in, localLogin, old, digest})
			aad := fingerprint.Sum(nil)
			ctx := r.Context()
			prior, _, e := store.Read(ctx, sessionKey(old))
			if e != nil {
				reject()
				return
			}
			if logout {
				if !now.Before(prior.Expires) || subtle.ConstantTimeCompare(digest[:], prior.CSRF[:]) != 1 || store.Revoke(ctx, sessionKey(old)) != nil {
					reject()
					return
				}
				for _, name := range []string{refreshCookie, csrfCookie} {
					http.SetCookie(w, &http.Cookie{Name: name, Secure: true, HttpOnly: name == refreshCookie, SameSite: http.SameSiteStrictMode, Path: "/", MaxAge: -1})
				}
				w.WriteHeader(204)
				return
			}
			receiptKey := "auth:refresh:receipt:" + key
			saved, duplicate, e := store.Receipt(ctx, receiptKey)
			if e != nil {
				reject()
				return
			}
			if duplicate {
				current, valid, err := store.Read(ctx, sessionKey(saved.Current))
				if err != nil || !valid || len(saved.Encrypted) < seal.NonceSize() || !now.Before(saved.Deadline) || !now.Before(current.Expires) {
					reject()
					return
				}
				n := seal.NonceSize()
				plain, err := seal.Open(nil, saved.Encrypted[:n], saved.Encrypted[n:], aad)
				var replay response
				if err != nil || json.Unmarshal(plain, &replay) != nil {
					reject()
					return
				}
				active, err := lookup(r.Context(), current.ID)
				if err == nil && active.Generation != current.Generation {
					_ = store.Revoke(ctx, sessionKey(saved.Current))
					reject()
					return
				}
				if err != nil || active.UserID != replay.Claims.UserID || !slices.Equal(active.Roles, replay.Claims.Roles) {
					reject()
					return
				}
				replay.write(w)
				return
			}
			s := session{Expires: now.Add(8 * time.Hour)}
			if refresh {
				s = prior
				if !now.Before(s.Expires) || subtle.ConstantTimeCompare(digest[:], s.CSRF[:]) != 1 {
					reject()
					return
				}
			} else {
				var id Identity
				if localLogin != nil {
					id, s.Generation, e = passwordsDB.check(ctx, *localLogin, "", "")
					if e != nil {
						passwordProblem(w, r, e)
						return
					}
				} else {
					id, e = v.Exchange(r.Context(), in)
				}
				if e != nil || id.Subject == "" || id.Issuer == "" {
					reject()
					return
				}
				s.ID = id
			}
			c, e := lookup(r.Context(), s.ID)
			// The database generation fences every refresh, including sessions issued
			// through OIDC and receipts replayed on a different API replica.
			if e == nil && refresh && c.Generation != s.Generation {
				_ = store.Revoke(ctx, sessionKey(old))
				reject()
				return
			}
			if e != nil || localLogin != nil && c.Generation != s.Generation || c.UserID == "" || c.Subject != s.ID.Subject || len(c.Roles) == 0 {
				reject()
				return
			}
			s.Generation = c.Generation
			c.ExpiresAt = now.Add(900 * time.Second).Unix()
			c.TokenID = randomValue()
			jwt, e := SignAdminJWT(c, secret)
			if e != nil {
				reject()
				return
			}
			token, csrf := randomValue(), randomValue()
			s.CSRF = sha256.Sum256([]byte(csrf))
			out := response{token, csrf, jwt, c, s.Expires}
			plain, _ := json.Marshal(out)
			nonce := randomBytes(seal.NonceSize())
			rec := receipt{now.Add(time.Minute), now.Add(24 * time.Hour), seal.Seal(nonce, nonce, plain, aad), sha256.Sum256([]byte(token))}
			previous := ""
			if refresh {
				previous = sessionKey(old)
			}
			if !time.Now().Before(s.Expires) || store.Rotate(ctx, previous, sessionKey(rec.Current), s, receiptKey, rec) != nil {
				reject()
				return
			}
			out.write(w)
		}
	}
	r.Post("/api/v1/auth/logout", handle(true))
	r.Post("/api/v1/auth/login", handle(false))
	r.Post("/api/v1/auth/refresh", handle(true))
}
