package auth

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"github.com/redis/go-redis/v9"
	"sync"
	"time"
)

func sessionKey(id [32]byte) string { return "auth:refresh:" + hex.EncodeToString(id[:]) }

type RefreshSessionStore interface {
	Read(context.Context, string) (session, bool, error)
	Receipt(context.Context, string) (receipt, bool, error)
	Rotate(context.Context, string, string, session, string, receipt) error
	Revoke(context.Context, string) error
}

type redisStore struct{ client *redis.Client }

func NewRedisRefreshStore(c *redis.Client) RefreshSessionStore { return redisStore{c} }

func readValue[T any](ctx context.Context, c *redis.Client, key string) (T, bool, error) {
	var v T
	b, e := c.Get(ctx, key).Bytes()
	if e == redis.Nil {
		return v, false, nil
	}
	if e != nil {
		return v, false, e
	}
	e = json.Unmarshal(b, &v)
	return v, e == nil, e
}
func (r redisStore) Read(ctx context.Context, key string) (session, bool, error) {
	return readValue[session](ctx, r.client, key)
}
func (r redisStore) Receipt(ctx context.Context, key string) (receipt, bool, error) {
	return readValue[receipt](ctx, r.client, key)
}
func (r redisStore) Revoke(ctx context.Context, key string) error {
	return r.client.Del(ctx, key).Err()
}

var rotateScript = redis.NewScript(`
if redis.call('exists',KEYS[2],KEYS[3])~=0 then return 0 end
if ARGV[1]=='rotate' and redis.call('exists',KEYS[1])==0 then return 0 end
if ARGV[1]=='rotate' then redis.call('del',KEYS[1]) end
redis.call('set',KEYS[2],ARGV[2],'PXAT',ARGV[3])
redis.call('set',KEYS[3],ARGV[4],'PXAT',ARGV[5])
return 1`)

func (r redisStore) Rotate(ctx context.Context, old, key string, s session, k string, t receipt) error {
	mode := "rotate"
	if old == "" {
		mode = "create"
		old = key
	}
	a, e := json.Marshal(s)
	if e != nil {
		return e
	}
	b, e := json.Marshal(t)
	if e != nil {
		return e
	}
	n, e := rotateScript.Run(ctx, r.client, []string{old, key, k}, mode, a, s.Expires.UnixMilli(), b, t.Expires.UnixMilli()).Int()
	if e != nil {
		return e
	}
	if n != 1 {
		return ErrInvalidToken
	}
	return nil
}

type memoryStore struct {
	sync.Mutex
	sessions map[string]session
	receipts map[string]receipt
}

func NewMemoryRefreshStore() RefreshSessionStore {
	return &memoryStore{sessions: map[string]session{}, receipts: map[string]receipt{}}
}
func (m *memoryStore) Read(_ context.Context, k string) (session, bool, error) {
	m.Lock()
	defer m.Unlock()
	s, ok := m.sessions[k]
	return s, ok && time.Now().Before(s.Expires), nil
}
func (m *memoryStore) Receipt(_ context.Context, k string) (receipt, bool, error) {
	m.Lock()
	defer m.Unlock()
	r, ok := m.receipts[k]
	return r, ok && time.Now().Before(r.Expires), nil
}
func (m *memoryStore) Revoke(_ context.Context, k string) error {
	m.Lock()
	defer m.Unlock()
	delete(m.sessions, k)
	return nil
}
func (m *memoryStore) Rotate(_ context.Context, old, key string, s session, k string, t receipt) error {
	m.Lock()
	defer m.Unlock()
	if old != "" && !time.Now().Before(m.sessions[old].Expires) || time.Now().Before(m.receipts[k].Expires) {
		return ErrInvalidToken
	}
	delete(m.sessions, old)
	m.sessions[key] = s
	m.receipts[k] = t
	return nil
}
