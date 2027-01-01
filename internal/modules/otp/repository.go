package otp

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/mtmdi/sms-hub/internal/domain/smsparts"
	"github.com/mtmdi/sms-hub/internal/ports"
)

var (
	ErrClientAppNotFound    = errors.New("otp client app not found")
	ErrClientAppKeyConflict = errors.New("otp client app_key already exists")
	ErrTemplateNotFound     = errors.New("active OTP template or service route not found")
	ErrTemplateParamInvalid = errors.New("OTP tokens or purpose mismatch template schema")
	ErrTemplateConflict     = errors.New("OTP template version already registered for provider line")
	ErrDispatchNotFound     = errors.New("OTP dispatch not found")
	ErrETagMismatch         = errors.New("client app updated_at ETag mismatch")
)

var (
	slugPattern         = regexp.MustCompile(`^[a-z][a-z0-9_-]{0,63}$`)
	templatePlaceholder = regexp.MustCompile(`\{\{([a-zA-Z0-9_]+)\}\}`)
)

// ClientApp represents an internal organizational application using the OTP Gateway.
type ClientApp struct {
	BusinessID             *string   `json:"business_id"`
	ClientAppID            string    `json:"client_app_id"`
	AppKey                 string    `json:"app_key"`
	APIKeyHash             []byte    `json:"-"`
	APIKeyHashKeyID        string    `json:"-"`
	Scopes                 []string  `json:"scopes"`
	RPSLimit               int       `json:"rps_limit"`
	PhoneCooldownSeconds   *int      `json:"phone_cooldown_seconds"`
	PhoneHourlyCap         *int      `json:"phone_hourly_cap"`
	PhoneDailyCap          *int      `json:"phone_daily_cap"`
	AmbiguousTimeoutPolicy string    `json:"ambiguous_timeout_policy"`
	IsActive               bool      `json:"is_active"`
	CreatedAt              time.Time `json:"created_at"`
	UpdatedAt              time.Time `json:"updated_at"`
}

// ProviderRoute captures a provider + sender line + tariff configuration for OTP routing.
type ProviderRoute struct {
	ProviderID                 string
	ProviderCode               ports.ProviderCode
	LineID                     string
	LineNumber                 string
	LineType                   ports.LineType
	AccountGroupID             string
	CredentialsRef             string
	WalletBalanceIRR           *int64
	LowBalanceThresholdIRR     int64
	TariffIDGSM7, TariffIDUCS2 string
	UnitTariffGSM7IRR          int64
	UnitTariffUCS2IRR          int64
	SupportsLocalIDLookup      bool
	ProviderAdapter            ports.SmsProviderPort
}

// TemplateParamRule constrains one token key inside parameter_schema.
type TemplateParamRule struct {
	Required  bool   `json:"required"`
	MinLength int    `json:"min_length,omitempty"`
	MaxLength int    `json:"max_length,omitempty"`
	Regex     string `json:"regex,omitempty"`
}

// Template stores an approved OTP pattern/template mapped to a SERVICE_PATTERN line.
type Template struct {
	TemplateID        string                       `json:"template_id"`
	TemplateKey       string                       `json:"template_key"`
	TemplateVersion   int                          `json:"template_version"`
	ProviderID        string                       `json:"provider_id"`
	LineID            string                       `json:"line_id"`
	LineType          ports.LineType               `json:"line_type"`
	ProviderPatternID string                       `json:"provider_pattern_id"`
	TemplateBody      string                       `json:"template_body"`
	ParameterSchema   map[string]TemplateParamRule `json:"parameter_schema"`
	ApprovedAt        *time.Time                   `json:"approved_at"`
	RetiredAt         *time.Time                   `json:"retired_at,omitempty"`
	CreatedAt         time.Time                    `json:"created_at"`
}

// DispatchRecord mirrors public.otp_dispatches with ZERO plaintext OTP or body.
type DispatchRecord struct {
	CreatedAt              time.Time           `json:"created_at"`
	DispatchID             string              `json:"dispatch_id"`
	ClientAppID            string              `json:"client_app_id"`
	PhoneE164              string              `json:"-"`
	MaskedPhone            string              `json:"masked_phone"`
	TemplateID             string              `json:"template_id"`
	TemplateKey            string              `json:"template_key"`
	TemplateVersion        int                 `json:"template_version"`
	Purpose                string              `json:"purpose"`
	PrimaryProviderID      string              `json:"primary_provider_id"`
	SecondaryProviderID    *string             `json:"secondary_provider_id,omitempty"`
	FinalProviderID        *string             `json:"-"`
	FinalProviderCode      *ports.ProviderCode `json:"provider_used"`
	ProviderMessageID      *string             `json:"provider_message_id,omitempty"`
	AmbiguousTimeoutPolicy string              `json:"ambiguous_timeout_policy"`
	FailoverTriggered      bool                `json:"failover_triggered"`
	AmbiguousDuplicateRisk bool                `json:"ambiguous_duplicate_risk"`
	Status                 string              `json:"status"`
	LatencyMs              *int                `json:"latency_ms"`
	ExpiresAt              time.Time           `json:"expires_at"`
	UpdatedAt              time.Time           `json:"updated_at"`
}

// AttemptRecord mirrors public.sms_dispatch_attempts (no plaintext OTP).
type AttemptRecord struct {
	AttemptID              string
	DispatchID             string
	DispatchCreatedAt      time.Time
	ClientAppID            string
	AttemptNo              int16
	ProviderID             string
	LineID                 string
	LineType               ports.LineType
	OTPTemplateID          string
	TariffID               string
	LocalID                string
	ProviderMessageID      *string
	Outcome                string
	AmbiguousDuplicateRisk bool
	FailureCode            *string
	DeliveryStatus         string
	AcceptedAt             *time.Time
	AttemptStartedAt       time.Time
}

// CostLedgerEstimateRecord captures an immutable ESTIMATE row for public.sms_cost_ledger.
type CostLedgerEstimateRecord struct {
	CreatedAt           time.Time
	LedgerEntryID       string
	DedupKey            []byte
	ClientAppID         string
	ReferenceDispatchID string
	AttemptID           string
	ProviderID          string
	LineID              string
	TariffID            string
	Encoding            smsparts.Encoding
	PartCount           int
	UnitTariffIRR       int64
	EstimatedCostIRR    int64
	DeliveryStatus      string
}

// Repository persists OTP configuration, dispatches, attempts, and billing estimates.
type Repository interface {
	CreateClientApp(ctx context.Context, app ClientApp) (ClientApp, error)
	GetClientAppByID(ctx context.Context, clientAppID string) (ClientApp, error)
	GetClientAppByAPIKeyHash(ctx context.Context, digest []byte, keyID string) (ClientApp, error)
	ListClientApps(ctx context.Context, activeFilter *bool, business *string, limit int) ([]ClientApp, error)
	UpdateClientAppWithETag(ctx context.Context, clientAppID string, expectedUpdatedAt time.Time, patch ClientAppPatch) (ClientApp, error)

	CreateTemplate(ctx context.Context, tpl Template) (Template, error)
	ListTemplates(ctx context.Context, limit int) ([]Template, error)
	ResolveRoutePair(ctx context.Context, templateKey, phone string, at time.Time) (primaryRoute ProviderRoute, primaryTpl Template, secondaryRoute *ProviderRoute, secondaryTpl *Template, err error)
	ListActiveRoutes(ctx context.Context) ([]ProviderRoute, error)
	UpdateWalletBalance(ctx context.Context, providerID string, balanceIRR int64, observedAt time.Time) error

	ClaimDispatch(ctx context.Context, id string) (bool, error)
	InsertDispatch(ctx context.Context, rec DispatchRecord) (DispatchRecord, error)
	GetDispatch(ctx context.Context, dispatchID, clientAppID string) (DispatchRecord, error)
	UpdateDispatchOutcome(ctx context.Context, dispatchID string, status string, finalProvider *ProviderRoute, providerMsgID *string, failover, ambiguousRisk bool, latencyMs int, now time.Time) (DispatchRecord, error)

	InsertAttemptWithEstimate(ctx context.Context, att AttemptRecord, entry CostLedgerEstimateRecord) error
	UpdateAttemptOutcome(ctx context.Context, attemptID, outcome, deliveryStatus string, providerMsgID, failureCode *string, ambiguousRisk bool, acceptedAt *time.Time) error
}

// ClientAppPatch holds optional PATCH fields for otp_client_apps.
type ClientAppPatch struct {
	BusinessID             *string `json:"business_id"`
	Scopes                 []string
	RPSLimit               *int
	PhoneCooldownSeconds   *int
	PhoneHourlyCap         *int
	PhoneDailyCap          *int
	AmbiguousTimeoutPolicy *string
	IsActive               *bool
	NewAPIKeyHash          []byte
	NewAPIKeyHashKeyID     *string
	NewUpdatedAt           time.Time
}

// MemoryRepository implements Repository deterministically in memory for unit & race testing.
type MemoryRepository struct {
	mu         sync.RWMutex
	apps       map[string]ClientApp
	routes     []ProviderRoute
	templates  []Template
	dispatches map[string]DispatchRecord
	attempts   map[string]AttemptRecord
	ledger     []CostLedgerEstimateRecord
}

// NewMemoryRepository constructs an empty thread-safe MemoryRepository.
func NewMemoryRepository() *MemoryRepository {
	return &MemoryRepository{
		apps:       make(map[string]ClientApp),
		dispatches: make(map[string]DispatchRecord),
		attempts:   make(map[string]AttemptRecord),
	}
}

// SeedRoute registers a ProviderRoute in test memory.
func (r *MemoryRepository) SeedRoute(route ProviderRoute) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.routes = append(r.routes, route)
}

// AttemptsSnapshot returns recorded dispatch attempts for assertions.
func (r *MemoryRepository) AttemptsSnapshot() []AttemptRecord {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]AttemptRecord, 0, len(r.attempts))
	for _, a := range r.attempts {
		out = append(out, a)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].AttemptNo < out[j].AttemptNo })
	return out
}

// CostLedgerSnapshot returns immutable ledger entries for assertions.
func (r *MemoryRepository) CostLedgerSnapshot() []CostLedgerEstimateRecord {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]CostLedgerEstimateRecord, len(r.ledger))
	copy(out, r.ledger)
	return out
}

func (r *MemoryRepository) CreateClientApp(_ context.Context, app ClientApp) (ClientApp, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, existing := range r.apps {
		if existing.AppKey == app.AppKey {
			return ClientApp{}, ErrClientAppKeyConflict
		}
	}
	r.apps[app.ClientAppID] = cloneClientApp(app)
	return cloneClientApp(app), nil
}

func (r *MemoryRepository) GetClientAppByID(_ context.Context, clientAppID string) (ClientApp, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	app, ok := r.apps[clientAppID]
	if !ok {
		return ClientApp{}, ErrClientAppNotFound
	}
	return cloneClientApp(app), nil
}

func (r *MemoryRepository) GetClientAppByAPIKeyHash(_ context.Context, digest []byte, keyID string) (ClientApp, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	for _, app := range r.apps {
		if !app.IsActive || app.APIKeyHashKeyID != keyID || len(app.APIKeyHash) != len(digest) {
			continue
		}
		if subtleEqual(app.APIKeyHash, digest) {
			return cloneClientApp(app), nil
		}
	}
	return ClientApp{}, ErrClientAppNotFound
}

func (r *MemoryRepository) ListClientApps(_ context.Context, activeFilter *bool, business *string, limit int) ([]ClientApp, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]ClientApp, 0, len(r.apps))
	for _, app := range r.apps {
		if business != nil && (app.BusinessID == nil || *app.BusinessID != *business) {
			continue
		}
		if activeFilter != nil && app.IsActive != *activeFilter {
			continue
		}
		out = append(out, cloneClientApp(app))
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.After(out[j].CreatedAt) })
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

func (r *MemoryRepository) UpdateClientAppWithETag(_ context.Context, clientAppID string, expectedUpdatedAt time.Time, patch ClientAppPatch) (ClientApp, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	app, ok := r.apps[clientAppID]
	if !ok {
		return ClientApp{}, ErrClientAppNotFound
	}
	if app.UpdatedAt.UnixNano() != expectedUpdatedAt.UnixNano() {
		return ClientApp{}, ErrETagMismatch
	}
	if patch.BusinessID != nil {
		app.BusinessID = patch.BusinessID
	}
	if len(patch.Scopes) > 0 {
		app.Scopes = append([]string(nil), patch.Scopes...)
	}
	if patch.RPSLimit != nil {
		app.RPSLimit = *patch.RPSLimit
	}
	if patch.PhoneCooldownSeconds != nil {
		v := *patch.PhoneCooldownSeconds
		app.PhoneCooldownSeconds = &v
	}
	if patch.PhoneHourlyCap != nil {
		v := *patch.PhoneHourlyCap
		app.PhoneHourlyCap = &v
	}
	if patch.PhoneDailyCap != nil {
		v := *patch.PhoneDailyCap
		app.PhoneDailyCap = &v
	}
	if patch.AmbiguousTimeoutPolicy != nil {
		app.AmbiguousTimeoutPolicy = *patch.AmbiguousTimeoutPolicy
	}
	if patch.IsActive != nil {
		app.IsActive = *patch.IsActive
	}
	if len(patch.NewAPIKeyHash) > 0 && patch.NewAPIKeyHashKeyID != nil {
		app.APIKeyHash = append([]byte(nil), patch.NewAPIKeyHash...)
		app.APIKeyHashKeyID = *patch.NewAPIKeyHashKeyID
	}
	app.UpdatedAt = patch.NewUpdatedAt
	r.apps[clientAppID] = cloneClientApp(app)
	return cloneClientApp(app), nil
}

func (r *MemoryRepository) CreateTemplate(_ context.Context, tpl Template) (Template, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, existing := range r.templates {
		if existing.TemplateKey == tpl.TemplateKey && existing.TemplateVersion == tpl.TemplateVersion && existing.ProviderID == tpl.ProviderID {
			return Template{}, ErrTemplateConflict
		}
	}
	r.templates = append(r.templates, tpl)
	return tpl, nil
}

func (r *MemoryRepository) ListTemplates(_ context.Context, limit int) ([]Template, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]Template, len(r.templates))
	copy(out, r.templates)
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

func (r *MemoryRepository) ResolveRoutePair(_ context.Context, templateKey, _ string, _ time.Time) (ProviderRoute, Template, *ProviderRoute, *Template, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	type match struct {
		route ProviderRoute
		tpl   Template
	}
	var matches []match
	for _, rt := range r.routes {
		for _, tpl := range r.templates {
			if tpl.TemplateKey == templateKey && tpl.ProviderID == rt.ProviderID && tpl.LineID == rt.LineID && tpl.ApprovedAt != nil && tpl.RetiredAt == nil {
				matches = append(matches, match{route: rt, tpl: tpl})
				break
			}
		}
	}
	if len(matches) == 0 {
		return ProviderRoute{}, Template{}, nil, nil, ErrTemplateNotFound
	}
	primary := matches[0]
	var secRoute *ProviderRoute
	var secTpl *Template
	if len(matches) > 1 {
		rCopy := matches[1].route
		tCopy := matches[1].tpl
		secRoute = &rCopy
		secTpl = &tCopy
	}
	return primary.route, primary.tpl, secRoute, secTpl, nil
}

func (r *MemoryRepository) ListActiveRoutes(_ context.Context) ([]ProviderRoute, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]ProviderRoute, len(r.routes))
	copy(out, r.routes)
	return out, nil
}

func (r *MemoryRepository) UpdateWalletBalance(_ context.Context, providerID string, balanceIRR int64, _ time.Time) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	for i := range r.routes {
		if r.routes[i].ProviderID == providerID {
			v := balanceIRR
			r.routes[i].WalletBalanceIRR = &v
		}
	}
	return nil
}

func (r *MemoryRepository) InsertDispatch(_ context.Context, rec DispatchRecord) (DispatchRecord, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.dispatches[rec.DispatchID] = rec
	return rec, nil
}

func (r *MemoryRepository) GetDispatch(_ context.Context, dispatchID, clientAppID string) (DispatchRecord, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	rec, ok := r.dispatches[dispatchID]
	if !ok || rec.ClientAppID != clientAppID {
		return DispatchRecord{}, ErrDispatchNotFound
	}
	return rec, nil
}

func (r *MemoryRepository) UpdateDispatchOutcome(_ context.Context, dispatchID string, status string, finalProvider *ProviderRoute, providerMsgID *string, failover, ambiguousRisk bool, latencyMs int, now time.Time) (DispatchRecord, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	rec, ok := r.dispatches[dispatchID]
	if !ok {
		return DispatchRecord{}, ErrDispatchNotFound
	}
	rec.Status = status
	if finalProvider != nil {
		id := finalProvider.ProviderID
		rec.FinalProviderID = &id
		fp := finalProvider.ProviderCode
		rec.FinalProviderCode = &fp
	}
	if providerMsgID != nil {
		pm := *providerMsgID
		rec.ProviderMessageID = &pm
	}
	rec.FailoverTriggered = failover
	rec.AmbiguousDuplicateRisk = ambiguousRisk
	l := latencyMs
	rec.LatencyMs = &l
	rec.UpdatedAt = now
	r.dispatches[dispatchID] = rec
	return rec, nil
}

func (r *MemoryRepository) InsertAttemptWithEstimate(_ context.Context, att AttemptRecord, entry CostLedgerEstimateRecord) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.attempts[att.AttemptID] = att
	r.ledger = append(r.ledger, entry)
	return nil
}

func (r *MemoryRepository) UpdateAttemptOutcome(_ context.Context, attemptID, outcome, deliveryStatus string, providerMsgID, failureCode *string, ambiguousRisk bool, acceptedAt *time.Time) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	att, ok := r.attempts[attemptID]
	if !ok {
		return nil
	}
	att.Outcome = outcome
	att.DeliveryStatus = deliveryStatus
	att.ProviderMessageID = providerMsgID
	att.FailureCode = failureCode
	att.AmbiguousDuplicateRisk = ambiguousRisk
	att.AcceptedAt = acceptedAt
	r.attempts[attemptID] = att
	return nil
}

// RenderTemplateInMemory validates parameter_schema rules and substitutes {{key}} in volatile memory.
func RenderTemplateInMemory(body string, schema map[string]TemplateParamRule, tokens map[string]string) (string, error) {
	if len(tokens) == 0 || len(tokens) > 16 {
		return "", ErrTemplateParamInvalid
	}
	for k, rule := range schema {
		val, present := tokens[k]
		if rule.Required && (!present || strings.TrimSpace(val) == "") {
			return "", fmt.Errorf("%w: missing required token %s", ErrTemplateParamInvalid, k)
		}
		if present {
			if rule.MinLength > 0 && len(val) < rule.MinLength {
				return "", fmt.Errorf("%w: token %s shorter than min_length", ErrTemplateParamInvalid, k)
			}
			if rule.MaxLength > 0 && len(val) > rule.MaxLength {
				return "", fmt.Errorf("%w: token %s exceeds max_length", ErrTemplateParamInvalid, k)
			}
			if rule.Regex != "" {
				re, err := regexp.Compile(rule.Regex)
				if err != nil || !re.MatchString(val) {
					return "", fmt.Errorf("%w: token %s failed schema pattern", ErrTemplateParamInvalid, k)
				}
			}
		}
	}
	for k := range tokens {
		if len(schema) > 0 {
			if _, allowed := schema[k]; !allowed {
				return "", fmt.Errorf("%w: unexpected token %s", ErrTemplateParamInvalid, k)
			}
		}
	}

	rendered := templatePlaceholder.ReplaceAllStringFunc(body, func(match string) string {
		key := strings.TrimSuffix(strings.TrimPrefix(match, "{{"), "}}")
		if val, ok := tokens[key]; ok {
			return val
		}
		return match
	})
	return rendered, nil
}

func cloneClientApp(app ClientApp) ClientApp {
	cp := app
	cp.Scopes = append([]string(nil), app.Scopes...)
	cp.APIKeyHash = append([]byte(nil), app.APIKeyHash...)
	return cp
}

func subtleEqual(a, b []byte) bool {
	if len(a) != len(b) {
		return false
	}
	var diff byte
	for i := range a {
		diff |= a[i] ^ b[i]
	}
	return diff == 0
}

func newUUIDv7String() string {
	var b [16]byte
	_, _ = io.ReadFull(rand.Reader, b[:])
	ms := uint64(time.Now().UnixMilli())
	b[0] = byte(ms >> 40)
	b[1] = byte(ms >> 32)
	b[2] = byte(ms >> 24)
	b[3] = byte(ms >> 16)
	b[4] = byte(ms >> 8)
	b[5] = byte(ms)
	b[6] = (b[6] & 0x0f) | 0x70
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%08x-%04x-%04x-%04x-%012x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

func sha256Bytes(parts ...string) []byte {
	raw, _ := json.Marshal(parts)
	sum := sha256.Sum256(raw)
	return sum[:]
}

func (r *MemoryRepository) ClaimDispatch(_ context.Context, id string) (bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	rec := r.dispatches[id]
	if rec.Status != "QUEUED" {
		return false, nil
	}
	rec.Status = "DISPATCHING"
	r.dispatches[id] = rec
	return true, nil
}
