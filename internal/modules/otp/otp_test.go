package otp

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	db "github.com/mtmdi/sms-hub/internal/platform/db/sqlcgen"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/mtmdi/sms-hub/internal/adapters/sms/asanak"
	"github.com/mtmdi/sms-hub/internal/adapters/sms/mock"
	"github.com/mtmdi/sms-hub/internal/modules/auth"
	"github.com/mtmdi/sms-hub/internal/platform/broker"
	"github.com/mtmdi/sms-hub/internal/platform/cache"
	"github.com/mtmdi/sms-hub/internal/platform/httpx"
	"github.com/mtmdi/sms-hub/internal/platform/logger"
	"github.com/mtmdi/sms-hub/internal/ports"
)

type testHarness struct {
	repo   *MemoryRepository
	store  *cache.MemoryOTPStore
	queue  *broker.MemoryOTPQueue
	svc    *Service
	logBuf *bytes.Buffer
	alerts []AlertEvent
	mu     sync.Mutex
	now    time.Time
}

func newHarness(t *testing.T, primary, secondary ports.SmsProviderPort, primaryAcctGroup, secondaryAcctGroup string) *testHarness {
	t.Helper()
	now := time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)
	aeadKey := make([]byte, 32)
	_, _ = rand.Read(aeadKey)
	pepper := []byte("test-pepper-secret-v1-32-bytes!!")
	var logBuf bytes.Buffer
	log := logger.New(&logBuf, "otp-test", "otp-plane", slog.LevelDebug)

	h := &testHarness{
		repo:   NewMemoryRepository(),
		store:  cache.NewMemoryOTPStoreWithClock(func() time.Time { return now }),
		queue:  broker.NewMemoryOTPQueue(32),
		logBuf: &logBuf,
		now:    now,
	}

	h.repo.SeedRoute(ProviderRoute{
		ProviderID:             "prov-1",
		ProviderCode:           primary.Provider(),
		LineID:                 "line-svc-1",
		LineNumber:             "982100011",
		LineType:               ports.LineTypeServicePattern,
		AccountGroupID:         primaryAcctGroup,
		CredentialsRef:         "cred-1",
		LowBalanceThresholdIRR: 100000,
		TariffIDGSM7:           "gsm-1", TariffIDUCS2: "ucs-1",
		UnitTariffGSM7IRR:     1500,
		UnitTariffUCS2IRR:     3500,
		SupportsLocalIDLookup: primary.SupportsLocalIDLookup(),
		ProviderAdapter:       primary,
	})
	_, _ = h.repo.CreateTemplate(context.Background(), Template{
		TemplateID:        "tpl-1",
		TemplateKey:       "login_code",
		TemplateVersion:   1,
		ProviderID:        "prov-1",
		LineID:            "line-svc-1",
		LineType:          ports.LineTypeServicePattern,
		ProviderPatternID: "4201",
		TemplateBody:      "کد تایید شما: {{code}}",
		ParameterSchema: map[string]TemplateParamRule{
			"code": {Required: true, MinLength: 4, MaxLength: 8, Regex: `^[0-9]+$`},
		},
		ApprovedAt: &now,
	})

	if secondary != nil {
		h.repo.SeedRoute(ProviderRoute{
			ProviderID:             "prov-2",
			ProviderCode:           secondary.Provider(),
			LineID:                 "line-svc-2",
			LineNumber:             "982100022",
			LineType:               ports.LineTypeServicePattern,
			AccountGroupID:         secondaryAcctGroup,
			CredentialsRef:         "cred-2",
			LowBalanceThresholdIRR: 100000,
			TariffIDGSM7:           "gsm-2", TariffIDUCS2: "ucs-2",
			UnitTariffGSM7IRR:     1600,
			UnitTariffUCS2IRR:     3600,
			SupportsLocalIDLookup: secondary.SupportsLocalIDLookup(),
			ProviderAdapter:       secondary,
		})
		_, _ = h.repo.CreateTemplate(context.Background(), Template{
			TemplateID:        "tpl-2",
			TemplateKey:       "login_code",
			TemplateVersion:   1,
			ProviderID:        "prov-2",
			LineID:            "line-svc-2",
			LineType:          ports.LineTypeServicePattern,
			ProviderPatternID: "4202",
			TemplateBody:      "کد تایید شما: {{code}}",
			ParameterSchema: map[string]TemplateParamRule{
				"code": {Required: true, MinLength: 4, MaxLength: 8, Regex: `^[0-9]+$`},
			},
			ApprovedAt: &now,
		})
	}

	h.svc = NewService(ServiceConfig{
		AuthPepper:        pepper,
		AuthPepperKeyID:   "v1",
		AEADKey:           aeadKey,
		AEADKeyID:         "aead-v1",
		GlobalHourlyCap:   10,
		GlobalDailyCap:    30,
		ProviderIOTimeout: 250 * time.Millisecond,
		LocalIDLookupCap:  250 * time.Millisecond,
		NowFn:             func() time.Time { return h.now },
		Logger:            log,
		AlertHook: func(evt AlertEvent) {
			h.mu.Lock()
			h.alerts = append(h.alerts, evt)
			h.mu.Unlock()
		},
	}, h.repo, h.store, h.queue, NewCircuitBreaker(2, 30*time.Second, func() time.Time { return h.now }))
	return h
}

func TestAsanakTwoServiceLinesFailoverAndZeroPlaintext(t *testing.T) {
	var seenSources []string
	var mu sync.Mutex

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		src, _ := body["source"].(string)
		mu.Lock()
		seenSources = append(seenSources, src)
		mu.Unlock()

		w.Header().Set("Content-Type", "application/json")
		if src == "982100011" {
			// Primary service line returns deterministic 406/1002 source inactive -> immediate failover to Secondary service line 2!
			w.WriteHeader(http.StatusNotAcceptable)
			_, _ = w.Write([]byte(`{"meta":{"status":1002,"message":"Source number is not active"}}`))
			return
		}
		_, _ = w.Write([]byte(`{"meta":{"status":200,"message":"success"},"data":[77889911]}`))
	}))
	defer srv.Close()

	asanakAdapter, err := asanak.New(asanak.Config{
		BaseURL: srv.URL,
		ResolveCreds: func(_ context.Context, _ string) (asanak.Credentials, error) {
			return asanak.Credentials{Username: "u", Password: "p", AccountGroupID: "asanak-main"}, nil
		},
	})
	if err != nil {
		t.Fatalf("asanak.New: %v", err)
	}

	h := newHarness(t, asanakAdapter, asanakAdapter, "asanak-main", "asanak-main")
	app, _, err := h.svc.CreateClientApp(context.Background(), CreateClientAppRequest{
		AppKey:                 "sso-portal",
		RPSLimit:               20,
		AmbiguousTimeoutPolicy: "FAILOVER_ON_AMBIGUOUS_TIMEOUT",
		IsActive:               true,
	})
	if err != nil {
		t.Fatalf("CreateClientApp: %v", err)
	}

	principal := auth.OTPClientPrincipal{
		ClientAppID:            app.ClientAppID,
		AppKey:                 app.AppKey,
		Scopes:                 app.Scopes,
		RPSLimit:               app.RPSLimit,
		AmbiguousTimeoutPolicy: app.AmbiguousTimeoutPolicy,
		IsActive:               true,
	}

	secretOTP := "839201"
	receipt, replay, err := h.svc.AdmitOTP(context.Background(), principal, "11111111-1111-4111-8111-111111111111", SendRequest{
		RecipientPhone: "09123456789",
		TemplateKey:    "login_code",
		Tokens:         map[string]string{"code": secretOTP},
		Purpose:        "login",
	})
	if err != nil || replay {
		t.Fatalf("AdmitOTP failed: (%+v, replay=%v, err=%v)", receipt, replay, err)
	}
	if receipt.MaskedPhone != "+989******89" {
		t.Fatalf("unexpected masked phone %q", receipt.MaskedPhone)
	}

	// Process queued job via worker
	ctx, cancel := context.WithCancel(context.Background())
	var finalRec DispatchRecord
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		_ = h.queue.ConsumeOTPDispatch(ctx, func(c context.Context, job broker.OTPDispatchMessage) error {
			var err error
			finalRec, err = h.svc.ProcessDispatchJob(c, job)
			cancel()
			return err
		})
	}()
	wg.Wait()

	if finalRec.Status != "ACCEPTED_BY_PROVIDER" || !finalRec.FailoverTriggered {
		t.Fatalf("expected failover acceptance, got %+v", finalRec)
	}
	if len(seenSources) != 2 || seenSources[0] != "982100011" || seenSources[1] != "982100022" {
		t.Fatalf("expected 2 service line calls Primary->Secondary, got %v", seenSources)
	}

	// Confirm sealed OTP key deleted & zero plaintext OTP in logs or ledger!
	if _, err := h.store.PopSealedOTP(context.Background(), receipt.DispatchID); !errors.Is(err, cache.ErrSealedOTPNotFound) {
		t.Fatalf("sealed OTP must be deleted after completion, got %v", err)
	}
	if strings.Contains(h.logBuf.String(), secretOTP) {
		t.Fatal("plaintext OTP leaked into slog output")
	}
	ledger := h.repo.CostLedgerSnapshot()
	if len(ledger) != 2 || ledger[0].EstimatedCostIRR <= 0 {
		t.Fatalf("expected 2 immutable ESTIMATE ledger rows (attempt 1 & 2), got %+v", ledger)
	}
}

func TestSharedWalletInsufficientCreditSkipsVsCrossAccountFailover(t *testing.T) {
	// Case 1: Same AccountGroupID -> INSUFFICIENT_CREDIT skips Secondary immediately & alerts!
	m1 := mock.New(ports.ProviderAsanak, false, 0)
	m1.EnqueueLineOutcome("982100011", mock.ScriptedOutcome{
		Normalized: &ports.NormalizedProviderError{
			Class:                ports.ProviderErrInsufficientCredit,
			ConfirmedNotEnqueued: true,
		},
	})
	hSame := newHarness(t, m1, m1, "shared-asanak-acct", "shared-asanak-acct")
	app, _, _ := hSame.svc.CreateClientApp(context.Background(), CreateClientAppRequest{
		AppKey: "portal-a", RPSLimit: 10, IsActive: true,
	})
	rec, _, _ := hSame.svc.AdmitOTP(context.Background(), auth.OTPClientPrincipal{
		ClientAppID: app.ClientAppID, Scopes: []string{"otp:send"}, RPSLimit: 10, AmbiguousTimeoutPolicy: "FAILOVER_ON_AMBIGUOUS_TIMEOUT", IsActive: true,
	}, "22222222-2222-4222-8222-222222222222", SendRequest{
		RecipientPhone: "+989121112233", TemplateKey: "login_code", Tokens: map[string]string{"code": "554433"}, Purpose: "login",
	})
	finalSame, err := hSame.svc.ProcessDispatchJob(context.Background(), broker.OTPDispatchMessage{
		OTPMessageID: rec.DispatchID, AppID: app.ClientAppID, DispatchCreatedAt: hSame.now,
	})
	if err != nil || finalSame.Status != "FAILED" || finalSame.FailoverTriggered {
		t.Fatalf("shared depleted wallet should fail fast without failover, got %+v (err=%v)", finalSame, err)
	}
	if len(m1.Calls()) != 1 {
		t.Fatalf("expected strictly 1 call (no futile Secondary retry on shared wallet), got %d", len(m1.Calls()))
	}
	if len(hSame.alerts) == 0 || hSame.alerts[0].Code != string(ports.ProviderErrInsufficientCredit) {
		t.Fatalf("expected critical INSUFFICIENT_CREDIT alert, got %+v", hSame.alerts)
	}

	// Case 2: Different AccountGroupID -> failovers cleanly to Secondary!
	mPrim := mock.New(ports.ProviderAsanak, false, 0)
	mPrim.EnqueueLineOutcome("982100011", mock.ScriptedOutcome{
		Normalized: &ports.NormalizedProviderError{
			Class:                ports.ProviderErrInsufficientCredit,
			ConfirmedNotEnqueued: true,
		},
	})
	mSec := mock.New(ports.ProviderKavenegar, true, 500000)
	hCross := newHarness(t, mPrim, mSec, "acct-1", "acct-2")
	app2, _, _ := hCross.svc.CreateClientApp(context.Background(), CreateClientAppRequest{
		AppKey: "portal-b", RPSLimit: 10, IsActive: true,
	})
	rec2, _, _ := hCross.svc.AdmitOTP(context.Background(), auth.OTPClientPrincipal{
		ClientAppID: app2.ClientAppID, Scopes: []string{"otp:send"}, RPSLimit: 10, AmbiguousTimeoutPolicy: "FAILOVER_ON_AMBIGUOUS_TIMEOUT", IsActive: true,
	}, "33333333-3333-4333-8333-333333333333", SendRequest{
		RecipientPhone: "+989121112233", TemplateKey: "login_code", Tokens: map[string]string{"code": "554433"}, Purpose: "login",
	})
	finalCross, err := hCross.svc.ProcessDispatchJob(context.Background(), broker.OTPDispatchMessage{
		OTPMessageID: rec2.DispatchID, AppID: app2.ClientAppID, DispatchCreatedAt: hCross.now,
	})
	if err != nil || finalCross.Status != "ACCEPTED_BY_PROVIDER" || !finalCross.FailoverTriggered {
		t.Fatalf("different AccountGroupID should failover cleanly, got %+v", finalCross)
	}
}

func TestLocalIDLookupBranchesAndHoldVsFailoverPolicy(t *testing.T) {
	// 1. Supported lookup FOUND -> stabilizes Primary, NO failover
	mFound := mock.New(ports.ProviderKavenegar, true, 100000)
	mFound.EnqueueLineOutcome("982100011", mock.ScriptedOutcome{
		Normalized: &ports.NormalizedProviderError{Class: ports.ProviderErrTimeout, Ambiguous: true},
	})
	hFound := newHarness(t, mFound, mFound, "a1", "a2")
	app1, _, _ := hFound.svc.CreateClientApp(context.Background(), CreateClientAppRequest{AppKey: "app1", RPSLimit: 10, IsActive: true})
	rec1, _, _ := hFound.svc.AdmitOTP(context.Background(), auth.OTPClientPrincipal{
		ClientAppID: app1.ClientAppID, Scopes: []string{"otp:send"}, RPSLimit: 10, AmbiguousTimeoutPolicy: "FAILOVER_ON_AMBIGUOUS_TIMEOUT", IsActive: true,
	}, "44444444-4444-4444-8444-444444444444", SendRequest{
		RecipientPhone: "+989120001122", TemplateKey: "login_code", Tokens: map[string]string{"code": "123456"}, Purpose: "login",
	})
	mFound.SetLookupOutcome(rec1.DispatchID+"-1", mock.LocalIDLookupOutcome{
		Result: ports.DeliveryStatusResult{ProviderMessageID: "prov-found-1", NormalizedStatus: "SENT_TO_OPERATOR", Conclusive: true},
	})
	out1, _ := hFound.svc.ProcessDispatchJob(context.Background(), broker.OTPDispatchMessage{
		OTPMessageID: rec1.DispatchID, AppID: app1.ClientAppID, DispatchCreatedAt: hFound.now,
	})
	if out1.Status != "ACCEPTED_BY_PROVIDER" || out1.FailoverTriggered {
		t.Fatalf("found local_id should confirm Primary without failover, got %+v", out1)
	}

	// 2. Supported lookup NOT FOUND -> clears ambiguity and fails over to Secondary
	mAbsent := mock.New(ports.ProviderKavenegar, true, 100000)
	mAbsent.EnqueueLineOutcome("982100011", mock.ScriptedOutcome{
		Normalized: &ports.NormalizedProviderError{Class: ports.ProviderErrTimeout, Ambiguous: true},
	})
	hAbsent := newHarness(t, mAbsent, mAbsent, "a1", "a2")
	app2, _, _ := hAbsent.svc.CreateClientApp(context.Background(), CreateClientAppRequest{AppKey: "app2", RPSLimit: 10, IsActive: true})
	rec2, _, _ := hAbsent.svc.AdmitOTP(context.Background(), auth.OTPClientPrincipal{
		ClientAppID: app2.ClientAppID, Scopes: []string{"otp:send"}, RPSLimit: 10, AmbiguousTimeoutPolicy: "HOLD_ON_AMBIGUOUS_TIMEOUT", IsActive: true,
	}, "55555555-5555-4555-8555-555555555555", SendRequest{
		RecipientPhone: "+989120001122", TemplateKey: "login_code", Tokens: map[string]string{"code": "123456"}, Purpose: "login",
	})
	out2, _ := hAbsent.svc.ProcessDispatchJob(context.Background(), broker.OTPDispatchMessage{
		OTPMessageID: rec2.DispatchID, AppID: app2.ClientAppID, DispatchCreatedAt: hAbsent.now,
	})
	if out2.Status != "ACCEPTED_BY_PROVIDER" || !out2.FailoverTriggered || out2.AmbiguousDuplicateRisk {
		t.Fatalf("deterministic local_id absent should failover with duplicate_risk=false, got %+v", out2)
	}

	// 3. Unsupported lookup (Asanak) + HOLD_ON_AMBIGUOUS_TIMEOUT -> AMBIGUOUS_PENDING_DLR, zero Secondary send
	mUnsupHold := mock.New(ports.ProviderAsanak, false, 100000)
	mUnsupHold.EnqueueLineOutcome("982100011", mock.ScriptedOutcome{
		Normalized: &ports.NormalizedProviderError{Class: ports.ProviderErrTimeout, Ambiguous: true},
	})
	hHold := newHarness(t, mUnsupHold, mUnsupHold, "a1", "a2")
	app3, _, _ := hHold.svc.CreateClientApp(context.Background(), CreateClientAppRequest{
		AppKey: "app3", RPSLimit: 10, AmbiguousTimeoutPolicy: "HOLD_ON_AMBIGUOUS_TIMEOUT", IsActive: true,
	})
	rec3, _, _ := hHold.svc.AdmitOTP(context.Background(), auth.OTPClientPrincipal{
		ClientAppID: app3.ClientAppID, Scopes: []string{"otp:send"}, RPSLimit: 10, AmbiguousTimeoutPolicy: "HOLD_ON_AMBIGUOUS_TIMEOUT", IsActive: true,
	}, "66666666-6666-4666-8666-666666666666", SendRequest{
		RecipientPhone: "+989120001122", TemplateKey: "login_code", Tokens: map[string]string{"code": "123456"}, Purpose: "login",
	})
	out3, _ := hHold.svc.ProcessDispatchJob(context.Background(), broker.OTPDispatchMessage{
		OTPMessageID: rec3.DispatchID, AppID: app3.ClientAppID, DispatchCreatedAt: hHold.now,
	})
	if out3.Status != "AMBIGUOUS_PENDING_DLR" || out3.FailoverTriggered || !out3.AmbiguousDuplicateRisk {
		t.Fatalf("expected AMBIGUOUS_PENDING_DLR without failover, got %+v", out3)
	}
	if len(mUnsupHold.Calls()) != 1 {
		t.Fatalf("HOLD policy must not invoke Secondary, calls=%d", len(mUnsupHold.Calls()))
	}

	// 4. INVALID_RECIPIENT -> terminal, ZERO failover
	mInvalid := mock.New(ports.ProviderAsanak, false, 100000)
	mInvalid.EnqueueLineOutcome("982100011", mock.ScriptedOutcome{
		Normalized: &ports.NormalizedProviderError{Class: ports.ProviderErrInvalidRecipient, ConfirmedNotEnqueued: true, DeterministicRejected: true},
	})
	hInv := newHarness(t, mInvalid, mInvalid, "a1", "a2")
	app4, _, _ := hInv.svc.CreateClientApp(context.Background(), CreateClientAppRequest{AppKey: "app4", RPSLimit: 10, IsActive: true})
	rec4, _, _ := hInv.svc.AdmitOTP(context.Background(), auth.OTPClientPrincipal{
		ClientAppID: app4.ClientAppID, Scopes: []string{"otp:send"}, RPSLimit: 10, AmbiguousTimeoutPolicy: "FAILOVER_ON_AMBIGUOUS_TIMEOUT", IsActive: true,
	}, "77777777-7777-4777-8777-777777777777", SendRequest{
		RecipientPhone: "+989120001122", TemplateKey: "login_code", Tokens: map[string]string{"code": "123456"}, Purpose: "login",
	})
	out4, _ := hInv.svc.ProcessDispatchJob(context.Background(), broker.OTPDispatchMessage{
		OTPMessageID: rec4.DispatchID, AppID: app4.ClientAppID, DispatchCreatedAt: hInv.now,
	})
	if out4.Status != "FAILED" || out4.FailoverTriggered || len(mInvalid.Calls()) != 1 {
		t.Fatalf("INVALID_RECIPIENT must fail terminally with 1 call, got %+v, calls=%d", out4, len(mInvalid.Calls()))
	}
}

func TestCircuitBreakerAndPromotionalLineBlockAndWalletBalanceCheck(t *testing.T) {
	now := time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)
	cb := NewCircuitBreaker(2, 30*time.Second, func() time.Time { return now })

	if st := cb.RecordAvailabilityFailure("l1"); st != BreakerClosed {
		t.Fatalf("1st failure should remain CLOSED, got %s", st)
	}
	if st := cb.RecordAvailabilityFailure("l1"); st != BreakerOpen {
		t.Fatalf("2nd failure should OPEN breaker, got %s", st)
	}
	if allowed, st, _ := cb.Allow("l1", ""); allowed || st != BreakerOpen {
		t.Fatalf("expected OPEN disallow, got (%v, %s)", allowed, st)
	}

	now = now.Add(31 * time.Second)
	allowed, st, probe := cb.Allow("l1", "")
	if !allowed || st != BreakerHalfOpen || !probe {
		t.Fatalf("expected HALF_OPEN probe after cooldown, got (%v, %s, %v)", allowed, st, probe)
	}
	// Concurrent second caller rejected during single HALF_OPEN probe
	if allowed2, _, _ := cb.Allow("l1", ""); allowed2 {
		t.Fatal("second caller must be rejected while HALF_OPEN probe is in flight")
	}
	cb.RecordSuccess("l1", "")
	if allowed3, st3, _ := cb.Allow("l1", ""); !allowed3 || st3 != BreakerClosed {
		t.Fatalf("expected CLOSED after probe success, got (%v, %s)", allowed3, st3)
	}

	// Promotional template registration blocked + low wallet alert test
	m := mock.New(ports.ProviderAsanak, false, 50000) // <= 100000 threshold!
	h := newHarness(t, m, nil, "a1", "")
	if _, err := h.svc.CreateTemplate(context.Background(), Template{
		TemplateKey:       "promo_tpl",
		TemplateVersion:   1,
		ProviderID:        "prov-1",
		LineID:            "line-promo-1",
		LineType:          ports.LineTypePromotional,
		ProviderPatternID: "p1",
		TemplateBody:      "{{code}}",
		ParameterSchema:   map[string]TemplateParamRule{"code": {Required: true}},
	}); !errors.Is(err, ports.ErrPromotionalLineForbiddenForOTP) {
		t.Fatalf("expected ErrPromotionalLineForbiddenForOTP, got %v", err)
	}

	_ = h.svc.CheckWalletBalances(context.Background())
	if len(h.alerts) != 1 || h.alerts[0].Code != "LOW_WALLET_BALANCE" {
		t.Fatalf("expected LOW_WALLET_BALANCE alert, got %+v", h.alerts)
	}
}

func TestHTTPEndToEndETagKeyRotationIdempotencyAndRateLimit(t *testing.T) {
	m := mock.New(ports.ProviderAsanak, false, 500000)
	h := newHarness(t, m, m, "a1", "a2")
	jwtSecret := []byte("admin-jwt-secret-test-32bytes!!")
	pepper := h.svc.cfg.AuthPepper

	router := chi.NewRouter()
	router.Use(httpx.SecurityHeaders)
	RegisterAdminOTPRoutes(router, h.svc, auth.BearerAuthMiddleware(jwtSecret, func() time.Time { return h.now }))
	RegisterOTPRoutes(router, h.svc, auth.APIKeyAuthMiddleware(
		func(ctx context.Context, digest []byte, keyID string) (auth.OTPClientPrincipal, error) {
			app, err := h.repo.GetClientAppByAPIKeyHash(ctx, digest, keyID)
			if err != nil {
				return auth.OTPClientPrincipal{}, err
			}
			return auth.OTPClientPrincipal{
				ClientAppID:            app.ClientAppID,
				AppKey:                 app.AppKey,
				Scopes:                 app.Scopes,
				RPSLimit:               app.RPSLimit,
				PhoneCooldownSeconds:   valOrZero(app.PhoneCooldownSeconds),
				PhoneHourlyCap:         valOrZero(app.PhoneHourlyCap),
				PhoneDailyCap:          valOrZero(app.PhoneDailyCap),
				AmbiguousTimeoutPolicy: app.AmbiguousTimeoutPolicy,
				IsActive:               app.IsActive,
			}, nil
		},
		[]auth.PepperVersion{{KeyID: h.svc.cfg.AuthPepperKeyID, Secret: pepper}},
		"otp:send",
	))

	adminToken, _ := auth.SignAdminJWT(auth.AdminClaims{
		Subject: "admin-1", UserID: "u-1", Roles: []string{auth.RolePlatformAdmin}, ExpiresAt: h.now.Add(time.Hour).Unix(),
	}, jwtSecret)

	// 1. Create Client App via HTTP
	createReq := httptest.NewRequest(http.MethodPost, "/api/v1/otp/client-apps", strings.NewReader(`{"app_key":"web-auth","rps_limit":5,"phone_cooldown_seconds":60,"is_active":true}`))
	createReq.Header.Set("Authorization", "Bearer "+adminToken)
	createReq.Header.Set("Content-Type", "application/json")
	createRec := httptest.NewRecorder()
	router.ServeHTTP(createRec, createReq)
	if createRec.Code != http.StatusCreated {
		t.Fatalf("create client app expected 201, got %d: %s", createRec.Code, createRec.Body.String())
	}
	var created struct {
		ClientApp
		APIKey string `json:"api_key"`
	}
	_ = json.Unmarshal(createRec.Body.Bytes(), &created)
	etag1 := createRec.Header().Get("ETag")

	// 2. PATCH without If-Match -> 428; stale ETag -> 412; valid ETag + rotate_api_key -> 200 & old key immediately revoked!
	patchMissing := httptest.NewRequest(http.MethodPatch, "/api/v1/otp/client-apps/"+created.ClientAppID, strings.NewReader(`{"rotate_api_key":true}`))
	patchMissing.Header.Set("Authorization", "Bearer "+adminToken)
	recMissing := httptest.NewRecorder()
	router.ServeHTTP(recMissing, patchMissing)
	if recMissing.Code != http.StatusPreconditionRequired {
		t.Fatalf("expected 428, got %d", recMissing.Code)
	}

	patchStale := httptest.NewRequest(http.MethodPatch, "/api/v1/otp/client-apps/"+created.ClientAppID, strings.NewReader(`{"rotate_api_key":true}`))
	patchStale.Header.Set("Authorization", "Bearer "+adminToken)
	patchStale.Header.Set("If-Match", `"wrong-etag"`)
	recStale := httptest.NewRecorder()
	router.ServeHTTP(recStale, patchStale)
	if recStale.Code != http.StatusPreconditionFailed {
		t.Fatalf("expected 412, got %d", recStale.Code)
	}

	h.now = h.now.Add(time.Second)
	patchOK := httptest.NewRequest(http.MethodPatch, "/api/v1/otp/client-apps/"+created.ClientAppID, strings.NewReader(`{"rotate_api_key":true}`))
	patchOK.Header.Set("Authorization", "Bearer "+adminToken)
	patchOK.Header.Set("If-Match", etag1)
	recOK := httptest.NewRecorder()
	router.ServeHTTP(recOK, patchOK)
	if recOK.Code != http.StatusOK {
		t.Fatalf("expected 200 rotation, got %d: %s", recOK.Code, recOK.Body.String())
	}
	var rotated struct {
		APIKey string `json:"api_key"`
	}
	_ = json.Unmarshal(recOK.Body.Bytes(), &rotated)

	// Old key immediately fails 401
	oldSend := httptest.NewRequest(http.MethodPost, "/api/v1/otp/send", strings.NewReader(`{"recipient_phone":"09123456789","template_key":"login_code","tokens":{"code":"123456"},"purpose":"login"}`))
	oldSend.Header.Set("X-API-Key", created.APIKey)
	oldSend.Header.Set("Idempotency-Key", "88888888-8888-4888-8888-888888888888")
	oldRec := httptest.NewRecorder()
	router.ServeHTTP(oldRec, oldSend)
	if oldRec.Code != http.StatusUnauthorized {
		t.Fatalf("rotated old key must fail immediately with 401, got %d", oldRec.Code)
	}

	// 3. New key sends OTP -> 202; identical replay -> 200; differing payload -> 409; cooldown repeat -> 429
	body1 := `{"recipient_phone":"09123456789","template_key":"login_code","tokens":{"code":"123456"},"purpose":"login"}`
	req202 := httptest.NewRequest(http.MethodPost, "/api/v1/otp/send", strings.NewReader(body1))
	req202.Header.Set("X-API-Key", rotated.APIKey)
	req202.Header.Set("Idempotency-Key", "99999999-9999-4999-8999-999999999999")
	rec202 := httptest.NewRecorder()
	router.ServeHTTP(rec202, req202)
	if rec202.Code != http.StatusAccepted {
		t.Fatalf("expected 202, got %d: %s", rec202.Code, rec202.Body.String())
	}

	reqReplay := httptest.NewRequest(http.MethodPost, "/api/v1/otp/send", strings.NewReader(body1))
	reqReplay.Header.Set("X-API-Key", rotated.APIKey)
	reqReplay.Header.Set("Idempotency-Key", "99999999-9999-4999-8999-999999999999")
	recReplay := httptest.NewRecorder()
	router.ServeHTTP(recReplay, reqReplay)
	if recReplay.Code != http.StatusOK {
		t.Fatalf("expected 200 replay, got %d", recReplay.Code)
	}

	reqConflict := httptest.NewRequest(http.MethodPost, "/api/v1/otp/send", strings.NewReader(`{"recipient_phone":"09123456789","template_key":"login_code","tokens":{"code":"654321"},"purpose":"login"}`))
	reqConflict.Header.Set("X-API-Key", rotated.APIKey)
	reqConflict.Header.Set("Idempotency-Key", "99999999-9999-4999-8999-999999999999")
	recConflict := httptest.NewRecorder()
	router.ServeHTTP(recConflict, reqConflict)
	if recConflict.Code != http.StatusConflict {
		t.Fatalf("expected 409 conflict, got %d", recConflict.Code)
	}

	req429 := httptest.NewRequest(http.MethodPost, "/api/v1/otp/send", strings.NewReader(body1))
	req429.Header.Set("X-API-Key", rotated.APIKey)
	req429.Header.Set("Idempotency-Key", "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa")
	rec429 := httptest.NewRecorder()
	router.ServeHTTP(rec429, req429)
	if rec429.Code != http.StatusTooManyRequests || rec429.Header().Get("Retry-After") == "" {
		t.Fatalf("expected 429 with Retry-After, got %d (hdr=%s)", rec429.Code, rec429.Header().Get("Retry-After"))
	}

	// Ensure GET client-apps never leaks api_key or hash
	getReq := httptest.NewRequest(http.MethodGet, "/api/v1/otp/client-apps/"+created.ClientAppID, nil)
	getReq.Header.Set("Authorization", "Bearer "+adminToken)
	getRec := httptest.NewRecorder()
	router.ServeHTTP(getRec, getReq)
	if getRec.Code != http.StatusOK || strings.Contains(getRec.Body.String(), "smshub_otp_") {
		t.Fatalf("GET client app unexpected or leaked key: %d %s", getRec.Code, getRec.Body.String())
	}

	// Concurrency safety check under -race
	var wg sync.WaitGroup
	var acceptedCount atomic.Int32
	for i := 0; i < 6; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			payload := `{"recipient_phone":"+98935000000` + string(rune('1'+idx)) + `","template_key":"login_code","tokens":{"code":"112233"},"purpose":"login"}`
			req := httptest.NewRequest(http.MethodPost, "/api/v1/otp/send", strings.NewReader(payload))
			req.Header.Set("X-API-Key", rotated.APIKey)
			req.Header.Set("Idempotency-Key", "bbbbbbbb-bbbb-4bbb-8bbb-00000000000"+string(rune('1'+idx)))
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)
			if rec.Code == http.StatusAccepted || rec.Code == http.StatusTooManyRequests {
				acceptedCount.Add(1)
			}
		}(i)
	}
	wg.Wait()
	if acceptedCount.Load() != 6 {
		t.Fatalf("expected all 6 concurrent requests cleanly handled, got %d", acceptedCount.Load())
	}

	// Marketing quiet-hours (22:00-08:00 Asia/Tehran -> 23:00 Tehran = 19:30 UTC) & opt-out non-interference (BR-OTP-009)
	hQuiet := newHarness(t, mock.New(ports.ProviderAsanak, false, 100000), nil, "a1", "")
	hQuiet.now = time.Date(2026, 12, 18, 19, 30, 0, 0, time.UTC)
	quietApp, _, _ := hQuiet.svc.CreateClientApp(context.Background(), CreateClientAppRequest{
		AppKey: "quiet-app", RPSLimit: 10, IsActive: true,
	})
	quietRec, _, qErr := hQuiet.svc.AdmitOTP(context.Background(), auth.OTPClientPrincipal{
		ClientAppID: quietApp.ClientAppID, Scopes: []string{"otp:send"}, RPSLimit: 10, AmbiguousTimeoutPolicy: "FAILOVER_ON_AMBIGUOUS_TIMEOUT", IsActive: true,
	}, "cccccccc-cccc-4ccc-8ccc-cccccccccccc", SendRequest{
		RecipientPhone: "+989123456789", TemplateKey: "login_code", Tokens: map[string]string{"code": "998877"}, Purpose: "login",
	})
	if qErr != nil || quietRec.DispatchID == "" {
		t.Fatalf("OTP must ignore marketing quiet hours (BR-OTP-009), got err=%v", qErr)
	}
	_ = io.Discard
}

func valOrZero(p *int) int {
	if p == nil {
		return 0
	}
	return *p
}

func TestHistoryFiltersFailClosed(t *testing.T) {
	for _, q := range []string{"?limit=101", "?business_id=bad", "?status=invalid", "?cursor=invalid", "?client_app_id=bad", "?phone=bad"} {
		w := httptest.NewRecorder()
		new(Service).history(w, httptest.NewRequest("GET", "/api/v1/otp/dispatches"+q, nil))
		if w.Code != 400 {
			t.Fatal(q, w.Code)
		}
	}
}

type testHistoryRepo struct{ Repository }

func (testHistoryRepo) History(_ context.Context, p db.AdminDispatchHistoryParams) ([]json.RawMessage, error) {
	row := json.RawMessage(`{"dispatch_id":"01940000-0000-7000-8000-000000000001","created_at":"2026-10-14T10:00:00Z","masked_phone":"+989***0000","status":"FAILED"}`)
	return []json.RawMessage{row, row}, nil
}
func TestAdminHistoryCursorScope(t *testing.T) {
	s := &Service{repo: testHistoryRepo{}}
	call := func(path string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		s.history(w, httptest.NewRequest("GET", "/api/v1/otp/dispatches?"+path, nil))
		return w
	}
	first := call("limit=1&status=FAILED")
	var page struct {
		Data []map[string]any `json:"data"`
		Meta struct {
			Next string `json:"next_cursor"`
		} `json:"meta"`
	}
	if first.Code != 200 || json.Unmarshal(first.Body.Bytes(), &page) != nil || len(page.Data) != 1 || page.Data[0]["masked_phone"] != "+989***0000" || page.Meta.Next == "" {
		t.Fatal("invalid history page")
	}
	if call("status=FAILED&cursor="+page.Meta.Next).Code != 200 || call("cursor="+page.Meta.Next).Code != 400 {
		t.Fatal("cursor scope")
	}
}
