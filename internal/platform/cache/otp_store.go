// Package cache provides the redis-otp atomic Lua anti-pumping store,
// Idempotency-Key registry, and short-lived AEAD sealed OTP envelope (SPEC-04C, ADR-003).
package cache

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/redis/go-redis/v9"
)

var (
	ErrOTPStoreUnavailable    = errors.New("redis-otp state store unavailable")
	ErrIdempotencyConflict    = errors.New("idempotency key reused with different payload")
	ErrIdempotencyInFlight    = errors.New("idempotent request still in flight")
	ErrSealedOTPNotFound      = errors.New("sealed OTP envelope not found or expired")
	ErrInvalidAEADKey         = errors.New("AEAD key must be 32 bytes")
)

// QuotaCheckRequest parameterizes atomic idempotency reservation and anti-pumping checks.
type QuotaCheckRequest struct {
	ClientAppID      string
	Purpose          string
	PhoneHash        string
	IdempotencyHash  string
	FingerprintHex   string
	DispatchID       string
	Now              time.Time
	CooldownSeconds  int
	GlobalHourlyCap  int
	GlobalDailyCap   int
	AppHourlyCap     int
	AppDailyCap      int
	RPSLimit         int
	ReserveTTL       time.Duration
	IdempotencyTTL   time.Duration
}

// QuotaDecision reports idempotency replay/conflict or rate-limit allowance/rejection.
type QuotaDecision struct {
	Allowed           bool
	IdempotentReplay  bool
	CachedResponse    []byte
	BreachReason      string
	RetryAfterSeconds int
	RateLimit         int
	RateRemaining     int
	RateResetUnix     int64
}

// SealedOTPEnvelope stores AEAD-encrypted OTP tokens under otp:sealed:{dispatch_id}
// with zero plaintext OTP or message content exposed to Redis or logs (BR-OTP-011).
type SealedOTPEnvelope struct {
	Version    int    `json:"version"`
	KeyID      string `json:"key_id"`
	NonceB64   string `json:"nonce"`
	CipherB64  string `json:"ciphertext"`
}

// OTPStateStore abstracts redis-otp for production Redis Lua execution and race-safe unit tests.
type OTPStateStore interface {
	ReserveAndCheckQuota(ctx context.Context, req QuotaCheckRequest) (QuotaDecision, error)
	CompleteIdempotency(ctx context.Context, clientAppID, idempotencyHash, fingerprintHex string, receiptJSON []byte, ttl time.Duration) error
	SealOTP(ctx context.Context, dispatchID string, env SealedOTPEnvelope, ttl time.Duration) error
	PopSealedOTP(ctx context.Context, dispatchID string) (*SealedOTPEnvelope, error)
	DeleteSealedOTP(ctx context.Context, dispatchID string) error
}

// SealTokens encrypts OTP token map with AES-256-GCM bound to AAD=(dispatchID|clientAppID|templateVersion).
func SealTokens(key []byte, keyID, dispatchID, clientAppID string, templateVersion int, tokens map[string]string) (SealedOTPEnvelope, error) {
	if len(key) != 32 {
		return SealedOTPEnvelope{}, ErrInvalidAEADKey
	}
	plaintext, err := json.Marshal(tokens)
	if err != nil {
		return SealedOTPEnvelope{}, err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return SealedOTPEnvelope{}, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return SealedOTPEnvelope{}, err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return SealedOTPEnvelope{}, err
	}
	aad := []byte(fmt.Sprintf("%s|%s|%d", dispatchID, clientAppID, templateVersion))
	ct := gcm.Seal(nil, nonce, plaintext, aad)
	return SealedOTPEnvelope{
		Version:   1,
		KeyID:     keyID,
		NonceB64:  base64.StdEncoding.EncodeToString(nonce),
		CipherB64: base64.StdEncoding.EncodeToString(ct),
	}, nil
}

// UnsealTokens decrypts and authenticates an AEAD-sealed OTP token map in volatile memory only.
func UnsealTokens(key []byte, dispatchID, clientAppID string, templateVersion int, env SealedOTPEnvelope) (map[string]string, error) {
	if len(key) != 32 {
		return nil, ErrInvalidAEADKey
	}
	nonce, err := base64.StdEncoding.DecodeString(env.NonceB64)
	if err != nil {
		return nil, err
	}
	ct, err := base64.StdEncoding.DecodeString(env.CipherB64)
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	aad := []byte(fmt.Sprintf("%s|%s|%d", dispatchID, clientAppID, templateVersion))
	pt, err := gcm.Open(nil, nonce, ct, aad)
	if err != nil {
		return nil, err
	}
	var tokens map[string]string
	if err := json.Unmarshal(pt, &tokens); err != nil {
		return nil, err
	}
	return tokens, nil
}

// AntiPumpingLuaScript executes single-round-trip idempotency reservation + cooldown +
// sliding hourly/daily ZSETs + RPS token bucket evaluation on redis-otp (BR-OTP-014..016).
// KEYS[1] = otp:idem:{app}:{idemHash}
// KEYS[2] = otp:cd:{app}:{purpose}:{phoneHash}
// KEYS[3] = otp:glob:hr:{phoneHash}
// KEYS[4] = otp:glob:day:{phoneHash}
// KEYS[5] = otp:app:hr:{app}:{phoneHash}
// KEYS[6] = otp:app:day:{app}:{phoneHash}
// KEYS[7] = otp:rps:{app}
const AntiPumpingLuaScript = `
local idem_key = KEYS[1]
local cd_key = KEYS[2]
local g_hr_key = KEYS[3]
local g_day_key = KEYS[4]
local a_hr_key = KEYS[5]
local a_day_key = KEYS[6]
local rps_key = KEYS[7]

local now_ms = tonumber(ARGV[1])
local fp = ARGV[2]
local dispatch_id = ARGV[3]
local reserve_sec = tonumber(ARGV[4])
local cd_sec = tonumber(ARGV[5])
local g_hr_cap = tonumber(ARGV[6])
local g_day_cap = tonumber(ARGV[7])
local a_hr_cap = tonumber(ARGV[8])
local a_day_cap = tonumber(ARGV[9])
local rps_limit = tonumber(ARGV[10])

local existing_status = redis.call("HGET", idem_key, "status")
if existing_status then
  local existing_fp = redis.call("HGET", idem_key, "fp")
  if existing_fp ~= fp then
    return {"CONFLICT", "0", "", "0"}
  end
  if existing_status == "COMPLETED" then
    local cached = redis.call("HGET", idem_key, "receipt") or ""
    return {"REPLAY", "0", cached, "0"}
  end
  return {"IN_FLIGHT", "2", "", "0"}
end

local hour_ms = 3600000
local day_ms = 86400000

redis.call("ZREMRANGEBYSCORE", g_hr_key, "-inf", now_ms - hour_ms)
redis.call("ZREMRANGEBYSCORE", g_day_key, "-inf", now_ms - day_ms)
if a_hr_cap > 0 then
  redis.call("ZREMRANGEBYSCORE", a_hr_key, "-inf", now_ms - hour_ms)
end
if a_day_cap > 0 then
  redis.call("ZREMRANGEBYSCORE", a_day_key, "-inf", now_ms - day_ms)
end

local block_reason = ""
local max_wait = 0
local limit_val = rps_limit
local rem_val = 0

local function zset_wait_sec(zkey, window_ms)
  local oldest = redis.call("ZRANGE", zkey, 0, 0, "WITHSCORES")
  if #oldest >= 2 then
    local release_ms = tonumber(oldest[2]) + window_ms
    local wait = math.ceil((release_ms - now_ms) / 1000)
    if wait < 1 then wait = 1 end
    return wait
  end
  return 1
end

local g_day_count = redis.call("ZCARD", g_day_key)
if g_day_cap > 0 and g_day_count >= g_day_cap then
  local w = zset_wait_sec(g_day_key, day_ms)
  if w > max_wait then max_wait = w; block_reason = "GLOBAL_DAILY_CAP"; limit_val = g_day_cap; rem_val = 0 end
end

local g_hr_count = redis.call("ZCARD", g_hr_key)
if g_hr_cap > 0 and g_hr_count >= g_hr_cap then
  local w = zset_wait_sec(g_hr_key, hour_ms)
  if w > max_wait then max_wait = w; block_reason = "GLOBAL_HOURLY_CAP"; limit_val = g_hr_cap; rem_val = 0 end
end

if a_day_cap > 0 then
  local a_day_count = redis.call("ZCARD", a_day_key)
  if a_day_count >= a_day_cap then
    local w = zset_wait_sec(a_day_key, day_ms)
    if w > max_wait then max_wait = w; block_reason = "APP_DAILY_CAP"; limit_val = a_day_cap; rem_val = 0 end
  end
end

if a_hr_cap > 0 then
  local a_hr_count = redis.call("ZCARD", a_hr_key)
  if a_hr_count >= a_hr_cap then
    local w = zset_wait_sec(a_hr_key, hour_ms)
    if w > max_wait then max_wait = w; block_reason = "APP_HOURLY_CAP"; limit_val = a_hr_cap; rem_val = 0 end
  end
end

local cd_ttl = redis.call("TTL", cd_key)
if cd_ttl > 0 then
  if cd_ttl > max_wait then max_wait = cd_ttl; block_reason = "PHONE_COOLDOWN"; limit_val = 1; rem_val = 0 end
end

local cur_sec = math.floor(now_ms / 1000)
local bucket_key = rps_key .. ":" .. tostring(cur_sec)
local rps_used = tonumber(redis.call("GET", bucket_key) or "0")
if rps_limit > 0 and rps_used >= rps_limit then
  if 1 > max_wait then max_wait = 1; block_reason = "APP_RPS_LIMIT"; limit_val = rps_limit; rem_val = 0 end
end

if block_reason ~= "" then
  return {"BLOCKED", tostring(max_wait), block_reason, tostring(limit_val)}
end

redis.call("HSET", idem_key, "status", "IN_FLIGHT", "fp", fp, "dispatch_id", dispatch_id)
redis.call("EXPIRE", idem_key, reserve_sec)

if cd_sec > 0 then
  redis.call("SET", cd_key, dispatch_id, "EX", cd_sec)
end

local member = tostring(now_ms) .. ":" .. dispatch_id
if g_hr_cap > 0 then
  redis.call("ZADD", g_hr_key, now_ms, member)
  redis.call("EXPIRE", g_hr_key, 3660)
end
if g_day_cap > 0 then
  redis.call("ZADD", g_day_key, now_ms, member)
  redis.call("EXPIRE", g_day_key, 86460)
end
if a_hr_cap > 0 then
  redis.call("ZADD", a_hr_key, now_ms, member)
  redis.call("EXPIRE", a_hr_key, 3660)
end
if a_day_cap > 0 then
  redis.call("ZADD", a_day_key, now_ms, member)
  redis.call("EXPIRE", a_day_key, 86460)
end

local new_rps = redis.call("INCR", bucket_key)
if new_rps == 1 then
  redis.call("EXPIRE", bucket_key, 2)
end
local rem = rps_limit - new_rps
if rem < 0 then rem = 0 end
return {"ALLOW", "0", "", tostring(rem)}
`

// RedisOTPStore executes OTP quota, idempotency, and sealed envelope persistence on redis-otp.
type RedisOTPStore struct {
	client *redis.Client
	script *redis.Script
}

// NewRedisOTPStore wraps an initialized go-redis client connected to redis-otp.
func NewRedisOTPStore(client *redis.Client) *RedisOTPStore {
	return &RedisOTPStore{
		client: client,
		script: redis.NewScript(AntiPumpingLuaScript),
	}
}

func (s *RedisOTPStore) ReserveAndCheckQuota(ctx context.Context, req QuotaCheckRequest) (QuotaDecision, error) {
	if s.client == nil {
		return QuotaDecision{}, ErrOTPStoreUnavailable
	}
	reserveSec := int(req.ReserveTTL.Seconds())
	if reserveSec <= 0 {
		reserveSec = 30
	}
	keys := []string{
		fmt.Sprintf("otp:idem:%s:%s", req.ClientAppID, req.IdempotencyHash),
		fmt.Sprintf("otp:cd:%s:%s:%s", req.ClientAppID, req.Purpose, req.PhoneHash),
		fmt.Sprintf("otp:glob:hr:%s", req.PhoneHash),
		fmt.Sprintf("otp:glob:day:%s", req.PhoneHash),
		fmt.Sprintf("otp:app:hr:%s:%s", req.ClientAppID, req.PhoneHash),
		fmt.Sprintf("otp:app:day:%s:%s", req.ClientAppID, req.PhoneHash),
		fmt.Sprintf("otp:rps:%s", req.ClientAppID),
	}
	res, err := s.script.Run(ctx, s.client, keys,
		req.Now.UnixMilli(),
		req.FingerprintHex,
		req.DispatchID,
		reserveSec,
		req.CooldownSeconds,
		req.GlobalHourlyCap,
		req.GlobalDailyCap,
		req.AppHourlyCap,
		req.AppDailyCap,
		req.RPSLimit,
	).StringSlice()
	if err != nil {
		return QuotaDecision{}, fmt.Errorf("%w: %v", ErrOTPStoreUnavailable, err)
	}
	if len(res) != 4 {
		return QuotaDecision{}, ErrOTPStoreUnavailable
	}

	switch res[0] {
	case "ALLOW":
		rem, _ := strconv.Atoi(res[3])
		return QuotaDecision{
			Allowed:       true,
			RateLimit:     req.RPSLimit,
			RateRemaining: rem,
			RateResetUnix: req.Now.Add(time.Second).Unix(),
		}, nil
	case "REPLAY":
		return QuotaDecision{
			Allowed:          true,
			IdempotentReplay: true,
			CachedResponse:   []byte(res[2]),
		}, nil
	case "CONFLICT":
		return QuotaDecision{}, ErrIdempotencyConflict
	case "IN_FLIGHT":
		return QuotaDecision{RetryAfterSeconds: 2}, ErrIdempotencyInFlight
	case "BLOCKED":
		waitSec, _ := strconv.Atoi(res[1])
		lim, _ := strconv.Atoi(res[3])
		return QuotaDecision{
			Allowed:           false,
			BreachReason:      res[2],
			RetryAfterSeconds: waitSec,
			RateLimit:         lim,
			RateRemaining:     0,
			RateResetUnix:     req.Now.Add(time.Duration(waitSec) * time.Second).Unix(),
		}, nil
	default:
		return QuotaDecision{}, ErrOTPStoreUnavailable
	}
}

func (s *RedisOTPStore) CompleteIdempotency(ctx context.Context, clientAppID, idempotencyHash, fingerprintHex string, receiptJSON []byte, ttl time.Duration) error {
	if s.client == nil {
		return ErrOTPStoreUnavailable
	}
	if ttl <= 0 {
		ttl = 24 * time.Hour
	}
	key := fmt.Sprintf("otp:idem:%s:%s", clientAppID, idempotencyHash)
	pipe := s.client.TxPipeline()
	pipe.HSet(ctx, key, "status", "COMPLETED", "fp", fingerprintHex, "receipt", string(receiptJSON))
	pipe.Expire(ctx, key, ttl)
	_, err := pipe.Exec(ctx)
	return err
}

func (s *RedisOTPStore) SealOTP(ctx context.Context, dispatchID string, env SealedOTPEnvelope, ttl time.Duration) error {
	if s.client == nil {
		return ErrOTPStoreUnavailable
	}
	raw, err := json.Marshal(env)
	if err != nil {
		return err
	}
	return s.client.Set(ctx, "otp:sealed:"+dispatchID, raw, ttl).Err()
}

func (s *RedisOTPStore) PopSealedOTP(ctx context.Context, dispatchID string) (*SealedOTPEnvelope, error) {
	if s.client == nil {
		return nil, ErrOTPStoreUnavailable
	}
	raw, err := s.client.Get(ctx, "otp:sealed:"+dispatchID).Bytes()
	if errors.Is(err, redis.Nil) {
		return nil, ErrSealedOTPNotFound
	}
	if err != nil {
		return nil, err
	}
	var env SealedOTPEnvelope
	if err := json.Unmarshal(raw, &env); err != nil {
		return nil, err
	}
	return &env, nil
}

func (s *RedisOTPStore) DeleteSealedOTP(ctx context.Context, dispatchID string) error {
	if s.client == nil {
		return ErrOTPStoreUnavailable
	}
	return s.client.Del(ctx, "otp:sealed:"+dispatchID).Err()
}

// MemoryOTPStore is a thread-safe in-memory implementation of OTPStateStore for tests.
type MemoryOTPStore struct {
	mu          sync.Mutex
	nowFn       func() time.Time
	unavailable bool
	idems       map[string]memIdemEntry
	cooldowns   map[string]time.Time
	windows     map[string][]time.Time
	rpsBuckets  map[string]int
	sealed      map[string]memSealedEntry
}

type memIdemEntry struct {
	status    string
	fp        string
	receipt   []byte
	expiresAt time.Time
}

type memSealedEntry struct {
	env       SealedOTPEnvelope
	expiresAt time.Time
}

// NewMemoryOTPStore constructs an in-memory OTPStateStore.
func NewMemoryOTPStore() *MemoryOTPStore {
	return NewMemoryOTPStoreWithClock(time.Now)
}

// NewMemoryOTPStoreWithClock constructs an in-memory OTPStateStore with an injected clock.
func NewMemoryOTPStoreWithClock(nowFn func() time.Time) *MemoryOTPStore {
	if nowFn == nil {
		nowFn = time.Now
	}
	return &MemoryOTPStore{
		nowFn:      nowFn,
		idems:      make(map[string]memIdemEntry),
		cooldowns:  make(map[string]time.Time),
		windows:    make(map[string][]time.Time),
		rpsBuckets: make(map[string]int),
		sealed:     make(map[string]memSealedEntry),
	}
}

// SetUnavailable simulates a redis-otp outage (triggering fail-closed ERR-OTP-005).
func (m *MemoryOTPStore) SetUnavailable(unavailable bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.unavailable = unavailable
}

func (m *MemoryOTPStore) ReserveAndCheckQuota(_ context.Context, req QuotaCheckRequest) (QuotaDecision, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.unavailable {
		return QuotaDecision{}, ErrOTPStoreUnavailable
	}

	now := req.Now
	if now.IsZero() {
		now = time.Now().UTC()
	}

	idemKey := req.ClientAppID + ":" + req.IdempotencyHash
	if entry, ok := m.idems[idemKey]; ok && entry.expiresAt.After(now) {
		if entry.fp != req.FingerprintHex {
			return QuotaDecision{}, ErrIdempotencyConflict
		}
		if entry.status == "COMPLETED" {
			copied := make([]byte, len(entry.receipt))
			copy(copied, entry.receipt)
			return QuotaDecision{
				Allowed:          true,
				IdempotentReplay: true,
				CachedResponse:   copied,
			}, nil
		}
		return QuotaDecision{RetryAfterSeconds: 2}, ErrIdempotencyInFlight
	}

	cdKey := strings.Join([]string{req.ClientAppID, req.Purpose, req.PhoneHash}, ":")
	gHrKey := "glob:hr:" + req.PhoneHash
	gDayKey := "glob:day:" + req.PhoneHash
	aHrKey := "app:hr:" + req.ClientAppID + ":" + req.PhoneHash
	aDayKey := "app:day:" + req.ClientAppID + ":" + req.PhoneHash
	rpsKey := fmt.Sprintf("rps:%s:%d", req.ClientAppID, now.Unix())

	m.pruneWindow(gHrKey, now.Add(-time.Hour))
	m.pruneWindow(gDayKey, now.Add(-24*time.Hour))
	m.pruneWindow(aHrKey, now.Add(-time.Hour))
	m.pruneWindow(aDayKey, now.Add(-24*time.Hour))

	blockReason := ""
	maxWait := 0
	limitVal := req.RPSLimit

	checkWindow := func(key string, capVal int, win time.Duration, reason string) {
		if capVal <= 0 {
			return
		}
		hits := m.windows[key]
		if len(hits) >= capVal {
			wait := int(hits[0].Add(win).Sub(now).Seconds() + 0.999)
			if wait < 1 {
				wait = 1
			}
			if wait > maxWait {
				maxWait = wait
				blockReason = reason
				limitVal = capVal
			}
		}
	}

	// Evaluate in priority order matching BR-OTP-016
	checkWindow(gDayKey, req.GlobalDailyCap, 24*time.Hour, "GLOBAL_DAILY_CAP")
	checkWindow(gHrKey, req.GlobalHourlyCap, time.Hour, "GLOBAL_HOURLY_CAP")
	checkWindow(aDayKey, req.AppDailyCap, 24*time.Hour, "APP_DAILY_CAP")
	checkWindow(aHrKey, req.AppHourlyCap, time.Hour, "APP_HOURLY_CAP")

	if until, ok := m.cooldowns[cdKey]; ok && until.After(now) {
		wait := int(until.Sub(now).Seconds() + 0.999)
		if wait < 1 {
			wait = 1
		}
		if wait > maxWait {
			maxWait = wait
			blockReason = "PHONE_COOLDOWN"
			limitVal = 1
		}
	}

	if req.RPSLimit > 0 && m.rpsBuckets[rpsKey] >= req.RPSLimit {
		if 1 > maxWait {
			maxWait = 1
			blockReason = "APP_RPS_LIMIT"
			limitVal = req.RPSLimit
		}
	}

	if blockReason != "" {
		return QuotaDecision{
			Allowed:           false,
			BreachReason:      blockReason,
			RetryAfterSeconds: maxWait,
			RateLimit:         limitVal,
			RateRemaining:     0,
			RateResetUnix:     now.Add(time.Duration(maxWait) * time.Second).Unix(),
		}, nil
	}

	reserveTTL := req.ReserveTTL
	if reserveTTL <= 0 {
		reserveTTL = 30 * time.Second
	}
	m.idems[idemKey] = memIdemEntry{
		status:    "IN_FLIGHT",
		fp:        req.FingerprintHex,
		expiresAt: now.Add(reserveTTL),
	}
	if req.CooldownSeconds > 0 {
		m.cooldowns[cdKey] = now.Add(time.Duration(req.CooldownSeconds) * time.Second)
	}
	if req.GlobalHourlyCap > 0 {
		m.windows[gHrKey] = append(m.windows[gHrKey], now)
	}
	if req.GlobalDailyCap > 0 {
		m.windows[gDayKey] = append(m.windows[gDayKey], now)
	}
	if req.AppHourlyCap > 0 {
		m.windows[aHrKey] = append(m.windows[aHrKey], now)
	}
	if req.AppDailyCap > 0 {
		m.windows[aDayKey] = append(m.windows[aDayKey], now)
	}
	m.rpsBuckets[rpsKey]++
	rem := req.RPSLimit - m.rpsBuckets[rpsKey]
	if rem < 0 {
		rem = 0
	}
	return QuotaDecision{
		Allowed:       true,
		RateLimit:     req.RPSLimit,
		RateRemaining: rem,
		RateResetUnix: now.Add(time.Second).Unix(),
	}, nil
}

func (m *MemoryOTPStore) pruneWindow(key string, cutoff time.Time) {
	items := m.windows[key]
	if len(items) == 0 {
		return
	}
	idx := 0
	for idx < len(items) && !items[idx].After(cutoff) {
		idx++
	}
	if idx > 0 {
		m.windows[key] = items[idx:]
	}
}

func (m *MemoryOTPStore) CompleteIdempotency(_ context.Context, clientAppID, idempotencyHash, fingerprintHex string, receiptJSON []byte, ttl time.Duration) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.unavailable {
		return ErrOTPStoreUnavailable
	}
	if ttl <= 0 {
		ttl = 24 * time.Hour
	}
	copied := make([]byte, len(receiptJSON))
	copy(copied, receiptJSON)
	m.idems[clientAppID+":"+idempotencyHash] = memIdemEntry{
		status:    "COMPLETED",
		fp:        fingerprintHex,
		receipt:   copied,
		expiresAt: m.nowFn().UTC().Add(ttl),
	}
	return nil
}

func (m *MemoryOTPStore) SealOTP(_ context.Context, dispatchID string, env SealedOTPEnvelope, ttl time.Duration) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.unavailable {
		return ErrOTPStoreUnavailable
	}
	m.sealed[dispatchID] = memSealedEntry{
		env:       env,
		expiresAt: m.nowFn().UTC().Add(ttl),
	}
	return nil
}

func (m *MemoryOTPStore) PopSealedOTP(_ context.Context, dispatchID string) (*SealedOTPEnvelope, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.unavailable {
		return nil, ErrOTPStoreUnavailable
	}
	entry, ok := m.sealed[dispatchID]
	if !ok || !entry.expiresAt.After(m.nowFn().UTC()) {
		return nil, ErrSealedOTPNotFound
	}
	copied := entry.env
	return &copied, nil
}

func (m *MemoryOTPStore) DeleteSealedOTP(_ context.Context, dispatchID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.sealed, dispatchID)
	return nil
}
