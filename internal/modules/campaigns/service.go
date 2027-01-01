package campaigns

import (
	"context"
	"log/slog"
	"strings"
	"time"

	"github.com/mtmdi/sms-hub/internal/domain/shortener"
	"github.com/mtmdi/sms-hub/internal/ports"
)

// ServiceConfig configures campaign lifecycle rules, bulkheads, and security keys.
type ServiceConfig struct {
	AEADSecret       []byte
	ShortLinkBaseURL string
	OptOutSuffix     string
	WalletFreshness  time.Duration
	NowFn            func() time.Time
	Logger           *slog.Logger
}

// Service implements Phase 5A campaign orchestration, costing, guardrails, provider/tariff APIs, and DLR ingestion.
type Service struct {
	cfg      ServiceConfig
	aeadKey  []byte
	repo     Repository
	adapters map[ports.ProviderCode]ports.SmsProviderPort
}

// NewService constructs a Campaign & SMS Management Service.
func NewService(cfg ServiceConfig, repo Repository, adapters map[ports.ProviderCode]ports.SmsProviderPort) *Service {
	if cfg.ShortLinkBaseURL == "" {
		cfg.ShortLinkBaseURL = "https://l.example.invalid"
	}
	if cfg.OptOutSuffix == "" {
		cfg.OptOutSuffix = DefaultOptOutSuffix
	}
	if cfg.WalletFreshness <= 0 {
		cfg.WalletFreshness = DefaultWalletFreshness
	}
	if cfg.NowFn == nil {
		cfg.NowFn = time.Now
	}
	if adapters == nil {
		adapters = map[ports.ProviderCode]ports.SmsProviderPort{}
	}
	return &Service{
		cfg:      cfg,
		aeadKey:  deriveCampaignAEADKey(cfg.AEADSecret),
		repo:     repo,
		adapters: adapters,
	}
}

// PreviewEncoding implements API-SMS-01.
func (s *Service) PreviewEncoding(ctx context.Context, req EncodingPreviewRequest) (EncodingPreview, error) {
	reg, err := s.repo.GetCustomAttributeRegistry(ctx)
	if err != nil {
		return EncodingPreview{}, err
	}
	return PreviewEncoding(req, reg)
}

func (s *Service) validateCampaignRoute(ctx context.Context, providerID, lineID *string) (*string, *string, error) {
	if (providerID == nil) != (lineID == nil) {
		return nil, nil, newFault("ERR-CMP-001", "provider_id and line_id must both be provided or both omitted")
	}
	if providerID == nil && lineID == nil {
		defProv, defLine, err := s.repo.GetDefaultPromotionalRoute(ctx)
		if err != nil {
			return nil, nil, err
		}
		return &defProv, &defLine, nil
	}
	p, l, err := s.repo.GetProviderRouteByIDs(ctx, *providerID, *lineID)
	if err != nil {
		return nil, nil, err
	}
	// INV-001: Strictly enforce PROMOTIONAL account & line for bulk campaigns.
	if p.AccountLineType != ports.LineTypePromotional || l.LineType != string(ports.LineTypePromotional) {
		return nil, nil, newFault("ERR-CMP-001", "bulk campaigns must use a PROMOTIONAL account and sender line (SERVICE_PATTERN is forbidden)", FieldError{
			Field: "/line_id", Reason: "must be PROMOTIONAL line", Code: "INV_001_LINE_TYPE_VIOLATION",
		})
	}
	if !p.IsActive || !l.IsActive {
		return nil, nil, newFault("ERR-CMP-001", "selected promotional provider or sender line is inactive")
	}
	return providerID, lineID, nil
}

func (s *Service) validateLandingAndToken(ctx context.Context, hasShortLink bool, landingURL *string, utm *UtmConfig, attachToken bool, scoped ...bool) error {
	if hasShortLink && (landingURL == nil || strings.TrimSpace(*landingURL) == "") {
		return newFault("ERR-CMP-001", "landing_url is required when message_template contains {{short_link}}", FieldError{
			Field: "/landing_url", Reason: "required with {{short_link}}", Code: "MISSING_LANDING_URL",
		})
	}
	if !hasShortLink && landingURL != nil && strings.TrimSpace(*landingURL) != "" {
		return newFault("ERR-CMP-001", "landing_url is allowed only when message_template includes {{short_link}}", FieldError{
			Field: "/landing_url", Reason: "unexpected landing_url without {{short_link}}", Code: "UNEXPECTED_LANDING_URL",
		})
	}
	if landingURL != nil && strings.TrimSpace(*landingURL) != "" {
		u, err := shortener.ValidateDestinationURL(*landingURL)
		if err != nil || strings.ToLower(u.Scheme) != "https" {
			return newFault("ERR-CMP-001", "landing_url must be a valid non-SSRF HTTPS URL", FieldError{
				Field: "/landing_url", Reason: "invalid or non-https landing_url", Code: "INVALID_LANDING_URL",
			})
		}
		if attachToken && (len(scoped) == 0 || !scoped[0]) {
			active, err := s.repo.IsFirstPartyTrackingDomainActive(ctx, strings.ToLower(u.Hostname()))
			if err != nil {
				return err
			}
			if !active {
				return newFault("ERR-CMP-001", "attach_opaque_click_token=true requires an allowlisted first-party tracking domain (API-OQ-01)", FieldError{
					Field: "/attach_opaque_click_token", Reason: "domain not in first_party_tracking_domains", Code: "DISALLOWED_CLICK_TOKEN_DOMAIN",
				})
			}
		}
	} else if attachToken && (len(scoped) == 0 || !scoped[0]) {
		return newFault("ERR-CMP-001", "attach_opaque_click_token=true requires an allowlisted HTTPS landing_url", FieldError{
			Field: "/attach_opaque_click_token", Reason: "missing landing_url", Code: "DISALLOWED_CLICK_TOKEN_DOMAIN",
		})
	}
	if utm != nil {
		if utm.UtmCampaign != nil && *utm.UtmCampaign != "" && !utmTokenPattern.MatchString(*utm.UtmCampaign) {
			return newFault("ERR-CMP-001", "invalid utm_campaign format", FieldError{Field: "/utm_config/utm_campaign", Reason: "invalid characters", Code: "INVALID_UTM"})
		}
		if utm.UtmContent != nil && *utm.UtmContent != "" && !utmTokenPattern.MatchString(*utm.UtmContent) {
			return newFault("ERR-CMP-001", "invalid utm_content format", FieldError{Field: "/utm_config/utm_content", Reason: "invalid characters", Code: "INVALID_UTM"})
		}
	}
	return nil
}

// CreateCampaign implements API-CMP-01.
func (s *Service) CreateCampaign(ctx context.Context, actor Actor, idempotencyKey string, req CreateCampaignRequest) (Campaign, bool, error) {
	name := strings.TrimSpace(req.Name)
	if name == "" || len([]rune(name)) > 120 {
		return Campaign{}, false, newFault("ERR-CMP-001", "campaign name must be 1..120 characters", FieldError{Field: "/name", Reason: "invalid length", Code: "INVALID_NAME"})
	}
	if req.BudgetCapIRR == nil || *req.BudgetCapIRR < 0 {
		return Campaign{}, false, newFault("ERR-CMP-001", "budget_cap_irr must be non-negative", FieldError{Field: "/budget_cap_irr", Reason: "must be >= 0", Code: "INVALID_BUDGET"})
	}
	overrideCap := req.OverrideFrequencyCap != nil && *req.OverrideFrequencyCap
	if overrideCap && !actor.HasRole("PLATFORM_ADMIN") {
		return Campaign{}, false, newFault("ERR-AUTH-002", "override_frequency_cap=true requires PLATFORM_ADMIN role")
	}
	if overrideCap && (req.OverrideReason == nil || len([]rune(strings.TrimSpace(*req.OverrideReason))) < 10) {
		return Campaign{}, false, newFault("ERR-CMP-001", "override_reason must be at least 10 characters when override_frequency_cap=true", FieldError{Field: "/override_reason", Reason: "minLength 10 required", Code: "INVALID_OVERRIDE_REASON"})
	}

	activeSeg, err := s.repo.CheckSegmentActive(ctx, req.SegmentID)
	if err != nil {
		return Campaign{}, false, err
	}
	if !activeSeg {
		return Campaign{}, false, newFault("ERR-CMP-001", "segment_id does not reference an active segment", FieldError{Field: "/segment_id", Reason: "unknown or archived segment", Code: "UNKNOWN_SEGMENT"})
	}

	reg, err := s.repo.GetCustomAttributeRegistry(ctx)
	if err != nil {
		return Campaign{}, false, err
	}
	parsed, err := ParseTemplate(req.MessageTemplate, reg)
	if err != nil {
		return Campaign{}, false, err
	}

	attachTok := req.AttachOpaqueClickToken != nil && *req.AttachOpaqueClickToken
	if err := s.validateLandingAndToken(ctx, parsed.HasShortLink(), req.LandingURL, req.UtmConfig, attachTok, req.BusinessID != nil); err != nil {
		return Campaign{}, false, err
	}

	qStart := req.QuietStartLocal
	if qStart == "" {
		qStart = "22:00:00"
	}
	qEnd := req.QuietEndLocal
	if qEnd == "" {
		qEnd = "08:00:00"
	}
	if _, err := IsQuietHour(s.cfg.NowFn(), qStart, qEnd); err != nil {
		return Campaign{}, false, newFault("ERR-CMP-001", err.Error())
	}

	provID, lineID, err := s.validateCampaignRoute(ctx, req.ProviderID, req.LineID)
	if err != nil && req.BusinessID != nil {
		return Campaign{}, false, newFault("ERR-BIZ-004", "invalid line")
	}
	if err != nil {
		return Campaign{}, false, err
	}

	excl := true
	if req.ExcludeKnownBlacklisted != nil {
		excl = *req.ExcludeKnownBlacklisted
	}

	now := s.cfg.NowFn().UTC()
	c := Campaign{BusinessID: req.BusinessID, ShortDomainID: req.ShortDomainID,
		CampaignID:              newUUIDv7(),
		SegmentID:               req.SegmentID,
		Name:                    name,
		MessageTemplate:         req.MessageTemplate,
		OptOutSuffix:            s.cfg.OptOutSuffix,
		LandingURL:              req.LandingURL,
		UtmConfig:               req.UtmConfig,
		ExcludeKnownBlacklisted: excl,
		OverrideFrequencyCap:    overrideCap,
		OverrideReason:          req.OverrideReason,
		AttachOpaqueClickToken:  attachTok,
		ProviderID:              provID,
		LineID:                  lineID,
		LineType:                string(ports.LineTypePromotional),
		Timezone:                "Asia/Tehran",
		QuietStartLocal:         qStart,
		QuietEndLocal:           qEnd,
		BudgetCapIRR:            *req.BudgetCapIRR,
		Status:                  "DRAFT",
		RowVersion:              1,
		CreatedBy:               actor.UserID,
		CreatedAt:               now,
		UpdatedAt:               now,
	}
	created, replay, err := s.repo.CreateCampaign(ctx, c, idempotencyKey)
	if err != nil {
		return Campaign{}, false, err
	}
	return redactOverrideReason(actor, created), replay, nil
}

// GetCampaign implements API-CMP-03.
func (s *Service) GetCampaign(ctx context.Context, actor Actor, campaignID string) (Campaign, error) {
	c, err := s.repo.GetCampaign(ctx, campaignID)
	if err != nil {
		return Campaign{}, err
	}
	return redactOverrideReason(actor, c), nil
}

// ListCampaigns implements API-CMP-02.
func (s *Service) ListCampaigns(ctx context.Context, actor Actor, status, segmentID, businessID *string, beforeAt *time.Time, beforeID string, limit int) ([]Campaign, error) {
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	items, err := s.repo.ListCampaigns(ctx, status, segmentID, businessID, beforeAt, beforeID, limit)
	if err != nil {
		return nil, err
	}
	for i := range items {
		items[i] = redactOverrideReason(actor, items[i])
	}
	return items, nil
}

// UpdateCampaign implements API-CMP-04 (PATCH with ETag/row_version check and DRAFT->SCHEDULED or re-prepare transitions).
func (s *Service) UpdateCampaign(ctx context.Context, actor Actor, campaignID string, expectedVersion int64, req UpdateCampaignRequest) (Campaign, bool, error) {
	cur, err := s.repo.GetCampaign(ctx, campaignID)
	if err != nil {
		return Campaign{}, false, err
	}
	if cur.RowVersion != expectedVersion {
		return Campaign{}, false, newFault("ERR-SYS-004", "stale ETag / row_version")
	}
	switch cur.Status {
	case "DRAFT", "SCHEDULED", "READY_FOR_APPROVAL":
	default:
		return Campaign{}, false, newFault("ERR-CMP-003", "campaign cannot be updated in status "+cur.Status)
	}

	tmpl := cur.MessageTemplate
	if req.MessageTemplate != nil {
		tmpl = *req.MessageTemplate
	}
	reg, err := s.repo.GetCustomAttributeRegistry(ctx)
	if err != nil {
		return Campaign{}, false, err
	}
	parsed, err := ParseTemplate(tmpl, reg)
	if err != nil {
		return Campaign{}, false, err
	}

	landing := cur.LandingURL
	if req.HasLandingURL {
		landing = req.LandingURL
	}
	attachTok := cur.AttachOpaqueClickToken
	if req.AttachOpaqueClickToken != nil {
		attachTok = *req.AttachOpaqueClickToken
	}
	utm := cur.UtmConfig
	if req.UtmConfig != nil {
		utm = req.UtmConfig
	}
	business, domain := cur.BusinessID, cur.ShortDomainID
	if req.BusinessID != nil {
		if business == nil || *business != *req.BusinessID {
			domain = nil
		}
		business = req.BusinessID
	}
	if req.ShortDomainID != nil {
		domain = req.ShortDomainID
	}
	if err := s.validateLandingAndToken(ctx, parsed.HasShortLink(), landing, utm, attachTok, business != nil); err != nil {
		return Campaign{}, false, err
	}

	if req.OverrideFrequencyCap != nil && *req.OverrideFrequencyCap && !actor.HasRole("PLATFORM_ADMIN") {
		return Campaign{}, false, newFault("ERR-AUTH-002", "override_frequency_cap=true requires PLATFORM_ADMIN")
	}
	ovrCap := cur.OverrideFrequencyCap
	if req.OverrideFrequencyCap != nil {
		ovrCap = *req.OverrideFrequencyCap
	}
	ovrReason := cur.OverrideReason
	if req.HasOverrideReason {
		ovrReason = req.OverrideReason
	}
	if ovrCap && (ovrReason == nil || len([]rune(strings.TrimSpace(*ovrReason))) < 10) {
		return Campaign{}, false, newFault("ERR-CMP-001", "override_reason must be >= 10 chars when override_frequency_cap=true")
	}

	if req.SegmentID != nil {
		okSeg, err := s.repo.CheckSegmentActive(ctx, *req.SegmentID)
		if err != nil {
			return Campaign{}, false, err
		}
		if !okSeg {
			return Campaign{}, false, newFault("ERR-CMP-001", "segment_id does not reference an active segment")
		}
	}

	var provID, lineID *string
	if req.HasRoute {
		provID, lineID, err = s.validateCampaignRoute(ctx, req.ProviderID, req.LineID)
		if err != nil && business != nil {
			return Campaign{}, false, newFault("ERR-BIZ-004", "invalid line")
		}
		if err != nil {
			return Campaign{}, false, err
		}
	}

	qStart, qEnd := cur.QuietStartLocal, cur.QuietEndLocal
	if req.QuietStartLocal != nil {
		qStart = *req.QuietStartLocal
	}
	if req.QuietEndLocal != nil {
		qEnd = *req.QuietEndLocal
	}
	if _, err := IsQuietHour(s.cfg.NowFn(), qStart, qEnd); err != nil {
		return Campaign{}, false, newFault("ERR-CMP-001", err.Error())
	}

	if req.BudgetCapIRR != nil && *req.BudgetCapIRR < 0 {
		return Campaign{}, false, newFault("ERR-CMP-001", "budget_cap_irr must be >= 0")
	}

	now := s.cfg.NowFn().UTC()
	newStatus := cur.Status
	var nextRun *time.Time
	setNextRun := false
	rePrepare := false

	if req.ScheduledAt != nil {
		if cur.Status == "DRAFT" {
			newStatus = "SCHEDULED"
			nr := req.ScheduledAt.UTC()
			nextRun = &nr
			setNextRun = true
		}
	}
	if cur.Status == "READY_FOR_APPROVAL" && (req.BusinessID != nil || req.ShortDomainID != nil || req.AttachOpaqueClickToken != nil || req.MessageTemplate != nil || req.SegmentID != nil || req.HasRoute || req.HasLandingURL || req.ExcludeKnownBlacklisted != nil) {
		rePrepare = true
	}

	effectiveLine := cur.LineID
	if req.HasRoute {
		effectiveLine = lineID
	}
	if business != nil || domain != nil {
		scoped := Campaign{BusinessID: business, ShortDomainID: domain, LandingURL: landing, LineID: effectiveLine, AttachOpaqueClickToken: attachTok}
		validator, ok := s.repo.(interface {
			ValidateBrand(context.Context, *Campaign) error
		})
		if !ok {
			return Campaign{}, false, newFault("ERR-BIZ-001", "scope unavailable")
		}
		if err := validator.ValidateBrand(ctx, &scoped); err != nil {
			return Campaign{}, false, err
		}
		domain = scoped.ShortDomainID
	}
	patch := CampaignPatch{BusinessID: business, ShortDomainID: domain,
		Name:                    req.Name,
		SegmentID:               req.SegmentID,
		MessageTemplate:         req.MessageTemplate,
		LandingURL:              req.LandingURL,
		SetLandingURL:           req.HasLandingURL,
		UtmConfig:               req.UtmConfig,
		ExcludeKnownBlacklisted: req.ExcludeKnownBlacklisted,
		OverrideFrequencyCap:    req.OverrideFrequencyCap,
		OverrideReason:          req.OverrideReason,
		SetOverrideReason:       req.HasOverrideReason,
		AttachOpaqueClickToken:  req.AttachOpaqueClickToken,
		ProviderID:              provID,
		LineID:                  lineID,
		SetRoute:                req.HasRoute,
		QuietStartLocal:         req.QuietStartLocal,
		QuietEndLocal:           req.QuietEndLocal,
		BudgetCapIRR:            req.BudgetCapIRR,
		ScheduledAt:             req.ScheduledAt,
		NextRunAt:               nextRun,
		SetNextRunAt:            setNextRun,
		NewStatus:               newStatus,
		ClearApproval:           rePrepare,
		Now:                     now,
	}
	updated, err := s.repo.UpdateCampaign(ctx, campaignID, expectedVersion, patch)
	if err != nil {
		return Campaign{}, false, err
	}
	return redactOverrideReason(actor, updated), rePrepare, nil
}

// PrepareSnapshot implements API-CMP-05.
func (s *Service) PrepareSnapshot(ctx context.Context, actor Actor, campaignID string, expectedVersion int64, idempotencyKey string) (Campaign, error) {
	cur, err := s.repo.GetCampaign(ctx, campaignID)
	if err != nil {
		return Campaign{}, err
	}
	if cur.RowVersion != expectedVersion {
		return Campaign{}, newFault("ERR-SYS-004", "stale ETag / row_version")
	}
	if cur.Status != "SCHEDULED" && cur.Status != "READY_FOR_APPROVAL" {
		return Campaign{}, newFault("ERR-CMP-003", "campaign must be SCHEDULED or READY_FOR_APPROVAL before preparing snapshot")
	}
	if cur.ProviderID == nil || cur.LineID == nil {
		return Campaign{}, newFault("ERR-CMP-001", "promotional route must be selected")
	}
	p, l, err := s.repo.GetProviderRouteByIDs(ctx, *cur.ProviderID, *cur.LineID)
	if err != nil {
		return Campaign{}, err
	}
	if p.AccountLineType != ports.LineTypePromotional || l.LineType != string(ports.LineTypePromotional) {
		return Campaign{}, newFault("ERR-CMP-001", "SERVICE_PATTERN route cannot be used for bulk campaigns")
	}

	reg, err := s.repo.GetCustomAttributeRegistry(ctx)
	if err != nil {
		return Campaign{}, err
	}
	parsed, err := ParseTemplate(cur.MessageTemplate, reg)
	if err != nil {
		return Campaign{}, err
	}

	out, err := s.repo.PrepareSnapshotTx(ctx, PrepareSnapshotParams{
		CampaignID:       campaignID,
		ExpectedVersion:  expectedVersion,
		ShortLinkBaseURL: s.cfg.ShortLinkBaseURL,
		AEADKey:          s.aeadKey,
		Registry:         reg,
		Parsed:           parsed,
		Now:              s.cfg.NowFn().UTC(),
		IdempotencyKey:   idempotencyKey,
		ActorID:          actor.UserID,
		WalletFreshness:  s.cfg.WalletFreshness,
	})
	if err != nil {
		return Campaign{}, err
	}
	return redactOverrideReason(actor, out), nil
}

// ApproveAndLaunch implements API-CMP-06 with budget cap, fresh wallet balance, PROMOTIONAL bulkhead, and quiet-hours guards.
func (s *Service) ApproveAndLaunch(ctx context.Context, actor Actor, campaignID string, expectedVersion int64, idempotencyKey string, req ApproveAndLaunchRequest) (Campaign, bool, error) {
	cur, err := s.repo.GetCampaign(ctx, campaignID)
	if err != nil {
		return Campaign{}, false, err
	}
	if cur.RowVersion != expectedVersion {
		return Campaign{}, false, newFault("ERR-SYS-004", "stale ETag / row_version")
	}
	if cur.Status != "READY_FOR_APPROVAL" {
		return Campaign{}, false, newFault("ERR-CMP-003", "campaign must be READY_FOR_APPROVAL to approve and launch")
	}
	if cur.SnapshotRevision != req.SnapshotRevision {
		return Campaign{}, false, newFault("ERR-CMP-004", "snapshot_revision does not match current frozen revision")
	}
	if cur.EstimatedCostIRR == nil {
		return Campaign{}, false, newFault("ERR-CMP-003", "campaign snapshot estimate missing")
	}
	if *cur.EstimatedCostIRR > cur.BudgetCapIRR {
		return Campaign{}, false, newFault("ERR-CMP-005", "estimated campaign cost exceeds budget_cap_irr")
	}
	if cur.ProviderID == nil || cur.LineID == nil {
		return Campaign{}, false, newFault("ERR-CMP-001", "promotional route missing")
	}

	p, l, err := s.repo.GetProviderRouteByIDs(ctx, *cur.ProviderID, *cur.LineID)
	if err != nil {
		return Campaign{}, false, err
	}
	if p.AccountLineType != ports.LineTypePromotional || l.LineType != string(ports.LineTypePromotional) || !p.IsActive || !l.IsActive {
		return Campaign{}, false, newFault("ERR-CMP-001", "active PROMOTIONAL provider/line required for launch (INV-001)")
	}

	now := s.cfg.NowFn().UTC()
	var balIRR int64
	var obsAt time.Time
	if p.WalletBalanceIRR != nil && p.WalletObservedAt != nil && absDuration(now.Sub(*p.WalletObservedAt)) <= s.cfg.WalletFreshness {
		balIRR = *p.WalletBalanceIRR
		obsAt = *p.WalletObservedAt
	} else if adapter := s.adapters[p.ProviderCode]; adapter != nil {
		balRes, bErr := adapter.GetAccountBalance(ctx, p.CredentialsRef)
		if bErr != nil {
			return Campaign{}, false, newFault("ERR-CMP-006", "unable to observe fresh provider wallet balance")
		}
		balIRR = balRes.BalanceIRR
		obsAt = balRes.CheckedAt
		if obsAt.IsZero() {
			obsAt = now
		}
		_ = s.repo.UpdateProviderWallet(ctx, p.ProviderID, balIRR, obsAt)
	} else {
		return Campaign{}, false, newFault("ERR-CMP-006", "fresh wallet balance snapshot unavailable")
	}

	if balIRR < *cur.EstimatedCostIRR {
		return Campaign{}, false, newFault("ERR-CMP-006", "provider wallet balance is below estimated campaign cost")
	}

	approvalMode := "STANDARD"
	if cur.OverrideFrequencyCap || (!cur.ExcludeKnownBlacklisted && cur.BlacklistWarning != nil) {
		approvalMode = "WITH_OVERRIDE"
	}

	launched, replay, err := s.repo.ApproveAndLaunchTx(ctx, ApproveLaunchParams{
		CampaignID:                  campaignID,
		ExpectedVersion:             expectedVersion,
		SnapshotRevision:            req.SnapshotRevision,
		AcknowledgeBlacklistWarning: req.AcknowledgeBlacklistWarning,
		ActorID:                     actor.UserID,
		IdempotencyKey:              idempotencyKey,
		WalletBalanceIRR:            balIRR,
		WalletObservedAt:            obsAt,
		ApprovalMode:                approvalMode,
		Now:                         now,
	})
	if err != nil {
		return Campaign{}, false, err
	}

	if !replay {
		if quiet, qErr := IsQuietHour(now, launched.QuietStartLocal, launched.QuietEndLocal); qErr == nil && quiet {
			nextAllowed, _ := NextAllowedWindowUTC(now, launched.QuietStartLocal, launched.QuietEndLocal)
			if paused, _, pErr := s.repo.PauseCampaignTx(ctx, launched.CampaignID, launched.RowVersion, "QUIET_HOURS", &nextAllowed, actor.UserID, "quiet:"+idempotencyKey, now); pErr == nil {
				launched = paused
			}
		}
	}
	return redactOverrideReason(actor, launched), replay, nil
}

// PauseCampaign implements API-CMP-07.
func (s *Service) PauseCampaign(ctx context.Context, actor Actor, campaignID string, expectedVersion int64, idempotencyKey string) (Campaign, bool, error) {
	c, replay, err := s.repo.PauseCampaignTx(ctx, campaignID, expectedVersion, "MANUAL", nil, actor.UserID, idempotencyKey, s.cfg.NowFn().UTC())
	if err != nil {
		return Campaign{}, false, err
	}
	return redactOverrideReason(actor, c), replay, nil
}

// ResumeCampaign implements API-CMP-08.
func (s *Service) ResumeCampaign(ctx context.Context, actor Actor, campaignID string, expectedVersion int64, idempotencyKey string) (Campaign, bool, error) {
	c, replay, err := s.repo.ResumeCampaignTx(ctx, campaignID, expectedVersion, actor.UserID, idempotencyKey, s.cfg.NowFn().UTC())
	if err != nil {
		return Campaign{}, false, err
	}
	return redactOverrideReason(actor, c), replay, nil
}

// CancelCampaign implements API-CMP-09.
func (s *Service) CancelCampaign(ctx context.Context, actor Actor, campaignID string, expectedVersion int64, idempotencyKey string) (Campaign, bool, error) {
	c, replay, err := s.repo.CancelCampaignTx(ctx, campaignID, expectedVersion, actor.UserID, idempotencyKey, s.cfg.NowFn().UTC())
	if err != nil {
		return Campaign{}, false, err
	}
	return redactOverrideReason(actor, c), replay, nil
}

// ListProviders implements API-SMS-02 with RBAC guard on SERVICE_PATTERN accounts.
func (s *Service) ListProviders(ctx context.Context, actor Actor, lineType *ports.LineType, isActive *bool, afterCode, afterKey, afterID string, limit int) ([]ProviderAccount, bool, error) {
	if lineType == nil && !actor.HasRole("PLATFORM_ADMIN") {
		promo := ports.LineTypePromotional
		lineType = &promo
	} else if lineType != nil && *lineType == ports.LineTypeServicePattern && !actor.HasRole("PLATFORM_ADMIN") {
		return nil, false, newFault("ERR-AUTH-002", "SERVICE_PATTERN provider accounts are restricted to PLATFORM_ADMIN")
	}
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	return s.repo.ListProviders(ctx, lineType, isActive, afterCode, afterKey, afterID, limit)
}

// GetProviderBalance implements API-SMS-03.
func (s *Service) GetProviderBalance(ctx context.Context, actor Actor, providerID string) (ProviderBalance, error) {
	pa, bal, err := s.repo.GetProviderBalance(ctx, providerID)
	if err != nil {
		return ProviderBalance{}, err
	}
	if pa.AccountLineType == ports.LineTypeServicePattern && !actor.HasRole("PLATFORM_ADMIN") {
		return ProviderBalance{}, newFault("ERR-AUTH-002", "SERVICE_PATTERN wallet balance is restricted to PLATFORM_ADMIN")
	}
	return bal, nil
}

// CreateProviderTariff implements API-SMS-04.
func (s *Service) CreateProviderTariff(ctx context.Context, actor Actor, idempotencyKey string, req CreateProviderTariffRequest) (ProviderTariff, bool, error) {
	if req.Encoding != "GSM7" && req.Encoding != "UCS2" {
		return ProviderTariff{}, false, newFault("ERR-SYS-006", "encoding must be GSM7 or UCS2")
	}
	if req.OperatorCode == "" {
		req.OperatorCode = "*"
	}
	if !operatorPattern.MatchString(req.OperatorCode) || !phonePrefixPattern.MatchString(req.PhonePrefix) {
		return ProviderTariff{}, false, newFault("ERR-SYS-006", "invalid operator_code or phone_prefix")
	}
	if req.UnitTariffIRR < 0 {
		return ProviderTariff{}, false, newFault("ERR-SYS-006", "unit_tariff_irr must be >= 0")
	}
	if req.EffectiveTo != nil && !req.EffectiveTo.After(req.EffectiveFrom) {
		return ProviderTariff{}, false, newFault("ERR-SYS-006", "effective_to must be after effective_from")
	}
	return s.repo.CreateProviderTariff(ctx, req, idempotencyKey, actor.UserID, s.cfg.NowFn().UTC())
}

// GetCostReport implements API-SMS-05.
func (s *Service) GetCostReport(ctx context.Context, actor Actor, from, to time.Time, trafficType, campaignID, clientAppID, providerID, businessID *string) (CostReport, error) {
	if !from.Before(to) || to.Sub(from) > 366*24*time.Hour {
		return CostReport{}, newFault("ERR-SMS-004", "from must precede to with maximum range 366 days")
	}
	if campaignID != nil && clientAppID != nil {
		return CostReport{}, newFault("ERR-SMS-004", "campaign_id and client_app_id cannot both be specified")
	}
	if campaignID != nil && trafficType != nil && *trafficType != "CAMPAIGN" {
		return CostReport{}, newFault("ERR-SMS-004", "campaign_id requires traffic_type=CAMPAIGN")
	}
	if clientAppID != nil && trafficType != nil && *trafficType != "OTP" {
		return CostReport{}, newFault("ERR-SMS-004", "client_app_id requires traffic_type=OTP")
	}

	canReadOTP := actor.HasRole("PLATFORM_ADMIN", "ANALYST")
	if clientAppID != nil || (trafficType != nil && *trafficType == "OTP") {
		if !canReadOTP {
			return CostReport{}, newFault("ERR-AUTH-002", "OTP cost report requires PLATFORM_ADMIN or ANALYST role")
		}
	}
	if trafficType == nil && !canReadOTP {
		cmpOnly := "CAMPAIGN"
		trafficType = &cmpOnly
	}
	return s.repo.GetCostReport(ctx, from, to, trafficType, campaignID, clientAppID, providerID, businessID)
}

func redactOverrideReason(actor Actor, c Campaign) Campaign {
	if !actor.HasRole("PLATFORM_ADMIN") {
		c.OverrideReason = nil
	}
	return c
}
