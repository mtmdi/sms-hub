// Package campaigns implements Phase 5A SMS marketing campaign lifecycles,
// template fallback rendering, rendered-message GSM-7/UCS-2 costing (INV-003),
// PROMOTIONAL-only bulkhead enforcement (INV-001), Asia/Tehran quiet hours,
// frequency capping, throttled bulk dispatch, and dual DLR reconciliation (SPEC-04B).
package campaigns

import (
	"crypto/rand"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"time"

	"github.com/mtmdi/sms-hub/internal/domain/jalali"
	"github.com/mtmdi/sms-hub/internal/ports"
)

const (
	DefaultOptOutSuffix      = "\nلغو11"
	DefaultShortLinkSample   = 22
	DefaultShortCodeLength   = 7
	DefaultFrequencyCap      = 2
	DefaultFrequencyWindow   = 168 * time.Hour
	DefaultWalletFreshness   = 15 * time.Minute
	DefaultDLRWebhookMaxSkew = 300 * time.Second
	DefaultDLRExpireWindow   = 48 * time.Hour
)

var dlrPollSchedule = []time.Duration{
	2 * time.Minute,
	15 * time.Minute,
	1 * time.Hour,
	6 * time.Hour,
	24 * time.Hour,
}

var (
	utmTokenPattern    = regexp.MustCompile(`^[A-Za-z0-9._-]{1,80}$`)
	localTimePattern   = regexp.MustCompile(`^([01][0-9]|2[0-3]):[0-5][0-9]:[0-5][0-9]$`)
	operatorPattern    = regexp.MustCompile(`^([A-Za-z0-9_-]+|[*])$`)
	phonePrefixPattern = regexp.MustCompile(`^[0-9]{0,12}$`)
	sigHeaderPattern   = regexp.MustCompile(`^v1=[0-9a-f]{64}$`)
)

// FieldError captures a structured RFC 7807 field validation error matching OpenAPI ProblemFieldError.
type FieldError struct {
	Field  string `json:"field"`
	Reason string `json:"reason"`
	Code   string `json:"code"`
}

// Fault maps campaign/SMS domain failures directly to RFC 7807 catalog codes.
type Fault struct {
	Status      int
	TypeURN     string
	Title       string
	Detail      string
	ErrorCode   string
	FieldErrors []FieldError
}

func (f *Fault) Error() string {
	return fmt.Sprintf("%s (%d): %s", f.ErrorCode, f.Status, f.Detail)
}

func newFault(code, detail string, fields ...FieldError) *Fault {
	status, urn, title := catalogMeta(code)
	return &Fault{
		Status:      status,
		TypeURN:     urn,
		Title:       title,
		Detail:      detail,
		ErrorCode:   code,
		FieldErrors: fields,
	}
}

func catalogMeta(code string) (int, string, string) {
	switch code {
	case "ERR-BIZ-001":
		return 404, "urn:crm:problem:biz:001", "Business unavailable"
	case "ERR-BIZ-003":
		return 422, "urn:crm:problem:biz:003", "Invalid business domain"
	case "ERR-BIZ-004":
		return 422, "urn:crm:problem:biz:004", "Unauthorized sender line"
	case "ERR-AUTH-001":
		return http.StatusUnauthorized, "urn:crm:problem:auth:001", "Unauthorized"
	case "ERR-AUTH-002":
		return http.StatusForbidden, "urn:crm:problem:auth:002", "Forbidden"
	case "ERR-CMP-001":
		return http.StatusUnprocessableEntity, "urn:crm:problem:cmp:001", "Invalid Campaign Configuration"
	case "ERR-CMP-002":
		return http.StatusNotFound, "urn:crm:problem:cmp:002", "Campaign Not Found"
	case "ERR-CMP-003":
		return http.StatusConflict, "urn:crm:problem:cmp:003", "Illegal Campaign State Transition"
	case "ERR-CMP-004":
		return http.StatusConflict, "urn:crm:problem:cmp:004", "Snapshot Revision Mismatch"
	case "ERR-CMP-005":
		return http.StatusUnprocessableEntity, "urn:crm:problem:cmp:005", "Campaign Budget Exceeded"
	case "ERR-CMP-006":
		return http.StatusUnprocessableEntity, "urn:crm:problem:cmp:006", "Insufficient or Stale Provider Wallet Balance"
	case "ERR-CMP-007":
		return http.StatusConflict, "urn:crm:problem:cmp:007", "Quiet Hours or Operational Pause Active"
	case "ERR-SMS-001":
		return http.StatusUnprocessableEntity, "urn:crm:problem:sms:001", "Invalid SMS Preview Input"
	case "ERR-SMS-002":
		return http.StatusNotFound, "urn:crm:problem:sms:002", "SMS Provider Not Found"
	case "ERR-SMS-003":
		return http.StatusConflict, "urn:crm:problem:sms:003", "Overlapping Provider Tariff Window"
	case "ERR-SMS-004":
		return http.StatusUnprocessableEntity, "urn:crm:problem:sms:004", "Invalid Cost Report Filter"
	case "ERR-SMS-005":
		return http.StatusUnauthorized, "urn:crm:problem:sms:005", "Invalid DLR Webhook Signature or Timestamp"
	case "ERR-SMS-006":
		return http.StatusForbidden, "urn:crm:problem:sms:006", "DLR Webhook Source or Account Forbidden"
	case "ERR-SMS-007":
		return http.StatusUnprocessableEntity, "urn:crm:problem:sms:007", "Unmappable DLR Payload"
	case "ERR-SMS-008":
		return http.StatusConflict, "urn:crm:problem:sms:008", "Conflicting DLR Identity Replay"
	case "ERR-SYS-001":
		return http.StatusBadRequest, "urn:crm:problem:sys:001", "Bad Request"
	case "ERR-SYS-002":
		return http.StatusConflict, "urn:crm:problem:sys:002", "Idempotency Conflict"
	case "ERR-SYS-003":
		return http.StatusConflict, "urn:crm:problem:sys:003", "Idempotency Request In Flight"
	case "ERR-SYS-004":
		return http.StatusPreconditionFailed, "urn:crm:problem:sys:004", "ETag Precondition Failed"
	case "ERR-SYS-006":
		return http.StatusUnprocessableEntity, "urn:crm:problem:sys:006", "Validation Failed"
	case "ERR-SYS-007":
		return http.StatusNotFound, "urn:crm:problem:sys:007", "Resource Not Found"
	case "ERR-SYS-008":
		return http.StatusTooManyRequests, "urn:crm:problem:sys:008", "Too Many Requests"
	default:
		return http.StatusInternalServerError, "urn:crm:problem:sys:009", "Internal Server Error"
	}
}

func asFault(err error) (*Fault, bool) {
	var f *Fault
	if errors.As(err, &f) {
		return f, true
	}
	return nil, false
}

// Actor identifies an authenticated Control-Plane operator.
type Actor struct {
	UserID string
	Roles  []string
}

func (a Actor) HasRole(want ...string) bool {
	for _, r := range a.Roles {
		for _, w := range want {
			if r == w {
				return true
			}
		}
	}
	return false
}

// UtmConfig matches OpenAPI UtmConfig.
type UtmConfig struct {
	UtmCampaign *string `json:"utm_campaign,omitempty"`
	UtmContent  *string `json:"utm_content,omitempty"`
}

// BlacklistWarning matches OpenAPI BlacklistWarning.
type BlacklistWarning struct {
	SnapshotRevision      int   `json:"snapshot_revision"`
	KnownBlacklistedCount int   `json:"known_blacklisted_count"`
	ProjectedWasteIRR     int64 `json:"projected_waste_irr"`
}

// CreateCampaignRequest matches OpenAPI CreateCampaignRequest.
type CreateCampaignRequest struct {
	BusinessID              *string    `json:"business_id,omitempty"`
	ShortDomainID           *string    `json:"short_domain_id,omitempty"`
	Name                    string     `json:"name"`
	SegmentID               string     `json:"segment_id"`
	MessageTemplate         string     `json:"message_template"`
	LandingURL              *string    `json:"landing_url,omitempty"`
	UtmConfig               *UtmConfig `json:"utm_config,omitempty"`
	ExcludeKnownBlacklisted *bool      `json:"exclude_known_blacklisted,omitempty"`
	OverrideFrequencyCap    *bool      `json:"override_frequency_cap,omitempty"`
	OverrideReason          *string    `json:"override_reason,omitempty"`
	AttachOpaqueClickToken  *bool      `json:"attach_opaque_click_token,omitempty"`
	ProviderID              *string    `json:"provider_id,omitempty"`
	LineID                  *string    `json:"line_id,omitempty"`
	QuietStartLocal         string     `json:"quiet_start_local,omitempty"`
	QuietEndLocal           string     `json:"quiet_end_local,omitempty"`
	BudgetCapIRR            *int64     `json:"budget_cap_irr"`
}

// UpdateCampaignRequest matches OpenAPI UpdateCampaignRequest.
type UpdateCampaignRequest struct {
	BusinessID              *string    `json:"business_id,omitempty"`
	ShortDomainID           *string    `json:"short_domain_id,omitempty"`
	Name                    *string    `json:"name,omitempty"`
	SegmentID               *string    `json:"segment_id,omitempty"`
	MessageTemplate         *string    `json:"message_template,omitempty"`
	LandingURL              *string    `json:"landing_url,omitempty"`
	HasLandingURL           bool       `json:"-"`
	UtmConfig               *UtmConfig `json:"utm_config,omitempty"`
	ExcludeKnownBlacklisted *bool      `json:"exclude_known_blacklisted,omitempty"`
	OverrideFrequencyCap    *bool      `json:"override_frequency_cap,omitempty"`
	OverrideReason          *string    `json:"override_reason,omitempty"`
	HasOverrideReason       bool       `json:"-"`
	AttachOpaqueClickToken  *bool      `json:"attach_opaque_click_token,omitempty"`
	ProviderID              *string    `json:"provider_id,omitempty"`
	LineID                  *string    `json:"line_id,omitempty"`
	HasRoute                bool       `json:"-"`
	QuietStartLocal         *string    `json:"quiet_start_local,omitempty"`
	QuietEndLocal           *string    `json:"quiet_end_local,omitempty"`
	BudgetCapIRR            *int64     `json:"budget_cap_irr,omitempty"`
	ScheduledAt             *time.Time `json:"scheduled_at,omitempty"`
}

// ApproveAndLaunchRequest matches OpenAPI ApproveAndLaunchRequest.
type ApproveAndLaunchRequest struct {
	SnapshotRevision            int  `json:"snapshot_revision"`
	AcknowledgeBlacklistWarning bool `json:"acknowledge_blacklist_warning,omitempty"`
}

// Campaign matches OpenAPI Campaign schema verbatim.
type Campaign struct {
	BusinessID              *string           `json:"business_id,omitempty"`
	ShortDomainID           *string           `json:"short_domain_id,omitempty"`
	CampaignID              string            `json:"campaign_id"`
	SegmentID               string            `json:"segment_id"`
	Name                    string            `json:"name"`
	MessageTemplate         string            `json:"message_template"`
	OptOutSuffix            string            `json:"opt_out_suffix"`
	LandingURL              *string           `json:"landing_url"`
	UtmConfig               *UtmConfig        `json:"utm_config"`
	ExcludeKnownBlacklisted bool              `json:"exclude_known_blacklisted"`
	OverrideFrequencyCap    bool              `json:"override_frequency_cap"`
	OverrideReason          *string           `json:"override_reason"`
	AttachOpaqueClickToken  bool              `json:"attach_opaque_click_token"`
	BlacklistWarning        *BlacklistWarning `json:"blacklist_warning,omitempty"`
	ProviderID              *string           `json:"provider_id"`
	LineID                  *string           `json:"line_id"`
	LineType                string            `json:"line_type"`
	Timezone                string            `json:"timezone"`
	QuietStartLocal         string            `json:"quiet_start_local"`
	QuietEndLocal           string            `json:"quiet_end_local"`
	BudgetCapIRR            int64             `json:"budget_cap_irr"`
	Status                  string            `json:"status"`
	RowVersion              int64             `json:"row_version"`
	CreatedBy               string            `json:"-"`
	CreatedAt               time.Time         `json:"created_at"`
	UpdatedAt               time.Time         `json:"updated_at"`
	ScheduledAt             *time.Time        `json:"scheduled_at"`
	NextRunAt               *time.Time        `json:"next_run_at"`
	PauseReason             *string           `json:"pause_reason"`
	SnapshotRevision        int               `json:"snapshot_revision"`
	SnapshotAt              *time.Time        `json:"snapshot_at"`
	SnapshotRecipientCount  *int              `json:"snapshot_recipient_count"`
	SnapshotPartCount       *int64            `json:"snapshot_part_count"`
	EstimatedCostIRR        *int64            `json:"estimated_cost_irr"`
	SegmentVersion          *int64            `json:"segment_version"`
	ApprovalRevision        *int              `json:"approval_revision"`
	ApprovalMode            *string           `json:"approval_mode"`
	ApprovedAt              *time.Time        `json:"approved_at"`
	ProjectionReadyAt       *time.Time        `json:"projection_ready_at"`
}

// PageMeta matches OpenAPI PageMeta.
type PageMeta struct {
	NextCursor *string `json:"next_cursor"`
	HasMore    bool    `json:"has_more"`
}

// EncodingPreviewRequest matches OpenAPI EncodingPreviewRequest.
type EncodingPreviewRequest struct {
	MessageTemplate string         `json:"message_template"`
	SampleContact   map[string]any `json:"sample_contact,omitempty"`
	ShortLinkLength *int           `json:"short_link_length,omitempty"`
	OptOutSuffix    *string        `json:"opt_out_suffix,omitempty"`
}

// EncodingPreview matches OpenAPI EncodingPreview.
type EncodingPreview struct {
	Encoding                string   `json:"encoding"`
	CharCount               int      `json:"char_count"`
	RenderedTextLength      int      `json:"rendered_text_length"`
	PartCount               int      `json:"part_count"`
	ContainsHiddenUCS2Chars bool     `json:"contains_hidden_ucs2_chars"`
	Warnings                []string `json:"warnings"`
}

// ProviderSenderLine matches OpenAPI ProviderSenderLine.
type ProviderSenderLine struct {
	LineID      string  `json:"line_id"`
	LineNumber  string  `json:"line_number"`
	LineType    string  `json:"line_type"`
	SenderLabel *string `json:"sender_label"`
	IsActive    bool    `json:"is_active"`
}

// ProviderAccount matches OpenAPI ProviderAccount (zero credentials_ref exposed).
type ProviderAccount struct {
	ProviderID                         string               `json:"provider_id"`
	ProviderCode                       ports.ProviderCode   `json:"provider_code"`
	AccountKey                         string               `json:"account_key"`
	AccountLineType                    ports.LineType       `json:"account_line_type"`
	IsActive                           bool                 `json:"is_active"`
	SupportsDeterministicLocalIDLookup bool                 `json:"supports_deterministic_local_id_lookup"`
	SupportsSignedWebhook              bool                 `json:"supports_signed_webhook"`
	LowBalanceThresholdIRR             int64                `json:"low_balance_threshold_irr"`
	WalletBalanceIRR                   *int64               `json:"wallet_balance_irr"`
	WalletObservedAt                   *time.Time           `json:"wallet_observed_at"`
	SenderLines                        []ProviderSenderLine `json:"sender_lines"`
	CredentialsRef                     string               `json:"-"`
}

// ProviderBalance matches OpenAPI ProviderBalance.
type ProviderBalance struct {
	ProviderID             string     `json:"provider_id"`
	WalletBalanceIRR       *int64     `json:"wallet_balance_irr"`
	WalletObservedAt       *time.Time `json:"wallet_observed_at"`
	LowBalanceThresholdIRR int64      `json:"low_balance_threshold_irr"`
	LowBalance             *bool      `json:"low_balance"`
}

// CreateProviderTariffRequest matches OpenAPI CreateProviderTariffRequest.
type CreateProviderTariffRequest struct {
	ProviderID    string     `json:"provider_id"`
	Encoding      string     `json:"encoding"`
	OperatorCode  string     `json:"operator_code,omitempty"`
	PhonePrefix   string     `json:"phone_prefix,omitempty"`
	EffectiveFrom time.Time  `json:"effective_from"`
	EffectiveTo   *time.Time `json:"effective_to,omitempty"`
	UnitTariffIRR int64      `json:"unit_tariff_irr"`
}

// ProviderTariff matches OpenAPI ProviderTariff.
type ProviderTariff struct {
	TariffID      string     `json:"tariff_id"`
	ProviderID    string     `json:"provider_id"`
	Encoding      string     `json:"encoding"`
	OperatorCode  string     `json:"operator_code"`
	PhonePrefix   string     `json:"phone_prefix"`
	EffectiveFrom time.Time  `json:"effective_from"`
	EffectiveTo   *time.Time `json:"effective_to"`
	UnitTariffIRR int64      `json:"unit_tariff_irr"`
	CreatedAt     time.Time  `json:"created_at"`
}

// CostReport matches OpenAPI CostReport.
type CostReport struct {
	Daily                   json.RawMessage `json:"daily"`
	BusinessID              *string         `json:"business_id"`
	GSM7Parts               int64           `json:"gsm7_parts"`
	GSM7CostIRR             int64           `json:"gsm7_cost_irr"`
	UCS2Parts               int64           `json:"ucs2_parts"`
	UCS2CostIRR             int64           `json:"ucs2_cost_irr"`
	From                    time.Time       `json:"from"`
	To                      time.Time       `json:"to"`
	TrafficType             *string         `json:"traffic_type"`
	CampaignID              *string         `json:"campaign_id"`
	ClientAppID             *string         `json:"client_app_id"`
	ProviderID              *string         `json:"provider_id"`
	EstimatedCostIRR        int64           `json:"estimated_cost_irr"`
	ReconciledBilledCostIRR int64           `json:"reconciled_billed_cost_irr"`
	RefundedCostIRR         int64           `json:"refunded_cost_irr"`
	NetBilledCostIRR        int64           `json:"net_billed_cost_irr"`
	TotalParts              int64           `json:"total_parts"`
	LedgerEntryCount        int64           `json:"ledger_entry_count"`
}

// DlrWebhookRequest matches OpenAPI DlrWebhookRequest.
type DlrWebhookRequest struct {
	ProviderEventID    *string    `json:"provider_event_id,omitempty"`
	ProviderMessageID  *string    `json:"provider_message_id,omitempty"`
	LocalID            *string    `json:"local_id,omitempty"`
	ProviderStatusCode string     `json:"provider_status_code"`
	ProviderReportedAt *time.Time `json:"provider_reported_at,omitempty"`
}

// DlrReceipt matches OpenAPI DlrReceipt.
type DlrReceipt struct {
	DLREventID       string `json:"dlr_event_id"`
	ReportedStatus   string `json:"reported_status"`
	ProcessingStatus string `json:"processing_status"`
	Duplicate        bool   `json:"duplicate"`
}

// CampaignBulkMessage matches AsyncAPI CampaignBulkMessage.
type CampaignBulkMessage struct {
	CampaignID          string `json:"campaign_id"`
	BatchID             string `json:"batch_id"`
	RecipientChunkStart int    `json:"recipient_chunk_start"`
	RecipientChunkEnd   int    `json:"recipient_chunk_end"`
	TraceID             string `json:"trace_id"`
}

// DlrReconcileMessage matches AsyncAPI DlrReconcileMessage.
type DlrReconcileMessage struct {
	Plane             string    `json:"plane"`
	MessageID         string    `json:"message_id"`
	ProviderCode      string    `json:"provider_code"`
	ProviderMessageID string    `json:"provider_message_id"`
	NormalizedStatus  string    `json:"normalized_status"`
	ObservedAt        time.Time `json:"observed_at"`
}

func newUUIDv7() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic(err)
	}
	ms := uint64(time.Now().UTC().UnixMilli())
	b[0] = byte(ms >> 40)
	b[1] = byte(ms >> 32)
	b[2] = byte(ms >> 24)
	b[3] = byte(ms >> 16)
	b[4] = byte(ms >> 8)
	b[5] = byte(ms)
	b[6] = (b[6] & 0x0f) | 0x70
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%08x-%04x-%04x-%04x-%012x",
		binary.BigEndian.Uint32(b[0:4]),
		binary.BigEndian.Uint16(b[4:6]),
		binary.BigEndian.Uint16(b[6:8]),
		binary.BigEndian.Uint16(b[8:10]),
		b[10:16],
	)
}

func maskPhone(canonical string) string {
	if len(canonical) < 6 {
		return "+989***0000"
	}
	return canonical[:4] + "***" + canonical[len(canonical)-4:]
}

func parseClockSec(hhmmss string) (int, error) {
	if !localTimePattern.MatchString(hhmmss) {
		return 0, fmt.Errorf("invalid HH:MM:SS clock: %q", hhmmss)
	}
	t, err := time.Parse("15:04:05", hhmmss)
	if err != nil {
		return 0, err
	}
	return t.Hour()*3600 + t.Minute()*60 + t.Second(), nil
}

// IsQuietHour reports whether at falls inside [startLocal, endLocal) in Asia/Tehran (BR-CMP-011).
func IsQuietHour(at time.Time, startLocal, endLocal string) (bool, error) {
	startSec, err := parseClockSec(startLocal)
	if err != nil {
		return false, err
	}
	endSec, err := parseClockSec(endLocal)
	if err != nil {
		return false, err
	}
	if startSec == endSec {
		return false, errors.New("quiet_start_local must differ from quiet_end_local")
	}
	loc := jalali.TehranLocation()
	lt := at.In(loc)
	curSec := lt.Hour()*3600 + lt.Minute()*60 + lt.Second()
	if startSec > endSec {
		return curSec >= startSec || curSec < endSec, nil
	}
	return curSec >= startSec && curSec < endSec, nil
}

// NextAllowedWindowUTC returns the next UTC instant outside quiet hours [startLocal, endLocal).
func NextAllowedWindowUTC(at time.Time, startLocal, endLocal string) (time.Time, error) {
	quiet, err := IsQuietHour(at, startLocal, endLocal)
	if err != nil {
		return time.Time{}, err
	}
	if !quiet {
		return at.UTC(), nil
	}
	endSec, _ := parseClockSec(endLocal)
	startSec, _ := parseClockSec(startLocal)
	loc := jalali.TehranLocation()
	lt := at.In(loc)
	curSec := lt.Hour()*3600 + lt.Minute()*60 + lt.Second()

	endHour := endSec / 3600
	endMin := (endSec % 3600) / 60
	endSecond := endSec % 60
	dayOffset := 0
	if startSec > endSec && curSec >= startSec {
		dayOffset = 1
	}
	targetLocal := time.Date(lt.Year(), lt.Month(), lt.Day()+dayOffset, endHour, endMin, endSecond, 0, loc)
	return targetLocal.UTC(), nil
}
