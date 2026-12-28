package analytics

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/mtmdi/sms-hub/internal/modules/auth"
	db "github.com/mtmdi/sms-hub/internal/platform/db/sqlcgen"
	"github.com/mtmdi/sms-hub/internal/platform/httpx"
	"github.com/mtmdi/sms-hub/internal/ports"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

type Reports struct {
	pool   *pgxpool.Pool
	cursor cipher.AEAD
	mu     sync.Mutex
	minute int64
	counts map[string]int
}

func RegisterRoutes(r chi.Router, pool *pgxpool.Pool, key []byte, bearer func(http.Handler) http.Handler) {
	sum := sha256.Sum256(append([]byte("analytics/v1:"), key...))
	block, _ := aes.NewCipher(sum[:])
	a, _ := cipher.NewGCM(block)
	reports := &Reports{pool: pool, cursor: a}
	for _, op := range []string{"summary", "breakdown"} {
		r.With(bearer, auth.RequireRoles("PLATFORM_ADMIN", "CAMPAIGN_MANAGER", "ANALYST")).Get("/api/v1/campaigns/{campaign_id}/analytics/"+op, func(w http.ResponseWriter, r *http.Request) { reports.serve(w, r, op) })
	}
}

type page struct {
	At    time.Time
	After string
}

func (a *Reports) seal(p page, scope []byte) string {
	n := make([]byte, a.cursor.NonceSize())
	if _, e := rand.Read(n); e != nil {
		panic(e)
	}
	b, _ := json.Marshal(p)
	return base64.RawURLEncoding.EncodeToString(a.cursor.Seal(n, n, b, scope))
}
func (a *Reports) open(token string, scope []byte, p *page) bool {
	data, e := base64.RawURLEncoding.DecodeString(token)
	n := a.cursor.NonceSize()
	if e != nil || len(data) <= n || len(token) > 1024 {
		return false
	}
	b, e := a.cursor.Open(nil, data[:n], data[n:], scope)
	return e == nil && json.Unmarshal(b, p) == nil
}

var dimension = regexp.MustCompile(`^(city|province|gender|age_bucket|device_family|os_family|custom\.[a-z][a-z0-9_]{0,63})$`)

type bucket struct {
	From  int  `json:"from_sec"`
	To    *int `json:"to_sec"`
	Count int  `json:"count"`
}

func histogram(times []float64) ([]bucket, int) {
	bounds := []int{0, 60, 300, 3600, 86400}
	bins := make([]bucket, len(bounds))
	missing := 0
	for i, v := range bounds {
		bins[i].From = v
		if i+1 < len(bounds) {
			bins[i].To = &bounds[i+1]
		}
	}
	for _, v := range times {
		if v < 0 {
			missing++
			continue
		}
		for i, b := range bins {
			if b.To == nil || v < float64(*b.To) {
				bins[i].Count++
				break
			}
		}
	}
	return bins, missing
}
func (a *Reports) quota(key string, w http.ResponseWriter) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	now := time.Now().Unix()
	if a.minute != now/60 {
		a.minute = now / 60
		a.counts = map[string]int{}
	}
	a.counts[key]++
	h := w.Header()
	h.Set("X-RateLimit-Limit", "30")
	h.Set("X-RateLimit-Remaining", fmt.Sprint(max(0, 30-a.counts[key])))
	h.Set("X-RateLimit-Reset", fmt.Sprint((a.minute+1)*60))
	if a.counts[key] > 30 {
		h.Set("Retry-After", fmt.Sprint(60-now%60))
		return false
	}
	return true
}
func (a *Reports) serve(w http.ResponseWriter, r *http.Request, op string) {
	id := chi.URLParam(r, "campaign_id")
	actor, _ := auth.AdminFromContext(r.Context())
	trace := r.Header.Get("X-Request-Id")
	if !httpx.IsUUID(trace) {
		trace = ports.NewEventID()
	}
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Request-Id", trace)
	fail := func(status int, code string) {
		httpx.WriteProblem(w, r, httpx.ProblemDetails{Status: status, Title: http.StatusText(status), Detail: http.StatusText(status), ErrorCode: code, TraceID: trace, Instance: "urn:request:" + trace, Type: "urn:crm:problem:" + strings.ToLower(strings.ReplaceAll(code[4:], "-", ":"))})
	}
	if !a.quota(actor.UserID+op, w) {
		fail(429, "ERR-SYS-008")
		return
	}
	v, e := url.ParseQuery(r.URL.RawQuery)
	if e != nil || !httpx.IsUUID(id) || id[14] != '7' || id != strings.ToLower(id) || !strings.ContainsRune("89ab", rune(id[19])) {
		fail(400, "ERR-SYS-001")
		return
	}
	for k, x := range v {
		if op == "summary" || len(x) != 1 || x[0] == "" || !slices.Contains([]string{"limit", "cursor", "group_by"}, k) {
			fail(400, "ERR-SYS-001")
			return
		}
	}
	limit := 20
	if v.Has("limit") {
		limit, e = strconv.Atoi(v.Get("limit"))
		if e != nil || limit < 1 || limit > 100 {
			fail(400, "ERR-SYS-001")
			return
		}
	}
	group := v.Get("group_by")
	if op == "breakdown" && !dimension.MatchString(group) {
		fail(422, "ERR-LNK-004")
		return
	}
	scope, _ := json.Marshal([]string{id, actor.UserID, group})
	p := page{At: time.Now().UTC().Truncate(time.Microsecond)}
	if v.Has("cursor") && !a.open(v.Get("cursor"), scope, &p) {
		fail(400, "ERR-SYS-001")
		return
	}
	out := map[string]any{"campaign_id": id, "as_of": p.At}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	e = pgx.BeginTxFunc(ctx, a.pool, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}, func(tx pgx.Tx) error {
		var exists bool
		if e := tx.QueryRow(ctx, "SELECT EXISTS(SELECT FROM campaigns WHERE campaign_id=$1 AND deleted_at IS NULL)", id).Scan(&exists); e != nil {
			return e
		}
		if !exists {
			return pgx.ErrNoRows
		}
		q := db.New(tx)
		if op == "summary" {
			data, e := q.CampaignFunnel(ctx, db.CampaignFunnelParams{Cid: id, Cutoff: p.At})
			if e != nil {
				return e
			}
			// Without a reconciled coverage watermark the count is a lower bound.
			var exposed bool
			if err := tx.QueryRow(ctx, "SELECT EXISTS(SELECT FROM short_links WHERE campaign_id=$1 AND activated_at <= $2)", id, p.At).Scan(&exposed); err != nil {
				return err
			}
			out["click_capture_partial"] = exposed
			decoder := json.NewDecoder(strings.NewReader(string(data)))
			decoder.UseNumber()
			return decoder.Decode(&out)
		}
		if key, custom := strings.CutPrefix(group, "custom."); custom {
			if !slices.Contains(strings.Split(os.Getenv("ANALYTICS_REPORTABLE_KEYS"), ","), key) {
				return denied
			}
			if e := tx.QueryRow(ctx, "SELECT EXISTS(SELECT FROM custom_attribute_definitions WHERE attribute_key=$1 AND is_active AND is_filterable)", key).Scan(&exists); e != nil {
				return e
			}
			if !exists {
				return denied
			}
		}
		data, e := q.ClickGroups(ctx, db.ClickGroupsParams{Cid: id, Cutoff: p.At, Dimension: group, AfterKey: p.After, PageSize: int32(limit + 1)})
		if e != nil {
			return e
		}
		times, e := q.FirstClickTimes(ctx, db.FirstClickTimesParams{Cid: id, Cutoff: p.At})
		if e != nil {
			return e
		}
		var next any
		if len(data) > limit {
			data = data[:limit]
			p.After = data[limit-1].GroupKey
			next = a.seal(p, scope)
		}
		out["data"] = data
		out["group_by"] = group
		out["meta"] = map[string]any{"has_more": next != nil, "next_cursor": next}
		out["time_to_first_click_histogram"], out["histogram_missing_count"] = histogram(times)
		return nil
	})
	switch {
	case errors.Is(e, pgx.ErrNoRows):
		fail(404, "ERR-CMP-002")
	case errors.Is(e, denied):
		fail(422, "ERR-LNK-004")
	case e != nil:
		fail(503, "ERR-SYS-010")
	default:
		httpx.WriteJSON(w, 200, out)
	}
}

var denied = errors.New("unapproved reporting dimension")
