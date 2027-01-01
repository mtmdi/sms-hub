package crm

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/mtmdi/sms-hub/internal/domain/filterast"
	"github.com/mtmdi/sms-hub/internal/domain/jalali"
	"github.com/mtmdi/sms-hub/internal/modules/auth"
)

func TestProfileAndTehranAge(t *testing.T) {
	m, e := decode([]byte(`{"phone_e164":"۰۹۱۲‌۰۰۰۱۲۳۴","first_name":"  علي    ك ","birth_date":"2000-02-29","gender":"UNKNOWN","custom_attributes":{}}`))
	if e != nil || normalize(m) != nil || m["first_name"] != "علی ک" || m["phone_e164"] != "+989"+"120001234" {
		t.Fatal("canonicalization")
	}
	now := time.Date(2025, 2, 28, 20, 30, 0, 0, time.UTC)
	a, e := profile(m, now)
	if e != nil || a.BirthYear.Int16 != 2000 {
		t.Fatal(e)
	}
	if bucket("2000-02-29", 2000, now) != "25-34" || bucket("2000-02-29", 2000, now.Add(-time.Minute)) != "18-24" || bucket("", 2000, now) != "25-34" || bucket("", 0, now) != nil {
		t.Fatal("Tehran age")
	}
	if e = normalize(object{"phone_e164": "02112345678"}); e != incompatible {
		t.Fatal("landline")
	}
	if d, e := jalali.ParseBirthDate("14030101", now); e != nil || d.ISODate != "2024-03-20" {
		t.Fatal(e)
	}
	m["birth_year"] = json.Number("2001")
	if _, e = profile(m, now); e != incompatible {
		t.Fatal("inconsistent year")
	}
}
func TestRegistryTypesAndHistory(t *testing.T) {
	for _, v := range []struct{ kind, good, bad string }{
		{"STRING", `"a"`, "1"}, {"NUMBER", "12345678901234567890.123", `"1"`}, {"DATE", `"2024-02-29"`, `"2023-02-29"`}, {"BOOLEAN", "true", "1"}, {"ENUM", `"gold"`, `"silver"`}, {"STRING_ARRAY", `["ok"]`, `[null]`}} {
		d := filterast.CustomAttributeDef{DataType: filterast.AttributeDataType(v.kind), IsActive: true, EnumValues: []string{"gold"}}
		for _, value := range []string{v.good, v.bad, "null"} {
			m, e := decode([]byte(`{"tier":` + value + "}"))
			if e != nil {
				t.Fatal(e)
			}
			if (validateCustom(m, filterast.MapRegistry{"tier": d}) == nil) != (value == v.good) {
				t.Fatal(v.kind)
			}
			if validateCustom(m, nil) == nil {
				t.Fatal("unknown")
			}
		}
	}
	old := object{"attribute_key": "tier", "data_type": "ENUM", "display_label_fa": "سطح", "enum_options": []any{"gold"}, "is_active": false}
	if _, e := attribute(old, nil); e != nil {
		t.Fatal(e)
	}
	for _, kind := range []string{"STRING", "ENUM"} {
		_, e := attribute(object{"attribute_key": "tier", "display_label_fa": "x", "data_type": kind, "enum_options": []any{"silver"}}, old)
		if e != incompatible {
			t.Fatal("breaking update")
		}
	}
}
func TestASTLimitsAndBinding(t *testing.T) {
	reg := filterast.MapRegistry{"tier": {Key: "tier", DataType: "STRING", IsActive: true, IsFilterable: true}}
	attack := "x' OR TRUE --"
	leaf := object{"field": "custom.tier", "operator": "EQ", "value": attack}
	c, e := compile(leaf, reg, time.Now())
	if e != nil || strings.Contains(c.WhereSQL, attack) || len(c.Args) == 0 {
		t.Fatal("unsafe predicate", e)
	}
	for _, v := range []any{object{"predicate": "has_tag", "slug": "bad slug"}, object{"field": "gender", "operator": "BETWEEN", "value": []any{1, 2}}, object{"field": "gender", "operator": "EQ", "value": "bogus"}} {
		if _, e = compile(v, reg, time.Now()); e != badAST {
			t.Fatal(v)
		}
	}
	nested := leaf
	for i := 0; i < 8; i++ {
		nested = object{"op": "NOT", "children": []any{nested}}
	}
	if _, e = compile(nested, reg, time.Now()); e != badAST {
		t.Fatal("depth")
	}
	children := []any{}
	for i := 0; i < 20; i++ {
		children = append(children, leaf)
	}
	group := object{"op": "AND", "children": children}
	if _, e = compile(object{"op": "OR", "children": []any{group, group, group, group, group}}, reg, time.Now()); e != badAST {
		t.Fatal("node limit")
	}
	reg["tier"] = filterast.CustomAttributeDef{DataType: "STRING", IsFilterable: true}
	if _, e = compile(leaf, reg, time.Now()); e != badAST {
		t.Fatal("deactivated")
	}
}
func TestScopedCursor(t *testing.T) {
	s := NewService(nil, []byte("fixture"))
	b := boundary{uuid(), time.Now().UTC()}
	token := s.cursor("owner", b)
	got, e := s.open("owner", token)
	if e != nil || got != b {
		t.Fatal(e)
	}
	if _, e = s.open("other", token); e != bad {
		t.Fatal("scope")
	}
	if _, e = s.open("owner", "!"+token); e != bad {
		t.Fatal("tamper")
	}
}

type handlerFunc func(context.Context, request) (raw, error)

func (f handlerFunc) execute(c context.Context, r request) (raw, error) { return f(c, r) }
func TestHTTPContract(t *testing.T) {
	secret := []byte("fixture")
	actor := uuid()
	id := uuid()
	router := chi.NewRouter()
	RegisterRoutes(router, handlerFunc(func(ctx context.Context, r request) (raw, error) {
		if r.actor != actor {
			t.Fatal("principal")
		}
		if r.method == "PATCH" {
			return nil, stale
		}
		if r.kind == contacts && r.method == "POST" {
			if r.body["phone_e164"] != "+989"+"120001234" {
				t.Fatal("phone")
			}
			return encode(object{"contact_id": id, "updated_at": "2025-01-01T00:00:00+00:00"}), nil
		}
		return encode(object{}), nil
	}), auth.BearerAuthMiddleware(secret, time.Now))
	call := func(role, method, path, body string, status int, code string) {
		claims := auth.AdminClaims{Subject: "admin", UserID: actor, Roles: []string{role}, ExpiresAt: time.Now().Add(time.Hour).Unix()}
		jwt, e := auth.SignAdminJWT(claims, secret)
		if e != nil {
			t.Fatal(e)
		}
		req := httptest.NewRequest(method, "/api/v1/"+path, strings.NewReader(body))
		if role != "" {
			req.Header.Set("Authorization", "Bearer "+jwt)
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Idempotency-Key", "12345678-1234-4234-8234-123456789012")
		if method == "PATCH" && status != 428 {
			req.Header.Set("If-Match", "stale")
		}
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		if w.Code != status || !strings.Contains(w.Body.String(), code) {
			t.Fatalf("%s %s: %d %s", method, path, w.Code, w.Body.String())
		}
		if status >= 400 && (!strings.HasPrefix(w.Header().Get("Content-Type"), "application/problem+json") || w.Header().Get("X-Request-Id") == "") {
			t.Fatal("problem headers")
		}
		if status == 201 && path == "contacts" && w.Header().Get("ETag") == "" {
			t.Fatal("missing etag")
		}
	}
	const op = "CRM_OCR_OPERATOR"
	call(op, "POST", "contacts", `{"phone_e164":"۰۹۱۲۰۰۰۱۲۳۴"}`, 201, "contact_id")
	call("", "GET", "contacts", "", 401, "ERR-AUTH-001")
	call("ANALYST", "GET", "contacts", "", 403, "ERR-AUTH-002")
	call("CAMPAIGN_MANAGER", "POST", "custom-attributes", "{}", 403, "ERR-AUTH-002")
	call(op, "POST", "contacts", `{"age":12}`, 422, "ERR-SYS-006")
	call(op, "POST", "contacts", `{"gender":"A","gender":"B"}`, 422, "ERR-SYS-006")
	call(op, "PATCH", "contacts/"+id, `{"gender":"MALE"}`, 428, "ERR-SYS-007")
	call(op, "PATCH", "contacts/"+id, `{"gender":"MALE"}`, 412, "ERR-SYS-004")
	call(op, "POST", "contacts/"+id+"/opt-out", "{}", 200, "")
	call("CAMPAIGN_MANAGER", "POST", "segments/preview", `{"filter_ast":{}}`, 200, "")
	call("CAMPAIGN_MANAGER", "POST", "segments/preview", `{"filter_ast":{},"business_id":"`+id+`"}`, 200, "")
	call("CAMPAIGN_MANAGER", "POST", "segments/preview", `{"filter_ast":{},"business_id":"bad"}`, 422, "ERR-SYS-006")
}
func TestRedactedDatabaseError(t *testing.T) {
	w := httptest.NewRecorder()
	phone := "+989" + strings.Repeat("1", 9)
	problem(w, httptest.NewRequest(http.MethodGet, "/", nil), errors.New(phone))
	if bytes.Contains(w.Body.Bytes(), []byte(phone)) {
		t.Fatal("raw phone in error")
	}
}

func TestRouteMatrixAndRateWindow(t *testing.T) {
	if len(routes) != 16 {
		t.Fatal("CRM route count")
	}
	seen := map[string]bool{}
	for _, route := range routes {
		key := route.method + route.path
		if seen[key] {
			t.Fatal("duplicate route")
		}
		seen[key] = true
		for _, role := range route.roles {
			if role == "ANALYST" || role == "CAMPAIGN_MANAGER" && (route.kind == contacts || route.kind == optout) {
				t.Fatal("PII role leak")
			}
		}
	}
	var l limiter
	w := httptest.NewRecorder()
	if !l.allow(w, "actor", 1) || l.allow(w, "actor", 1) || !l.allow(w, "other", 1) || w.Header().Get("Retry-After") == "" {
		t.Fatal("rate limit")
	}
}
func TestMutationHeadersAndBody(t *testing.T) {
	for _, v := range []struct {
		body, key, ct string
		want          error
	}{
		{"{}", "", "application/json", bad},
		{"{}", "12345678-1234-4234-8234-123456789012", "text/plain", fault("ERR-SYS-005")},
		{"{}", "12345678-1234-4234-8234-123456789012", "application/json", invalid},
	} {
		r := httptest.NewRequest("POST", "/api/v1/contacts", strings.NewReader(v.body))
		r.Header.Set("Idempotency-Key", v.key)
		r.Header.Set("Content-Type", v.ct)
		if _, e := parseRequest(r, routes[3], uuid()); e != v.want {
			t.Fatal(e)
		}
	}
}
func TestConsentRejectsUnverifiedEvidence(t *testing.T) {
	s := NewService(nil, nil)
	if s.InboundOptOut(context.Background(), VerifiedSignal{Keyword: "لغو۱۱"}) == nil {
		t.Fatal("unauthenticated")
	}
	if s.ReOptIn(context.Background(), "0912"+"0001234", "0912"+"0001235", "evidence", time.Now()) == nil {
		t.Fatal("mismatched phone")
	}
}
func TestConcurrentCursors(t *testing.T) {
	s := NewService(nil, []byte("fixture"))
	done := make(chan bool, 32)
	for i := 0; i < 32; i++ {
		go func() {
			b := boundary{ID: uuid(), At: time.Now().UTC()}
			got, e := s.open("principal", s.cursor("principal", b))
			done <- e == nil && got == b
		}()
	}
	for i := 0; i < 32; i++ {
		if !<-done {
			t.Fatal("concurrent cursor")
		}
	}
}

func TestServerSearchAndTags(t *testing.T) {
	if normalizedQuery("  كيان ۱۲ ") != "کیان 12" {
		t.Fatal("search normalization")
	}
	for _, tc := range []struct{ kind, method, body string }{
		{"contact_tags", "PUT", `{"tag_ids":[]}`}, {"tags", "POST", `{"slug":"vip","label_fa":"ویژه"}`}, {"tags", "DELETE", ""},
	} {
		req := httptest.NewRequest(tc.method, "/api/v1/tags", strings.NewReader(tc.body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Idempotency-Key", "12345678-1234-4234-8234-123456789012")
		if _, e := parseRequest(req, endpoint{tc.method, "", tc.kind, operators}, uuid()); e != nil {
			t.Fatal(tc.method, e)
		}
	}
}
