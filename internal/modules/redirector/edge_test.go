package redirector

import (
	"context"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	db "github.com/mtmdi/sms-hub/internal/platform/db/sqlcgen"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

type lookup struct {
	row   db.VEdgeShortLink
	err   error
	calls int
}

func (l *lookup) Domains(context.Context) []db.VEdgeActiveDomain {
	return []db.VEdgeActiveDomain{{Hostname: "mnchn.ir", DomainRole: "SHORT_LINK"}}
}
func (l *lookup) Resolve(context.Context, string, string) (db.VEdgeShortLink, error) {
	l.calls++
	return l.row, l.err
}
func TestEdge(t *testing.T) {
	t.Setenv("EDGE_TRACKING_HOSTS", "shop.example.org")
	l := &lookup{row: db.VEdgeShortLink{DestinationUrl: "https://shop.example.org/a?sms_cid=fake&phone=secret", UtmParams: []byte(`{"utm_campaign":"spring","utm_content":"12345678901"}`)}}
	relay := NewRelay(1)
	h := New(l, relay)
	run := func(method, path string, status int, token bool) {
		w := httptest.NewRecorder()
		r := httptest.NewRequest(method, path+"?url=https://evil.example", nil)
		r.Host = "MnChN.ir:443"
		h.ServeHTTP(w, r)
		loc := w.Header().Get("Location")
		if w.Code != status || strings.Contains(loc, "sms_cid=") != token || strings.Contains(loc, "secret") || strings.Contains(loc, "evil") || strings.Contains(loc, "12345678901") {
			t.Fatal(w.Code, loc)
		}
		if status == 302 && (!strings.Contains(loc, "utm_campaign=spring") || w.Header().Get("Cache-Control") != "no-store, no-cache, must-revalidate" || w.Header().Get("Referrer-Policy") != "no-referrer" || w.Body.Len() != 0) {
			t.Fatal(w.Header())
		}
	}
	run("GET", "/invalid!!", 404, false)
	run("OPTIONS", "/aBc123", 405, false)
	if l.calls != 0 {
		t.Fatal("unexpected lookup")
	}
	run("GET", "/aBc123", 302, false)
	l.row.OpaqueClickToken = pgtype.Text{Valid: true, String: strings.Repeat("a", 32)}
	run("HEAD", "/aBc123", 302, true)
	if relay.Dropped.Load() != 1 {
		t.Fatal("full queue")
	}
	l.row.DestinationUrl = "https://other.example.org"
	run("GET", "/aBc123", 302, false)
	for _, s := range []string{"javascript:x", "https://127.0.0.1", "https://foo@example.org"} {
		l.row.DestinationUrl = s
		run("GET", "/aBc123", 404, false)
	}
	l.row.ExpiresAt = pgtype.Timestamptz{Valid: true, Time: time.Now().Add(-time.Second)}
	run("GET", "/aBc123", 410, false)
	l.err = pgx.ErrNoRows
	run("GET", "/aBc123", 404, false)
	l.err = context.DeadlineExceeded
	run("GET", "/aBc123", 503, false)
}
func BenchmarkBuildRedirect(b *testing.B) {
	l := db.VEdgeShortLink{DestinationUrl: "https://shop.example.org/", UtmParams: []byte("{}")}
	for i := 0; i < b.N; i++ {
		if _, e := location(l, nil); e != nil {
			b.Fatal(e)
		}
	}
}
