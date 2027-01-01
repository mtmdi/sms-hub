package crm

import (
	"context"

	"errors"
	"io"
	"mime"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/mtmdi/sms-hub/internal/modules/auth"
	"github.com/mtmdi/sms-hub/internal/platform/httpx"
)

type endpoint struct {
	method, path, kind string
	roles              []string
}

var admin = []string{"PLATFORM_ADMIN"}
var operators = []string{"PLATFORM_ADMIN", "CRM_OCR_OPERATOR"}
var managers = []string{"PLATFORM_ADMIN", "CRM_OCR_OPERATOR", "CAMPAIGN_MANAGER"}
var routes = []endpoint{
	{"POST", "/api/v1/custom-attributes", attributes, admin},
	{"GET", "/api/v1/custom-attributes", attributes, managers},
	{"PATCH", "/api/v1/custom-attributes/{attribute_key}", attributes, admin},
	{"POST", "/api/v1/contacts", contacts, operators},
	{"GET", "/api/v1/contacts", contacts, operators},
	{"GET", "/api/v1/contacts/{contact_id}", contacts, operators},
	{"PATCH", "/api/v1/contacts/{contact_id}", contacts, operators},
	{"POST", "/api/v1/contacts/{contact_id}/opt-out", optout, operators},
	{"POST", "/api/v1/segments/preview", previewOp, managers},
	{"POST", "/api/v1/segments", segments, managers},
	{"GET", "/api/v1/segments", segments, managers},
	{"PATCH", "/api/v1/segments/{segment_id}", segments, managers},
	{"GET", "/api/v1/tags", "tags", managers},
	{"POST", "/api/v1/tags", "tags", operators},
	{"DELETE", "/api/v1/tags/{tag_id}", "tags", operators},
	{"PUT", "/api/v1/contacts/{contact_id}/tags", "contact_tags", operators},
}

type backend interface {
	execute(context.Context, request) (raw, error)
}
type limiter struct {
	sync.Mutex
	minute int64
	counts map[string]int
}

func (l *limiter) allow(w http.ResponseWriter, key string, max int) bool {
	l.Lock()
	defer l.Unlock()
	now := time.Now().Unix()
	if l.minute != now/60 {
		l.minute = now / 60
		l.counts = make(map[string]int)
	}
	reset := (l.minute + 1) * 60
	h := w.Header()
	h.Set("X-RateLimit-Limit", strconv.Itoa(max))
	h.Set("X-RateLimit-Reset", strconv.FormatInt(reset, 10))
	if l.counts[key] >= max {
		h.Set("Retry-After", strconv.FormatInt(reset-now, 10))
		h.Set("X-RateLimit-Remaining", "0")
		return false
	}
	l.counts[key]++
	h.Set("X-RateLimit-Remaining", strconv.Itoa(max-l.counts[key]))
	return true
}
func requestID(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := r.Header.Get("X-Request-Id")
		if !httpx.IsUUID(id) {
			id = uuid()
			r.Header.Set("X-Request-Id", id)
		}
		w.Header().Set("X-Request-Id", id)
		w.Header().Set("Cache-Control", "no-store")
		next.ServeHTTP(w, r)
	})
}
func RegisterRoutes(router chi.Router, svc backend, bearer func(http.Handler) http.Handler) {
	var limits limiter
	for _, ep := range routes {
		router.With(requestID, bearer, auth.RequireRoles(ep.roles...)).MethodFunc(ep.method, ep.path, func(w http.ResponseWriter, r *http.Request) {
			actor, _ := auth.AdminFromContext(r.Context())
			max := 30
			if ep.method == "GET" {
				max = 120
			}
			if ep.kind == previewOp {
				max = 20
			}
			if !limits.allow(w, actor.UserID+ep.method+ep.path, max) {
				problem(w, r, fault("ERR-SYS-008"))
				return
			}
			req, e := parseRequest(r, ep, actor.UserID)
			if e != nil {
				problem(w, r, e)
				return
			}
			b, e := svc.execute(r.Context(), req)
			if e != nil {
				problem(w, r, e)
				return
			}
			m, e := decode(b)
			if e != nil {
				problem(w, r, errors.New("CRM output"))
				return
			}
			wireTimes(m)
			if tag := etag(m); tag != "" {
				w.Header().Set("ETag", tag)
			}
			status := 200
			if req.method == "POST" && req.kind != previewOp && req.kind != optout {
				status = 201
			}
			httpx.WriteJSON(w, status, m)
		})
	}
}
func wireTimes(m object) {
	for _, k := range []string{"created_at", "updated_at", "age_recorded_at", "opt_out_at", "telecom_blacklisted_at", "last_preview_at"} {
		if at, e := time.Parse(time.RFC3339Nano, str(m[k])); e == nil {
			m[k] = at.UTC().Format(time.RFC3339Nano)
		}
	}
	rows, _ := m["data"].([]any)
	for _, row := range rows {
		if item, ok := row.(object); ok {
			wireTimes(item)
		}
	}
}
func parseRequest(r *http.Request, ep endpoint, actor string) (request, error) {
	x := request{kind: ep.kind, actor: actor, method: ep.method, query: r.URL.Query()}
	params, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil {
		return x, bad
	}
	x.query = params
	if ep.kind == contacts && ep.method == "GET" && params.Has("business_id") {
		if len(params["business_id"]) != 1 || !uid(params.Get("business_id")).Valid {
			return x, bad
		}
		x.business = params.Get("business_id")
		params.Del("business_id")
	}
	for _, name := range []string{"tag_id", "contact_id", "segment_id", "attribute_key"} {
		if id := chi.URLParam(r, name); id != "" {
			if name == "attribute_key" {
				if !keyPattern.MatchString(id) {
					return x, bad
				}
			} else if !validID(id, '7') {
				return x, bad
			}
			x.id = id
		}
	}
	if ep.method == "DELETE" {
		if r.URL.RawQuery != "" {
			return x, bad
		}
		return x, nil
	}
	if (params.Has("q") || params.Has("tag_id")) && (ep.kind != contacts || x.id != "") {
		return x, bad
	}
	if ep.method == "GET" {

		if x.id != "" && len(params) != 0 {
			return x, bad
		}
		return x, nil
	}
	if r.URL.RawQuery != "" {
		return x, bad
	}
	if ep.method == "PATCH" {
		x.match = r.Header.Get("If-Match")
		if x.match == "" {
			return x, missing
		}
		if len(r.Header.Values("If-Match")) != 1 {
			return x, stale
		}
	} else if ep.kind != previewOp && ep.method != "PUT" {
		x.key = r.Header.Get("Idempotency-Key")
		if !validID(x.key, '4') || len(r.Header.Values("Idempotency-Key")) != 1 {
			return x, bad
		}
	}
	ct, _, e := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if e != nil || ct != "application/json" {
		return x, fault("ERR-SYS-005")
	}
	b, e := io.ReadAll(io.LimitReader(r.Body, 1048577))
	if e != nil || len(b) > 1048576 {
		return x, bad
	}
	x.body, e = decode(b)
	if e != nil {
		return x, e
	}
	if ep.method == "PATCH" && len(x.body) == 0 {
		return x, invalid
	}
	allowed := ""
	switch ep.kind {
	case "tags":
		allowed = "slug label_fa"
	case "contact_tags":
		allowed = "tag_ids"
	case attributes:
		allowed = "display_label_fa data_type enum_options is_active is_filterable"
		if ep.method == "POST" {
			allowed += " attribute_key"
		}
	case contacts:
		allowed = "phone_e164 first_name last_name gender birth_date birth_year age_recorded_at province_id city_id custom_attributes"
	case segments:
		allowed = "name filter_ast ast_schema_version"
	case previewOp:
		allowed = "filter_ast ast_schema_version business_id"
	case optout:
		allowed = "business_id"
	}
	if b, ok := x.body["business_id"]; ok {
		x.business = str(b)
		if !uid(x.business).Valid {
			return x, invalid
		}
	}
	if e = fields(x.body, allowed); e != nil {
		return x, e
	}
	if ep.method == "POST" {
		required := map[string]string{attributes: "attribute_key display_label_fa data_type", contacts: "phone_e164", segments: "name filter_ast", previewOp: "filter_ast"}
		for _, k := range strings.Fields(required[ep.kind]) {
			if x.body[k] == nil {
				return x, invalid
			}
		}
	}
	if ep.kind == "tags" || ep.kind == "contact_tags" {
		return x, nil
	}
	return x, normalize(x.body)
}

var statuses = map[fault]int{
	"ERR-BIZ-001": 404, bad: 400, conflict: 409, busy: 409, stale: 412, missing: 428, invalid: 422, "ERR-SYS-005": 415, "ERR-SYS-008": 429, "ERR-SYS-009": 500, "ERR-SYS-010": 503,
	"ERR-CRM-001": 409, "ERR-CRM-002": 404, incompatible: 422, "ERR-CRM-004": 409, "ERR-CRM-005": 404, badAST: 422, "ERR-CRM-007": 404,
}

func problem(w http.ResponseWriter, r *http.Request, e error) {
	var code fault
	var pg *pgconn.PgError
	if !errors.As(e, &code) {
		code = "ERR-SYS-010"
		if errors.As(e, &pg) {
			switch pg.ConstraintName {
			case "ux_contacts_phone_e164":
				code = "ERR-CRM-004"
			case "custom_attribute_definitions_pkey":
				code = "ERR-CRM-001"
			default:
				if strings.HasPrefix(pg.Code, "22") || strings.HasPrefix(pg.Code, "23") {
					code = incompatible
				}
			}
		}
	}
	if code == busy {
		w.Header().Set("Retry-After", "1")
	}
	status := statuses[code]
	if status == 0 {
		code = "ERR-SYS-009"
		status = 500
	}
	title := http.StatusText(status)
	typ := "urn:crm:problem:" + strings.ToLower(strings.ReplaceAll(strings.TrimPrefix(string(code), "ERR-"), "-", ":"))
	httpx.WriteProblem(w, r, httpx.ProblemDetails{Status: status, Title: title, Detail: title, Type: typ, ErrorCode: string(code), TraceID: r.Header.Get("X-Request-Id")})
}
