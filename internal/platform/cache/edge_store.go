package cache

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5"
	"github.com/mtmdi/sms-hub/internal/modules/redirector"
	db "github.com/mtmdi/sms-hub/internal/platform/db/sqlcgen"
	"github.com/redis/go-redis/v9"
	"golang.org/x/sync/singleflight"
	"net/http"
	"time"
)

type edgeDB interface {
	ResolveEdgeCode(context.Context, string) (db.VEdgeShortLink, error)
}
type edgeRedis interface {
	MGet(context.Context, ...string) *redis.SliceCmd
	Set(context.Context, string, interface{}, time.Duration) *redis.StatusCmd
}
type EdgeStore struct {
	redis  edgeRedis
	db     edgeDB
	flight singleflight.Group
}

func EdgeHandler(ctx context.Context, r *redis.Client, q *db.Queries, broker string) http.Handler {
	relay := redirector.NewRelay(8192)
	go relay.Run(ctx, broker)
	return redirector.New(&EdgeStore{redis: r, db: q}, relay)
}
func (s *EdgeStore) Resolve(ctx context.Context, code string) (db.VEdgeShortLink, error) {
	key, miss := "sl:"+code, "sl:miss:"+code
	var link db.VEdgeShortLink
	read, cancel := context.WithTimeout(ctx, 4*time.Millisecond)
	values, e := s.redis.MGet(read, key, miss).Result()
	cancel()
	if e == nil && len(values) == 2 {
		if data, ok := values[0].(string); ok && json.Unmarshal([]byte(data), &link) == nil && link.ShortCode == code && link.DestinationUrl != "" {
			return link, nil
		}
		if values[0] == nil && values[1] == "1" {
			return db.VEdgeShortLink{}, pgx.ErrNoRows
		}
	}
	result, e, _ := s.flight.Do(code, func() (any, error) {
		start := time.Now()
		lookup, cancel := context.WithTimeout(context.WithoutCancel(ctx), 12*time.Millisecond)
		row, err := s.db.ResolveEdgeCode(lookup, code)
		cancel()
		write, stop := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Millisecond)
		defer stop()
		if errors.Is(err, pgx.ErrNoRows) {
			s.redis.Set(write, miss, "1", 5*time.Second)
		}
		if err == nil {
			ttl := time.Until(start.Add(time.Minute))
			if row.ExpiresAt.Valid {
				ttl = min(ttl, time.Until(row.ExpiresAt.Time))
			}
			if data, e := json.Marshal(row); e == nil && ttl > time.Millisecond {
				s.redis.Set(write, key, data, ttl)
			}
		}
		return row, err
	})
	return result.(db.VEdgeShortLink), e
}
