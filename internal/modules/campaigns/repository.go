package campaigns

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/mtmdi/sms-hub/internal/domain/filterast"
	"github.com/mtmdi/sms-hub/internal/domain/shortener"
	"github.com/mtmdi/sms-hub/internal/domain/smsparts"
	"github.com/mtmdi/sms-hub/internal/ports"
)

// CampaignPatch carries validated fields for UpdateCampaign.
type CampaignPatch struct {
	BusinessID, ShortDomainID *string
	Name                      *string
	SegmentID                 *string
	MessageTemplate           *string
	LandingURL                *string
	SetLandingURL             bool
	UtmConfig                 *UtmConfig
	ExcludeKnownBlacklisted   *bool
	OverrideFrequencyCap      *bool
	OverrideReason            *string
	SetOverrideReason         bool
	AttachOpaqueClickToken    *bool
	ProviderID                *string
	LineID                    *string
	SetRoute                  bool
	QuietStartLocal           *string
	QuietEndLocal             *string
	BudgetCapIRR              *int64
	ScheduledAt               *time.Time
	NextRunAt                 *time.Time
	SetNextRunAt              bool
	NewStatus                 string
	ClearApproval             bool
	Now                       time.Time
}

// PrepareSnapshotParams configures atomic audience & link materialization.
type PrepareSnapshotParams struct {
	CampaignID       string
	ExpectedVersion  int64
	ShortLinkBaseURL string
	AEADKey          []byte
	Registry         filterast.MapRegistry
	Parsed           ParsedTemplate
	Now              time.Time
	IdempotencyKey   string
	ActorID          string
	WalletFreshness  time.Duration
}

// ApproveLaunchParams configures atomic approval + launch guardrails.
type ApproveLaunchParams struct {
	CampaignID                  string
	ExpectedVersion             int64
	SnapshotRevision            int
	AcknowledgeBlacklistWarning bool
	ActorID                     string
	IdempotencyKey              string
	WalletBalanceIRR            int64
	WalletObservedAt            time.Time
	ApprovalMode                string
	Now                         time.Time
}

// WebhookConfig holds verified webhook secret and allowlisted IP CIDRs/IPs.
type WebhookConfig struct {
	HMACSecret string
	AllowedIPs []string
}

// ClaimedDispatchItem represents a claimed recipient with pre-I/O attempt & ledger records persisted.
type ClaimedDispatchItem struct {
	CampaignRecipientID string
	CampaignID          string
	ContactID           string
	PhoneE164           string
	RenderedText        string
	PartCount           int
	AttemptID           string
	ProviderID          string
	LineID              string
	LineNumber          string
	CredentialsRef      string
	TariffID            string
	LocalID             string
	EstimatedCostIRR    int64
}

// OutboxItem represents a pending message_outbox item.
type OutboxItem struct {
	Lane        string
	OutboxID    string
	ReferenceID string
	ReferenceAt *time.Time
	ClaimToken  string
}

// DLRReconcileInput carries a normalized DLR callback or poller outcome.
type DLRReconcileInput struct {
	ProviderID         string
	ProviderCode       ports.ProviderCode
	IngestSource       string // "WEBHOOK" | "POLL"
	ProviderEventID    *string
	ProviderMessageID  *string
	LocalID            *string
	ProviderStatusCode string
	NormalizedStatus   string
	ProviderReportedAt *time.Time
	ObservedAt         time.Time
	FinalBilledCostIRR *int64
	ProviderFactRef    *string
}

// DueDLRAttempt represents a campaign attempt eligible for periodic DLR polling.
type DueDLRAttempt struct {
	AttemptID         string
	CampaignID        string
	ProviderID        string
	ProviderCode      ports.ProviderCode
	CredentialsRef    string
	ProviderMessageID string
	LocalID           string
	DeliveryStatus    string
	AttemptStartedAt  time.Time
	AcceptedAt        *time.Time
	PollStep          int16
}

// Repository abstracts Phase 5A persistence across PostgreSQL and MemoryRepository tests.
type Repository interface {
	GetCustomAttributeRegistry(ctx context.Context) (filterast.MapRegistry, error)
	CheckSegmentActive(ctx context.Context, segmentID string) (bool, error)
	IsFirstPartyTrackingDomainActive(ctx context.Context, host string) (bool, error)
	GetDefaultPromotionalRoute(ctx context.Context) (string, string, error)
	GetProviderRouteByIDs(ctx context.Context, providerID, lineID string) (ProviderAccount, ProviderSenderLine, error)
	ListProviders(ctx context.Context, lineType *ports.LineType, isActive *bool, afterCode, afterKey, afterID string, limit int) ([]ProviderAccount, bool, error)
	GetProviderBalance(ctx context.Context, providerID string) (ProviderAccount, ProviderBalance, error)
	UpdateProviderWallet(ctx context.Context, providerID string, balanceIRR int64, observedAt time.Time) error
	CreateProviderTariff(ctx context.Context, req CreateProviderTariffRequest, idempotencyKey, actorID string, now time.Time) (ProviderTariff, bool, error)
	GetCostReport(ctx context.Context, from, to time.Time, trafficType, campaignID, clientAppID, providerID, businessID *string) (CostReport, error)

	CreateCampaign(ctx context.Context, c Campaign, idempotencyKey string) (Campaign, bool, error)
	GetCampaign(ctx context.Context, campaignID string) (Campaign, error)
	ListCampaigns(ctx context.Context, status, segmentID, businessID *string, beforeAt *time.Time, beforeID string, limit int) ([]Campaign, error)
	UpdateCampaign(ctx context.Context, campaignID string, expectedVersion int64, patch CampaignPatch) (Campaign, error)
	PrepareSnapshotTx(ctx context.Context, params PrepareSnapshotParams) (Campaign, error)
	ApproveAndLaunchTx(ctx context.Context, params ApproveLaunchParams) (Campaign, bool, error)
	PauseCampaignTx(ctx context.Context, campaignID string, expectedVersion int64, reason string, nextRunAt *time.Time, actorID, idempotencyKey string, now time.Time) (Campaign, bool, error)
	ResumeCampaignTx(ctx context.Context, campaignID string, expectedVersion int64, actorID, idempotencyKey string, now time.Time) (Campaign, bool, error)
	CancelCampaignTx(ctx context.Context, campaignID string, expectedVersion int64, actorID, idempotencyKey string, now time.Time) (Campaign, bool, error)
	ListDueCampaigns(ctx context.Context, now time.Time, limit int) ([]Campaign, error)
	ListRunningCampaigns(ctx context.Context, limit int) ([]Campaign, error)
	TryCompleteCampaign(ctx context.Context, campaignID string, now time.Time) (bool, error)
	MarkCampaignFailed(ctx context.Context, campaignID string, now time.Time) error

	ClaimRecipientsAndLedgerEstimates(ctx context.Context, campaign Campaign, aeadKey []byte, batchSize int, now time.Time) ([]ClaimedDispatchItem, int64, error)
	RecordBulkAttemptOutcome(ctx context.Context, item ClaimedDispatchItem, res ports.BulkDispatchResult, now time.Time) error
	ClaimOutboxBulkDispatch(ctx context.Context, now time.Time, limit int) ([]OutboxItem, error)
	MarkOutboxPublished(ctx context.Context, lane, outboxID, claimToken string, now time.Time) error

	GetWebhookProvider(ctx context.Context, slug, accountKey string) (ProviderAccount, WebhookConfig, error)
	ReconcileDLR(ctx context.Context, input DLRReconcileInput) (DlrReceipt, error)
	ListDueDLRAttempts(ctx context.Context, now time.Time, limit int) ([]DueDLRAttempt, error)
	AdvanceDLRAttemptSchedule(ctx context.Context, attemptID, deliveryStatus string, nextPollAt *time.Time, nextStep int16, now time.Time) error
}

// MemoryContact stores contact test fixtures for MemoryRepository.
type MemoryContact struct {
	ContactID          string
	PhoneE164          string
	FirstName          *string
	LastName           *string
	Gender             string
	ProvinceName       string
	CityName           string
	AgeBucket          string
	OptOutMarketing    bool
	TelecomBlacklisted bool
	BlacklistedAt      *time.Time
	CustomAttributes   map[string]any
}

type memoryRecipient struct {
	CampaignRecipientID string
	CampaignID          string
	ContactID           string
	SnapshotRevision    int
	PhoneE164           string
	Ciphertext          []byte
	TextHash            []byte
	RenderedLength      int
	Encoding            string
	PartCount           int
	EstimatedCostIRR    int64
	EstimatedTariffID   string
	DispatchStatus      string
	ProviderMessageID   *string
	DLRStatus           string
	DispatchedAt        *time.Time
	NextAttemptAt       *time.Time
}

type memoryShortLink struct {
	ShortCode          string
	CampaignID         string
	RecipientID        string
	ContactID          string
	DestinationURL     string
	UTMParams          map[string]string
	OpaqueClickToken   *string
	ProjectionRevision int64
	ActivatedAt        *time.Time
	RevokedAt          *time.Time
}

type memoryAttempt struct {
	AttemptID        string
	CampaignID       string
	RecipientID      string
	ContactID        string
	AttemptNo        int16
	ProviderID       string
	LineID           string
	TariffID         string
	LocalID          string
	ProviderMsgID    string
	Outcome          string
	DeliveryStatus   string
	Encoding         string
	PartCount        int
	UnitTariffIRR    int64
	EstimatedCostIRR int64
	AcceptedAt       *time.Time
	NextDLRPollAt    *time.Time
	DLRPollStep      int16
	AttemptStartedAt time.Time
}

type memoryLedgerEntry struct {
	CreatedAt           time.Time
	LedgerEntryID       string
	DedupKey            string
	TrafficType         string
	CampaignID          *string
	ClientAppID         *string
	ReferenceDispatchID string
	AttemptID           string
	ProviderID          string
	Encoding            string
	PartCount           int
	UnitTariffIRR       int64
	EstimatedCostIRR    int64
	FinalBilledCostIRR  *int64
	BilledDeltaIRR      int64
	EntryType           string
	ProviderFactRef     *string
	DeliveryStatus      string
}

type memoryDLREvent struct {
	DLREventID         string
	DedupKey           string
	ReportedStatus     string
	ProcessingStatus   string
	ProviderStatusCode string
	IngestSource       string
}

// MemoryRepository is a thread-safe in-memory Repository implementing full Phase 5A semantics for race tests.
type MemoryRepository struct {
	AppBusinesses   map[string]string
	mu              sync.Mutex
	Registry        filterast.MapRegistry
	Segments        map[string][]MemoryContact
	SegmentVersions map[string]int64
	TrackingDomains map[string]bool
	Providers       map[string]ProviderAccount
	WebhookSecrets  map[string]WebhookConfig
	Tariffs         []ProviderTariff
	Campaigns       map[string]Campaign
	Warnings        map[string]*BlacklistWarning
	Recipients      map[string]*memoryRecipient
	ShortLinks      map[string]*memoryShortLink
	EdgeShortLinks  map[string]bool
	Attempts        map[string]*memoryAttempt
	Ledger          []memoryLedgerEntry
	DLREvents       map[string]memoryDLREvent
	Contacts        map[string]*MemoryContact
	Idempotency     map[string][]byte
	Outbox          map[string]OutboxItem
	PublishedOutbox map[string]bool
	InjectLedgerErr error
}

// NewMemoryRepository initializes an empty MemoryRepository.
func NewMemoryRepository() *MemoryRepository {
	return &MemoryRepository{
		Registry:        filterast.MapRegistry{},
		Segments:        make(map[string][]MemoryContact),
		SegmentVersions: make(map[string]int64),
		TrackingDomains: make(map[string]bool),
		Providers:       make(map[string]ProviderAccount),
		WebhookSecrets:  make(map[string]WebhookConfig),
		Campaigns:       make(map[string]Campaign),
		Warnings:        make(map[string]*BlacklistWarning),
		Recipients:      make(map[string]*memoryRecipient),
		ShortLinks:      make(map[string]*memoryShortLink),
		EdgeShortLinks:  make(map[string]bool),
		Attempts:        make(map[string]*memoryAttempt),
		DLREvents:       make(map[string]memoryDLREvent),
		Contacts:        make(map[string]*MemoryContact),
		Idempotency:     make(map[string][]byte),
		Outbox:          make(map[string]OutboxItem),
		PublishedOutbox: make(map[string]bool),
	}
}

func (m *MemoryRepository) GetCustomAttributeRegistry(_ context.Context) (filterast.MapRegistry, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make(filterast.MapRegistry, len(m.Registry))
	for k, v := range m.Registry {
		out[k] = v
	}
	return out, nil
}

func (m *MemoryRepository) CheckSegmentActive(_ context.Context, segmentID string) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	_, ok := m.Segments[segmentID]
	return ok, nil
}

func (m *MemoryRepository) IsFirstPartyTrackingDomainActive(_ context.Context, host string) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.TrackingDomains[strings.ToLower(host)], nil
}

func (m *MemoryRepository) GetDefaultPromotionalRoute(_ context.Context) (string, string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	ids := make([]string, 0, len(m.Providers))
	for id := range m.Providers {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		p := m.Providers[id]
		if p.IsActive && p.AccountLineType == ports.LineTypePromotional {
			for _, l := range p.SenderLines {
				if l.IsActive && l.LineType == string(ports.LineTypePromotional) {
					return p.ProviderID, l.LineID, nil
				}
			}
		}
	}
	return "", "", newFault("ERR-CMP-001", "no active PROMOTIONAL provider line available")
}

func (m *MemoryRepository) GetProviderRouteByIDs(_ context.Context, providerID, lineID string) (ProviderAccount, ProviderSenderLine, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	p, ok := m.Providers[providerID]
	if !ok {
		return ProviderAccount{}, ProviderSenderLine{}, newFault("ERR-CMP-001", "provider_id not found", FieldError{Field: "/provider_id", Reason: "unknown provider_id", Code: "UNKNOWN_PROVIDER"})
	}
	for _, l := range p.SenderLines {
		if l.LineID == lineID {
			return p, l, nil
		}
	}
	return ProviderAccount{}, ProviderSenderLine{}, newFault("ERR-CMP-001", "line_id does not belong to provider_id", FieldError{Field: "/line_id", Reason: "unknown line_id", Code: "UNKNOWN_LINE"})
}

func (m *MemoryRepository) ListProviders(_ context.Context, lineType *ports.LineType, isActive *bool, afterCode, afterKey, afterID string, limit int) ([]ProviderAccount, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var list []ProviderAccount
	for _, p := range m.Providers {
		if lineType != nil && p.AccountLineType != *lineType {
			continue
		}
		if isActive != nil && p.IsActive != *isActive {
			continue
		}
		if afterCode != "" {
			if string(p.ProviderCode) < afterCode ||
				(string(p.ProviderCode) == afterCode && p.AccountKey < afterKey) ||
				(string(p.ProviderCode) == afterCode && p.AccountKey == afterKey && p.ProviderID <= afterID) {
				continue
			}
		}
		list = append(list, p)
	}
	sort.Slice(list, func(i, j int) bool {
		if list[i].ProviderCode != list[j].ProviderCode {
			return list[i].ProviderCode < list[j].ProviderCode
		}
		if list[i].AccountKey != list[j].AccountKey {
			return list[i].AccountKey < list[j].AccountKey
		}
		return list[i].ProviderID < list[j].ProviderID
	})
	hasMore := len(list) > limit
	if hasMore {
		list = list[:limit]
	}
	return list, hasMore, nil
}

func (m *MemoryRepository) GetProviderBalance(_ context.Context, providerID string) (ProviderAccount, ProviderBalance, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	p, ok := m.Providers[providerID]
	if !ok {
		return ProviderAccount{}, ProviderBalance{}, newFault("ERR-SMS-002", "provider not found")
	}
	var low *bool
	if p.WalletBalanceIRR != nil {
		b := *p.WalletBalanceIRR <= p.LowBalanceThresholdIRR
		low = &b
	}
	return p, ProviderBalance{
		ProviderID:             p.ProviderID,
		WalletBalanceIRR:       p.WalletBalanceIRR,
		WalletObservedAt:       p.WalletObservedAt,
		LowBalanceThresholdIRR: p.LowBalanceThresholdIRR,
		LowBalance:             low,
	}, nil
}

func (m *MemoryRepository) UpdateProviderWallet(_ context.Context, providerID string, balanceIRR int64, observedAt time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	p, ok := m.Providers[providerID]
	if !ok {
		return newFault("ERR-SMS-002", "provider not found")
	}
	if p.WalletObservedAt == nil || !observedAt.Before(*p.WalletObservedAt) {
		b := balanceIRR
		ts := observedAt
		p.WalletBalanceIRR = &b
		p.WalletObservedAt = &ts
		m.Providers[providerID] = p
	}
	return nil
}

func (m *MemoryRepository) CreateProviderTariff(_ context.Context, req CreateProviderTariffRequest, idempotencyKey, _ string, now time.Time) (ProviderTariff, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	opKey := "TARIFF:" + idempotencyKey
	if raw, ok := m.Idempotency[opKey]; ok {
		var out ProviderTariff
		if err := json.Unmarshal(raw, &out); err == nil {
			return out, true, nil
		}
	}
	if _, ok := m.Providers[req.ProviderID]; !ok {
		return ProviderTariff{}, false, newFault("ERR-SMS-002", "provider not found")
	}
	for i := range m.Tariffs {
		t := &m.Tariffs[i]
		if t.ProviderID == req.ProviderID && t.Encoding == req.Encoding && t.OperatorCode == req.OperatorCode && t.PhonePrefix == req.PhonePrefix {
			if t.EffectiveTo == nil && t.EffectiveFrom.Before(req.EffectiveFrom) {
				ef := req.EffectiveFrom
				t.EffectiveTo = &ef
				continue
			}
			tEnd := time.Date(9999, 12, 31, 0, 0, 0, 0, time.UTC)
			if t.EffectiveTo != nil {
				tEnd = *t.EffectiveTo
			}
			reqEnd := time.Date(9999, 12, 31, 0, 0, 0, 0, time.UTC)
			if req.EffectiveTo != nil {
				reqEnd = *req.EffectiveTo
			}
			if t.EffectiveFrom.Before(reqEnd) && req.EffectiveFrom.Before(tEnd) {
				return ProviderTariff{}, false, newFault("ERR-SMS-003", "overlapping provider tariff interval")
			}
		}
	}
	row := ProviderTariff{
		TariffID:      newUUIDv7(),
		ProviderID:    req.ProviderID,
		Encoding:      req.Encoding,
		OperatorCode:  req.OperatorCode,
		PhonePrefix:   req.PhonePrefix,
		EffectiveFrom: req.EffectiveFrom,
		EffectiveTo:   req.EffectiveTo,
		UnitTariffIRR: req.UnitTariffIRR,
		CreatedAt:     now,
	}
	m.Tariffs = append(m.Tariffs, row)
	b, _ := json.Marshal(row)
	m.Idempotency[opKey] = b
	return row, false, nil
}

func (m *MemoryRepository) GetCostReport(_ context.Context, from, to time.Time, trafficType, campaignID, clientAppID, providerID, businessID *string) (CostReport, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	type day struct {
		Date  string `json:"day"`
		Parts int64  `json:"parts"`
		Cost  int64  `json:"cost_irr"`
	}
	daily := map[string]*day{}
	loc, _ := time.LoadLocation("Asia/Tehran")
	rep := CostReport{BusinessID: businessID,
		From:        from,
		To:          to,
		TrafficType: trafficType,
		CampaignID:  campaignID,
		ClientAppID: clientAppID,
		ProviderID:  providerID,
	}
	for _, e := range m.Ledger {
		if e.CreatedAt.Before(from) || !e.CreatedAt.Before(to) {
			continue
		}
		if trafficType != nil && e.TrafficType != *trafficType {
			continue
		}
		if campaignID != nil && (e.CampaignID == nil || *e.CampaignID != *campaignID) {
			continue
		}
		if clientAppID != nil && (e.ClientAppID == nil || *e.ClientAppID != *clientAppID) {
			continue
		}
		if providerID != nil && e.ProviderID != *providerID {
			continue
		}
		if businessID != nil {
			match := e.ClientAppID != nil && m.AppBusinesses[*e.ClientAppID] == *businessID
			if e.CampaignID != nil {
				c := m.Campaigns[*e.CampaignID]
				match = c.BusinessID != nil && *c.BusinessID == *businessID
			}
			if !match {
				continue
			}
		}
		key := e.CreatedAt.In(loc).Format(time.DateOnly)
		if daily[key] == nil {
			daily[key] = &day{Date: key}
		}
		var parts, cost int64
		cost = e.BilledDeltaIRR
		if e.EntryType == "ESTIMATE" {
			parts = int64(e.PartCount)
			cost = e.EstimatedCostIRR
		}
		if e.EntryType == "REFUND" && cost > 0 {
			cost = -cost
		}
		daily[key].Parts += parts
		daily[key].Cost += cost
		if e.Encoding == "GSM7" {
			rep.GSM7Parts += parts
			rep.GSM7CostIRR += cost
		} else if e.Encoding == "UCS2" {
			rep.UCS2Parts += parts
			rep.UCS2CostIRR += cost
		}
		rep.LedgerEntryCount++
		switch e.EntryType {
		case "ESTIMATE":
			rep.EstimatedCostIRR += e.EstimatedCostIRR
			rep.TotalParts += int64(e.PartCount)
		case "RECONCILIATION_ADJUSTMENT":
			rep.ReconciledBilledCostIRR += e.BilledDeltaIRR
		case "REFUND":
			if e.BilledDeltaIRR < 0 {
				rep.RefundedCostIRR += -e.BilledDeltaIRR
			} else {
				rep.RefundedCostIRR += e.BilledDeltaIRR
			}
		}
	}
	rep.NetBilledCostIRR = rep.EstimatedCostIRR + rep.ReconciledBilledCostIRR - rep.RefundedCostIRR
	days := make([]day, 0, len(daily))
	for _, v := range daily {
		days = append(days, *v)
	}
	sort.Slice(days, func(i, j int) bool { return days[i].Date < days[j].Date })
	rep.Daily, _ = json.Marshal(days)
	return rep, nil
}

func (m *MemoryRepository) CreateCampaign(_ context.Context, c Campaign, idempotencyKey string) (Campaign, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	opKey := "CREATE_CMP:" + idempotencyKey
	if raw, ok := m.Idempotency[opKey]; ok {
		var existing Campaign
		if err := json.Unmarshal(raw, &existing); err == nil {
			return existing, true, nil
		}
	}
	m.Campaigns[c.CampaignID] = c
	b, _ := json.Marshal(c)
	m.Idempotency[opKey] = b
	return c, false, nil
}

func (m *MemoryRepository) GetCampaign(_ context.Context, campaignID string) (Campaign, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	c, ok := m.Campaigns[campaignID]
	if !ok {
		return Campaign{}, newFault("ERR-CMP-002", "campaign not found")
	}
	c.BlacklistWarning = m.Warnings[campaignID]
	return c, nil
}

func (m *MemoryRepository) ListCampaigns(_ context.Context, status, segmentID, businessID *string, beforeAt *time.Time, beforeID string, limit int) ([]Campaign, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var list []Campaign
	for _, c := range m.Campaigns {
		if status != nil && c.Status != *status {
			continue
		}
		if businessID != nil && (c.BusinessID == nil || *businessID != *c.BusinessID) {
			continue
		}
		if segmentID != nil && c.SegmentID != *segmentID {
			continue
		}
		if beforeAt != nil {
			if c.CreatedAt.After(*beforeAt) || (c.CreatedAt.Equal(*beforeAt) && c.CampaignID >= beforeID) {
				continue
			}
		}
		c.BlacklistWarning = m.Warnings[c.CampaignID]
		list = append(list, c)
	}
	sort.Slice(list, func(i, j int) bool {
		if !list[i].CreatedAt.Equal(list[j].CreatedAt) {
			return list[i].CreatedAt.After(list[j].CreatedAt)
		}
		return list[i].CampaignID > list[j].CampaignID
	})
	if len(list) > limit {
		list = list[:limit]
	}
	return list, nil
}

func (m *MemoryRepository) UpdateCampaign(_ context.Context, campaignID string, expectedVersion int64, patch CampaignPatch) (Campaign, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	c, ok := m.Campaigns[campaignID]
	if !ok {
		return Campaign{}, newFault("ERR-CMP-002", "campaign not found")
	}
	if c.RowVersion != expectedVersion {
		return Campaign{}, newFault("ERR-SYS-004", "stale ETag / row_version")
	}
	if patch.Name != nil {
		c.Name = *patch.Name
	}
	if patch.SegmentID != nil {
		c.SegmentID = *patch.SegmentID
	}
	if patch.MessageTemplate != nil {
		c.MessageTemplate = *patch.MessageTemplate
	}
	if patch.SetLandingURL {
		c.LandingURL = patch.LandingURL
	}
	if patch.UtmConfig != nil {
		c.UtmConfig = patch.UtmConfig
	}
	if patch.ExcludeKnownBlacklisted != nil {
		c.ExcludeKnownBlacklisted = *patch.ExcludeKnownBlacklisted
	}
	if patch.OverrideFrequencyCap != nil {
		c.OverrideFrequencyCap = *patch.OverrideFrequencyCap
	}
	if patch.SetOverrideReason {
		c.OverrideReason = patch.OverrideReason
	}
	if patch.AttachOpaqueClickToken != nil {
		c.AttachOpaqueClickToken = *patch.AttachOpaqueClickToken
	}
	if patch.SetRoute {
		c.ProviderID = patch.ProviderID
		c.LineID = patch.LineID
	}
	if patch.QuietStartLocal != nil {
		c.QuietStartLocal = *patch.QuietStartLocal
	}
	if patch.QuietEndLocal != nil {
		c.QuietEndLocal = *patch.QuietEndLocal
	}
	if patch.BudgetCapIRR != nil {
		c.BudgetCapIRR = *patch.BudgetCapIRR
	}
	if patch.ScheduledAt != nil {
		c.ScheduledAt = patch.ScheduledAt
	}
	if patch.SetNextRunAt {
		c.NextRunAt = patch.NextRunAt
	}
	if patch.NewStatus != "" {
		c.Status = patch.NewStatus
	}
	if patch.ClearApproval {
		c.ApprovalRevision = nil
		c.ApprovalMode = nil
		c.ApprovedAt = nil
		c.ProjectionReadyAt = nil
	}
	c.RowVersion++
	c.UpdatedAt = patch.Now
	m.Campaigns[campaignID] = c
	c.BlacklistWarning = m.Warnings[campaignID]
	return c, nil
}

func (m *MemoryRepository) resolveEffectiveTariffLocked(providerID, encoding, phoneE164 string, at time.Time) (ProviderTariff, bool) {
	digits := strings.TrimPrefix(phoneE164, "+")
	var best ProviderTariff
	found := false
	for _, t := range m.Tariffs {
		if t.ProviderID != providerID || t.Encoding != encoding {
			continue
		}
		if t.EffectiveFrom.After(at) {
			continue
		}
		if t.EffectiveTo != nil && !t.EffectiveTo.After(at) {
			continue
		}
		if t.PhonePrefix != "" && !strings.HasPrefix(digits, t.PhonePrefix) {
			continue
		}
		if !found || len(t.PhonePrefix) > len(best.PhonePrefix) || (len(t.PhonePrefix) == len(best.PhonePrefix) && t.EffectiveFrom.After(best.EffectiveFrom)) {
			best = t
			found = true
		}
	}
	return best, found
}

func (m *MemoryRepository) countFreqLocked(contactID string, now time.Time) int {
	winStart := now.Add(-DefaultFrequencyWindow)
	seen := make(map[string]struct{})
	for _, a := range m.Attempts {
		if a.ContactID != contactID {
			continue
		}
		if a.Outcome != "IN_FLIGHT" && a.Outcome != "AMBIGUOUS" && a.Outcome != "ACCEPTED" {
			continue
		}
		if !a.AttemptStartedAt.Before(winStart) && a.AttemptStartedAt.Before(now) {
			seen[a.RecipientID] = struct{}{}
		}
	}
	return len(seen)
}

func (m *MemoryRepository) PrepareSnapshotTx(_ context.Context, params PrepareSnapshotParams) (Campaign, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	c, ok := m.Campaigns[params.CampaignID]
	if !ok {
		return Campaign{}, newFault("ERR-CMP-002", "campaign not found")
	}
	if c.RowVersion != params.ExpectedVersion {
		return Campaign{}, newFault("ERR-SYS-004", "stale ETag / row_version")
	}
	if c.Status != "SCHEDULED" && c.Status != "READY_FOR_APPROVAL" {
		return Campaign{}, newFault("ERR-CMP-003", "campaign status must be SCHEDULED or READY_FOR_APPROVAL to prepare snapshot")
	}
	if c.ProviderID == nil || c.LineID == nil {
		return Campaign{}, newFault("ERR-CMP-001", "promotional provider and line must be selected before preparing snapshot")
	}
	contacts, ok := m.Segments[c.SegmentID]
	if !ok {
		return Campaign{}, newFault("ERR-CMP-001", "segment not found")
	}

	c.SnapshotRevision++
	rev := c.SnapshotRevision
	c.Status = "PREPARING_SNAPSHOT"
	c.ApprovalRevision = nil
	c.ApprovalMode = nil
	c.ApprovedAt = nil

	var totalParts int64
	var estCost int64
	var recCount int
	var knownBlacklisted int
	var wasteIRR int64
	keptContacts := make(map[string]struct{})

	for _, ct := range contacts {
		latest := ct
		if live, ok := m.Contacts[ct.ContactID]; ok {
			latest = *live
		}
		if latest.OptOutMarketing {
			continue
		}
		if !c.OverrideFrequencyCap && m.countFreqLocked(latest.ContactID, params.Now) >= DefaultFrequencyCap {
			continue
		}
		if latest.TelecomBlacklisted {
			knownBlacklisted++
			if c.ExcludeKnownBlacklisted {
				continue
			}
		}

		var existingID string
		for _, r := range m.Recipients {
			if r.CampaignID == c.CampaignID && r.ContactID == latest.ContactID {
				existingID = r.CampaignRecipientID
				break
			}
		}
		recID := existingID
		if recID == "" {
			recID = newUUIDv7()
		}

		shortURL := ""
		if params.Parsed.HasShortLink() && c.LandingURL != nil {
			var existingCode string
			for _, sl := range m.ShortLinks {
				if sl.RecipientID == recID && sl.RevokedAt == nil {
					existingCode = sl.ShortCode
					break
				}
			}
			code := existingCode
			if code == "" {
				var err error
				code, err = shortener.GenerateShortCode(DefaultShortCodeLength)
				if err != nil {
					return Campaign{}, err
				}
			}
			var opaqueToken *string
			if c.AttachOpaqueClickToken {
				tok, err := shortener.GenerateOpaqueClickToken()
				if err != nil {
					return Campaign{}, err
				}
				opaqueToken = &tok
			}
			utm := map[string]string{"utm_source": "sms", "utm_medium": "campaign"}
			if c.UtmConfig != nil {
				if c.UtmConfig.UtmCampaign != nil && *c.UtmConfig.UtmCampaign != "" {
					utm["utm_campaign"] = *c.UtmConfig.UtmCampaign
				}
				if c.UtmConfig.UtmContent != nil && *c.UtmConfig.UtmContent != "" {
					utm["utm_content"] = *c.UtmConfig.UtmContent
				}
			}
			m.ShortLinks[code] = &memoryShortLink{
				ShortCode:          code,
				CampaignID:         c.CampaignID,
				RecipientID:        recID,
				ContactID:          latest.ContactID,
				DestinationURL:     *c.LandingURL,
				UTMParams:          utm,
				OpaqueClickToken:   opaqueToken,
				ProjectionRevision: int64(rev),
			}
			shortURL = strings.TrimRight(params.ShortLinkBaseURL, "/") + "/" + code
		}

		base := map[string]string{
			"gender":        latest.Gender,
			"province_name": latest.ProvinceName,
			"city_name":     latest.CityName,
			"age_bucket":    latest.AgeBucket,
		}
		if latest.FirstName != nil {
			base["first_name"] = *latest.FirstName
		}
		if latest.LastName != nil {
			base["last_name"] = *latest.LastName
		}
		rendered := params.Parsed.Render(base, latest.CustomAttributes, shortURL, c.OptOutSuffix)
		analysis := smsparts.Analyze(rendered)
		parts := analysis.PartCount
		if parts < 1 {
			parts = 1
		}
		tariff, hasTariff := m.resolveEffectiveTariffLocked(*c.ProviderID, string(analysis.Encoding), latest.PhoneE164, params.Now)
		if !hasTariff {
			return Campaign{}, newFault("ERR-CMP-001", "no effective provider tariff configured for snapshot time")
		}
		cost := int64(parts) * tariff.UnitTariffIRR
		cipherBytes, hashBytes, err := sealRenderedText(params.AEADKey, c.CampaignID, recID, rendered)
		if err != nil {
			return Campaign{}, err
		}

		m.Recipients[recID] = &memoryRecipient{
			CampaignRecipientID: recID,
			CampaignID:          c.CampaignID,
			ContactID:           latest.ContactID,
			SnapshotRevision:    rev,
			PhoneE164:           latest.PhoneE164,
			Ciphertext:          cipherBytes,
			TextHash:            hashBytes,
			RenderedLength:      analysis.RenderedLength,
			Encoding:            string(analysis.Encoding),
			PartCount:           parts,
			EstimatedCostIRR:    cost,
			EstimatedTariffID:   tariff.TariffID,
			DispatchStatus:      "PENDING",
			DLRStatus:           "QUEUED",
		}
		keptContacts[latest.ContactID] = struct{}{}
		recCount++
		totalParts += int64(parts)
		estCost += cost
		if latest.TelecomBlacklisted {
			wasteIRR += cost
		}
	}

	for _, r := range m.Recipients {
		if r.CampaignID == c.CampaignID && r.SnapshotRevision < rev {
			r.DispatchStatus = "CANCELLED"
		}
	}
	for _, sl := range m.ShortLinks {
		if sl.CampaignID == c.CampaignID {
			if rec := m.Recipients[sl.RecipientID]; rec != nil && rec.SnapshotRevision < rev {
				ts := params.Now
				sl.RevokedAt = &ts
			}
		}
	}

	segVer := m.SegmentVersions[c.SegmentID]
	if segVer == 0 {
		segVer = 1
	}
	ts := params.Now
	c.Status = "READY_FOR_APPROVAL"
	c.SegmentVersion = &segVer
	c.SnapshotAt = &ts
	c.SnapshotRecipientCount = &recCount
	c.SnapshotPartCount = &totalParts
	c.EstimatedCostIRR = &estCost
	c.RowVersion++
	c.UpdatedAt = params.Now
	if !c.ExcludeKnownBlacklisted && knownBlacklisted > 0 {
		w := &BlacklistWarning{
			SnapshotRevision:      rev,
			KnownBlacklistedCount: knownBlacklisted,
			ProjectedWasteIRR:     wasteIRR,
		}
		m.Warnings[c.CampaignID] = w
		c.BlacklistWarning = w
	} else {
		delete(m.Warnings, c.CampaignID)
		c.BlacklistWarning = nil
	}
	m.Campaigns[c.CampaignID] = c
	return c, nil
}

func (m *MemoryRepository) ApproveAndLaunchTx(_ context.Context, params ApproveLaunchParams) (Campaign, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	opKey := "LAUNCH:" + params.CampaignID + ":" + params.IdempotencyKey
	if raw, ok := m.Idempotency[opKey]; ok {
		var existing Campaign
		if err := json.Unmarshal(raw, &existing); err == nil {
			return existing, true, nil
		}
	}
	c, ok := m.Campaigns[params.CampaignID]
	if !ok {
		return Campaign{}, false, newFault("ERR-CMP-002", "campaign not found")
	}
	if c.RowVersion != params.ExpectedVersion {
		return Campaign{}, false, newFault("ERR-SYS-004", "stale ETag / row_version")
	}
	if c.Status != "READY_FOR_APPROVAL" {
		return Campaign{}, false, newFault("ERR-CMP-003", "campaign must be in READY_FOR_APPROVAL to approve and launch")
	}
	if c.SnapshotRevision != params.SnapshotRevision {
		return Campaign{}, false, newFault("ERR-CMP-004", "snapshot_revision does not match current campaign revision")
	}
	if w := m.Warnings[c.CampaignID]; w != nil && !c.ExcludeKnownBlacklisted && !params.AcknowledgeBlacklistWarning {
		return Campaign{}, false, newFault("ERR-CMP-003", "blacklist_warning must be acknowledged when exclude_known_blacklisted=false")
	}

	ts := params.Now
	for _, sl := range m.ShortLinks {
		if sl.CampaignID == c.CampaignID && sl.RevokedAt == nil {
			sl.ActivatedAt = &ts
			m.EdgeShortLinks[sl.ShortCode] = true
		}
	}
	rev := params.SnapshotRevision
	mode := params.ApprovalMode
	if mode == "" {
		mode = "STANDARD"
	}
	bal := params.WalletBalanceIRR
	obs := params.WalletObservedAt
	c.ApprovalRevision = &rev
	c.ApprovalMode = &mode
	c.ApprovedAt = &ts
	c.ProjectionReadyAt = &ts
	c.Status = "RUNNING"
	c.PauseReason = nil
	c.NextRunAt = nil
	c.RowVersion++
	c.UpdatedAt = ts
	m.Campaigns[c.CampaignID] = c
	_ = bal
	_ = obs

	oid := newUUIDv7()
	m.Outbox[oid] = OutboxItem{
		Lane:        "BULK_DISPATCH",
		OutboxID:    oid,
		ReferenceID: c.CampaignID,
		ReferenceAt: &ts,
		ClaimToken:  oid,
	}

	c.BlacklistWarning = m.Warnings[c.CampaignID]
	b, _ := json.Marshal(c)
	m.Idempotency[opKey] = b
	return c, false, nil
}

func (m *MemoryRepository) PauseCampaignTx(_ context.Context, campaignID string, expectedVersion int64, reason string, nextRunAt *time.Time, _, idempotencyKey string, now time.Time) (Campaign, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	opKey := "PAUSE:" + campaignID + ":" + idempotencyKey
	if raw, ok := m.Idempotency[opKey]; ok {
		var existing Campaign
		if err := json.Unmarshal(raw, &existing); err == nil {
			return existing, true, nil
		}
	}
	c, ok := m.Campaigns[campaignID]
	if !ok {
		return Campaign{}, false, newFault("ERR-CMP-002", "campaign not found")
	}
	if c.RowVersion != expectedVersion {
		return Campaign{}, false, newFault("ERR-SYS-004", "stale ETag / row_version")
	}
	if c.Status != "RUNNING" {
		return Campaign{}, false, newFault("ERR-CMP-003", "campaign must be RUNNING to pause")
	}
	r := reason
	c.Status = "PAUSED"
	c.PauseReason = &r
	c.NextRunAt = nextRunAt
	c.RowVersion++
	c.UpdatedAt = now
	m.Campaigns[campaignID] = c
	b, _ := json.Marshal(c)
	m.Idempotency[opKey] = b
	return c, false, nil
}

func (m *MemoryRepository) ResumeCampaignTx(_ context.Context, campaignID string, expectedVersion int64, _, idempotencyKey string, now time.Time) (Campaign, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	opKey := "RESUME:" + campaignID + ":" + idempotencyKey
	if raw, ok := m.Idempotency[opKey]; ok {
		var existing Campaign
		if err := json.Unmarshal(raw, &existing); err == nil {
			return existing, true, nil
		}
	}
	c, ok := m.Campaigns[campaignID]
	if !ok {
		return Campaign{}, false, newFault("ERR-CMP-002", "campaign not found")
	}
	if c.RowVersion != expectedVersion {
		return Campaign{}, false, newFault("ERR-SYS-004", "stale ETag / row_version")
	}
	if c.Status != "PAUSED" {
		return Campaign{}, false, newFault("ERR-CMP-003", "campaign must be PAUSED to resume")
	}
	if c.PauseReason != nil && *c.PauseReason == "OPERATIONAL" {
		return Campaign{}, false, newFault("ERR-CMP-007", "operational pause blocker must be cleared before resuming")
	}
	quiet, err := IsQuietHour(now, c.QuietStartLocal, c.QuietEndLocal)
	if err != nil {
		return Campaign{}, false, err
	}
	if quiet {
		return Campaign{}, false, newFault("ERR-CMP-007", "cannot resume campaign inside Asia/Tehran quiet hours")
	}
	c.Status = "RUNNING"
	c.PauseReason = nil
	c.NextRunAt = nil
	c.RowVersion++
	c.UpdatedAt = now
	m.Campaigns[campaignID] = c
	b, _ := json.Marshal(c)
	m.Idempotency[opKey] = b
	return c, false, nil
}

func (m *MemoryRepository) CancelCampaignTx(_ context.Context, campaignID string, expectedVersion int64, _, idempotencyKey string, now time.Time) (Campaign, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	opKey := "CANCEL:" + campaignID + ":" + idempotencyKey
	if raw, ok := m.Idempotency[opKey]; ok {
		var existing Campaign
		if err := json.Unmarshal(raw, &existing); err == nil {
			return existing, true, nil
		}
	}
	c, ok := m.Campaigns[campaignID]
	if !ok {
		return Campaign{}, false, newFault("ERR-CMP-002", "campaign not found")
	}
	if c.RowVersion != expectedVersion {
		return Campaign{}, false, newFault("ERR-SYS-004", "stale ETag / row_version")
	}
	switch c.Status {
	case "COMPLETED", "CANCELLED", "FAILED":
		return Campaign{}, false, newFault("ERR-CMP-003", "cannot cancel terminal campaign")
	}
	c.Status = "CANCELLED"
	c.PauseReason = nil
	c.NextRunAt = nil
	c.RowVersion++
	c.UpdatedAt = now
	m.Campaigns[campaignID] = c
	for _, r := range m.Recipients {
		if r.CampaignID == campaignID && (r.DispatchStatus == "PENDING" || r.DispatchStatus == "RETRYABLE") {
			r.DispatchStatus = "CANCELLED"
		}
	}
	b, _ := json.Marshal(c)
	m.Idempotency[opKey] = b
	return c, false, nil
}

func (m *MemoryRepository) ListDueCampaigns(_ context.Context, now time.Time, limit int) ([]Campaign, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []Campaign
	for _, c := range m.Campaigns {
		if (c.Status == "SCHEDULED" || c.Status == "PAUSED") && c.NextRunAt != nil && !c.NextRunAt.After(now) {
			out = append(out, c)
		}
	}
	if len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

func (m *MemoryRepository) ListRunningCampaigns(_ context.Context, limit int) ([]Campaign, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []Campaign
	for _, c := range m.Campaigns {
		if c.Status == "RUNNING" {
			out = append(out, c)
		}
	}
	if len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

func (m *MemoryRepository) TryCompleteCampaign(_ context.Context, campaignID string, now time.Time) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	c, ok := m.Campaigns[campaignID]
	if !ok || c.Status != "RUNNING" {
		return false, nil
	}
	for _, r := range m.Recipients {
		if r.CampaignID == campaignID && (r.DispatchStatus == "PENDING" || r.DispatchStatus == "RETRYABLE" || r.DispatchStatus == "CLAIMED") {
			return false, nil
		}
	}
	c.Status = "COMPLETED"
	c.RowVersion++
	c.UpdatedAt = now
	m.Campaigns[campaignID] = c
	return true, nil
}

func (m *MemoryRepository) MarkCampaignFailed(_ context.Context, campaignID string, now time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	c, ok := m.Campaigns[campaignID]
	if !ok {
		return nil
	}
	c.Status = "FAILED"
	c.RowVersion++
	c.UpdatedAt = now
	m.Campaigns[campaignID] = c
	return nil
}

func (m *MemoryRepository) ClaimRecipientsAndLedgerEstimates(_ context.Context, campaign Campaign, aeadKey []byte, batchSize int, now time.Time) ([]ClaimedDispatchItem, int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.InjectLedgerErr != nil {
		return nil, 0, m.InjectLedgerErr
	}
	c, ok := m.Campaigns[campaign.CampaignID]
	if !ok || c.Status != "RUNNING" || c.ProviderID == nil || c.LineID == nil {
		return nil, 0, nil
	}
	p, ok := m.Providers[*c.ProviderID]
	if !ok || !p.IsActive || p.AccountLineType != ports.LineTypePromotional {
		return nil, 0, newFault("ERR-CMP-001", "campaign provider is inactive or not PROMOTIONAL")
	}
	var line ProviderSenderLine
	for _, l := range p.SenderLines {
		if l.LineID == *c.LineID && l.IsActive && l.LineType == string(ports.LineTypePromotional) {
			line = l
			break
		}
	}
	if line.LineID == "" {
		return nil, 0, newFault("ERR-CMP-001", "campaign promotional line is missing or inactive")
	}

	var committed int64
	for _, le := range m.Ledger {
		if le.CampaignID != nil && *le.CampaignID == c.CampaignID {
			if le.EntryType == "ESTIMATE" {
				committed += le.EstimatedCostIRR
			} else {
				committed += le.BilledDeltaIRR
			}
		}
	}

	var keys []string
	for k, r := range m.Recipients {
		if r.CampaignID == c.CampaignID && r.SnapshotRevision == c.SnapshotRevision &&
			(r.DispatchStatus == "PENDING" || r.DispatchStatus == "RETRYABLE") &&
			(r.NextAttemptAt == nil || !r.NextAttemptAt.After(now)) {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)

	var claimed []ClaimedDispatchItem
	var batchParts int64
	for _, k := range keys {
		if len(claimed) >= batchSize {
			break
		}
		r := m.Recipients[k]
		if live, ok := m.Contacts[r.ContactID]; ok {
			if live.OptOutMarketing || live.PhoneE164 != r.PhoneE164 || (c.ExcludeKnownBlacklisted && live.TelecomBlacklisted) {
				r.DispatchStatus = "SUPPRESSED"
				continue
			}
		}
		if !c.OverrideFrequencyCap && m.countFreqLocked(r.ContactID, now) >= DefaultFrequencyCap {
			r.DispatchStatus = "SUPPRESSED"
			continue
		}
		tariff, hasTariff := m.resolveEffectiveTariffLocked(p.ProviderID, r.Encoding, r.PhoneE164, now)
		if !hasTariff {
			return nil, 0, newFault("ERR-CMP-001", "missing effective tariff before dispatch")
		}
		estCost := int64(r.PartCount) * tariff.UnitTariffIRR
		if committed+estCost > c.BudgetCapIRR {
			reason := "OPERATIONAL"
			c.Status = "PAUSED"
			c.PauseReason = &reason
			c.RowVersion++
			c.UpdatedAt = now
			m.Campaigns[c.CampaignID] = c
			break
		}
		plain, err := openRenderedText(aeadKey, c.CampaignID, r.CampaignRecipientID, r.Ciphertext)
		if err != nil {
			return nil, 0, err
		}

		var attemptNo int16 = 1
		for _, a := range m.Attempts {
			if a.RecipientID == r.CampaignRecipientID && a.AttemptNo >= attemptNo {
				attemptNo = a.AttemptNo + 1
			}
		}
		attID := newUUIDv7()
		localID := fmt.Sprintf("cmp-%s-%d", r.CampaignRecipientID, attemptNo)
		r.DispatchStatus = "CLAIMED"
		r.DLRStatus = "DISPATCHING"
		m.Attempts[attID] = &memoryAttempt{
			AttemptID:        attID,
			CampaignID:       c.CampaignID,
			RecipientID:      r.CampaignRecipientID,
			ContactID:        r.ContactID,
			AttemptNo:        attemptNo,
			ProviderID:       p.ProviderID,
			LineID:           line.LineID,
			TariffID:         tariff.TariffID,
			LocalID:          localID,
			Outcome:          "IN_FLIGHT",
			DeliveryStatus:   "DISPATCHING",
			Encoding:         r.Encoding,
			PartCount:        r.PartCount,
			UnitTariffIRR:    tariff.UnitTariffIRR,
			EstimatedCostIRR: estCost,
			AttemptStartedAt: now,
		}
		dedup := sha256.Sum256([]byte("BILLING:" + attID + ":ESTIMATE"))
		cid := c.CampaignID
		m.Ledger = append(m.Ledger, memoryLedgerEntry{
			CreatedAt:           now,
			LedgerEntryID:       newUUIDv7(),
			DedupKey:            fmt.Sprintf("%x", dedup[:]),
			TrafficType:         "CAMPAIGN",
			CampaignID:          &cid,
			ReferenceDispatchID: r.CampaignRecipientID,
			AttemptID:           attID,
			ProviderID:          p.ProviderID,
			Encoding:            r.Encoding,
			PartCount:           r.PartCount,
			UnitTariffIRR:       tariff.UnitTariffIRR,
			EstimatedCostIRR:    estCost,
			BilledDeltaIRR:      0,
			EntryType:           "ESTIMATE",
			DeliveryStatus:      "DISPATCHING",
		})
		committed += estCost
		batchParts += int64(r.PartCount)
		claimed = append(claimed, ClaimedDispatchItem{
			CampaignRecipientID: r.CampaignRecipientID,
			CampaignID:          c.CampaignID,
			ContactID:           r.ContactID,
			PhoneE164:           r.PhoneE164,
			RenderedText:        plain,
			PartCount:           r.PartCount,
			AttemptID:           attID,
			ProviderID:          p.ProviderID,
			LineID:              line.LineID,
			LineNumber:          line.LineNumber,
			CredentialsRef:      p.CredentialsRef,
			TariffID:            tariff.TariffID,
			LocalID:             localID,
			EstimatedCostIRR:    estCost,
		})
	}
	return claimed, batchParts, nil
}

func (m *MemoryRepository) RecordBulkAttemptOutcome(_ context.Context, item ClaimedDispatchItem, res ports.BulkDispatchResult, now time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	att := m.Attempts[item.AttemptID]
	rec := m.Recipients[item.CampaignRecipientID]
	if att == nil || rec == nil {
		return nil
	}
	if res.Accepted {
		ts := now
		nextPoll := now.Add(dlrPollSchedule[0])
		att.Outcome = "ACCEPTED"
		att.ProviderMsgID = res.ProviderMessageID
		att.DeliveryStatus = "ACCEPTED_BY_PROVIDER"
		att.AcceptedAt = &ts
		att.NextDLRPollAt = &nextPoll
		att.DLRPollStep = 0
		rec.DispatchStatus = "ACCEPTED"
		pm := res.ProviderMessageID
		rec.ProviderMessageID = &pm
		rec.DLRStatus = "ACCEPTED_BY_PROVIDER"
		rec.DispatchedAt = &ts
		return nil
	}
	if res.Ambiguous || (res.Error != nil && res.Error.Ambiguous) {
		att.Outcome = "AMBIGUOUS"
		att.DeliveryStatus = "DISPATCHING"
		nextPoll := now.Add(dlrPollSchedule[0])
		att.NextDLRPollAt = &nextPoll
		rec.DispatchStatus = "ACCEPTED" // Never double-send ambiguous attempt!
		rec.DLRStatus = "DISPATCHING"
		return nil
	}
	att.Outcome = "NOT_ACCEPTED"
	if res.Error != nil {
		switch res.Error.Class {
		case ports.ProviderErrTelecomBlacklisted:
			att.DeliveryStatus = "FAILED_BLACKLIST"
			rec.DispatchStatus = "FAILED"
			rec.DLRStatus = "FAILED_BLACKLIST"
			if ct, ok := m.Contacts[rec.ContactID]; ok {
				ct.TelecomBlacklisted = true
				ts := now
				ct.BlacklistedAt = &ts
			}
			return nil
		case ports.ProviderErrInvalidRecipient:
			att.DeliveryStatus = "FAILED_INVALID_NUMBER"
			rec.DispatchStatus = "FAILED"
			rec.DLRStatus = "FAILED_INVALID_NUMBER"
			return nil
		}
	}
	att.DeliveryStatus = "FAILED_PROVIDER"
	next := now.Add(15 * time.Second)
	rec.DispatchStatus = "RETRYABLE"
	rec.DLRStatus = "QUEUED"
	rec.NextAttemptAt = &next
	return nil
}

func (m *MemoryRepository) ClaimOutboxBulkDispatch(_ context.Context, _ time.Time, limit int) ([]OutboxItem, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []OutboxItem
	for _, it := range m.Outbox {
		if it.Lane == "BULK_DISPATCH" && !m.PublishedOutbox[it.OutboxID] {
			out = append(out, it)
			if len(out) >= limit {
				break
			}
		}
	}
	return out, nil
}

func (m *MemoryRepository) MarkOutboxPublished(_ context.Context, _, outboxID, _ string, _ time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.PublishedOutbox[outboxID] = true
	return nil
}

func (m *MemoryRepository) GetWebhookProvider(_ context.Context, slug, accountKey string) (ProviderAccount, WebhookConfig, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	code, ok := slugToProviderCode(slug)
	if !ok {
		return ProviderAccount{}, WebhookConfig{}, newFault("ERR-SMS-007", "unknown provider_slug")
	}
	for _, p := range m.Providers {
		if p.ProviderCode == code && p.AccountKey == accountKey {
			cfg, has := m.WebhookSecrets[p.ProviderID]
			if !has || !p.SupportsSignedWebhook || cfg.HMACSecret == "" {
				return ProviderAccount{}, WebhookConfig{}, newFault("ERR-SMS-006", "webhook not enabled for provider account")
			}
			return p, cfg, nil
		}
	}
	return ProviderAccount{}, WebhookConfig{}, newFault("ERR-SMS-006", "unknown DLR account")
}

func (m *MemoryRepository) ReconcileDLR(_ context.Context, input DLRReconcileInput) (DlrReceipt, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	dedupKey := computeDLRDedupHex(input)
	if prev, ok := m.DLREvents[dedupKey]; ok {
		if prev.ReportedStatus != input.NormalizedStatus {
			return DlrReceipt{}, newFault("ERR-SMS-008", "conflicting status for replayed DLR event identity")
		}
		return DlrReceipt{
			DLREventID:       prev.DLREventID,
			ReportedStatus:   prev.ReportedStatus,
			ProcessingStatus: prev.ProcessingStatus,
			Duplicate:        true,
		}, nil
	}

	var matched *memoryAttempt
	for _, a := range m.Attempts {
		if a.ProviderID != input.ProviderID {
			continue
		}
		if input.ProviderMessageID != nil && *input.ProviderMessageID != "" && a.ProviderMsgID == *input.ProviderMessageID {
			matched = a
			break
		}
		if input.LocalID != nil && *input.LocalID != "" && a.LocalID == *input.LocalID {
			matched = a
			break
		}
	}

	eventID := newUUIDv7()
	procStatus := "QUARANTINED"
	if matched != nil {
		if isTerminalDLRStatus(matched.DeliveryStatus) && isTerminalDLRStatus(input.NormalizedStatus) && matched.DeliveryStatus != input.NormalizedStatus {
			return DlrReceipt{}, newFault("ERR-SMS-008", "conflicting terminal DLR status for delivery attempt")
		}
		procStatus = "APPLIED"
		if !isTerminalDLRStatus(matched.DeliveryStatus) || matched.DeliveryStatus == "ACCEPTED_BY_PROVIDER" {
			matched.DeliveryStatus = input.NormalizedStatus
			if isTerminalDLRStatus(input.NormalizedStatus) {
				matched.NextDLRPollAt = nil
			}
		}
		if rec := m.Recipients[matched.RecipientID]; rec != nil {
			if !isTerminalDLRStatus(rec.DLRStatus) || rec.DLRStatus == "ACCEPTED_BY_PROVIDER" {
				rec.DLRStatus = input.NormalizedStatus
			}
			if input.NormalizedStatus == "FAILED_BLACKLIST" {
				if ct := m.Contacts[rec.ContactID]; ct != nil && ct.PhoneE164 == rec.PhoneE164 {
					ts := input.ObservedAt
					if input.ProviderReportedAt != nil {
						ts = *input.ProviderReportedAt
					}
					if ct.BlacklistedAt == nil || ct.BlacklistedAt.Before(ts) {
						ct.TelecomBlacklisted = true
						ct.BlacklistedAt = &ts
					}
				}
			}
		}
		if input.FinalBilledCostIRR != nil {
			var priorNet int64
			for _, le := range m.Ledger {
				if le.AttemptID == matched.AttemptID {
					if le.EntryType == "ESTIMATE" {
						priorNet += le.EstimatedCostIRR
					} else {
						priorNet += le.BilledDeltaIRR
					}
				}
			}
			delta := *input.FinalBilledCostIRR - priorNet
			entryType := "RECONCILIATION_ADJUSTMENT"
			if delta < 0 {
				entryType = "REFUND"
			}
			factRef := fmt.Sprintf("dlr:%s", eventID)
			if input.ProviderFactRef != nil {
				factRef = *input.ProviderFactRef
			}
			finalCost := *input.FinalBilledCostIRR
			cid := matched.CampaignID
			billDedup := fmt.Sprintf("%x", sha256.Sum256([]byte("BILLING:"+matched.AttemptID+":"+factRef)))
			m.Ledger = append(m.Ledger, memoryLedgerEntry{
				CreatedAt:           input.ObservedAt,
				LedgerEntryID:       newUUIDv7(),
				DedupKey:            billDedup,
				TrafficType:         "CAMPAIGN",
				CampaignID:          &cid,
				ReferenceDispatchID: matched.RecipientID,
				AttemptID:           matched.AttemptID,
				ProviderID:          matched.ProviderID,
				Encoding:            matched.Encoding,
				PartCount:           matched.PartCount,
				UnitTariffIRR:       matched.UnitTariffIRR,
				EstimatedCostIRR:    matched.EstimatedCostIRR,
				FinalBilledCostIRR:  &finalCost,
				BilledDeltaIRR:      delta,
				EntryType:           entryType,
				ProviderFactRef:     &factRef,
				DeliveryStatus:      input.NormalizedStatus,
			})
		}
	}

	m.DLREvents[dedupKey] = memoryDLREvent{
		DLREventID:         eventID,
		DedupKey:           dedupKey,
		ReportedStatus:     input.NormalizedStatus,
		ProcessingStatus:   procStatus,
		ProviderStatusCode: input.ProviderStatusCode,
		IngestSource:       input.IngestSource,
	}
	return DlrReceipt{
		DLREventID:       eventID,
		ReportedStatus:   input.NormalizedStatus,
		ProcessingStatus: procStatus,
		Duplicate:        false,
	}, nil
}

func (m *MemoryRepository) ListDueDLRAttempts(_ context.Context, now time.Time, limit int) ([]DueDLRAttempt, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []DueDLRAttempt
	for _, a := range m.Attempts {
		if a.NextDLRPollAt != nil && !a.NextDLRPollAt.After(now) && (a.DeliveryStatus == "DISPATCHING" || a.DeliveryStatus == "ACCEPTED_BY_PROVIDER") {
			p := m.Providers[a.ProviderID]
			out = append(out, DueDLRAttempt{
				AttemptID:         a.AttemptID,
				CampaignID:        a.CampaignID,
				ProviderID:        a.ProviderID,
				ProviderCode:      p.ProviderCode,
				CredentialsRef:    p.CredentialsRef,
				ProviderMessageID: a.ProviderMsgID,
				LocalID:           a.LocalID,
				DeliveryStatus:    a.DeliveryStatus,
				AttemptStartedAt:  a.AttemptStartedAt,
				AcceptedAt:        a.AcceptedAt,
				PollStep:          a.DLRPollStep,
			})
			if len(out) >= limit {
				break
			}
		}
	}
	return out, nil
}

func (m *MemoryRepository) AdvanceDLRAttemptSchedule(_ context.Context, attemptID, deliveryStatus string, nextPollAt *time.Time, nextStep int16, _ time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if a := m.Attempts[attemptID]; a != nil {
		a.DeliveryStatus = deliveryStatus
		a.NextDLRPollAt = nextPollAt
		a.DLRPollStep = nextStep
	}
	return nil
}
