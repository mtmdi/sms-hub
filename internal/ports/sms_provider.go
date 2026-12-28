// Package ports defines hexagonal domain boundaries (ADR-004, ADR-005).
package ports

import (
	"context"
	"errors"
	"time"
)

var (
	// ErrLocalIDLookupUnsupported is returned by provider adapters whose wire contract
	// does not support deterministic lookup by client-assigned local_id.
	ErrLocalIDLookupUnsupported = errors.New("provider does not support local_id lookup")

	// ErrPromotionalLineForbiddenForOTP enforces INV-001 OTP-vs-Bulk line bulkhead.
	ErrPromotionalLineForbiddenForOTP = errors.New("promotional sender line is forbidden for OTP dispatch")

	// ErrServiceLineForbiddenForBulk enforces INV-001 Bulk-vs-OTP line bulkhead.
	ErrServiceLineForbiddenForBulk = errors.New("service_pattern sender line is forbidden for bulk campaign dispatch")

	// ErrLocalIDNotFound indicates a deterministic provider confirmation that local_id was never enqueued.
	ErrLocalIDNotFound = errors.New("local_id deterministically not found at provider")
)

// ProviderCode identifies supported Iranian SMS gateway providers.
type ProviderCode string

const (
	ProviderAsanak          ProviderCode = "ASANAK"
	ProviderKavenegar       ProviderCode = "KAVENEGAR"
	ProviderMeliPayamak     ProviderCode = "MELIPAYAMAK"
	ProviderFarazSMSIPPanel ProviderCode = "FARAZSMS_IPPANEL"
	ProviderSMSIR           ProviderCode = "SMS_IR"
	ProviderGhasedak        ProviderCode = "GHASEDAK"
)

// LineType classifies Iranian SMS sender lines (INV-001).
type LineType string

const (
	LineTypeServicePattern LineType = "SERVICE_PATTERN"
	LineTypePromotional    LineType = "PROMOTIONAL"
)

// NormalizedProviderErrorClass defines the 8 canonical provider error classes
// specified in SPEC-04 (OTP Gateway & Shared SMS Core) and ADR-004.
type NormalizedProviderErrorClass string

const (
	ProviderErrAuthError           NormalizedProviderErrorClass = "AUTH_ERROR"
	ProviderErrInsufficientCredit  NormalizedProviderErrorClass = "INSUFFICIENT_CREDIT"
	ProviderErrInvalidRecipient    NormalizedProviderErrorClass = "INVALID_RECIPIENT"
	ProviderErrTelecomBlacklisted  NormalizedProviderErrorClass = "TELECOM_BLACKLISTED"
	ProviderErrRateLimited         NormalizedProviderErrorClass = "RATE_LIMITED"
	ProviderErrTemplateNotApproved NormalizedProviderErrorClass = "TEMPLATE_NOT_APPROVED"
	ProviderErrProviderUnavailable NormalizedProviderErrorClass = "PROVIDER_UNAVAILABLE"
	ProviderErrTimeout             NormalizedProviderErrorClass = "TIMEOUT"
)

// NormalizedProviderError captures deterministic or ambiguous gateway outcomes.
type NormalizedProviderError struct {
	Class                 NormalizedProviderErrorClass `json:"class"`
	ConfirmedNotEnqueued  bool                         `json:"confirmed_not_enqueued"`
	DeterministicRejected bool                         `json:"deterministic_rejected"`
	Ambiguous             bool                         `json:"ambiguous"`
	ProviderStatusCode    string                       `json:"provider_status_code,omitempty"`
	Message               string                       `json:"message"`
}

// BulkDispatchItem pairs a normalized +989XXXXXXXXX recipient with rendered SMS text.
type BulkDispatchItem struct {
	LocalID        string `json:"local_id"`
	RecipientE164  string `json:"recipient_e164"`
	RenderedText   string `json:"rendered_text"`
	EstimatedParts int    `json:"estimated_parts"`
}

// BulkDispatchRequest is passed by worker-bulk to a promotional SmsProviderPort adapter.
type BulkDispatchRequest struct {
	LineNumber     string             `json:"line_number"`
	LineType       LineType           `json:"line_type,omitempty"`
	CredentialsRef string             `json:"credentials_ref"`
	Items          []BulkDispatchItem `json:"items"`
}

// BulkDispatchResult records per-item provider acceptance metadata.
type BulkDispatchResult struct {
	LocalID           string                   `json:"local_id"`
	ProviderMessageID string                   `json:"provider_message_id,omitempty"`
	Accepted          bool                     `json:"accepted"`
	Ambiguous         bool                     `json:"ambiguous"`
	Error             *NormalizedProviderError `json:"error,omitempty"`
}

// PatternOTPRequest invokes an approved service-line OTP pattern/template on a provider.
type PatternOTPRequest struct {
	LocalID        string            `json:"local_id"`
	LineNumber     string            `json:"line_number"`
	LineType       LineType          `json:"line_type"`
	AccountGroupID string            `json:"account_group_id,omitempty"`
	CredentialsRef string            `json:"credentials_ref"`
	RecipientE164  string            `json:"recipient_e164"`
	PatternCode    string            `json:"pattern_code"`
	RenderedText   string            `json:"-"`
	Tokens         map[string]string `json:"-"`
	Timeout        time.Duration     `json:"timeout"`
}

// PatternOTPResult captures the provider attempt outcome.
type PatternOTPResult struct {
	LocalID           string `json:"local_id"`
	ProviderMessageID string `json:"provider_message_id,omitempty"`
	Accepted          bool   `json:"accepted"`
	Ambiguous         bool   `json:"ambiguous"`
}

// DeliveryStatusQuery queries DLR state by provider_message_id or local_id.
type DeliveryStatusQuery struct {
	CredentialsRef    string `json:"credentials_ref"`
	ProviderMessageID string `json:"provider_message_id,omitempty"`
	LocalID           string `json:"local_id,omitempty"`
}

// DeliveryStatusResult captures a normalized provider status snapshot.
type DeliveryStatusResult struct {
	ProviderMessageID string    `json:"provider_message_id"`
	NormalizedStatus  string    `json:"normalized_status"`
	ObservedAt        time.Time `json:"observed_at"`
	Conclusive        bool      `json:"conclusive"`
}

// AccountBalanceResult reports the provider wallet balance in IRR/Rial.
type AccountBalanceResult struct {
	Currency   string    `json:"currency"`
	BalanceIRR int64     `json:"balance_irr"`
	CheckedAt  time.Time `json:"checked_at"`
}

// SmsProviderPort is implemented by adapters for Asanak, Kavenegar, MeliPayamak,
// FarazSMS/IPPanel, SMS.ir, and Ghasedak. All +989XXXXXXXXX conversion happens
// strictly inside the concrete adapter.
type SmsProviderPort interface {
	Provider() ProviderCode
	SupportsLocalIDLookup() bool
	SendBulk(ctx context.Context, req BulkDispatchRequest) ([]BulkDispatchResult, error)
	SendPatternOTP(ctx context.Context, req PatternOTPRequest) (PatternOTPResult, error)
	LookupByLocalID(ctx context.Context, credentialsRef, localID string) (DeliveryStatusResult, error)
	FetchDeliveryStatus(ctx context.Context, query DeliveryStatusQuery) (DeliveryStatusResult, error)
	GetAccountBalance(ctx context.Context, credentialsRef string) (AccountBalanceResult, error)
	NormalizeError(err error) NormalizedProviderError
}
