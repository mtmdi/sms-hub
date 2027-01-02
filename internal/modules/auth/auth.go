// Package auth implements Control-Plane Admin Bearer JWT / RBAC middleware and
// OTP Client Application X-API-Key HMAC-SHA256 generation and verification (SPEC-03, SPEC-04C).
package auth

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/mtmdi/sms-hub/internal/platform/httpx"
)

const (
	RolePlatformAdmin   = "PLATFORM_ADMIN"
	RoleCampaignManager = "CAMPAIGN_MANAGER"
	RoleAnalyst         = "ANALYST"
	RoleCRMOcrOperator  = "CRM_OCR_OPERATOR"
)

type ctxKey string

const (
	ctxKeyAdminPrincipal ctxKey = "smshub_admin_principal"
	ctxKeyOTPClient      ctxKey = "smshub_otp_client"
)

var (
	ErrInvalidToken = errors.New("invalid or malformed bearer token")
	ErrExpiredToken = errors.New("bearer token expired")
)

// AdminClaims represents verified administrative JWT identity and RBAC roles.
type AdminClaims struct {
	Generation  int64    `json:"-"`
	TokenID     string   `json:"jti,omitempty"`
	Subject     string   `json:"sub"`
	UserID      string   `json:"uid"`
	DisplayName string   `json:"name,omitempty"`
	Roles       []string `json:"roles"`
	ExpiresAt   int64    `json:"exp"`
	NotBefore   int64    `json:"nbf,omitempty"`
}

// HasRole checks whether claims include any of the allowed RBAC roles.
func (c AdminClaims) HasRole(allowed ...string) bool {
	for _, r := range c.Roles {
		for _, want := range allowed {
			if r == want {
				return true
			}
		}
	}
	return false
}

// AdminFromContext extracts verified AdminClaims from request context.
func AdminFromContext(ctx context.Context) (AdminClaims, bool) {
	v, ok := ctx.Value(ctxKeyAdminPrincipal).(AdminClaims)
	return v, ok
}

// PepperVersion pairs a version identifier with HMAC-SHA256 secret pepper bytes.
type PepperVersion struct {
	KeyID  string
	Secret []byte
}

// OTPClientPrincipal describes an authenticated OTP client application resolved from X-API-Key.
type OTPClientPrincipal struct {
	ClientAppID            string
	AppKey                 string
	Scopes                 []string
	RPSLimit               int
	PhoneCooldownSeconds   int
	PhoneHourlyCap         int
	PhoneDailyCap          int
	AmbiguousTimeoutPolicy string
	IsActive               bool
}

// HasScope reports whether the OTP client holds the required scope.
func (p OTPClientPrincipal) HasScope(scope string) bool {
	for _, s := range p.Scopes {
		if s == scope {
			return true
		}
	}
	return false
}

// OTPClientFromContext extracts verified OTPClientPrincipal from request context.
func OTPClientFromContext(ctx context.Context) (OTPClientPrincipal, bool) {
	v, ok := ctx.Value(ctxKeyOTPClient).(OTPClientPrincipal)
	return v, ok
}

// APIKeyLookupFunc resolves active OTPClientPrincipal by HMAC digest and pepper key ID.
type APIKeyLookupFunc func(ctx context.Context, digest []byte, keyID string) (OTPClientPrincipal, error)

// GenerateAPIKey creates an opaque ASCII key with >= 32 bytes CSPRNG entropy (BR-OTP-002).
func GenerateAPIKey() (string, error) {
	raw := make([]byte, 32)
	if _, err := io.ReadFull(rand.Reader, raw); err != nil {
		return "", err
	}
	return "smshub_otp_" + base64.RawURLEncoding.EncodeToString(raw), nil
}

// HashAPIKey computes a 32-byte HMAC-SHA256 digest of rawKey using pepper.
func HashAPIKey(rawKey string, pepper []byte) []byte {
	mac := hmac.New(sha256.New, pepper)
	_, _ = mac.Write([]byte(rawKey))
	return mac.Sum(nil)
}

// ConstantTimeVerifyDigest compares two 32-byte API key digests without timing leakage.
func ConstantTimeVerifyDigest(a, b []byte) bool {
	return len(a) == sha256.Size && len(b) == sha256.Size && hmac.Equal(a, b)
}

// SignAdminJWT issues a compact HS256 JWT token for tests and internal authentication wiring.
func SignAdminJWT(claims AdminClaims, secret []byte) (string, error) {
	if len(secret) == 0 {
		return "", errors.New("empty JWT signing secret")
	}
	headerB64 := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"HS256","typ":"JWT"}`))
	payloadBytes, err := json.Marshal(claims)
	if err != nil {
		return "", err
	}
	payloadB64 := base64.RawURLEncoding.EncodeToString(payloadBytes)
	signingInput := headerB64 + "." + payloadB64

	mac := hmac.New(sha256.New, secret)
	_, _ = mac.Write([]byte(signingInput))
	sigB64 := base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	return signingInput + "." + sigB64, nil
}

// VerifyAdminJWT verifies an HS256 Bearer token and validates exp/nbf against now.
func VerifyAdminJWT(token string, secret []byte, now time.Time) (AdminClaims, error) {
	if len(secret) == 0 {
		return AdminClaims{}, ErrInvalidToken
	}
	parts := strings.Split(strings.TrimSpace(token), ".")
	if len(parts) != 3 {
		return AdminClaims{}, ErrInvalidToken
	}
	signingInput := parts[0] + "." + parts[1]
	sig, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil {
		return AdminClaims{}, ErrInvalidToken
	}
	mac := hmac.New(sha256.New, secret)
	_, _ = mac.Write([]byte(signingInput))
	if !hmac.Equal(sig, mac.Sum(nil)) {
		return AdminClaims{}, ErrInvalidToken
	}

	headerBytes, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return AdminClaims{}, ErrInvalidToken
	}
	var hdr struct {
		Alg string `json:"alg"`
	}
	if err := json.Unmarshal(headerBytes, &hdr); err != nil || hdr.Alg != "HS256" {
		return AdminClaims{}, ErrInvalidToken
	}

	payloadBytes, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return AdminClaims{}, ErrInvalidToken
	}
	var claims AdminClaims
	if err := json.Unmarshal(payloadBytes, &claims); err != nil || claims.Subject == "" {
		return AdminClaims{}, ErrInvalidToken
	}
	nowUnix := now.Unix()
	if claims.ExpiresAt <= nowUnix {
		return AdminClaims{}, ErrExpiredToken
	}
	if claims.NotBefore > 0 && nowUnix < claims.NotBefore {
		return AdminClaims{}, ErrInvalidToken
	}
	return claims, nil
}

// BearerAuthMiddleware authenticates Admin Bearer JWT requests and sets AdminClaims on context.
func BearerAuthMiddleware(secret []byte, nowFn func() time.Time) func(http.Handler) http.Handler {
	if nowFn == nil {
		nowFn = time.Now
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			traceID := r.Header.Get("X-Request-Id")
			authz := strings.TrimSpace(r.Header.Get("Authorization"))
			if !strings.HasPrefix(authz, "Bearer ") {
				w.Header().Set("WWW-Authenticate", "Bearer")
				httpx.WriteProblem(w, r, httpx.ProblemDetails{
					Type:      "urn:crm:problem:auth:001",
					Title:     "Unauthorized",
					Status:    http.StatusUnauthorized,
					Detail:    "missing or invalid Bearer authorization header",
					ErrorCode: "ERR-AUTH-001",
					TraceID:   traceID,
				})
				return
			}
			claims, err := VerifyAdminJWT(strings.TrimPrefix(authz, "Bearer "), secret, nowFn())
			if err != nil {
				w.Header().Set("WWW-Authenticate", "Bearer")
				httpx.WriteProblem(w, r, httpx.ProblemDetails{
					Type:      "urn:crm:problem:auth:001",
					Title:     "Unauthorized",
					Status:    http.StatusUnauthorized,
					Detail:    "bearer token rejected or expired",
					ErrorCode: "ERR-AUTH-001",
					TraceID:   traceID,
				})
				return
			}
			ctx := context.WithValue(r.Context(), ctxKeyAdminPrincipal, claims)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

// RequireRoles rejects authenticated admin requests lacking any required role with 403 ERR-AUTH-002.
func RequireRoles(allowedRoles ...string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			traceID := r.Header.Get("X-Request-Id")
			claims, ok := AdminFromContext(r.Context())
			if !ok {
				httpx.WriteProblem(w, r, httpx.ProblemDetails{
					Type:      "urn:crm:problem:auth:001",
					Title:     "Unauthorized",
					Status:    http.StatusUnauthorized,
					Detail:    "authentication required",
					ErrorCode: "ERR-AUTH-001",
					TraceID:   traceID,
				})
				return
			}
			if !claims.HasRole(allowedRoles...) {
				httpx.WriteProblem(w, r, httpx.ProblemDetails{
					Type:      "urn:crm:problem:auth:002",
					Title:     "Forbidden",
					Status:    http.StatusForbidden,
					Detail:    "insufficient RBAC role",
					ErrorCode: "ERR-AUTH-002",
					TraceID:   traceID,
				})
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// APIKeyAuthMiddleware authenticates X-API-Key requests against registered OTP client apps.
func APIKeyAuthMiddleware(lookup APIKeyLookupFunc, peppers []PepperVersion, requiredScope string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			traceID := r.Header.Get("X-Request-Id")
			rawKey := strings.TrimSpace(r.Header.Get("X-API-Key"))
			if len(rawKey) < 32 || len(rawKey) > 256 || strings.ContainsAny(rawKey, " \t\r\n") {
				httpx.WriteProblem(w, r, httpx.ProblemDetails{
					Type:      "urn:crm:problem:auth:001",
					Title:     "Unauthorized",
					Status:    http.StatusUnauthorized,
					Detail:    "missing or malformed X-API-Key credential",
					ErrorCode: "ERR-AUTH-001",
					TraceID:   traceID,
				})
				return
			}

			var matched OTPClientPrincipal
			found := false
			for _, p := range peppers {
				digest := HashAPIKey(rawKey, p.Secret)
				app, err := lookup(r.Context(), digest, p.KeyID)
				if err == nil && app.IsActive {
					matched = app
					found = true
					break
				}
			}
			if !found {
				httpx.WriteProblem(w, r, httpx.ProblemDetails{
					Type:      "urn:crm:problem:auth:001",
					Title:     "Unauthorized",
					Status:    http.StatusUnauthorized,
					Detail:    "X-API-Key credential rejected or inactive",
					ErrorCode: "ERR-AUTH-001",
					TraceID:   traceID,
				})
				return
			}
			if requiredScope != "" && !matched.HasScope(requiredScope) {
				httpx.WriteProblem(w, r, httpx.ProblemDetails{
					Type:      "urn:crm:problem:auth:002",
					Title:     "Forbidden",
					Status:    http.StatusForbidden,
					Detail:    "OTP client app lacks required scope",
					ErrorCode: "ERR-AUTH-002",
					TraceID:   traceID,
				})
				return
			}
			ctx := context.WithValue(r.Context(), ctxKeyOTPClient, matched)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}
