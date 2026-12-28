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
	return redis.NewSliceResult([]any{f.values[keys[0]], f.values[keys[1]]}, nil)
}
func (f *edgeFixture) Set(ctx context.Context, k string, v any, ttl time.Duration) *redis.StatusCmd {
	if b, ok := v.([]byte); ok {
		v = string(b)
	}
	f.values[k] = v
	return redis.NewStatusResult("OK", nil)
}
func (f *edgeFixture) ResolveEdgeCode(ctx context.Context, k string) (db.VEdgeShortLink, error) {
	f.calls++
	if k == "absent" {
		return db.VEdgeShortLink{}, pgx.ErrNoRows
	}
	return db.VEdgeShortLink{ShortCode: k, DestinationUrl: "https://example.org", UtmParams: []byte("{}")}, nil
}
func TestEdgeCache(t *testing.T) {
	f := &edgeFixture{values: map[string]any{}}
	s := EdgeStore{db: f, redis: f}
	for i := 0; i < 2; i++ {
		if _, e := s.Resolve(context.Background(), "absent"); e != pgx.ErrNoRows {
			t.Fatal(e)
		}
		if _, e := s.Resolve(context.Background(), "active"); e != nil {
			t.Fatal(e)
		}
	}
	if f.calls != 2 {
		t.Fatal(f.calls)
	}
}
