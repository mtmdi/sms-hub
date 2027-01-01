package businesses

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/mtmdi/sms-hub/internal/modules/auth"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

type stub struct{}

func (stub) Verify(context.Context, string) (bool, error) { return true, nil }
func TestBusinessAPI(t *testing.T) {
	for _, s := range []string{"localhost", "127.0.0.1", "bad.internal", "a.lan", "a@b.com"} {
		if validHost(s) {
			t.Fatal(s)
		}
	}
	ctx := context.Background()
	var p *pgxpool.Pool
	if d := os.Getenv("SMSHUB_DISPOSABLE_PG_URL"); d != "" {
		cfg, e := pgxpool.ParseConfig(d)
		if e != nil || cfg.ConnConfig.Host != "127.0.0.1" || cfg.ConnConfig.Database != "smshub_ac_cmp_016" {
			t.Fatal("requires disposable database")
		}
		p, e = pgxpool.NewWithConfig(ctx, cfg)
		if e != nil {
			t.Fatal(e)
		}
		defer p.Close()
		if _, e = p.Exec(ctx, "INSERT INTO admin_users(admin_user_id,identity_issuer,identity_subject,display_name,roles) VALUES('01940000-0000-7000-8000-000000000001','test','biz','test',ARRAY['PLATFORM_ADMIN']) ON CONFLICT DO NOTHING"); e != nil {
			t.Fatal(e)
		}
	}
	r := chi.NewRouter()
	key := []byte(strings.Repeat("x", 32))
	RegisterRoutes(r, p, auth.BearerAuthMiddleware(key, time.Now), stub{})
	role := "UNKNOWN"
	i := time.Now().UnixNano() % 100000000000
	call := func(method, path, body string, status int) map[string]any {
		t.Helper()
		i++
		token, _ := auth.SignAdminJWT(auth.AdminClaims{Subject: "test", UserID: "01940000-0000-7000-8000-000000000001", Roles: []string{role}, ExpiresAt: time.Now().Unix() + 60}, key)
		req := httptest.NewRequest(method, "/api/v1/businesses"+path, strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Idempotency-Key", fmt.Sprintf("01940000-0000-4000-8000-%012d", i))
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		if w.Code != status {
			t.Fatalf("%s %s: %d %s", method, path, w.Code, w.Body)
		}
		var m map[string]any
		if status != 204 && json.Unmarshal(w.Body.Bytes(), &m) != nil {
			t.Fatal("json")
		}
		return m
	}
	call("GET", "", "", 403)
	role = "PLATFORM_ADMIN"
	call("POST", "", "{\"code\":\"!\"}", 422)
	if p == nil {
		return
	}
	create := func() string {
		return "/" + call("POST", "", fmt.Sprintf(`{"code":"b%d","name_fa":"Test"}`, i), 201)["business_id"].(string)
	}
	a, b := create(), create()
	call("GET", "?limit=1", "", 200)
	call("PATCH", a, `{"matomo_site_id":9}`, 200)
	for j := 0; j < 2; j++ {
		body := fmt.Sprintf(`{"hostname":"Test%d.ir","domain_role":"SHORT_LINK"}`, i)
		d := a + "/domains/" + call("POST", a+"/domains", body, 201)["domain_id"].(string)
		if call("POST", b+"/domains", body, 409)["error_code"] != "ERR-BIZ-002" {
			t.Fatal("duplicate")
		}
		call("PATCH", d, `{"status":"ACTIVE"}`, 422)
		call("POST", d+"/verify", "", 200)
		call("PATCH", d, `{"is_primary":true}`, 200)
		if j == 1 {
			list := call("GET", a+"/domains", "", 200)["items"].([]any)
			count := 0
			for _, v := range list {
				if v.(map[string]any)["is_primary"] == true {
					count++
				}
			}
			if count != 1 {
				t.Fatal(count)
			}
			call("DELETE", d, "", 204)
		}
	}
	var line string
	e := p.QueryRow(ctx, "WITH provider AS (INSERT INTO sms_providers(provider_id,provider_code,account_key,account_line_type,credentials_ref,low_balance_threshold_irr) VALUES(gen_random_uuid(),'ASANAK',gen_random_uuid()::text,'PROMOTIONAL','MOCK',0) RETURNING provider_id) INSERT INTO sms_sender_lines(line_id,provider_id,line_number,line_type,is_active) SELECT gen_random_uuid(),provider_id,'12345','PROMOTIONAL',true FROM provider RETURNING line_id::text").Scan(&line)
	if e != nil {
		t.Fatal(e)
	}
	for _, id := range []string{a, b} {
		call("PUT", id+"/sender-lines", fmt.Sprintf(`{"sender_lines":[{"sender_line_id":"%s","is_default":true}]}`, line), 200)
		if len(call("GET", id, "", 200)["sender_lines"].([]any)) != 1 {
			t.Fatal("assignment")
		}
	}
}

func TestBusinessReadRoles(t *testing.T) {
	key := []byte("test")
	r := chi.NewRouter()
	register(r, auth.BearerAuthMiddleware(key, time.Now), stub{}, func(context.Context, func(pgx.Tx) error) error { return nil })
	for _, role := range []string{"MARKETING_OPERATOR", "ANALYST_VIEWER", "ANALYST", "CRM_OCR_OPERATOR", "CAMPAIGN_MANAGER"} {
		token, _ := auth.SignAdminJWT(auth.AdminClaims{Subject: "test", Roles: []string{role}, ExpiresAt: time.Now().Unix() + 60}, key)
		for _, ep := range endpoints {
			method, path, _ := strings.Cut(ep, " ")
			path = strings.ReplaceAll(path, "{business_id}", "01940000-0000-7000-8000-000000000001")
			req := httptest.NewRequest(method, "/api/v1/businesses"+path, nil)
			req.Header.Set("Authorization", "Bearer "+token)
			w := httptest.NewRecorder()
			r.ServeHTTP(w, req)
			want := 403
			if method == "GET" {
				want = 200
			}
			if w.Code != want {
				t.Errorf("%s %s: %d", role, ep, w.Code)
			}
		}
	}
}
