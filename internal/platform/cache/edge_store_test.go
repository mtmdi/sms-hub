package cache

import (
	"context"
	"github.com/jackc/pgx/v5"
	db "github.com/mtmdi/sms-hub/internal/platform/db/sqlcgen"
	"github.com/redis/go-redis/v9"
	"testing"
	"time"
)

type edgeFixture struct {
	values map[string]any
	calls  int
}

func (f *edgeFixture) MGet(ctx context.Context, keys ...string) *redis.SliceCmd {
	if len(keys) == 1 {
		return redis.NewSliceResult([]any{f.values[keys[0]]}, nil)
	}
	return redis.NewSliceResult([]any{f.values[keys[0]], f.values[keys[1]]}, nil)
}
func (f *edgeFixture) Set(ctx context.Context, k string, v any, ttl time.Duration) *redis.StatusCmd {
	if b, ok := v.([]byte); ok {
		v = string(b)
	}
	f.values[k] = v
	return redis.NewStatusResult("OK", nil)
}
func (f *edgeFixture) ResolveEdgeCode(ctx context.Context, arg db.ResolveEdgeCodeParams) (db.VEdgeShortLink, error) {
	k := arg.ShortCode
	f.calls++
	if arg.Host != "mnchn.ir" || k == "absent" {
		return db.VEdgeShortLink{}, pgx.ErrNoRows
	}
	return db.VEdgeShortLink{ShortCode: k, DestinationUrl: "https://example.org", UtmParams: []byte("{}")}, nil
}
func TestEdgeCache(t *testing.T) {
	f := &edgeFixture{values: map[string]any{}}
	s := EdgeStore{db: f, redis: f}
	for i := 0; i < 2; i++ {
		if _, e := s.Resolve(context.Background(), "mnchn.ir", "absent"); e != pgx.ErrNoRows {
			t.Fatal(e)
		}
		if _, e := s.Resolve(context.Background(), "mnchn.ir", "active"); e != nil {
			t.Fatal(e)
		}
	}
	if _, e := s.Resolve(context.Background(), "anmd.ir", "active"); e != pgx.ErrNoRows || f.values["sl:miss:anmd.ir:active"] != "1" || f.values["sl:mnchn.ir:active"] == nil {
		t.Fatal("cross-brand")
	}
	if f.calls != 3 {
		t.Fatal(f.calls)
	}
}

func (f *edgeFixture) ActiveEdgeDomains(context.Context) ([]db.VEdgeActiveDomain, error) {
	f.calls++
	return []db.VEdgeActiveDomain{{Hostname: "anmd.ir", DomainRole: "SHORT_LINK"}}, nil
}
func TestDomainRefresh(t *testing.T) {
	f := &edgeFixture{values: map[string]any{}}
	s := EdgeStore{db: f, redis: f}
	for i := 0; i < 3; i++ {
		if i == 2 {
			delete(f.values, "sl:active-domains")
		}
		if s.Domains(context.Background())[0].Hostname != "anmd.ir" {
			t.Fatal("lookup")
		}
	}
	if f.calls != 2 {
		t.Fatal(f.calls)
	}
}
