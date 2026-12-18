package auth

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestBearerJWTAndRBACMiddleware(t *testing.T) {
	secret := []byte("super-secret-jwt-key-for-tests-32b")
	now := time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)

	tok, err := SignAdminJWT(AdminClaims{
		Subject:   "user-1",
		UserID:    "uuid-1",
		Roles:     []string{RoleAnalyst},
		ExpiresAt: now.Add(time.Hour).Unix(),
		NotBefore: now.Add(-time.Minute).Unix(),
	}, secret)
	if err != nil {
		t.Fatalf("SignAdminJWT failed: %v", err)
	}

	okHandler := BearerAuthMiddleware(secret, func() time.Time { return now })(
		RequireRoles(RolePlatformAdmin)(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusOK)
		})),
	)

	// Missing Bearer -> 401
	rec401 := httptest.NewRecorder()
	okHandler.ServeHTTP(rec401, httptest.NewRequest(http.MethodGet, "/api/v1/otp/client-apps", nil))
	if rec401.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 for missing bearer, got %d", rec401.Code)
	}

	// Wrong role (ANALYST hitting PLATFORM_ADMIN route) -> 403
	req403 := httptest.NewRequest(http.MethodGet, "/api/v1/otp/client-apps", nil)
	req403.Header.Set("Authorization", "Bearer "+tok)
	rec403 := httptest.NewRecorder()
	okHandler.ServeHTTP(rec403, req403)
	if rec403.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for insufficient role, got %d", rec403.Code)
	}

	// Correct role passes
	adminTok, _ := SignAdminJWT(AdminClaims{
		Subject:   "admin-1",
		UserID:    "uuid-admin",
		Roles:     []string{RolePlatformAdmin},
		ExpiresAt: now.Add(time.Hour).Unix(),
	}, secret)
	req200 := httptest.NewRequest(http.MethodGet, "/api/v1/otp/client-apps", nil)
	req200.Header.Set("Authorization", "Bearer "+adminTok)
	rec200 := httptest.NewRecorder()
	okHandler.ServeHTTP(rec200, req200)
	if rec200.Code != http.StatusOK {
		t.Fatalf("expected 200 for PLATFORM_ADMIN, got %d", rec200.Code)
	}

	// Expired token rejected
	expTok, _ := SignAdminJWT(AdminClaims{
		Subject:   "admin-1",
		ExpiresAt: now.Add(-time.Second).Unix(),
	}, secret)
	if _, err := VerifyAdminJWT(expTok, secret, now); !errors.Is(err, ErrExpiredToken) {
		t.Fatalf("expected ErrExpiredToken, got %v", err)
	}
}

func TestAPIKeyGenerationHashAndAuthMiddleware(t *testing.T) {
	rawKey, err := GenerateAPIKey()
	if err != nil {
		t.Fatalf("GenerateAPIKey failed: %v", err)
	}
	if len(rawKey) < 40 || strings.Contains(rawKey, " ") {
		t.Fatalf("invalid generated API key format: %q", rawKey)
	}

	pepper := []byte("pepper-secret-v1")
	digest := HashAPIKey(rawKey, pepper)
	if len(digest) != sha256.Size || !ConstantTimeVerifyDigest(digest, HashAPIKey(rawKey, pepper)) {
		t.Fatal("API key HMAC verification failed")
	}

	lookup := func(_ context.Context, d []byte, keyID string) (OTPClientPrincipal, error) {
		if keyID == "v1" && ConstantTimeVerifyDigest(d, digest) {
			return OTPClientPrincipal{
				ClientAppID: "app-uuid-1",
				AppKey:      "portal-app",
				Scopes:      []string{"otp:send"},
				RPSLimit:    20,
				IsActive:    true,
			}, nil
		}
		return OTPClientPrincipal{}, errors.New("not found")
	}

	mw := APIKeyAuthMiddleware(lookup, []PepperVersion{{KeyID: "v1", Secret: pepper}}, "otp:send")(
		http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			p, ok := OTPClientFromContext(r.Context())
			if !ok || p.ClientAppID != "app-uuid-1" {
				t.Fatal("missing OTPClientPrincipal in context")
			}
			w.WriteHeader(http.StatusAccepted)
		}),
	)

	// Invalid key -> 401
	reqBad := httptest.NewRequest(http.MethodPost, "/api/v1/otp/send", nil)
	reqBad.Header.Set("X-API-Key", "invalid-short-key")
	recBad := httptest.NewRecorder()
	mw.ServeHTTP(recBad, reqBad)
	if recBad.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 for malformed X-API-Key, got %d", recBad.Code)
	}

	// Wrong key -> 401
	reqWrong := httptest.NewRequest(http.MethodPost, "/api/v1/otp/send", nil)
	reqWrong.Header.Set("X-API-Key", "smshub_otp_"+hex.EncodeToString(make([]byte, 20)))
	recWrong := httptest.NewRecorder()
	mw.ServeHTTP(recWrong, reqWrong)
	if recWrong.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 for unknown X-API-Key, got %d", recWrong.Code)
	}

	// Valid key passes
	reqOK := httptest.NewRequest(http.MethodPost, "/api/v1/otp/send", nil)
	reqOK.Header.Set("X-API-Key", rawKey)
	recOK := httptest.NewRecorder()
	mw.ServeHTTP(recOK, reqOK)
	if recOK.Code != http.StatusAccepted {
		t.Fatalf("expected 202, got %d", recOK.Code)
	}
}
