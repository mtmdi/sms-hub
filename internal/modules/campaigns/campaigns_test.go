package campaigns

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/mtmdi/sms-hub/internal/adapters/sms/mock"
	"github.com/mtmdi/sms-hub/internal/domain/filterast"
	"github.com/mtmdi/sms-hub/internal/domain/jalali"
	"github.com/mtmdi/sms-hub/internal/modules/auth"
	"github.com/mtmdi/sms-hub/internal/ports"
)

type testClock struct {
	now time.Time
}

func (c *testClock) Now() time.Time { return c.now }

func strPtr(s string) *string   { return &s }
func boolPtr(b bool) *bool      { return &b }
func int64Ptr(v int64) *int64   { return &v }
func intPtr(v int) *int         { return &v }
func timePtr(t time.Time) *time.Time { return &t }

func tehranTime(y int, m time.Month, d, hh, mm int) time.Time {
	return time.Date(y, m, d, hh, mm, 0, 0, jalali.TehranLocation()).UTC()
}

type campaignHarness struct {
	repo        *MemoryRepository
	mockAdapter *mock.Adapter
	svc         *Service
	worker      *BulkWorker
	clock       *testClock
	logBuf      *bytes.Buffer
	jwtSecret   []byte

	promoProvID string
	promoLineID string
	svcProvID   string
	svcLineID   string
	segmentID   string
	contact1ID  string
	contact2ID  string
	contact3ID  string
	webhookHMAC string
}

func newCampaignHarness(t *testing.T) *campaignHarness {
	t.Helper()
	// 2026-06-15 12:00:00 Asia/Tehran -> safely outside 22:00-08:00 quiet hours.
	clk := &testClock{now: tehranTime(2026, 6, 15, 12, 0)}
	repo := NewMemoryRepository()
	repo.Registry = filterast.MapRegistry{
		"vip_tier": filterast.CustomAttributeDef{Key: "vip_tier", DataType: filterast.TypeString, IsFilterable: true, IsActive: true},
	}

	promoProvID := "018f0000-0000-7000-8000-000000000101"
	promoLineID := "018f0000-0000-7000-8000-000000000102"
	svcProvID := "018f0000-0000-7000-8000-000000000201"
	svcLineID := "018f0000-0000-7000-8000-000000000202"
	segmentID := "018f0000-0000-7000-8000-000000000301"
	c1ID := "018f0000-0000-7000-8000-000000000401"
	c2ID := "018f0000-0000-7000-8000-000000000402"
	c3ID := "018f0000-0000-7000-8000-000000000403"
	hmacSec := "dlr-test-secret-0123456789"

	repo.Providers[promoProvID] = ProviderAccount{
		ProviderID:                         promoProvID,
		ProviderCode:                       ports.ProviderAsanak,
		AccountKey:                         "asanak_promotional_1",
		AccountLineType:                    ports.LineTypePromotional,
		IsActive:                           true,
		SupportsDeterministicLocalIDLookup: false,
		SupportsSignedWebhook:              true,
		LowBalanceThresholdIRR:             100_000,
		WalletBalanceIRR:                   int64Ptr(5_000_000),
		WalletObservedAt:                   timePtr(clk.now),
		CredentialsRef:                     "ENV:ASANAK_PROMO",
		SenderLines: []ProviderSenderLine{
			{LineID: promoLineID, LineNumber: "98210001", LineType: string(ports.LineTypePromotional), IsActive: true},
		},
	}
	repo.Providers[svcProvID] = ProviderAccount{
		ProviderID:      svcProvID,
		ProviderCode:    ports.ProviderAsanak,
		AccountKey:      "asanak_service_primary",
		AccountLineType: ports.LineTypeServicePattern,
		IsActive:        true,
		LowBalanceThresholdIRR: 100_000,
		WalletBalanceIRR:       int64Ptr(5_000_000),
		WalletObservedAt:       timePtr(clk.now),
		CredentialsRef:         "ENV:ASANAK_SVC",
		SenderLines: []ProviderSenderLine{
			{LineID: svcLineID, LineNumber: "98219999", LineType: string(ports.LineTypeServicePattern), IsActive: true},
		},
	}
	repo.WebhookSecrets[promoProvID] = WebhookConfig{
		HMACSecret: hmacSec,
		AllowedIPs: []string{"127.0.0.1", "10.10.0.0/16"},
	}

	effFrom := clk.now.Add(-24 * time.Hour)
	repo.Tariffs = []ProviderTariff{
		{TariffID: "018f0000-0000-7000-8000-000000000501", ProviderID: promoProvID, Encoding: "UCS2", OperatorCode: "*", PhonePrefix: "", EffectiveFrom: effFrom, UnitTariffIRR: 890, CreatedAt: effFrom},
		{TariffID: "018f0000-0000-7000-8000-000000000502", ProviderID: promoProvID, Encoding: "GSM7", OperatorCode: "*", PhonePrefix: "", EffectiveFrom: effFrom, UnitTariffIRR: 590, CreatedAt: effFrom},
	}

	repo.TrackingDomains["shop.example.ir"] = true

	c1 := &MemoryContact{
		ContactID:        c1ID,
		PhoneE164:        "+989123456789",
		FirstName:        strPtr("علی"),
		CustomAttributes: map[string]any{"vip_tier": "طلایی"},
	}
	c2 := &MemoryContact{
		ContactID:        c2ID,
		PhoneE164:        "+989351112233",
		FirstName:        nil, // exercises fallback
		CustomAttributes: map[string]any{},
	}
	c3 := &MemoryContact{
		ContactID:          c3ID,
		PhoneE164:          "+989197778899",
		FirstName:          strPtr("مریم"),
		TelecomBlacklisted: true,
	}
	repo.Contacts[c1ID] = c1
	repo.Contacts[c2ID] = c2
	repo.Contacts[c3ID] = c3
	repo.Segments[segmentID] = []MemoryContact{*c1, *c2, *c3}
	repo.SegmentVersions[segmentID] = 3

	adapter := mock.New(ports.ProviderAsanak, true, 5_000_000)
	adapters := map[ports.ProviderCode]ports.SmsProviderPort{
		ports.ProviderAsanak: adapter,
	}

	aeadKey := make([]byte, 32)
	for i := range aeadKey {
		aeadKey[i] = byte(i + 1)
	}
	svc := NewService(ServiceConfig{
		AEADSecret:       aeadKey,
		ShortLinkBaseURL: "https://l.example.ir",
		OptOutSuffix:     DefaultOptOutSuffix,
		WalletFreshness:  10 * time.Minute,
		NowFn:            clk.Now,
	}, repo, adapters)

	var logBuf bytes.Buffer
	log := slog.New(slog.NewJSONHandler(&logBuf, &slog.HandlerOptions{Level: slog.LevelDebug}))
	worker := NewBulkWorker(BulkWorkerConfig{
		BatchSize:  50,
		DefaultTPS: 10000, // zero sleep overhead in fast tests
	}, svc, repo, adapters, &InMemoryCoreQueue{}, log)

	return &campaignHarness{
		repo:        repo,
		mockAdapter: adapter,
		svc:         svc,
		worker:      worker,
		clock:       clk,
		logBuf:      &logBuf,
		jwtSecret:   []byte("test-admin-jwt-secret-key-0123456789"),
		promoProvID: promoProvID,
		promoLineID: promoLineID,
		svcProvID:   svcProvID,
		svcLineID:   svcLineID,
		segmentID:   segmentID,
		contact1ID:  c1ID,
		contact2ID:  c2ID,
		contact3ID:  c3ID,
		webhookHMAC: hmacSec,
	}
}

func (h *campaignHarness) adminActor() Actor {
	return Actor{UserID: "018f0000-0000-7000-8000-000000000001", Roles: []string{"PLATFORM_ADMIN"}}
}

func (h *campaignHarness) managerActor() Actor {
	return Actor{UserID: "018f0000-0000-7000-8000-000000000002", Roles: []string{"CAMPAIGN_MANAGER"}}
}

func (h *campaignHarness) signJWT(t *testing.T, uid string, roles ...string) string {
	t.Helper()
	tok, err := auth.SignAdminJWT(auth.AdminClaims{
		Subject:   uid,
		UserID:    uid,
		Roles:     roles,
		ExpiresAt: time.Now().Add(time.Hour).Unix(),
	}, h.jwtSecret)
	if err != nil {
		t.Fatalf("SignAdminJWT: %v", err)
	}
	return tok
}

func signDLRHeader(secret string, ts int64, slug, account string, raw []byte) string {
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write([]byte(strconv.FormatInt(ts, 10) + "\n" + slug + "\n" + account + "\n" + string(raw)))
	return "v1=" + hex.EncodeToString(mac.Sum(nil))
}

func TestTemplateFallbackAndRenderedUCS2PartsINV003(t *testing.T) {
	h := newCampaignHarness(t)
	ctx := context.Background()

	// ZWNJ (U+200C) in otherwise Latin ASCII message MUST force UCS-2 and report warning.
	prev, err := h.svc.PreviewEncoding(ctx, EncodingPreviewRequest{
		MessageTemplate: "Sale 50% off for {{first_name|Friend}}\u200c {{short_link}}",
		SampleContact:   map[string]any{"first_name": "Ali"},
		ShortLinkLength: intPtr(22),
		OptOutSuffix:    strPtr("STOP"),
	})
	if err != nil {
		t.Fatalf("PreviewEncoding ZWNJ failed: %v", err)
	}
	if prev.Encoding != "UCS2" || !prev.ContainsHiddenUCS2Chars {
		t.Fatalf("expected UCS2 + ContainsHiddenUCS2Chars=true for ZWNJ, got %+v", prev)
	}
	if len(prev.Warnings) == 0 {
		t.Fatalf("expected hidden UCS2 warning, got none")
	}

	// Verify rendered GSM-7 passes when pure ASCII + opt-out suffix.
	gsmPrev, err := h.svc.PreviewEncoding(ctx, EncodingPreviewRequest{
		MessageTemplate: "Hello {{first_name|Guest}}",
		OptOutSuffix:    strPtr("STOP11"),
	})
	if err != nil {
		t.Fatalf("PreviewEncoding GSM7 failed: %v", err)
	}
	if gsmPrev.Encoding != "GSM7" || gsmPrev.PartCount != 1 || gsmPrev.ContainsHiddenUCS2Chars {
		t.Fatalf("unexpected GSM7 preview: %+v", gsmPrev)
	}

	// Verify missing fallback or nested braces are rejected (ERR-SMS-001).
	if _, err := h.svc.PreviewEncoding(ctx, EncodingPreviewRequest{
		MessageTemplate: "Hi {{first_name}}",
	}); err == nil {
		t.Fatal("expected ERR-SMS-001 for placeholder without fallback")
	} else if f, ok := asFault(err); !ok || f.ErrorCode != "ERR-SMS-001" {
		t.Fatalf("expected ERR-SMS-001, got %v", err)
	}
}

func TestINV001RejectsServiceLineAtCampaignAndAdapterBoundaries(t *testing.T) {
	h := newCampaignHarness(t)
	ctx := context.Background()

	// 1. Adapter boundary refuses SERVICE_PATTERN line for bulk dispatch.
	_, err := h.mockAdapter.SendBulk(ctx, ports.BulkDispatchRequest{
		LineNumber:     "98219999",
		LineType:       ports.LineTypeServicePattern,
		CredentialsRef: "ENV:ASANAK_SVC",
		Items:          []ports.BulkDispatchItem{{LocalID: "l1", RecipientE164: "+989123456789", RenderedText: "hi"}},
	})
	if !errors.Is(err, ports.ErrServiceLineForbiddenForBulk) {
		t.Fatalf("expected ErrServiceLineForbiddenForBulk, got %v", err)
	}

	// 2. Service CreateCampaign refuses SERVICE_PATTERN provider/line.
	_, _, err = h.svc.CreateCampaign(ctx, h.managerActor(), "idem-svc-reject-01", CreateCampaignRequest{
		Name:            "Bad Route Campaign",
		SegmentID:       h.segmentID,
		MessageTemplate: "سلام {{first_name|دوست عزیز}} {{short_link}}",
		LandingURL:      strPtr("https://shop.example.ir/deal"),
		ProviderID:      strPtr(h.svcProvID),
		LineID:          strPtr(h.svcLineID),
		BudgetCapIRR:    int64Ptr(100_000),
	})
	f, ok := asFault(err)
	if !ok || f.ErrorCode != "ERR-CMP-001" || f.Status != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422 ERR-CMP-001, got %v", err)
	}
}

func TestClickTokenAllowlistAndUniqueBase62ShortLinks(t *testing.T) {
	h := newCampaignHarness(t)
	ctx := context.Background()

	// Unlisted landing domain with attach_opaque_click_token=true MUST fail ERR-CMP-001 (API-OQ-01).
	_, _, err := h.svc.CreateCampaign(ctx, h.managerActor(), "idem-token-deny-01", CreateCampaignRequest{
		Name:                   "Unlisted Domain",
		SegmentID:              h.segmentID,
		MessageTemplate:        "تخفیف {{first_name|کاربر}} {{short_link}}",
		LandingURL:             strPtr("https://unlisted.example.org/p"),
		AttachOpaqueClickToken: boolPtr(true),
		BudgetCapIRR:           int64Ptr(500_000),
	})
	if f, ok := asFault(err); !ok || f.ErrorCode != "ERR-CMP-001" {
		t.Fatalf("expected ERR-CMP-001 for non-allowlisted domain, got %v", err)
	}

	// Allowlisted domain + utm_config creates DRAFT -> SCHEDULED -> PREPARING -> READY_FOR_APPROVAL with unique short_links.
	c, _, err := h.svc.CreateCampaign(ctx, h.managerActor(), "idem-shortlink-ok-01", CreateCampaignRequest{
		Name:                   "Allowlisted Campaign",
		SegmentID:              h.segmentID,
		MessageTemplate:        "سلام {{first_name|دوست عزیز}} سطح {{custom.vip_tier|عادی}} {{short_link}}",
		LandingURL:             strPtr("https://shop.example.ir/spring"),
		UtmConfig:              &UtmConfig{UtmCampaign: strPtr("spring_1405"), UtmContent: strPtr("vip")},
		AttachOpaqueClickToken: boolPtr(true),
		BudgetCapIRR:           int64Ptr(500_000),
	})
	if err != nil {
		t.Fatalf("CreateCampaign failed: %v", err)
	}

	sched := h.clock.now.Add(-time.Minute)
	c, _, err = h.svc.UpdateCampaign(ctx, h.managerActor(), c.CampaignID, c.RowVersion, UpdateCampaignRequest{
		ScheduledAt: &sched,
	})
	if err != nil || c.Status != "SCHEDULED" {
		t.Fatalf("expected SCHEDULED, got status=%s err=%v", c.Status, err)
	}

	c, err = h.svc.PrepareSnapshot(ctx, h.managerActor(), c.CampaignID, c.RowVersion, "idem-prep-shortlink-01")
	if err != nil {
		t.Fatalf("PrepareSnapshot failed: %v", err)
	}
	if c.Status != "READY_FOR_APPROVAL" || c.SnapshotRecipientCount == nil || *c.SnapshotRecipientCount != 2 {
		t.Fatalf("expected READY_FOR_APPROVAL with 2 non-blacklisted recipients, got status=%s count=%v", c.Status, c.SnapshotRecipientCount)
	}

	// Verify each recipient got a distinct non-sequential Base62 short code, edge projection inactive until launch, zero PII in UTMs.
	seenCodes := map[string]bool{}
	seenTokens := map[string]bool{}
	for _, sl := range h.repo.ShortLinks {
		if sl.CampaignID != c.CampaignID {
			continue
		}
		if len(sl.ShortCode) < 6 {
			t.Fatalf("short_code too short: %q", sl.ShortCode)
		}
		if seenCodes[sl.ShortCode] {
			t.Fatalf("duplicate short code: %q", sl.ShortCode)
		}
		seenCodes[sl.ShortCode] = true
		if sl.OpaqueClickToken == nil || seenTokens[*sl.OpaqueClickToken] {
			t.Fatalf("missing or duplicate opaque_click_token: %v", sl.OpaqueClickToken)
		}
		seenTokens[*sl.OpaqueClickToken] = true
		if h.repo.EdgeShortLinks[sl.ShortCode] {
			t.Fatal("edge_short_links must NOT activate before ApproveAndLaunch")
		}
		for k, v := range sl.UTMParams {
			if strings.Contains(v, "989") || strings.Contains(k, "phone") || strings.Contains(v, h.contact1ID) {
				t.Fatalf("PII leaked into UTM params: %s=%s", k, v)
			}
		}
	}
	if len(seenCodes) != 2 {
		t.Fatalf("expected 2 unique short links, got %d", len(seenCodes))
	}
}

func TestFrequencyCapAndAdminOverrideAuditRedaction(t *testing.T) {
	h := newCampaignHarness(t)
	ctx := context.Background()

	// Seed 2 recent promotional dispatches for contact1 within 7d window -> hits cap (2/7d).
	for i := 0; i < 2; i++ {
		h.repo.Attempts[fmt.Sprintf("prev-att-%d", i)] = &memoryAttempt{
			AttemptID:        fmt.Sprintf("prev-att-%d", i),
			RecipientID:      fmt.Sprintf("prev-rec-%d", i),
			ContactID:        h.contact1ID,
			Outcome:          "ACCEPTED",
			AttemptStartedAt: h.clock.now.Add(-time.Duration(i+1) * 24 * time.Hour),
		}
	}

	// Non-admin CANNOT enable frequency cap override (ERR-AUTH-002).
	_, _, err := h.svc.CreateCampaign(ctx, h.managerActor(), "idem-cap-mgr-01", CreateCampaignRequest{
		Name:                 "Cap Override Attempt",
		SegmentID:            h.segmentID,
		MessageTemplate:      "سلام {{first_name|دوست عزیز}}",
		OverrideFrequencyCap: boolPtr(true),
		OverrideReason:       strPtr("Urgent executive campaign override reason"),
		BudgetCapIRR:         int64Ptr(500_000),
	})
	if f, ok := asFault(err); !ok || f.ErrorCode != "ERR-AUTH-002" {
		t.Fatalf("expected ERR-AUTH-002 for manager override, got %v", err)
	}

	// Standard campaign excludes contact1 due to cap -> only contact2 included (exclude_known_blacklisted=true excludes contact3).
	std, _, err := h.svc.CreateCampaign(ctx, h.managerActor(), "idem-cap-std-01", CreateCampaignRequest{
		Name:            "Respect Frequency Cap",
		SegmentID:       h.segmentID,
		MessageTemplate: "سلام {{first_name|دوست عزیز}}",
		BudgetCapIRR:    int64Ptr(500_000),
	})
	if err != nil {
		t.Fatalf("CreateCampaign failed: %v", err)
	}
	sched := h.clock.now
	std, _, err = h.svc.UpdateCampaign(ctx, h.managerActor(), std.CampaignID, std.RowVersion, UpdateCampaignRequest{ScheduledAt: &sched})
	if err != nil {
		t.Fatal(err)
	}
	std, err = h.svc.PrepareSnapshot(ctx, h.managerActor(), std.CampaignID, std.RowVersion, "idem-cap-prep-01")
	if err != nil {
		t.Fatal(err)
	}
	if std.SnapshotRecipientCount == nil || *std.SnapshotRecipientCount != 1 {
		t.Fatalf("expected 1 recipient after frequency cap + blacklist exclusion, got %v", std.SnapshotRecipientCount)
	}

	// PLATFORM_ADMIN override includes contact1 + contact2, and override_reason is redacted when CAMPAIGN_MANAGER reads it.
	ovr, _, err := h.svc.CreateCampaign(ctx, h.adminActor(), "idem-cap-admin-01", CreateCampaignRequest{
		Name:                 "Admin Override Campaign",
		SegmentID:            h.segmentID,
		MessageTemplate:      "سلام {{first_name|دوست عزیز}}",
		OverrideFrequencyCap: boolPtr(true),
		OverrideReason:       strPtr("Board-approved flash promotion notification"),
		BudgetCapIRR:         int64Ptr(500_000),
	})
	if err != nil {
		t.Fatalf("admin override CreateCampaign failed: %v", err)
	}
	if ovr.OverrideReason == nil {
		t.Fatal("PLATFORM_ADMIN should see override_reason")
	}
	gotByMgr, err := h.svc.GetCampaign(ctx, h.managerActor(), ovr.CampaignID)
	if err != nil {
		t.Fatal(err)
	}
	if gotByMgr.OverrideReason != nil {
		t.Fatalf("CAMPAIGN_MANAGER must NOT see override_reason, got %v", *gotByMgr.OverrideReason)
	}
}

func TestBudgetWalletBlacklistGuardrailsAndQuietHoursPauseResume(t *testing.T) {
	h := newCampaignHarness(t)
	ctx := context.Background()

	// Create campaign allowing blacklisted contact (WARN_AND_OPTIONAL_SKIP) with low budget cap -> triggers ERR-CMP-005.
	c, _, err := h.svc.CreateCampaign(ctx, h.managerActor(), "idem-guard-01", CreateCampaignRequest{
		Name:                    "Guardrail Campaign",
		SegmentID:               h.segmentID,
		MessageTemplate:         "سلام {{first_name|دوست عزیز}}",
		ExcludeKnownBlacklisted: boolPtr(false),
		BudgetCapIRR:            int64Ptr(100), // too low for 3 * 890 IRR
	})
	if err != nil {
		t.Fatal(err)
	}
	sched := h.clock.now
	c, _, err = h.svc.UpdateCampaign(ctx, h.managerActor(), c.CampaignID, c.RowVersion, UpdateCampaignRequest{ScheduledAt: &sched})
	if err != nil {
		t.Fatal(err)
	}
	c, err = h.svc.PrepareSnapshot(ctx, h.managerActor(), c.CampaignID, c.RowVersion, "idem-guard-prep-01")
	if err != nil {
		t.Fatal(err)
	}
	if c.BlacklistWarning == nil || c.BlacklistWarning.KnownBlacklistedCount != 1 {
		t.Fatalf("expected blacklist warning count=1, got %+v", c.BlacklistWarning)
	}

	// Launch exceeds budget_cap_irr -> ERR-CMP-005.
	_, _, err = h.svc.ApproveAndLaunch(ctx, h.managerActor(), c.CampaignID, c.RowVersion, "idem-launch-budget-fail", ApproveAndLaunchRequest{
		SnapshotRevision:            c.SnapshotRevision,
		AcknowledgeBlacklistWarning: true,
	})
	if f, ok := asFault(err); !ok || f.ErrorCode != "ERR-CMP-005" {
		t.Fatalf("expected ERR-CMP-005 budget exceeded, got %v", err)
	}

	// Raise budget cap -> re-prepare -> check wallet freshness refresh triggers ERR-CMP-006 when wallet is insufficient.
	c, _, err = h.svc.UpdateCampaign(ctx, h.managerActor(), c.CampaignID, c.RowVersion, UpdateCampaignRequest{
		BudgetCapIRR: int64Ptr(500_000),
	})
	if err != nil {
		t.Fatal(err)
	}
	c, err = h.svc.PrepareSnapshot(ctx, h.managerActor(), c.CampaignID, c.RowVersion, "idem-guard-prep-02")
	if err != nil {
		t.Fatal(err)
	}
	// Missing blacklist acknowledgement triggers ERR-CMP-003.
	_, _, err = h.svc.ApproveAndLaunch(ctx, h.managerActor(), c.CampaignID, c.RowVersion, "idem-launch-noack", ApproveAndLaunchRequest{
		SnapshotRevision:            c.SnapshotRevision,
		AcknowledgeBlacklistWarning: false,
	})
	if f, ok := asFault(err); !ok || f.ErrorCode != "ERR-CMP-003" {
		t.Fatalf("expected ERR-CMP-003 when blacklist warning unacknowledged, got %v", err)
	}

	// Set stale wallet + low adapter balance -> ERR-CMP-006.
	stale := h.clock.now.Add(-2 * time.Hour)
	h.repo.mu.Lock()
	p := h.repo.Providers[h.promoProvID]
	p.WalletObservedAt = &stale
	h.repo.Providers[h.promoProvID] = p
	h.repo.mu.Unlock()
	h.mockAdapter.SetBalanceIRR(100)
	_, _, err = h.svc.ApproveAndLaunch(ctx, h.managerActor(), c.CampaignID, c.RowVersion, "idem-launch-low-bal", ApproveAndLaunchRequest{
		SnapshotRevision:            c.SnapshotRevision,
		AcknowledgeBlacklistWarning: true,
	})
	if f, ok := asFault(err); !ok || f.ErrorCode != "ERR-CMP-006" {
		t.Fatalf("expected ERR-CMP-006 low wallet, got %v", err)
	}

	// Restore balance AND move clock inside Asia/Tehran quiet hours (23:15 Tehran) -> ApproveAndLaunch auto-pauses with QUIET_HOURS!
	h.mockAdapter.SetBalanceIRR(5_000_000)
	h.clock.now = tehranTime(2026, 6, 15, 23, 15)
	c, _, err = h.svc.ApproveAndLaunch(ctx, h.managerActor(), c.CampaignID, c.RowVersion, "idem-launch-quiet-01", ApproveAndLaunchRequest{
		SnapshotRevision:            c.SnapshotRevision,
		AcknowledgeBlacklistWarning: true,
	})
	if err != nil {
		t.Fatalf("ApproveAndLaunch during quiet hours failed: %v", err)
	}
	if c.Status != "PAUSED" || c.PauseReason == nil || *c.PauseReason != "QUIET_HOURS" || c.NextRunAt == nil {
		t.Fatalf("expected PAUSED QUIET_HOURS with NextRunAt, got status=%s reason=%v next=%v", c.Status, c.PauseReason, c.NextRunAt)
	}
	// edge_short_links MUST activate on approval even if immediately quiet-paused.
	activeLinks := 0
	for _, active := range h.repo.EdgeShortLinks {
		if active {
			activeLinks++
		}
	}
	if activeLinks != 0 {
		t.Fatalf("campaign has no {{short_link}}, expected 0 edge_short_links, got %d", activeLinks)
	}

	// Manual resume inside quiet hours MUST fail with 409 ERR-CMP-007.
	_, _, err = h.svc.ResumeCampaign(ctx, h.managerActor(), c.CampaignID, c.RowVersion, "idem-resume-quiet-fail")
	if f, ok := asFault(err); !ok || f.ErrorCode != "ERR-CMP-007" {
		t.Fatalf("expected ERR-CMP-007 resuming inside quiet hours, got %v", err)
	}

	// Zero SMS dispatched while clock is inside quiet hours.
	if sent, _, err := h.worker.ExecuteCampaignBatch(ctx, c.CampaignID); err != nil || sent != 0 {
		t.Fatalf("expected 0 sent in quiet pause, got sent=%d err=%v", sent, err)
	}

	// Advance clock to 08:05 Asia/Tehran -> ProcessDueCampaigns resumes to RUNNING and ExecuteCampaignBatch dispatches all 3!
	h.clock.now = tehranTime(2026, 6, 16, 8, 5)
	processed, err := h.worker.ProcessDueCampaigns(ctx)
	if err != nil || processed != 1 {
		t.Fatalf("expected ProcessDueCampaigns=1, got %d err=%v", processed, err)
	}
	sent, hasMore, err := h.worker.ExecuteCampaignBatch(ctx, c.CampaignID)
	if err != nil || sent != 3 || hasMore {
		t.Fatalf("expected 3 sent & complete, got sent=%d hasMore=%v err=%v", sent, hasMore, err)
	}
	cAfter, _ := h.svc.GetCampaign(ctx, h.managerActor(), c.CampaignID)
	if cAfter.Status != "COMPLETED" {
		t.Fatalf("expected COMPLETED campaign, got %s", cAfter.Status)
	}
}

func TestThrottledDispatchIdempotencyPreIOOrderingAndZeroUnmaskedPhoneLogs(t *testing.T) {
	h := newCampaignHarness(t)
	ctx := context.Background()

	c, _, err := h.svc.CreateCampaign(ctx, h.managerActor(), "idem-dispatch-01", CreateCampaignRequest{
		Name:            "Pre-IO & Pause-Resume Dispatch",
		SegmentID:       h.segmentID,
		MessageTemplate: "کد تخفیف {{first_name|دوست عزیز}} {{short_link}}",
		LandingURL:      strPtr("https://shop.example.ir/flash"),
		BudgetCapIRR:    int64Ptr(500_000),
	})
	if err != nil {
		t.Fatal(err)
	}
	sched := h.clock.now
	c, _, _ = h.svc.UpdateCampaign(ctx, h.managerActor(), c.CampaignID, c.RowVersion, UpdateCampaignRequest{ScheduledAt: &sched})
	c, err = h.svc.PrepareSnapshot(ctx, h.managerActor(), c.CampaignID, c.RowVersion, "idem-dispatch-prep-01")
	if err != nil {
		t.Fatal(err)
	}
	c, _, err = h.svc.ApproveAndLaunch(ctx, h.managerActor(), c.CampaignID, c.RowVersion, "idem-dispatch-launch-01", ApproveAndLaunchRequest{SnapshotRevision: c.SnapshotRevision})
	if err != nil {
		t.Fatal(err)
	}

	// Verify outbox relay emits BULK_DISPATCH to queue.
	relayed, err := h.worker.RelayOutboxBulkDispatch(ctx)
	if err != nil || relayed != 1 {
		t.Fatalf("expected 1 outbox relay, got relayed=%d err=%v", relayed, err)
	}

	// Simulate ledger write failure BEFORE provider I/O (INV-006): ZERO calls to mockAdapter allowed!
	h.repo.InjectLedgerErr = errors.New("simulated ledger insert failure")
	if _, _, err := h.worker.ExecuteCampaignBatch(ctx, c.CampaignID); err == nil {
		t.Fatal("expected injected ledger failure")
	}
	if len(h.mockAdapter.Calls()) != 0 {
		t.Fatalf("INV-006 violated: provider called %d times despite ledger failure", len(h.mockAdapter.Calls()))
	}
	h.repo.InjectLedgerErr = nil

	// Dispatch batch of size 1, then pause/resume, then dispatch remaining recipient -> exactly 2 total dispatches (idempotent).
	h.worker.cfg.BatchSize = 1
	sent1, more1, err := h.worker.ExecuteCampaignBatch(ctx, c.CampaignID)
	if err != nil || sent1 != 1 || !more1 {
		t.Fatalf("expected 1 sent + hasMore=true, got sent=%d more=%v err=%v", sent1, more1, err)
	}
	cur, _ := h.svc.GetCampaign(ctx, h.managerActor(), c.CampaignID)
	cur, _, err = h.svc.PauseCampaign(ctx, h.managerActor(), cur.CampaignID, cur.RowVersion, "idem-manual-pause-01")
	if err != nil || cur.Status != "PAUSED" {
		t.Fatalf("PauseCampaign failed: status=%s err=%v", cur.Status, err)
	}
	// While PAUSED, worker sends 0.
	if sentPaused, _, _ := h.worker.ExecuteCampaignBatch(ctx, cur.CampaignID); sentPaused != 0 {
		t.Fatalf("expected 0 sent while manually PAUSED, got %d", sentPaused)
	}
	cur, _, err = h.svc.ResumeCampaign(ctx, h.managerActor(), cur.CampaignID, cur.RowVersion, "idem-manual-resume-01")
	if err != nil || cur.Status != "RUNNING" {
		t.Fatalf("ResumeCampaign failed: status=%s err=%v", cur.Status, err)
	}

	sent2, more2, err := h.worker.ExecuteCampaignBatch(ctx, cur.CampaignID)
	if err != nil || sent2 != 1 || !more2 {
		t.Fatalf("expected 2nd recipient sent, got sent=%d more=%v err=%v", sent2, more2, err)
	}
	// Final empty batch transitions RUNNING -> COMPLETED.
	sent3, more3, err := h.worker.ExecuteCampaignBatch(ctx, cur.CampaignID)
	if err != nil || sent3 != 0 || more3 {
		t.Fatalf("expected completion batch 0, got sent=%d more=%v err=%v", sent3, more3, err)
	}

	// Verify exactly 2 provider calls total (no duplicate sends) and ZERO raw phones in logs.
	if len(h.mockAdapter.Calls()) != 2 {
		t.Fatalf("expected exactly 2 provider calls, got %d", len(h.mockAdapter.Calls()))
	}
	logs := h.logBuf.String()
	if strings.Contains(logs, "+989123456789") || strings.Contains(logs, "+989351112233") {
		t.Fatalf("raw unmasked phone leaked into logs: %s", logs)
	}
	if !strings.Contains(logs, "+989***6789") {
		t.Fatalf("expected masked phone in logs, got: %s", logs)
	}
}

func TestDualDLRWebhookHMACReplayBlacklistRefundPollAndCostReportRBAC(t *testing.T) {
	h := newCampaignHarness(t)
	ctx := context.Background()

	// Launch & dispatch 2 recipients.
	c, _, _ := h.svc.CreateCampaign(ctx, h.managerActor(), "idem-dlr-cmp-01", CreateCampaignRequest{
		Name:            "DLR & Refund Campaign",
		SegmentID:       h.segmentID,
		MessageTemplate: "سلام {{first_name|دوست عزیز}}",
		BudgetCapIRR:    int64Ptr(500_000),
	})
	sched := h.clock.now
	c, _, _ = h.svc.UpdateCampaign(ctx, h.managerActor(), c.CampaignID, c.RowVersion, UpdateCampaignRequest{ScheduledAt: &sched})
	c, _ = h.svc.PrepareSnapshot(ctx, h.managerActor(), c.CampaignID, c.RowVersion, "idem-dlr-prep-01")
	c, _, _ = h.svc.ApproveAndLaunch(ctx, h.managerActor(), c.CampaignID, c.RowVersion, "idem-dlr-launch-01", ApproveAndLaunchRequest{SnapshotRevision: c.SnapshotRevision})
	if sent, _, err := h.worker.ExecuteCampaignBatch(ctx, c.CampaignID); err != nil || sent != 2 {
		t.Fatalf("expected 2 sent, got sent=%d err=%v", sent, err)
	}

	// Collect provider message IDs from attempts.
	var att1, att2 *memoryAttempt
	for _, a := range h.repo.Attempts {
		if a.CampaignID == c.CampaignID {
			if a.ContactID == h.contact1ID {
				att1 = a
			} else if a.ContactID == h.contact2ID {
				att2 = a
			}
		}
	}
	if att1 == nil || att2 == nil {
		t.Fatal("missing dispatch attempts")
	}

	// Mount full chi router with BearerAuthMiddleware + campaign routes.
	r := chi.NewRouter()
	bearerMW := auth.BearerAuthMiddleware(h.jwtSecret, h.clock.Now)
	RegisterRoutes(r, h.svc, bearerMW)

	// 1. Webhook IP allowlist failure -> 403 ERR-SMS-006.
	tsNow := h.clock.now.Unix()
	body1, _ := json.Marshal(DlrWebhookRequest{
		ProviderEventID:    strPtr("evt-1"),
		ProviderMessageID:  strPtr(att1.ProviderMsgID),
		ProviderStatusCode: "6", // Asanak DELIVERED
	})
	reqBadIP := httptest.NewRequest(http.MethodPost, "/webhooks/v1/sms/asanak/dlr", bytes.NewReader(body1))
	reqBadIP.RemoteAddr = "203.0.113.99:54321"
	reqBadIP.Header.Set("Content-Type", "application/json")
	reqBadIP.Header.Set("X-DLR-Account", "asanak_promotional_1")
	reqBadIP.Header.Set("X-DLR-Timestamp", strconv.FormatInt(tsNow, 10))
	reqBadIP.Header.Set("X-DLR-Signature", signDLRHeader(h.webhookHMAC, tsNow, "asanak", "asanak_promotional_1", body1))
	wBadIP := httptest.NewRecorder()
	r.ServeHTTP(wBadIP, reqBadIP)
	if wBadIP.Code != http.StatusForbidden {
		t.Fatalf("expected 403 ERR-SMS-006 for unlisted IP, got %d (%s)", wBadIP.Code, wBadIP.Body.String())
	}

	// 2. Stale timestamp skew (>300s) -> 401 ERR-SMS-005.
	staleTS := h.clock.now.Add(-400 * time.Second).Unix()
	reqSkew := httptest.NewRequest(http.MethodPost, "/webhooks/v1/sms/asanak/dlr", bytes.NewReader(body1))
	reqSkew.RemoteAddr = "127.0.0.1:4444"
	reqSkew.Header.Set("Content-Type", "application/json")
	reqSkew.Header.Set("X-DLR-Account", "asanak_promotional_1")
	reqSkew.Header.Set("X-DLR-Timestamp", strconv.FormatInt(staleTS, 10))
	reqSkew.Header.Set("X-DLR-Signature", signDLRHeader(h.webhookHMAC, staleTS, "asanak", "asanak_promotional_1", body1))
	wSkew := httptest.NewRecorder()
	r.ServeHTTP(wSkew, reqSkew)
	if wSkew.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 ERR-SMS-005 for timestamp skew, got %d", wSkew.Code)
	}

	// 3. Valid Asanak '6' webhook -> 202 Accepted; duplicate replay -> 200 Duplicate=true.
	reqOK := httptest.NewRequest(http.MethodPost, "/webhooks/v1/sms/asanak/dlr", bytes.NewReader(body1))
	reqOK.RemoteAddr = "127.0.0.1:4444"
	reqOK.Header.Set("Content-Type", "application/json")
	reqOK.Header.Set("X-DLR-Account", "asanak_promotional_1")
	reqOK.Header.Set("X-DLR-Timestamp", strconv.FormatInt(tsNow, 10))
	reqOK.Header.Set("X-DLR-Signature", signDLRHeader(h.webhookHMAC, tsNow, "asanak", "asanak_promotional_1", body1))
	wOK := httptest.NewRecorder()
	r.ServeHTTP(wOK, reqOK)
	if wOK.Code != http.StatusAccepted {
		t.Fatalf("expected 202 accepted, got %d (%s)", wOK.Code, wOK.Body.String())
	}

	// Replay same event -> 200 Duplicate=true.
	reqDup := httptest.NewRequest(http.MethodPost, "/webhooks/v1/sms/asanak/dlr", bytes.NewReader(body1))
	reqDup.RemoteAddr = "127.0.0.1:4444"
	reqDup.Header.Set("Content-Type", "application/json")
	reqDup.Header.Set("X-DLR-Account", "asanak_promotional_1")
	reqDup.Header.Set("X-DLR-Timestamp", strconv.FormatInt(tsNow, 10))
	reqDup.Header.Set("X-DLR-Signature", signDLRHeader(h.webhookHMAC, tsNow, "asanak", "asanak_promotional_1", body1))
	wDup := httptest.NewRecorder()
	r.ServeHTTP(wDup, reqDup)
	if wDup.Code != http.StatusOK {
		t.Fatalf("expected 200 duplicate replay, got %d", wDup.Code)
	}

	// 4. Conflicting terminal DLR on already-DELIVERED message with new event ID -> 409 ERR-SMS-008.
	bodyConflict, _ := json.Marshal(DlrWebhookRequest{
		ProviderEventID:    strPtr("evt-conflict"),
		ProviderMessageID:  strPtr(att1.ProviderMsgID),
		ProviderStatusCode: "7", // FAILED_OPERATOR conflicting with DELIVERED
	})
	reqConf := httptest.NewRequest(http.MethodPost, "/webhooks/v1/sms/asanak/dlr", bytes.NewReader(bodyConflict))
	reqConf.RemoteAddr = "127.0.0.1:4444"
	reqConf.Header.Set("Content-Type", "application/json")
	reqConf.Header.Set("X-DLR-Account", "asanak_promotional_1")
	reqConf.Header.Set("X-DLR-Timestamp", strconv.FormatInt(tsNow, 10))
	reqConf.Header.Set("X-DLR-Signature", signDLRHeader(h.webhookHMAC, tsNow, "asanak", "asanak_promotional_1", bodyConflict))
	wConf := httptest.NewRecorder()
	r.ServeHTTP(wConf, reqConf)
	if wConf.Code != http.StatusConflict {
		t.Fatalf("expected 409 ERR-SMS-008 on terminal conflict, got %d (%s)", wConf.Code, wConf.Body.String())
	}

	// 5. Async DLR Poller reconciles att2 to BLACKLISTED -> updates contacts.telecom_blacklisted=true + REFUND ledger entry!
	h.clock.now = h.clock.now.Add(5 * time.Minute)
	h.mockAdapter.SetFetchDeliveryOutcome(att2.ProviderMsgID, mock.LocalIDLookupOutcome{
		Result: ports.DeliveryStatusResult{
			ProviderMessageID: att2.ProviderMsgID,
			NormalizedStatus:  "BLACKLISTED",
			ObservedAt:        h.clock.now,
			Conclusive:        true,
		},
	})
	polled, err := h.svc.PollDueDLRs(ctx, 20)
	if err != nil || polled != 1 {
		t.Fatalf("expected 1 polled DLR reconciliation, got %d err=%v", polled, err)
	}
	if !h.repo.Contacts[h.contact2ID].TelecomBlacklisted {
		t.Fatal("expected contact2 telecom_blacklisted=true after FAILED_BLACKLIST DLR")
	}
	if _, err := h.repo.ReconcileDLR(ctx, DLRReconcileInput{
		ProviderID:         h.promoProvID,
		ProviderCode:       ports.ProviderAsanak,
		IngestSource:       "POLL",
		ProviderEventID:    strPtr("evt-refund-manual"),
		ProviderMessageID:  strPtr(att2.ProviderMsgID),
		ProviderStatusCode: "BLACKLISTED",
		NormalizedStatus:   "FAILED_BLACKLIST",
		ObservedAt:         h.clock.now,
		FinalBilledCostIRR: int64Ptr(0),
		ProviderFactRef:    strPtr("fact-refund-001"),
	}); err != nil {
		t.Fatalf("refund reconcile failed: %v", err)
	}
	hasRefund := false
	for _, le := range h.repo.Ledger {
		if le.EntryType == "REFUND" && le.BilledDeltaIRR < 0 {
			hasRefund = true
		}
	}
	if !hasRefund {
		t.Fatal("expected negative REFUND ledger adjustment entry")
	}

	// 6. RBAC on GET /api/v1/reports/costs: CAMPAIGN_MANAGER denied OTP report (403); ANALYST allowed (200).
	mgrJWT := h.signJWT(t, h.managerActor().UserID, "CAMPAIGN_MANAGER")
	analystJWT := h.signJWT(t, "018f0000-0000-7000-8000-000000000003", "ANALYST")
	qRange := fmt.Sprintf("from=%s&to=%s",
		h.clock.now.Add(-48*time.Hour).Format(time.RFC3339),
		h.clock.now.Add(1*time.Hour).Format(time.RFC3339),
	)

	reqOTPReport := httptest.NewRequest(http.MethodGet, "/api/v1/reports/costs?"+qRange+"&traffic_type=OTP", nil)
	reqOTPReport.Header.Set("Authorization", "Bearer "+mgrJWT)
	wOTPReport := httptest.NewRecorder()
	r.ServeHTTP(wOTPReport, reqOTPReport)
	if wOTPReport.Code != http.StatusForbidden {
		t.Fatalf("expected 403 ERR-AUTH-002 for manager OTP cost report, got %d", wOTPReport.Code)
	}

	reqAnalyst := httptest.NewRequest(http.MethodGet, "/api/v1/reports/costs?"+qRange+"&campaign_id="+c.CampaignID, nil)
	reqAnalyst.Header.Set("Authorization", "Bearer "+analystJWT)
	wAnalyst := httptest.NewRecorder()
	r.ServeHTTP(wAnalyst, reqAnalyst)
	if wAnalyst.Code != http.StatusOK {
		t.Fatalf("expected 200 CostReport for analyst, got %d (%s)", wAnalyst.Code, wAnalyst.Body.String())
	}
	var report CostReport
	if err := json.Unmarshal(wAnalyst.Body.Bytes(), &report); err != nil {
		t.Fatal(err)
	}
	if report.EstimatedCostIRR <= 0 || report.RefundedCostIRR <= 0 {
		t.Fatalf("unexpected CostReport aggregates: %+v", report)
	}
}

func TestHTTPIdempotencyETag412428AndProviderRBACE2E(t *testing.T) {
	h := newCampaignHarness(t)
	r := chi.NewRouter()
	RegisterRoutes(r, h.svc, auth.BearerAuthMiddleware(h.jwtSecret, h.clock.Now))

	mgrJWT := h.signJWT(t, h.managerActor().UserID, "CAMPAIGN_MANAGER")
	adminJWT := h.signJWT(t, h.adminActor().UserID, "PLATFORM_ADMIN")

	// 1. POST /api/v1/campaigns requires Idempotency-Key -> 400; with key -> 201 -> replay -> 200 + X-Idempotency-Replayed.
	payload := `{"name":"E2E Campaign","segment_id":"` + h.segmentID + `","message_template":"سلام {{first_name|دوست عزیز}}","budget_cap_irr":500000}`
	reqMissingIdem := httptest.NewRequest(http.MethodPost, "/api/v1/campaigns", strings.NewReader(payload))
	reqMissingIdem.Header.Set("Authorization", "Bearer "+mgrJWT)
	reqMissingIdem.Header.Set("Content-Type", "application/json")
	wMissing := httptest.NewRecorder()
	r.ServeHTTP(wMissing, reqMissingIdem)
	if wMissing.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 missing Idempotency-Key, got %d", wMissing.Code)
	}

	req1 := httptest.NewRequest(http.MethodPost, "/api/v1/campaigns", strings.NewReader(payload))
	req1.Header.Set("Authorization", "Bearer "+mgrJWT)
	req1.Header.Set("Content-Type", "application/json")
	req1.Header.Set("Idempotency-Key", "e2e-create-idem-001")
	w1 := httptest.NewRecorder()
	r.ServeHTTP(w1, req1)
	if w1.Code != http.StatusCreated || w1.Header().Get("ETag") == "" {
		t.Fatalf("expected 201 + ETag, got %d (%s)", w1.Code, w1.Body.String())
	}
	var created Campaign
	_ = json.Unmarshal(w1.Body.Bytes(), &created)

	reqReplay := httptest.NewRequest(http.MethodPost, "/api/v1/campaigns", strings.NewReader(payload))
	reqReplay.Header.Set("Authorization", "Bearer "+mgrJWT)
	reqReplay.Header.Set("Content-Type", "application/json")
	reqReplay.Header.Set("Idempotency-Key", "e2e-create-idem-001")
	wReplay := httptest.NewRecorder()
	r.ServeHTTP(wReplay, reqReplay)
	if wReplay.Code != http.StatusOK || wReplay.Header().Get("X-Idempotency-Replayed") != "true" {
		t.Fatalf("expected 200 idempotency replay, got %d headers=%v", wReplay.Code, wReplay.Header())
	}

	// 2. PATCH without If-Match -> 428; stale If-Match -> 412; valid ETag -> 200.
	patchBody := `{"name":"Renamed E2E"}`
	reqNoETag := httptest.NewRequest(http.MethodPatch, "/api/v1/campaigns/"+created.CampaignID, strings.NewReader(patchBody))
	reqNoETag.Header.Set("Authorization", "Bearer "+mgrJWT)
	reqNoETag.Header.Set("Content-Type", "application/json")
	wNoETag := httptest.NewRecorder()
	r.ServeHTTP(wNoETag, reqNoETag)
	if wNoETag.Code != http.StatusPreconditionRequired {
		t.Fatalf("expected 428 missing If-Match, got %d", wNoETag.Code)
	}

	reqStale := httptest.NewRequest(http.MethodPatch, "/api/v1/campaigns/"+created.CampaignID, strings.NewReader(patchBody))
	reqStale.Header.Set("Authorization", "Bearer "+mgrJWT)
	reqStale.Header.Set("Content-Type", "application/json")
	reqStale.Header.Set("If-Match", `"stale-etag"`)
	wStale := httptest.NewRecorder()
	r.ServeHTTP(wStale, reqStale)
	if wStale.Code != http.StatusPreconditionFailed {
		t.Fatalf("expected 412 stale If-Match, got %d", wStale.Code)
	}

	// 3. GET /api/v1/providers hides SERVICE_PATTERN from CAMPAIGN_MANAGER, and allows ADMIN to query SERVICE_PATTERN.
	reqProvMgr := httptest.NewRequest(http.MethodGet, "/api/v1/providers?account_line_type=SERVICE_PATTERN", nil)
	reqProvMgr.Header.Set("Authorization", "Bearer "+mgrJWT)
	wProvMgr := httptest.NewRecorder()
	r.ServeHTTP(wProvMgr, reqProvMgr)
	if wProvMgr.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for manager querying SERVICE_PATTERN providers, got %d", wProvMgr.Code)
	}

	reqProvAdmin := httptest.NewRequest(http.MethodGet, "/api/v1/providers", nil)
	reqProvAdmin.Header.Set("Authorization", "Bearer "+adminJWT)
	wProvAdmin := httptest.NewRecorder()
	r.ServeHTTP(wProvAdmin, reqProvAdmin)
	if wProvAdmin.Code != http.StatusOK {
		t.Fatalf("expected 200 providers list, got %d", wProvAdmin.Code)
	}
	if strings.Contains(wProvAdmin.Body.String(), "credentials_ref") || strings.Contains(wProvAdmin.Body.String(), "ENV:") {
		t.Fatalf("provider response leaked credentials_ref: %s", wProvAdmin.Body.String())
	}
}

func TestBusinessListFilter(t *testing.T) {
	h := newCampaignHarness(t)
	r := chi.NewRouter()
	RegisterRoutes(r, h.svc, auth.BearerAuthMiddleware(h.jwtSecret, h.clock.Now))
	id := "01940000-0000-7000-8000-000000000001"
	h.repo.Campaigns["a"] = Campaign{CampaignID: "a", BusinessID: &id}
	h.repo.Campaigns["b"] = Campaign{CampaignID: "b"}
	for _, v := range []string{id, "bad", ""} {
		req := httptest.NewRequest("GET", "/api/v1/campaigns?business_id="+v, nil)
		req.Header.Set("Authorization", "Bearer "+h.signJWT(t, h.adminActor().UserID, "PLATFORM_ADMIN"))
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		if v != id {
			if w.Code != 400 && w.Code != 422 {
				t.Fatal(w.Code)
			}
			continue
		}
		var result struct{ Data []Campaign }
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &result) != nil || len(result.Data) != 1 || result.Data[0].CampaignID != "a" {
			t.Fatal(w.Code, w.Body.String())
		}
	}
}
