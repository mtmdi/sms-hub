package analytics

import (
	"context"
	"errors"
	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/mtmdi/sms-hub/internal/modules/auth"
	db "github.com/mtmdi/sms-hub/internal/platform/db/sqlcgen"
	"github.com/mtmdi/sms-hub/internal/ports"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

type ledger struct {
	db.Querier
	at     time.Time
	seen   map[string]bool
	events []db.RecordClickParams
	scoped bool
	queued int
}

func (l *ledger) ClickDispatch(context.Context, string) (db.ClickDispatchRow, error) {
	return db.ClickDispatchRow{Scoped: l.scoped, DispatchedAt: pgtype.Timestamptz{Time: l.at, Valid: true}}, nil
}
func (l *ledger) ClaimClick(_ context.Context, p db.ClaimClickParams) (int64, error) {
	key := string(p.DedupKey)
	if l.seen[key] {
		return 0, nil
	}
	l.seen[key] = true
	return 1, nil
}
func (l *ledger) RecordClick(_ context.Context, p db.RecordClickParams) (int64, error) {
	l.events = append(l.events, p)
	return 1, nil
}
func (l *ledger) EnqueueHumanClick(_ context.Context, p db.EnqueueHumanClickParams) error {
	if l.events[len(l.events)-1].Eid != p.OutboxID {
		return errors.New("missing ledger row")
	}
	l.queued++
	return nil
}
func TestClickLedger(t *testing.T) {
	l := &ledger{seen: map[string]bool{}, at: time.Now()}
	for _, tc := range []struct {
		method, ua string
		delay      int
		reason     string
	}{
		{"GET", "iPhone", 2, ""}, {"GET", "Android", 4, ""}, {"HEAD", "Safari", 4, "PREVIEW_METHOD"}, {"OPTIONS", "Safari", 3, "PREVIEW_METHOD"}, {"GET", "Safari", 1, "EARLY_DATACENTER"}, {"GET", "TelegramBot", 3, "KNOWN_BOT_UA"}, {"GET", "WhatsApp", 4, "KNOWN_BOT_UA"}, {"GET", "Applebot", 3, "KNOWN_BOT_UA"}, {"GET", "Google-PageRenderer", 6, "KNOWN_BOT_UA"}, {"GET", "curl/8", 4, "KNOWN_BOT_UA"},
	} {
		c := ports.Click{ID: ports.NewEventID(), Code: "aBc123", Token: strings.Repeat("a", 32), Class: "HUMAN_CANDIDATE", At: l.at.Add(time.Duration(tc.delay) * time.Second), UA: tc.ua, Method: tc.method, Cloud: true}
		for range 2 {
			if e := persist(context.Background(), l, c); e != nil {
				t.Fatal(e)
			}
		}
		row := l.events[len(l.events)-1]
		if row.Reason != tc.reason || row.Bot != (tc.reason != "") {
			t.Fatal(tc, row.Reason)
		}
	}
	if len(l.events) != 10 || l.queued != 2 || l.events[0].Os != "iOS" || l.events[1].Os != "Android" {
		t.Fatal("unexpected aggregation")
	}
	l.scoped = true
	c := ports.Click{ID: ports.NewEventID(), Code: "aBc123", Token: strings.Repeat("a", 32), Class: "HUMAN_CANDIDATE", At: l.at.Add(time.Minute), UA: "Android", Method: "GET"}
	if e := persist(context.Background(), l, c, "99"); e != nil || len(l.events) != 11 || l.queued != 2 {
		t.Fatal("unconfigured business must stay first-party only")
	}
	if !errors.Is((Worker{}).ingest(context.Background(), []byte("{")), malformed) {
		t.Fatal("invalid event")
	}
}
func TestDimensionsAndDecay(t *testing.T) {
	for _, key := range []string{"city", "province", "gender", "age_bucket", "os_family", "device_family", "custom.tier"} {
		if !dimension.MatchString(key) {
			t.Fatal(key)
		}
	}
	for _, key := range []string{"contact_id", "phone", "custom.x.y", "custom.X", "custom.x'"} {
		if dimension.MatchString(key) {
			t.Fatal(key)
		}
	}
	bins, missing := histogram([]float64{-1, 0, 59.9, 60, 300, 3600, 86400})
	if missing != 1 || bins[4].To != nil {
		t.Fatal(bins)
	}
	for i, n := range []int{2, 1, 1, 1, 1} {
		if bins[i].Count != n {
			t.Fatal(bins)
		}
	}
}
func TestReportsAuthAndValidation(t *testing.T) {
	r := chi.NewRouter()
	key := []byte(strings.Repeat("k", 32))
	RegisterRoutes(r, nil, key, auth.BearerAuthMiddleware(key, time.Now))
	for _, tc := range []struct {
		role, path string
		status     int
	}{
		{"", "summary", 401}, {"OCR_REVIEWER", "summary", 403}, {"ANALYST", "summary?extra=1", 400}, {"ANALYST", "breakdown?group_by=phone", 422}, {"ANALYST", "breakdown?group_by=city&cursor=bogus", 400},
	} {
		w := httptest.NewRecorder()
		req := httptest.NewRequest("GET", "/api/v1/campaigns/"+ports.NewEventID()+"/analytics/"+tc.path, nil)
		if tc.role != "" {
			token, e := auth.SignAdminJWT(auth.AdminClaims{Subject: "admin", UserID: ports.NewEventID(), Roles: []string{tc.role}, ExpiresAt: time.Now().Unix() + 60}, key)
			if e != nil {
				t.Fatal(e)
			}
			req.Header.Set("Authorization", "Bearer "+token)
		}
		r.ServeHTTP(w, req)
		if w.Code != tc.status {
			t.Fatal(tc, w.Code, w.Body.String())
		}
	}
	if e := (Management{}).Expire(context.Background(), "aBc123", 1); e != denied {
		t.Fatal("unauthorized expiry")
	}
}

func TestFrozenSite(t *testing.T) {
	for _, x := range []struct {
		site           int32
		fallback, want string
	}{{99, "1", "99"}, {0, "1", "1"}, {0, "", "0"}} {
		key := forwardKey(make([]byte, 32), x.site, x.fallback)
		if frozenSite(key) != x.want {
			t.Fatal("route changed")
		}
	}
	if frozenSite(make([]byte, 32)) != "" {
		t.Fatal("legacy")
	}
}
