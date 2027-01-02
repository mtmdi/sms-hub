package auth

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestPasswordPHC(t *testing.T) {
	pass := randomValue()
	if _, e := passwordHash(string([]rune(pass)[:11])); e == nil {
		t.Fatal("accepted short password")
	}
	a, e := passwordHash(pass)
	if e != nil {
		t.Fatal("hash")
	}
	b, e := passwordHash(pass)
	if e != nil || a == b || !strings.HasPrefix(a, phcPrefix) || !matches(pass, a) {
		t.Fatal("salt or verification")
	}
	for _, raw := range []string{"", a, "malformed", strings.Replace(a, "65536", "9999999", 1)} {
		if matches(randomValue(), raw) {
			t.Fatal("dummy or invalid password accepted")
		}
	}
	if SetPassword([]string{"--password", randomValue()}, strings.NewReader(""), &bytes.Buffer{}) == nil {
		t.Fatal("argv password accepted")
	}
}

// Local throwaway database only. A failed assertion must never log request bodies.
func TestDisposablePasswordFlow(t *testing.T) {
	dsn := os.Getenv("SMSHUB_DISPOSABLE_PG_URL")
	if dsn == "" {
		t.Skip("requires disposable PostgreSQL")
	}
	cfg, e := pgxpool.ParseConfig(dsn)
	if e != nil || cfg.ConnConfig.Host != "127.0.0.1" || cfg.ConnConfig.Database != "smshub_ac_cmp_016" || cfg.ConnConfig.User != "smshub_ac_app" {
		t.Fatal("unsafe target")
	}
	ctx := context.Background()
	pool, e := pgxpool.NewWithConfig(ctx, cfg)
	if e != nil {
		t.Fatal("pool")
	}
	defer pool.Close()
	t.Setenv("SMSHUB_DB_APP_URL", dsn)
	email := strings.ToLower(randomValue()[:14]) + "@example.test"
	old, next := randomValue(), randomValue()
	provision := func(pass string, create bool) {
		t.Helper()
		args := []string{"--email", email}
		if create {
			args = append(args, "--create", "--role", "PLATFORM_ADMIN", "--full-name", "Test")
		}
		var out bytes.Buffer
		if SetPassword(args, strings.NewReader(pass+"\n"), &out) != nil || out.String() != "OK admin password updated for "+email+" (role=PLATFORM_ADMIN)\n" {
			t.Fatal("provision")
		}
	}
	provision(old, true)
	secret := make([]byte, 32)
	rand.Read(secret)
	router := chi.NewRouter()
	store := NewMemoryRefreshStore()
	RegisterSessions(router, secret, "https://app.test/", mockOIDC{}, ActiveAdmin(pool), store, pool)
	send := func(path string, body any, bearer string, cookies []*http.Cookie, want int) *httptest.ResponseRecorder {
		t.Helper()
		raw, _ := json.Marshal(body)
		req := httptest.NewRequest("POST", "/api/v1/auth/"+path, bytes.NewReader(raw))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Origin", "https://app.test")
		req.Header.Set("Idempotency-Key", fmt.Sprintf("01940000-0000-4000-8000-%012x", randomBytes(6)))
		if bearer != "" {
			req.Header.Set("Authorization", "Bearer "+bearer)
		}
		for _, c := range cookies {
			req.AddCookie(c)
			if c.Name == csrfCookie {
				req.Header.Set("X-CSRF-Token", c.Value)
			}
		}
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		if w.Code != want {
			t.Fatalf("%s expected %d got %d", path, want, w.Code)
		}
		if want == 401 && (!strings.Contains(w.Body.String(), "ERR-AUTH-001") || !strings.Contains(w.Header().Get("Content-Type"), "problem+json")) {
			t.Fatal("unauthorized problem")
		}
		return w
	}
	login := func(pass string, want int) *httptest.ResponseRecorder {
		return send("login", credentials{" " + strings.ToUpper(email) + " ", pass}, "", nil, want)
	}
	if _, err := pool.Exec(ctx, "UPDATE admin_users SET password_hash=NULL WHERE email=$1", email); err != nil {
		t.Fatal("unconfigure")
	}
	login(old, 401)
	provision(old, false)
	send("login", credentials{"unknown@example.test", old}, "", nil, 401)
	for i := 1; i <= 5; i++ {
		login(randomValue(), 401)
		var n int
		var locked bool
		if e = pool.QueryRow(ctx, "SELECT failed_login_count,coalesce(locked_until>now(),false) FROM admin_users WHERE email=$1", email).Scan(&n, &locked); e != nil || n != i || locked != (i == 5) {
			t.Fatal("failure counter", i)
		}
	}
	login(old, 401)
	provision(old, false)
	w := login(old, 200)
	var out struct {
		JWT string `json:"access_token"`
		TTL int    `json:"expires_in"`
	}
	if json.Unmarshal(w.Body.Bytes(), &out) != nil || out.TTL != 900 || len(w.Result().Cookies()) != 2 {
		t.Fatal("session shape")
	}
	c, e := VerifyAdminJWT(out.JWT, secret, time.Now())
	if e != nil || !c.HasRole(RolePlatformAdmin) {
		t.Fatal("JWT")
	}
	if strings.Contains(w.Body.String(), old) || strings.Contains(w.Body.String(), phcPrefix) {
		t.Fatal("session disclosure")
	}
	rotated := send("refresh", nil, "", w.Result().Cookies(), 200)
	change := func(cur string, want int) {
		send("change-password", map[string]string{"current_password": cur, "new_password": next}, out.JWT, nil, want)
	}
	send("change-password", map[string]string{"current_password": old, "new_password": string([]rune(next)[:11])}, out.JWT, nil, 422)
	change(randomValue(), 401)
	second := login(old, 200)
	change(old, 204)
	send("refresh", nil, "", second.Result().Cookies(), 401)
	send("refresh", nil, "", rotated.Result().Cookies(), 401)
	login(old, 401)
	after := login(next, 200)
	provision(randomValue(), false)
	send("refresh", nil, "", after.Result().Cookies(), 401)
	var count int
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM audit_logs WHERE actor_user_id=$1 AND action IN ('AUTH_LOGIN_PASSWORD','AUTH_PASSWORD_CHANGED') AND safe_details='{}'", c.UserID).Scan(&count); err != nil || count != 4 {
		t.Fatal("audit", count)
	}
	if _, err := pool.Exec(ctx, "UPDATE admin_users SET is_active=false,disabled_at=now() WHERE email=$1", email); err != nil {
		t.Fatal("disable")
	}
	login(next, 401)
}

// Exercise the exact DDL in an isolated transaction. The outer rollback keeps
// the disposable acceptances on the current schema even on test failure.
func TestDisposableMigration004(t *testing.T) {
	dsn := os.Getenv("SMSHUB_MIGRATION_TEST_URL")
	if dsn == "" {
		t.Skip("disposable owner only")
	}
	cfg, e := pgx.ParseConfig(dsn)
	if e != nil || cfg.Host != "127.0.0.1" || cfg.Database != "smshub_ac_cmp_016" || cfg.User != "postgres" {
		t.Fatal("unsafe database")
	}
	ctx := context.Background()
	c, e := pgx.ConnectConfig(ctx, cfg)
	if e != nil {
		t.Fatal("connect")
	}
	defer c.Close(ctx)
	tx, e := c.Begin(ctx)
	if e != nil {
		t.Fatal(e)
	}
	defer tx.Rollback(ctx)
	for i, step := range []string{"down", "up", "down", "up"} {
		sql, e := os.ReadFile(filepath.Join("../../../db/migrations", "004_admin_local_password_auth."+step+".sql"))
		if e != nil {
			t.Fatal(e)
		}
		if _, e = tx.Exec(ctx, string(sql)); e != nil {
			t.Fatal("DDL step", i, e)
		}
		var n int
		var exists bool
		if e = tx.QueryRow(ctx, "SELECT count(*),to_regclass('public.ux_admin_users_lower_email') IS NOT NULL FROM information_schema.columns WHERE table_schema='public' AND table_name='admin_users' AND column_name IN ('email','password_hash','password_updated_at','failed_login_count','locked_until')").Scan(&n, &exists); e != nil || step == "up" && (n != 5 || !exists) || step == "down" && (n != 0 || exists) {
			t.Fatal("migration parity", i, e)
		}
	}
}

func TestHashConcurrencyBound(t *testing.T) {
	svc := passwords{slots: make(chan struct{})}
	if _, _, err := svc.check(context.Background(), credentials{}, "", ""); err != errBusy {
		t.Fatal("hash capacity")
	}
}
