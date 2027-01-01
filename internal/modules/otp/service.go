package otp

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"sort"
	"time"

	"github.com/mtmdi/sms-hub/internal/domain/phone"
	"github.com/mtmdi/sms-hub/internal/domain/smsparts"
	"github.com/mtmdi/sms-hub/internal/modules/auth"
	"github.com/mtmdi/sms-hub/internal/platform/broker"
	"github.com/mtmdi/sms-hub/internal/platform/cache"
	"github.com/mtmdi/sms-hub/internal/ports"
)

// SendRequest matches contracts/openapi.yaml#OtpSendRequest.
type SendRequest struct {
	RecipientPhone string            `json:"recipient_phone"`
	TemplateKey    string            `json:"template_key"`
	Tokens         map[string]string `json:"tokens"`
	Purpose        string            `json:"purpose"`
}

// Receipt matches contracts/openapi.yaml#OtpReceipt.
type Receipt struct {
	DispatchID             string              `json:"dispatch_id"`
	Status                 string              `json:"status"`
	MaskedPhone            string              `json:"masked_phone"`
	ProviderUsed           *ports.ProviderCode `json:"provider_used"`
	FailoverTriggered      bool                `json:"failover_triggered"`
	AmbiguousDuplicateRisk bool                `json:"ambiguous_duplicate_risk"`
}

// QuotaRejectedError carries exact 429 Retry-After and X-RateLimit-* values per BR-OTP-016.
type QuotaRejectedError struct {
	Reason        string
	RetryAfterSec int
	Limit         int
	Remaining     int
	ResetUnix     int64
}

func (e *QuotaRejectedError) Error() string {
	return fmt.Sprintf("otp quota exceeded (%s): retry after %ds", e.Reason, e.RetryAfterSec)
}

// AlertEvent carries wallet/auth operational alerts without leaking OTP or phone PII.
type AlertEvent struct {
	Code           string
	ProviderID     string
	AccountGroupID string
	LineID         string
	Detail         string
}

// ServiceConfig configures OTP gateway invariants and timeouts.
type ServiceConfig struct {
	AuthPepper         []byte
	AuthPepperKeyID    string
	AEADKey            []byte
	AEADKeyID          string
	GlobalHourlyCap    int
	GlobalDailyCap     int
	DefaultCooldownSec int
	IdempotencyTTL     time.Duration
	DispatchExpiresIn  time.Duration
	ProviderIOTimeout  time.Duration
	LocalIDLookupCap   time.Duration
	NowFn              func() time.Time
	AlertHook          func(AlertEvent)
	Logger             *slog.Logger
}

// Service orchestrates Admin OTP App management, Admission, Worker Failover, and Wallet Checks.
type Service struct {
	cfg     ServiceConfig
	repo    Repository
	store   cache.OTPStateStore
	queue   broker.OTPQueue
	breaker *CircuitBreaker
}

// NewService constructs an OTP Gateway Service.
func NewService(cfg ServiceConfig, repo Repository, store cache.OTPStateStore, queue broker.OTPQueue, breaker *CircuitBreaker) *Service {
	if cfg.GlobalHourlyCap <= 0 {
		cfg.GlobalHourlyCap = 10
	}
	if cfg.GlobalDailyCap <= 0 {
		cfg.GlobalDailyCap = 30
	}
	if cfg.DefaultCooldownSec <= 0 {
		cfg.DefaultCooldownSec = 60
	}
	if cfg.IdempotencyTTL <= 0 {
		cfg.IdempotencyTTL = 24 * time.Hour
	}
	if cfg.DispatchExpiresIn <= 0 {
		cfg.DispatchExpiresIn = 5 * time.Minute
	}
	if cfg.ProviderIOTimeout <= 0 {
		cfg.ProviderIOTimeout = 3 * time.Second
	}
	if cfg.LocalIDLookupCap <= 0 {
		cfg.LocalIDLookupCap = 250 * time.Millisecond
	}
	if cfg.NowFn == nil {
		cfg.NowFn = time.Now
	}
	if breaker == nil {
		breaker = NewCircuitBreaker(5, 30*time.Second, cfg.NowFn)
	}
	return &Service{
		cfg:     cfg,
		repo:    repo,
		store:   store,
		queue:   queue,
		breaker: breaker,
	}
}

// CreateClientAppRequest matches OpenAPI CreateOtpClientAppRequest.
type CreateClientAppRequest struct {
	BusinessID             *string  `json:"business_id"`
	AppKey                 string   `json:"app_key"`
	Scopes                 []string `json:"scopes"`
	RPSLimit               int      `json:"rps_limit"`
	PhoneCooldownSeconds   *int     `json:"phone_cooldown_seconds"`
	PhoneHourlyCap         *int     `json:"phone_hourly_cap"`
	PhoneDailyCap          *int     `json:"phone_daily_cap"`
	AmbiguousTimeoutPolicy string   `json:"ambiguous_timeout_policy"`
	IsActive               bool     `json:"is_active"`
}

// UpdateClientAppRequest matches OpenAPI UpdateOtpClientAppRequest.
type UpdateClientAppRequest struct {
	BusinessID             *string  `json:"business_id"`
	Scopes                 []string `json:"scopes,omitempty"`
	RPSLimit               *int     `json:"rps_limit,omitempty"`
	PhoneCooldownSeconds   *int     `json:"phone_cooldown_seconds,omitempty"`
	PhoneHourlyCap         *int     `json:"phone_hourly_cap,omitempty"`
	PhoneDailyCap          *int     `json:"phone_daily_cap,omitempty"`
	AmbiguousTimeoutPolicy *string  `json:"ambiguous_timeout_policy,omitempty"`
	IsActive               *bool    `json:"is_active,omitempty"`
	RotateAPIKey           bool     `json:"rotate_api_key,omitempty"`
}

// CreateClientApp registers an OTP client application and issues a one-time API key.
func (s *Service) CreateClientApp(ctx context.Context, req CreateClientAppRequest) (ClientApp, string, error) {
	if req.BusinessID != nil && !businessUUID(req.BusinessID).Valid {
		return ClientApp{}, "", ErrClientAppKeyConflict
	}
	if !slugPattern.MatchString(req.AppKey) || req.RPSLimit <= 0 {
		return ClientApp{}, "", ErrTemplateParamInvalid
	}
	if req.PhoneDailyCap != nil && req.PhoneHourlyCap != nil && *req.PhoneDailyCap < *req.PhoneHourlyCap {
		return ClientApp{}, "", ErrClientAppKeyConflict
	}
	scopes := req.Scopes
	if len(scopes) == 0 {
		scopes = []string{"otp:send"}
	}
	policy := req.AmbiguousTimeoutPolicy
	if policy == "" {
		policy = "FAILOVER_ON_AMBIGUOUS_TIMEOUT"
	}

	rawKey, err := auth.GenerateAPIKey()
	if err != nil {
		return ClientApp{}, "", err
	}
	digest := auth.HashAPIKey(rawKey, s.cfg.AuthPepper)
	now := s.cfg.NowFn().UTC()

	app := ClientApp{BusinessID: req.BusinessID,
		ClientAppID:            newUUIDv7String(),
		AppKey:                 req.AppKey,
		APIKeyHash:             digest,
		APIKeyHashKeyID:        s.cfg.AuthPepperKeyID,
		Scopes:                 scopes,
		RPSLimit:               req.RPSLimit,
		PhoneCooldownSeconds:   req.PhoneCooldownSeconds,
		PhoneHourlyCap:         req.PhoneHourlyCap,
		PhoneDailyCap:          req.PhoneDailyCap,
		AmbiguousTimeoutPolicy: policy,
		IsActive:               req.IsActive,
		CreatedAt:              now,
		UpdatedAt:              now,
	}
	created, err := s.repo.CreateClientApp(ctx, app)
	if err != nil {
		return ClientApp{}, "", err
	}
	return created, rawKey, nil
}

// GetClientApp retrieves an OTP client app without returning secrets or digests.
func (s *Service) GetClientApp(ctx context.Context, clientAppID string) (ClientApp, error) {
	return s.repo.GetClientAppByID(ctx, clientAppID)
}

// ListClientApps lists registered OTP client apps.
func (s *Service) ListClientApps(ctx context.Context, activeFilter *bool, business *string, limit int) ([]ClientApp, error) {
	return s.repo.ListClientApps(ctx, activeFilter, business, limit)
}

// UpdateClientApp applies ETag-guarded PATCH updates and atomic 0s-overlap API key rotation.
func (s *Service) UpdateClientApp(ctx context.Context, clientAppID string, expectedUpdatedAt time.Time, req UpdateClientAppRequest) (ClientApp, string, error) {
	if req.BusinessID != nil && !businessUUID(req.BusinessID).Valid {
		return ClientApp{}, "", ErrClientAppKeyConflict
	}
	patch := ClientAppPatch{
		BusinessID:             req.BusinessID,
		Scopes:                 req.Scopes,
		RPSLimit:               req.RPSLimit,
		PhoneCooldownSeconds:   req.PhoneCooldownSeconds,
		PhoneHourlyCap:         req.PhoneHourlyCap,
		PhoneDailyCap:          req.PhoneDailyCap,
		AmbiguousTimeoutPolicy: req.AmbiguousTimeoutPolicy,
		IsActive:               req.IsActive,
		NewUpdatedAt:           s.cfg.NowFn().UTC(),
	}
	var rotatedKey string
	if req.RotateAPIKey {
		k, err := auth.GenerateAPIKey()
		if err != nil {
			return ClientApp{}, "", err
		}
		rotatedKey = k
		patch.NewAPIKeyHash = auth.HashAPIKey(k, s.cfg.AuthPepper)
		keyID := s.cfg.AuthPepperKeyID
		patch.NewAPIKeyHashKeyID = &keyID
	}
	updated, err := s.repo.UpdateClientAppWithETag(ctx, clientAppID, expectedUpdatedAt, patch)
	if err != nil {
		return ClientApp{}, "", err
	}
	return updated, rotatedKey, nil
}

// CreateTemplate registers an approved SERVICE_PATTERN template (promotional lines are rejected).
func (s *Service) CreateTemplate(ctx context.Context, tpl Template) (Template, error) {
	if tpl.LineType != ports.LineTypeServicePattern {
		return Template{}, ports.ErrPromotionalLineForbiddenForOTP
	}
	if tpl.TemplateID == "" {
		tpl.TemplateID = newUUIDv7String()
	}
	now := s.cfg.NowFn().UTC()
	if tpl.CreatedAt.IsZero() {
		tpl.CreatedAt = now
	}
	if tpl.ApprovedAt == nil {
		tpl.ApprovedAt = &now
	}
	return s.repo.CreateTemplate(ctx, tpl)
}

// ListTemplates returns registered OTP templates.
func (s *Service) ListTemplates(ctx context.Context, limit int) ([]Template, error) {
	return s.repo.ListTemplates(ctx, limit)
}

// AdmitOTP validates phone, idempotency, rate limits, seals tokens in volatile AEAD envelope,
// persists dispatch (zero plaintext OTP), and publishes to otp.dispatch.
func (s *Service) AdmitOTP(ctx context.Context, client auth.OTPClientPrincipal, idempotencyKey string, req SendRequest) (Receipt, bool, error) {
	canonicalPhone, err := phone.Normalize(req.RecipientPhone)
	if err != nil {
		return Receipt{}, false, fmt.Errorf("%w: %v", errInvalidRecipientPhone, err)
	}
	if !slugPattern.MatchString(req.Purpose) || !slugPattern.MatchString(req.TemplateKey) {
		return Receipt{}, false, ErrTemplateParamInvalid
	}

	now := s.cfg.NowFn().UTC()
	dispatchID := newUUIDv7String()
	idemHash := hex.EncodeToString(hmacSHA256(s.cfg.AuthPepper, client.ClientAppID, idempotencyKey))
	fpHex := hex.EncodeToString(fingerprintRequest(s.cfg.AuthPepper, canonicalPhone, req.TemplateKey, req.Purpose, req.Tokens))
	phoneHash := hex.EncodeToString(hmacSHA256(s.cfg.AuthPepper, "phone", canonicalPhone))

	cooldown := client.PhoneCooldownSeconds
	if cooldown <= 0 {
		cooldown = s.cfg.DefaultCooldownSec
	}

	dec, err := s.store.ReserveAndCheckQuota(ctx, cache.QuotaCheckRequest{
		ClientAppID:     client.ClientAppID,
		Purpose:         req.Purpose,
		PhoneHash:       phoneHash,
		IdempotencyHash: idemHash,
		FingerprintHex:  fpHex,
		DispatchID:      dispatchID,
		Now:             now,
		CooldownSeconds: cooldown,
		GlobalHourlyCap: s.cfg.GlobalHourlyCap,
		GlobalDailyCap:  s.cfg.GlobalDailyCap,
		AppHourlyCap:    client.PhoneHourlyCap,
		AppDailyCap:     client.PhoneDailyCap,
		RPSLimit:        client.RPSLimit,
		ReserveTTL:      30 * time.Second,
		IdempotencyTTL:  s.cfg.IdempotencyTTL,
	})
	if err != nil {
		return Receipt{}, false, err
	}
	if dec.IdempotentReplay {
		var cached Receipt
		if err := json.Unmarshal(dec.CachedResponse, &cached); err == nil && cached.DispatchID != "" {
			if latest, getErr := s.repo.GetDispatch(ctx, cached.DispatchID, client.ClientAppID); getErr == nil {
				cached.Status = latest.Status
				cached.ProviderUsed = latest.FinalProviderCode
				cached.FailoverTriggered = latest.FailoverTriggered
				cached.AmbiguousDuplicateRisk = latest.AmbiguousDuplicateRisk
			}
			return cached, true, nil
		}
		return Receipt{}, false, cache.ErrIdempotencyInFlight
	}
	if !dec.Allowed {
		return Receipt{}, false, &QuotaRejectedError{
			Reason:        dec.BreachReason,
			RetryAfterSec: dec.RetryAfterSeconds,
			Limit:         dec.RateLimit,
			Remaining:     dec.RateRemaining,
			ResetUnix:     dec.RateResetUnix,
		}
	}

	// Resolve approved SERVICE_PATTERN template & route pair (NEVER queries marketing opt-out per BR-OTP-009).
	primaryRoute, primaryTpl, secRoute, _, err := s.repo.ResolveRoutePair(ctx, req.TemplateKey, canonicalPhone, now)
	if err != nil {
		return Receipt{}, false, err
	}
	if primaryRoute.LineType != ports.LineTypeServicePattern || primaryTpl.LineType != ports.LineTypeServicePattern {
		return Receipt{}, false, ports.ErrPromotionalLineForbiddenForOTP
	}
	if secRoute != nil && secRoute.LineType != ports.LineTypeServicePattern {
		return Receipt{}, false, ports.ErrPromotionalLineForbiddenForOTP
	}

	if _, err := RenderTemplateInMemory(primaryTpl.TemplateBody, primaryTpl.ParameterSchema, req.Tokens); err != nil {
		return Receipt{}, false, err
	}

	env, err := cache.SealTokens(s.cfg.AEADKey, s.cfg.AEADKeyID, dispatchID, client.ClientAppID, primaryTpl.TemplateVersion, req.Tokens)
	if err != nil {
		return Receipt{}, false, err
	}
	if err := s.store.SealOTP(ctx, dispatchID, env, s.cfg.DispatchExpiresIn); err != nil {
		return Receipt{}, false, fmt.Errorf("%w: %v", cache.ErrOTPStoreUnavailable, err)
	}

	masked := maskWirePhone(canonicalPhone)
	var secProvID *string
	if secRoute != nil {
		id := secRoute.ProviderID
		secProvID = &id
	}
	rec := DispatchRecord{
		CreatedAt:              now,
		DispatchID:             dispatchID,
		ClientAppID:            client.ClientAppID,
		PhoneE164:              canonicalPhone,
		MaskedPhone:            masked,
		TemplateID:             primaryTpl.TemplateID,
		TemplateKey:            primaryTpl.TemplateKey,
		TemplateVersion:        primaryTpl.TemplateVersion,
		Purpose:                req.Purpose,
		PrimaryProviderID:      primaryRoute.ProviderID,
		SecondaryProviderID:    secProvID,
		AmbiguousTimeoutPolicy: client.AmbiguousTimeoutPolicy,
		Status:                 "QUEUED",
		ExpiresAt:              now.Add(s.cfg.DispatchExpiresIn),
		UpdatedAt:              now,
	}
	if _, err := s.repo.InsertDispatch(ctx, rec); err != nil {
		return Receipt{}, false, err
	}

	if err := s.queue.PublishOTPDispatch(ctx, broker.OTPDispatchMessage{
		OTPMessageID:      dispatchID,
		AppID:             client.ClientAppID,
		CorrelationID:     dispatchID,
		DispatchCreatedAt: now,
		Attempt:           1,
		EnqueuedAt:        now,
	}); err != nil {
		return Receipt{}, false, err
	}

	receipt := Receipt{
		DispatchID:             dispatchID,
		Status:                 "QUEUED",
		MaskedPhone:            masked,
		FailoverTriggered:      false,
		AmbiguousDuplicateRisk: false,
	}
	receiptBytes, _ := json.Marshal(receipt)
	_ = s.store.CompleteIdempotency(ctx, client.ClientAppID, idemHash, fpHex, receiptBytes, s.cfg.IdempotencyTTL)

	return receipt, false, nil
}

// GetDispatch returns owner-scoped dispatch state (ERR-OTP-006 on non-owner).
func (s *Service) GetDispatch(ctx context.Context, dispatchID, clientAppID string) (DispatchRecord, error) {
	return s.repo.GetDispatch(ctx, dispatchID, clientAppID)
}

// ProcessDispatchJob runs worker-otp dispatch, split Circuit Breaker evaluation, bounded local_id lookup,
// Primary->Secondary failover, immutable billing ESTIMATE insert, and sealed OTP cleanup.
func (s *Service) ProcessDispatchJob(ctx context.Context, job broker.OTPDispatchMessage) (DispatchRecord, error) {
	start := s.cfg.NowFn().UTC()
	rec, err := s.repo.GetDispatch(ctx, job.OTPMessageID, job.AppID)
	if err != nil {
		return DispatchRecord{}, err
	}
	if rec.Status != "QUEUED" {
		return rec, nil
	}
	claimed, err := s.repo.ClaimDispatch(ctx, rec.DispatchID)
	if err != nil {
		return DispatchRecord{}, err
	}
	if !claimed {
		return s.repo.GetDispatch(ctx, rec.DispatchID, rec.ClientAppID)
	}
	defer func() { _ = s.store.DeleteSealedOTP(context.Background(), rec.DispatchID) }()

	if !rec.ExpiresAt.After(start) {
		return s.repo.UpdateDispatchOutcome(ctx, rec.DispatchID, "EXPIRED", nil, nil, false, false, 0, s.cfg.NowFn().UTC())
	}

	primaryRoute, primaryTpl, secRoute, secTpl, err := s.repo.ResolveRoutePair(ctx, rec.TemplateKey, rec.PhoneE164, start)
	if err != nil || primaryRoute.ProviderID != rec.PrimaryProviderID || primaryTpl.TemplateID != rec.TemplateID || (secRoute != nil && (rec.SecondaryProviderID == nil || *rec.SecondaryProviderID != secRoute.ProviderID)) {
		return s.repo.UpdateDispatchOutcome(ctx, rec.DispatchID, "FAILED", nil, nil, false, false, int(s.cfg.NowFn().UTC().Sub(start).Milliseconds()), s.cfg.NowFn().UTC())
	}

	env, err := s.store.PopSealedOTP(ctx, rec.DispatchID)
	if err != nil {
		return s.repo.UpdateDispatchOutcome(ctx, rec.DispatchID, "FAILED", nil, nil, false, false, int(s.cfg.NowFn().UTC().Sub(start).Milliseconds()), s.cfg.NowFn().UTC())
	}
	tokens, err := cache.UnsealTokens(s.cfg.AEADKey, rec.DispatchID, rec.ClientAppID, rec.TemplateVersion, *env)
	if err != nil {
		return s.repo.UpdateDispatchOutcome(ctx, rec.DispatchID, "FAILED", nil, nil, false, false, int(s.cfg.NowFn().UTC().Sub(start).Milliseconds()), s.cfg.NowFn().UTC())
	}

	// Execute Primary Attempt (#1)
	res1, norm1, skipPrimary, persistErr := s.executeRouteAttempt(ctx, rec, 1, primaryRoute, primaryTpl, tokens)
	if persistErr != nil {
		return s.persistenceFailure(ctx, rec, persistErr, false, false, start)
	}
	if res1.Accepted {
		fp := primaryRoute
		pm := res1.ProviderMessageID
		return s.repo.UpdateDispatchOutcome(ctx, rec.DispatchID, "ACCEPTED_BY_PROVIDER", &fp, &pm, false, false, elapsedMs(start, s.cfg.NowFn()), s.cfg.NowFn().UTC())
	}

	// Decide Primary failure / ambiguity -> Failover, Hold, or Terminal
	shouldFailover := false
	ambiguousRisk := false

	switch {
	case skipPrimary:
		shouldFailover = true

	case norm1.Class == ports.ProviderErrInvalidRecipient || norm1.Class == ports.ProviderErrTemplateNotApproved || norm1.Class == ports.ProviderErrTelecomBlacklisted:
		return s.repo.UpdateDispatchOutcome(ctx, rec.DispatchID, "FAILED", nil, nil, false, false, elapsedMs(start, s.cfg.NowFn()), s.cfg.NowFn().UTC())

	case norm1.Class == ports.ProviderErrInsufficientCredit || norm1.Class == ports.ProviderErrAuthError:
		s.breaker.TripAccountGroup(primaryRoute.AccountGroupID, string(norm1.Class))
		s.emitAlert(AlertEvent{
			Code:           string(norm1.Class),
			ProviderID:     primaryRoute.ProviderID,
			AccountGroupID: primaryRoute.AccountGroupID,
			LineID:         primaryRoute.LineID,
			Detail:         "primary OTP route exhausted credit or failed authentication",
		})
		if secRoute != nil && secRoute.AccountGroupID != "" && secRoute.AccountGroupID == primaryRoute.AccountGroupID {
			// Secondary shares exact same depleted/invalid wallet -> skip futile failover.
			return s.repo.UpdateDispatchOutcome(ctx, rec.DispatchID, "FAILED", nil, nil, false, false, elapsedMs(start, s.cfg.NowFn()), s.cfg.NowFn().UTC())
		}
		shouldFailover = true

	case norm1.ConfirmedNotEnqueued:
		s.breaker.RecordAvailabilityFailure(primaryRoute.LineID)
		shouldFailover = true

	case norm1.Ambiguous:
		ambiguousRisk = true
		s.breaker.RecordAvailabilityFailure(primaryRoute.LineID)

		if primaryRoute.ProviderAdapter != nil && primaryRoute.ProviderAdapter.SupportsLocalIDLookup() {
			localID := fmt.Sprintf("%s-1", rec.DispatchID)
			lookupCtx, cancel := context.WithTimeout(ctx, s.cfg.LocalIDLookupCap)
			lr, lErr := primaryRoute.ProviderAdapter.LookupByLocalID(lookupCtx, primaryRoute.CredentialsRef, localID)
			cancel()
			if lErr == nil && lr.Conclusive && lr.ProviderMessageID != "" {
				fp := primaryRoute
				pm := lr.ProviderMessageID
				return s.repo.UpdateDispatchOutcome(ctx, rec.DispatchID, "ACCEPTED_BY_PROVIDER", &fp, &pm, false, true, elapsedMs(start, s.cfg.NowFn()), s.cfg.NowFn().UTC())
			}
			if errors.Is(lErr, ports.ErrLocalIDNotFound) {
				ambiguousRisk = false
				shouldFailover = true
			} else {
				if rec.AmbiguousTimeoutPolicy == "HOLD_ON_AMBIGUOUS_TIMEOUT" {
					return s.repo.UpdateDispatchOutcome(ctx, rec.DispatchID, "AMBIGUOUS_PENDING_DLR", nil, nil, false, true, elapsedMs(start, s.cfg.NowFn()), s.cfg.NowFn().UTC())
				}
				shouldFailover = true
			}
		} else {
			if rec.AmbiguousTimeoutPolicy == "HOLD_ON_AMBIGUOUS_TIMEOUT" {
				return s.repo.UpdateDispatchOutcome(ctx, rec.DispatchID, "AMBIGUOUS_PENDING_DLR", nil, nil, false, true, elapsedMs(start, s.cfg.NowFn()), s.cfg.NowFn().UTC())
			}
			shouldFailover = true
		}
	}

	if !shouldFailover || secRoute == nil || secTpl == nil {
		return s.repo.UpdateDispatchOutcome(ctx, rec.DispatchID, "FAILED", nil, nil, false, ambiguousRisk, elapsedMs(start, s.cfg.NowFn()), s.cfg.NowFn().UTC())
	}

	// Execute Secondary Attempt (#2)
	res2, _, skipSec, persistErr := s.executeRouteAttempt(ctx, rec, 2, *secRoute, *secTpl, tokens)
	if persistErr != nil {
		return s.persistenceFailure(ctx, rec, persistErr, true, ambiguousRisk, start)
	}
	if !skipSec && res2.Accepted {
		fp := *secRoute
		pm := res2.ProviderMessageID
		return s.repo.UpdateDispatchOutcome(ctx, rec.DispatchID, "ACCEPTED_BY_PROVIDER", &fp, &pm, true, ambiguousRisk, elapsedMs(start, s.cfg.NowFn()), s.cfg.NowFn().UTC())
	}
	return s.repo.UpdateDispatchOutcome(ctx, rec.DispatchID, "FAILED", nil, nil, true, ambiguousRisk, elapsedMs(start, s.cfg.NowFn()), s.cfg.NowFn().UTC())
}

var errAttemptOutcome = errors.New("provider outcome not persisted")

func (s *Service) persistenceFailure(ctx context.Context, rec DispatchRecord, cause error, secondary, risk bool, start time.Time) (DispatchRecord, error) {
	status := "FAILED"
	if errors.Is(cause, errAttemptOutcome) || risk {
		status = "AMBIGUOUS_PENDING_DLR"
		risk = true
	}
	now := s.cfg.NowFn().UTC()
	updated, err := s.repo.UpdateDispatchOutcome(ctx, rec.DispatchID, status, nil, nil, secondary, risk, elapsedMs(start, now), now)
	return updated, errors.Join(cause, err)
}

var ErrMissingTariff = errors.New("no effective tariff for rendered OTP encoding")

func (s *Service) executeRouteAttempt(
	ctx context.Context,
	rec DispatchRecord,
	attemptNo int16,
	route ProviderRoute,
	tpl Template,
	tokens map[string]string,
) (ports.PatternOTPResult, ports.NormalizedProviderError, bool, error) {
	if route.LineType != ports.LineTypeServicePattern || tpl.LineType != ports.LineTypeServicePattern {
		return ports.PatternOTPResult{}, ports.NormalizedProviderError{
			Class:                 ports.ProviderErrInvalidRecipient,
			ConfirmedNotEnqueued:  true,
			DeterministicRejected: true,
			Message:               "promotional line blocked on OTP route",
		}, false, nil
	}

	allowed, _, _ := s.breaker.Allow(route.LineID, route.AccountGroupID)
	if !allowed {
		return ports.PatternOTPResult{}, ports.NormalizedProviderError{
			Class:                ports.ProviderErrProviderUnavailable,
			ConfirmedNotEnqueued: true,
			Message:              "circuit breaker open",
		}, true, nil
	}

	rendered, err := RenderTemplateInMemory(tpl.TemplateBody, tpl.ParameterSchema, tokens)
	if err != nil {
		return ports.PatternOTPResult{}, ports.NormalizedProviderError{
			Class:                 ports.ProviderErrTemplateNotApproved,
			ConfirmedNotEnqueued:  true,
			DeterministicRejected: true,
			Message:               err.Error(),
		}, false, nil
	}

	analysis := smsparts.Analyze(rendered)
	parts := analysis.PartCount
	if parts <= 0 {
		parts = 1
	}
	tariffID := route.TariffIDGSM7
	unitTariff := route.UnitTariffGSM7IRR
	if analysis.Encoding == smsparts.EncodingUCS2 {
		tariffID = route.TariffIDUCS2
		unitTariff = route.UnitTariffUCS2IRR
	}
	fail := func(stage string, err error) (ports.PatternOTPResult, ports.NormalizedProviderError, bool, error) {
		log := s.cfg.Logger
		if log == nil {
			log = slog.Default()
		}
		log.Error("OTP persistence failed", "stage", stage, "dispatch_id", rec.DispatchID, "provider", string(route.ProviderCode), "masked_phone", maskWirePhone(rec.PhoneE164), "encoding", analysis.Encoding, "error_type", fmt.Sprintf("%T", err))
		return ports.PatternOTPResult{}, ports.NormalizedProviderError{}, false, fmt.Errorf("%s: %w", stage, err)
	}
	if tariffID == "" {
		return fail("missing effective tariff", ErrMissingTariff)
	}
	estCost := int64(parts) * unitTariff

	attemptID := newUUIDv7String()
	localID := fmt.Sprintf("%s-%d", rec.DispatchID, attemptNo)
	startedAt := s.cfg.NowFn().UTC()

	att := AttemptRecord{
		AttemptID:         attemptID,
		DispatchID:        rec.DispatchID,
		DispatchCreatedAt: rec.CreatedAt,
		ClientAppID:       rec.ClientAppID,
		AttemptNo:         attemptNo,
		ProviderID:        route.ProviderID,
		LineID:            route.LineID,
		LineType:          route.LineType,
		OTPTemplateID:     tpl.TemplateID,
		TariffID:          tariffID,
		LocalID:           localID,
		Outcome:           "IN_FLIGHT",
		DeliveryStatus:    "DISPATCHING",
		AttemptStartedAt:  startedAt,
	}
	entry := CostLedgerEstimateRecord{
		CreatedAt:           startedAt,
		LedgerEntryID:       newUUIDv7String(),
		DedupKey:            sha256Bytes("BILLING", attemptID, "ESTIMATE"),
		ClientAppID:         rec.ClientAppID,
		ReferenceDispatchID: rec.DispatchID,
		AttemptID:           attemptID,
		ProviderID:          route.ProviderID,
		LineID:              route.LineID,
		TariffID:            tariffID,
		Encoding:            analysis.Encoding,
		PartCount:           parts,
		UnitTariffIRR:       unitTariff,
		EstimatedCostIRR:    estCost,
		DeliveryStatus:      "DISPATCHING",
	}
	if err := s.repo.InsertAttemptWithEstimate(ctx, att, entry); err != nil {
		return fail("attempt and ledger", err)
	}
	callCtx, cancel := context.WithTimeout(ctx, s.cfg.ProviderIOTimeout)
	defer cancel()

	res, callErr := route.ProviderAdapter.SendPatternOTP(callCtx, ports.PatternOTPRequest{
		LocalID:        localID,
		LineNumber:     route.LineNumber,
		LineType:       route.LineType,
		AccountGroupID: route.AccountGroupID,
		CredentialsRef: route.CredentialsRef,
		RecipientE164:  rec.PhoneE164,
		PatternCode:    tpl.ProviderPatternID,
		RenderedText:   rendered,
		Tokens:         tokens,
		Timeout:        s.cfg.ProviderIOTimeout,
	})

	now := s.cfg.NowFn().UTC()
	if callErr == nil && res.Accepted {
		s.breaker.RecordSuccess(route.LineID, route.AccountGroupID)
		pm := res.ProviderMessageID
		if err := s.repo.UpdateAttemptOutcome(ctx, attemptID, "ACCEPTED", "ACCEPTED_BY_PROVIDER", &pm, nil, false, &now); err != nil {
			return fail("attempt outcome", errors.Join(errAttemptOutcome, err))
		}
		return res, ports.NormalizedProviderError{}, false, nil
	}

	norm := route.ProviderAdapter.NormalizeError(callErr)
	failCode := string(norm.Class)
	if norm.Ambiguous {
		if err := s.repo.UpdateAttemptOutcome(ctx, attemptID, "AMBIGUOUS", "DISPATCHING", nil, &failCode, true, nil); err != nil {
			return fail("attempt outcome", errors.Join(errAttemptOutcome, err))
		}
		return ports.PatternOTPResult{LocalID: localID, Ambiguous: true}, norm, false, nil
	}
	if err := s.repo.UpdateAttemptOutcome(ctx, attemptID, "NOT_ACCEPTED", "FAILED_PROVIDER", nil, &failCode, false, nil); err != nil {
		return fail("attempt outcome", errors.Join(errAttemptOutcome, err))
	}
	return ports.PatternOTPResult{LocalID: localID}, norm, false, nil
}

// CheckWalletBalances polls GetAccountBalance across active routes and emits low-balance alerts.
func (s *Service) CheckWalletBalances(ctx context.Context) error {
	routes, err := s.repo.ListActiveRoutes(ctx)
	if err != nil {
		return err
	}
	checkedAccounts := make(map[string]struct{})
	for _, rt := range routes {
		if rt.ProviderAdapter == nil {
			continue
		}
		if rt.AccountGroupID != "" {
			if _, seen := checkedAccounts[rt.AccountGroupID]; seen {
				continue
			}
			checkedAccounts[rt.AccountGroupID] = struct{}{}
		}
		bal, err := rt.ProviderAdapter.GetAccountBalance(ctx, rt.CredentialsRef)
		if err != nil {
			continue
		}
		_ = s.repo.UpdateWalletBalance(ctx, rt.ProviderID, bal.BalanceIRR, bal.CheckedAt)
		if bal.BalanceIRR <= rt.LowBalanceThresholdIRR {
			s.emitAlert(AlertEvent{
				Code:           "LOW_WALLET_BALANCE",
				ProviderID:     rt.ProviderID,
				AccountGroupID: rt.AccountGroupID,
				LineID:         rt.LineID,
				Detail:         fmt.Sprintf("wallet balance %d IRR <= threshold %d IRR", bal.BalanceIRR, rt.LowBalanceThresholdIRR),
			})
		}
	}
	return nil
}

func (s *Service) emitAlert(evt AlertEvent) {
	if s.cfg.Logger != nil {
		s.cfg.Logger.Warn("otp operational alert",
			slog.String("alert_code", evt.Code),
			slog.String("provider_id", evt.ProviderID),
			slog.String("account_group_id", evt.AccountGroupID),
			slog.String("line_id", evt.LineID),
		)
	}
	if s.cfg.AlertHook != nil {
		s.cfg.AlertHook(evt)
	}
}

var errInvalidRecipientPhone = errors.New("invalid Iranian mobile phone")

func maskWirePhone(canonical string) string {
	if len(canonical) != 13 {
		return "+989******00"
	}
	return canonical[:4] + "******" + canonical[len(canonical)-2:]
}

func hmacSHA256(pepper []byte, parts ...string) []byte {
	mac := hmac.New(sha256.New, pepper)
	for _, p := range parts {
		_, _ = mac.Write([]byte(p))
		_, _ = mac.Write([]byte{0})
	}
	return mac.Sum(nil)
}

func fingerprintRequest(pepper []byte, phoneE164, templateKey, purpose string, tokens map[string]string) []byte {
	keys := make([]string, 0, len(tokens))
	for k := range tokens {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, 0, 3+len(keys)*2)
	parts = append(parts, phoneE164, templateKey, purpose)
	for _, k := range keys {
		parts = append(parts, k, tokens[k])
	}
	return hmacSHA256(pepper, parts...)
}

func elapsedMs(start, end time.Time) int {
	ms := int(end.Sub(start).Milliseconds())
	if ms < 0 {
		return 0
	}
	return ms
}
