package cache

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"
)

func TestSealAndUnsealTokensZeroPlaintextLeak(t *testing.T) {
	key := make([]byte, 32)
	_, _ = rand.Read(key)

	env, err := SealTokens(key, "aead-v1", "disp-1", "app-1", 2, map[string]string{"code": "948271"})
	if err != nil {
		t.Fatalf("SealTokens failed: %v", err)
	}
	if strings.Contains(env.CipherB64, "948271") {
		t.Fatal("plaintext OTP appeared inside ciphertext")
	}

	got, err := UnsealTokens(key, "disp-1", "app-1", 2, env)
	if err != nil || got["code"] != "948271" {
		t.Fatalf("UnsealTokens unexpected: %+v, %v", got, err)
	}

	// Wrong AAD fails authentication
	if _, err := UnsealTokens(key, "disp-2", "app-1", 2, env); err == nil {
		t.Fatal("expected AAD mismatch failure")
	}
}

func TestMemoryOTPStoreIdempotencyCooldownCapsAndRPS(t *testing.T) {
	now := time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)
	store := NewMemoryOTPStoreWithClock(func() time.Time { return now })

	// 1. Reserve succeeds
	dec, err := store.ReserveAndCheckQuota(context.Background(), QuotaCheckRequest{
		ClientAppID:     "app-1",
		Purpose:         "login",
		PhoneHash:       "ph-1",
		IdempotencyHash: "idem-1",
		FingerprintHex:  "fp-1",
		DispatchID:      "d-1",
		Now:             now,
		CooldownSeconds: 60,
		GlobalHourlyCap: 5,
		GlobalDailyCap:  10,
		AppHourlyCap:    3,
		AppDailyCap:     6,
		RPSLimit:        2,
		ReserveTTL:      30 * time.Second,
	})
	if err != nil || !dec.Allowed {
		t.Fatalf("expected allowed reserve, got (%+v, %v)", dec, err)
	}

	// 2. Concurrent duplicate returns in-flight
	if _, err := store.ReserveAndCheckQuota(context.Background(), QuotaCheckRequest{
		ClientAppID:     "app-1",
		IdempotencyHash: "idem-1",
		FingerprintHex:  "fp-1",
		Now:             now.Add(time.Second),
	}); !errors.Is(err, ErrIdempotencyInFlight) {
		t.Fatalf("expected ErrIdempotencyInFlight, got %v", err)
	}

	// 3. Conflicting payload on same Idempotency-Key returns conflict
	if _, err := store.ReserveAndCheckQuota(context.Background(), QuotaCheckRequest{
		ClientAppID:     "app-1",
		IdempotencyHash: "idem-1",
		FingerprintHex:  "fp-different",
		Now:             now.Add(time.Second),
	}); !errors.Is(err, ErrIdempotencyConflict) {
		t.Fatalf("expected ErrIdempotencyConflict, got %v", err)
	}

	// 4. Complete idempotency and verify replay returns cached JSON without quota hit
	_ = store.CompleteIdempotency(context.Background(), "app-1", "idem-1", "fp-1", []byte(`{"dispatch_id":"d-1"}`), time.Hour)
	replay, err := store.ReserveAndCheckQuota(context.Background(), QuotaCheckRequest{
		ClientAppID:     "app-1",
		IdempotencyHash: "idem-1",
		FingerprintHex:  "fp-1",
		Now:             now.Add(2 * time.Second),
	})
	if err != nil || !replay.IdempotentReplay || string(replay.CachedResponse) != `{"dispatch_id":"d-1"}` {
		t.Fatalf("expected idempotent replay, got (%+v, %v)", replay, err)
	}

	// 5. Same app+purpose+phone within cooldown is blocked with Retry-After > 0
	cdBlock, err := store.ReserveAndCheckQuota(context.Background(), QuotaCheckRequest{
		ClientAppID:     "app-1",
		Purpose:         "login",
		PhoneHash:       "ph-1",
		IdempotencyHash: "idem-2",
		FingerprintHex:  "fp-2",
		DispatchID:      "d-2",
		Now:             now.Add(10 * time.Second),
		CooldownSeconds: 60,
		GlobalHourlyCap: 5,
		GlobalDailyCap:  10,
		AppHourlyCap:    3,
		AppDailyCap:     6,
		RPSLimit:        2,
	})
	if err != nil || cdBlock.Allowed || cdBlock.BreachReason != "PHONE_COOLDOWN" || cdBlock.RetryAfterSeconds <= 0 {
		t.Fatalf("expected cooldown block, got (%+v, %v)", cdBlock, err)
	}

	// 6. After cooldown passes, hit AppHourlyCap (cap=3) using distinct purposes
	for i, purpose := range []string{"reset", "verify"} {
		d, err := store.ReserveAndCheckQuota(context.Background(), QuotaCheckRequest{
			ClientAppID:     "app-1",
			Purpose:         purpose,
			PhoneHash:       "ph-1",
			IdempotencyHash: fmt.Sprintf("idem-p-%d", i),
			FingerprintHex:  "fp-x",
			DispatchID:      fmt.Sprintf("d-p-%d", i),
			Now:             now.Add(time.Duration(i+1) * time.Minute),
			CooldownSeconds: 60,
			GlobalHourlyCap: 5,
			GlobalDailyCap:  10,
			AppHourlyCap:    3,
			AppDailyCap:     6,
			RPSLimit:        10,
		})
		if err != nil || !d.Allowed {
			t.Fatalf("purpose %s should pass cap, got (%+v, %v)", purpose, d, err)
		}
	}
	capBlock, err := store.ReserveAndCheckQuota(context.Background(), QuotaCheckRequest{
		ClientAppID:     "app-1",
		Purpose:         "bind",
		PhoneHash:       "ph-1",
		IdempotencyHash: "idem-p-3",
		FingerprintHex:  "fp-x",
		DispatchID:      "d-p-3",
		Now:             now.Add(4 * time.Minute),
		CooldownSeconds: 60,
		GlobalHourlyCap: 5,
		GlobalDailyCap:  10,
		AppHourlyCap:    3,
		AppDailyCap:     6,
		RPSLimit:        10,
	})
	if err != nil || capBlock.Allowed || capBlock.BreachReason != "APP_HOURLY_CAP" {
		t.Fatalf("expected APP_HOURLY_CAP block, got (%+v, %v)", capBlock, err)
	}

	// 7. RPS ceiling blocks 3rd request in same second across different phones
	for idx, phone := range []string{"ph-r1", "ph-r2"} {
		d, _ := store.ReserveAndCheckQuota(context.Background(), QuotaCheckRequest{
			ClientAppID:     "app-rps",
			Purpose:         "login",
			PhoneHash:       phone,
			IdempotencyHash: fmt.Sprintf("idem-r-%d", idx),
			FingerprintHex:  "fp-r",
			DispatchID:      fmt.Sprintf("d-r-%d", idx),
			Now:             now,
			RPSLimit:        2,
		})
		if !d.Allowed {
			t.Fatalf("RPS item %d should succeed", idx)
		}
	}
	rpsBlock, _ := store.ReserveAndCheckQuota(context.Background(), QuotaCheckRequest{
		ClientAppID:     "app-rps",
		Purpose:         "login",
		PhoneHash:       "ph-r3",
		IdempotencyHash: "idem-r-3",
		FingerprintHex:  "fp-r",
		DispatchID:      "d-r-3",
		Now:             now,
		RPSLimit:        2,
	})
	if rpsBlock.Allowed || rpsBlock.BreachReason != "APP_RPS_LIMIT" {
		t.Fatalf("expected APP_RPS_LIMIT block, got %+v", rpsBlock)
	}

	// 8. Redis outage fails closed
	store.SetUnavailable(true)
	if _, err := store.ReserveAndCheckQuota(context.Background(), QuotaCheckRequest{}); !errors.Is(err, ErrOTPStoreUnavailable) {
		t.Fatalf("expected ErrOTPStoreUnavailable, got %v", err)
	}
}
