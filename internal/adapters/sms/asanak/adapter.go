// Package asanak implements ports.SmsProviderPort against the Asanak v2 REST API
// (https://sms.asanak.ir/webservice/v2rest). See DOC_WIRE_CONTRACT.md for the verified contract.
package asanak

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/mtmdi/sms-hub/internal/domain/phone"
	"github.com/mtmdi/sms-hub/internal/ports"
)

const (
	DefaultBaseURL        = "https://sms.asanak.ir/webservice/v2rest"
	DefaultRequestTimeout = 3 * time.Second
)

// Credentials holds Asanak webservice account credentials resolved from credentials_ref.
type Credentials struct {
	Username       string
	Password       string
	AccountGroupID string
}

// CredentialResolver resolves secret references without embedding secrets in DB or logs.
type CredentialResolver func(ctx context.Context, credentialsRef string) (Credentials, error)

// Config configures the Asanak SMS adapter.
type Config struct {
	BaseURL         string
	Timeout         time.Duration
	HTTPClient      *http.Client
	ResolveCreds    CredentialResolver
	UseTemplateAPI  bool
	SendToBlacklist int // Defaults to 1 for service-line OTP unless explicitly set.
}

// APIError captures non-200 HTTP or Asanak meta.status error responses.
type APIError struct {
	HTTPStatus int
	MetaStatus int
	Message    string
}

func (e *APIError) Error() string {
	return fmt.Sprintf("asanak api error (http=%d meta_status=%d): %s", e.HTTPStatus, e.MetaStatus, e.Message)
}

// Adapter implements ports.SmsProviderPort for Asanak v2 REST.
type Adapter struct {
	baseURL         string
	timeout         time.Duration
	client          *http.Client
	resolveCreds    CredentialResolver
	useTemplateAPI  bool
	sendToBlacklist int
}

// New constructs a configured Asanak adapter.
func New(cfg Config) (*Adapter, error) {
	if cfg.ResolveCreds == nil {
		return nil, errors.New("asanak adapter requires ResolveCreds")
	}
	baseURL := strings.TrimRight(strings.TrimSpace(cfg.BaseURL), "/")
	if baseURL == "" {
		baseURL = DefaultBaseURL
	}
	timeout := cfg.Timeout
	if timeout <= 0 {
		timeout = DefaultRequestTimeout
	}
	httpClient := cfg.HTTPClient
	if httpClient == nil {
		httpClient = &http.Client{Timeout: timeout}
	}
	stb := 1
	if cfg.SendToBlacklist == 0 && cfg.UseTemplateAPI {
		stb = 1
	}
	return &Adapter{
		baseURL:         baseURL,
		timeout:         timeout,
		client:          httpClient,
		resolveCreds:    cfg.ResolveCreds,
		useTemplateAPI:  cfg.UseTemplateAPI,
		sendToBlacklist: stb,
	}, nil
}

// Provider returns ProviderAsanak.
func (a *Adapter) Provider() ports.ProviderCode {
	return ports.ProviderAsanak
}

// SupportsLocalIDLookup returns false because Asanak v2rest has no client udid/local_id lookup.
func (a *Adapter) SupportsLocalIDLookup() bool {
	return false
}

// LookupByLocalID returns ErrLocalIDLookupUnsupported per ADR-004.
func (a *Adapter) LookupByLocalID(_ context.Context, _ string, _ string) (ports.DeliveryStatusResult, error) {
	return ports.DeliveryStatusResult{}, ports.ErrLocalIDLookupUnsupported
}

// SendPatternOTP dispatches a single OTP message over an approved SERVICE_PATTERN line.
// Promotional lines are strictly rejected (INV-001).
func (a *Adapter) SendPatternOTP(ctx context.Context, req ports.PatternOTPRequest) (ports.PatternOTPResult, error) {
	if req.LineType != ports.LineTypeServicePattern {
		return ports.PatternOTPResult{}, ports.ErrPromotionalLineForbiddenForOTP
	}
	if strings.TrimSpace(req.LineNumber) == "" {
		return ports.PatternOTPResult{}, errors.New("service line_number is required")
	}

	localDest, err := phone.ToLocal09(req.RecipientE164)
	if err != nil {
		return ports.PatternOTPResult{}, fmt.Errorf("%w: %v", errInvalidDestinationInput, err)
	}

	creds, err := a.resolveCreds(ctx, req.CredentialsRef)
	if err != nil {
		return ports.PatternOTPResult{}, fmt.Errorf("%w: %v", errCredentialResolve, err)
	}

	callCtx, cancel := withBoundedTimeout(ctx, req.Timeout, a.timeout)
	defer cancel()

	var endpoint string
	var body any

	// Use /template only when configured for panel template_id and no explicit rendered text overrides source-line routing.
	if templateID, ok := parsePositiveInt64(req.PatternCode); ok && req.RenderedText == "" && a.useTemplateAPI {
		endpoint = "/template"
		body = templateRequest{
			Username:        creds.Username,
			Password:        creds.Password,
			TemplateID:      templateID,
			Destination:     localDest,
			Parameters:      req.Tokens,
			SendToBlacklist: a.sendToBlacklist,
		}
	} else {
		msg := req.RenderedText
		if msg == "" {
			msg = renderFallbackTokenString(req.Tokens)
		}
		if strings.TrimSpace(msg) == "" {
			return ports.PatternOTPResult{}, fmt.Errorf("%w: empty message body", errBadRequestValidation)
		}
		endpoint = "/sendsms"
		body = sendSMSRequest{
			Username:        creds.Username,
			Password:        creds.Password,
			Source:          req.LineNumber,
			Destination:     localDest,
			Message:         msg,
			SendToBlacklist: 1,
		}
	}

	var resp sendSMSResponse
	if err := a.postJSON(callCtx, endpoint, body, &resp); err != nil {
		return ports.PatternOTPResult{}, err
	}
	if len(resp.Data) == 0 {
		return ports.PatternOTPResult{}, &APIError{HTTPStatus: http.StatusOK, MetaStatus: resp.Meta.Status.Int(), Message: "empty message id list in asanak response"}
	}

	return ports.PatternOTPResult{
		LocalID:           req.LocalID,
		ProviderMessageID: strconv.FormatInt(resp.Data[0], 10),
		Accepted:          true,
		Ambiguous:         false,
	}, nil
}

// SendBulk sends promotional messages via /sendsms (with send_to_blacklist=0).
// Service lines are strictly rejected (INV-001).
func (a *Adapter) SendBulk(ctx context.Context, req ports.BulkDispatchRequest) ([]ports.BulkDispatchResult, error) {
	if req.LineType == ports.LineTypeServicePattern {
		return nil, ports.ErrServiceLineForbiddenForBulk
	}
	if strings.TrimSpace(req.LineNumber) == "" {
		return nil, errors.New("line_number is required")
	}
	creds, err := a.resolveCreds(ctx, req.CredentialsRef)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", errCredentialResolve, err)
	}

	results := make([]ports.BulkDispatchResult, 0, len(req.Items))
	for _, item := range req.Items {
		localDest, err := phone.ToLocal09(item.RecipientE164)
		if err != nil {
			norm := a.NormalizeError(fmt.Errorf("%w: %v", errInvalidDestinationInput, err))
			results = append(results, ports.BulkDispatchResult{LocalID: item.LocalID, Accepted: false, Error: &norm})
			continue
		}
		var resp sendSMSResponse
		err = a.postJSON(ctx, "/sendsms", sendSMSRequest{
			Username:        creds.Username,
			Password:        creds.Password,
			Source:          req.LineNumber,
			Destination:     localDest,
			Message:         item.RenderedText,
			SendToBlacklist: 0,
		}, &resp)
		if err != nil {
			norm := a.NormalizeError(err)
			results = append(results, ports.BulkDispatchResult{
				LocalID:   item.LocalID,
				Accepted:  false,
				Ambiguous: norm.Ambiguous,
				Error:     &norm,
			})
			continue
		}
		msgID := ""
		if len(resp.Data) > 0 {
			msgID = strconv.FormatInt(resp.Data[0], 10)
		}
		results = append(results, ports.BulkDispatchResult{
			LocalID:           item.LocalID,
			ProviderMessageID: msgID,
			Accepted:          true,
		})
	}
	return results, nil
}

// FetchDeliveryStatus queries /msgstatus for an Asanak-issued numeric MsgID.
func (a *Adapter) FetchDeliveryStatus(ctx context.Context, query ports.DeliveryStatusQuery) (ports.DeliveryStatusResult, error) {
	if strings.TrimSpace(query.ProviderMessageID) == "" {
		return ports.DeliveryStatusResult{}, ports.ErrLocalIDLookupUnsupported
	}
	creds, err := a.resolveCreds(ctx, query.CredentialsRef)
	if err != nil {
		return ports.DeliveryStatusResult{}, fmt.Errorf("%w: %v", errCredentialResolve, err)
	}

	var resp msgStatusResponse
	if err := a.postJSON(ctx, "/msgstatus", msgStatusRequest{
		Username: creds.Username,
		Password: creds.Password,
		MsgID:    query.ProviderMessageID,
	}, &resp); err != nil {
		return ports.DeliveryStatusResult{}, err
	}
	if len(resp.Data) == 0 {
		return ports.DeliveryStatusResult{
			ProviderMessageID: query.ProviderMessageID,
			NormalizedStatus:  "SENT_TO_OPERATOR",
			ObservedAt:        time.Now().UTC(),
			Conclusive:        false,
		}, nil
	}

	item := resp.Data[0]
	status, conclusive := mapAsanakDLRStatus(item.Status, item.DeliverTime)
	return ports.DeliveryStatusResult{
		ProviderMessageID: item.MsgID,
		NormalizedStatus:  status,
		ObservedAt:        time.Now().UTC(),
		Conclusive:        conclusive,
	}, nil
}

// GetAccountBalance queries /getrialcredit to obtain the wallet balance in IRR (Rial).
func (a *Adapter) GetAccountBalance(ctx context.Context, credentialsRef string) (ports.AccountBalanceResult, error) {
	creds, err := a.resolveCreds(ctx, credentialsRef)
	if err != nil {
		return ports.AccountBalanceResult{}, fmt.Errorf("%w: %v", errCredentialResolve, err)
	}
	var resp creditResponse
	if err := a.postJSON(ctx, "/getrialcredit", authOnlyRequest{
		Username: creds.Username,
		Password: creds.Password,
	}, &resp); err != nil {
		return ports.AccountBalanceResult{}, err
	}
	return ports.AccountBalanceResult{
		Currency:   "IRR",
		BalanceIRR: resp.Data.Credit,
		CheckedAt:  time.Now().UTC(),
	}, nil
}

// NormalizeError translates HTTP/transport/Asanak API errors into the 8 ADR-004 error classes.
func (a *Adapter) NormalizeError(err error) ports.NormalizedProviderError {
	if err == nil {
		return ports.NormalizedProviderError{}
	}
	if errors.Is(err, ports.ErrPromotionalLineForbiddenForOTP) || errors.Is(err, errInvalidDestinationInput) || errors.Is(err, errBadRequestValidation) {
		return ports.NormalizedProviderError{
			Class:                 ports.ProviderErrInvalidRecipient,
			ConfirmedNotEnqueued:  true,
			DeterministicRejected: true,
			Message:               err.Error(),
		}
	}
	if errors.Is(err, errCredentialResolve) {
		return ports.NormalizedProviderError{
			Class:                 ports.ProviderErrAuthError,
			ConfirmedNotEnqueued:  true,
			DeterministicRejected: true,
			Message:               "provider credentials could not be resolved",
		}
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return ports.NormalizedProviderError{
			Class:     ports.ProviderErrTimeout,
			Ambiguous: true,
			Message:   "asanak request timed out",
		}
	}
	var netErr net.Error
	if errors.As(err, &netErr) && netErr.Timeout() {
		return ports.NormalizedProviderError{
			Class:     ports.ProviderErrTimeout,
			Ambiguous: true,
			Message:   "asanak network timeout",
		}
	}
	if errors.Is(err, errPreDispatchTransport) {
		return ports.NormalizedProviderError{
			Class:                ports.ProviderErrProviderUnavailable,
			ConfirmedNotEnqueued: true,
			Message:              err.Error(),
		}
	}

	var apiErr *APIError
	if errors.As(err, &apiErr) {
		return normalizeAPIError(apiErr)
	}

	return ports.NormalizedProviderError{
		Class:     ports.ProviderErrProviderUnavailable,
		Ambiguous: true,
		Message:   err.Error(),
	}
}

func normalizeAPIError(apiErr *APIError) ports.NormalizedProviderError {
	codeStr := strconv.Itoa(apiErr.MetaStatus)
	msgLower := strings.ToLower(apiErr.Message)

	switch apiErr.MetaStatus {
	case 1012, 1015:
		return ports.NormalizedProviderError{
			Class:                 ports.ProviderErrAuthError,
			ConfirmedNotEnqueued:  true,
			DeterministicRejected: true,
			ProviderStatusCode:    codeStr,
			Message:               apiErr.Message,
		}
	case 1008:
		if apiErr.HTTPStatus == http.StatusUnauthorized || strings.Contains(msgLower, "username") || strings.Contains(msgLower, "password") {
			return ports.NormalizedProviderError{
				Class:                 ports.ProviderErrAuthError,
				ConfirmedNotEnqueued:  true,
				DeterministicRejected: true,
				ProviderStatusCode:    codeStr,
				Message:               apiErr.Message,
			}
		}
		return ports.NormalizedProviderError{
			Class:                 ports.ProviderErrInvalidRecipient,
			ConfirmedNotEnqueued:  true,
			DeterministicRejected: true,
			ProviderStatusCode:    codeStr,
			Message:               apiErr.Message,
		}
	case 1014:
		return ports.NormalizedProviderError{
			Class:                 ports.ProviderErrTemplateNotApproved,
			ConfirmedNotEnqueued:  true,
			DeterministicRejected: true,
			ProviderStatusCode:    codeStr,
			Message:               apiErr.Message,
		}
	case 1005, 1006:
		return ports.NormalizedProviderError{
			Class:                ports.ProviderErrInsufficientCredit,
			ConfirmedNotEnqueued: true,
			ProviderStatusCode:   codeStr,
			Message:              apiErr.Message,
		}
	case 1003, 1010:
		return ports.NormalizedProviderError{
			Class:                 ports.ProviderErrInvalidRecipient,
			ConfirmedNotEnqueued:  true,
			DeterministicRejected: true,
			ProviderStatusCode:    codeStr,
			Message:               apiErr.Message,
		}
	case 1002, 1013:
		return ports.NormalizedProviderError{
			Class:                ports.ProviderErrProviderUnavailable,
			ConfirmedNotEnqueued: true,
			ProviderStatusCode:   codeStr,
			Message:              apiErr.Message,
		}
	case 1009, 429:
		return ports.NormalizedProviderError{
			Class:                ports.ProviderErrRateLimited,
			ConfirmedNotEnqueued: true,
			ProviderStatusCode:   codeStr,
			Message:              apiErr.Message,
		}
	case 1004:
		return ports.NormalizedProviderError{
			Class:              ports.ProviderErrProviderUnavailable,
			Ambiguous:          true,
			ProviderStatusCode: codeStr,
			Message:            apiErr.Message,
		}
	}

	if apiErr.HTTPStatus == http.StatusTooManyRequests {
		return ports.NormalizedProviderError{
			Class:                ports.ProviderErrRateLimited,
			ConfirmedNotEnqueued: true,
			ProviderStatusCode:   codeStr,
			Message:              apiErr.Message,
		}
	}
	if apiErr.HTTPStatus == http.StatusUnauthorized || apiErr.HTTPStatus == http.StatusForbidden {
		return ports.NormalizedProviderError{
			Class:                 ports.ProviderErrAuthError,
			ConfirmedNotEnqueued:  true,
			DeterministicRejected: true,
			ProviderStatusCode:    codeStr,
			Message:               apiErr.Message,
		}
	}
	if apiErr.HTTPStatus >= 500 || apiErr.HTTPStatus == 0 {
		return ports.NormalizedProviderError{
			Class:              ports.ProviderErrProviderUnavailable,
			Ambiguous:          true,
			ProviderStatusCode: codeStr,
			Message:            apiErr.Message,
		}
	}
	return ports.NormalizedProviderError{
		Class:                ports.ProviderErrProviderUnavailable,
		ConfirmedNotEnqueued: true,
		ProviderStatusCode:   codeStr,
		Message:              apiErr.Message,
	}
}

var (
	errInvalidDestinationInput = errors.New("invalid destination phone")
	errCredentialResolve       = errors.New("credential resolution failed")
	errBadRequestValidation    = errors.New("invalid request payload")
	errPreDispatchTransport    = errors.New("pre-dispatch connection failure")
)

func (a *Adapter) postJSON(ctx context.Context, path string, payload any, out any) error {
	rawBody, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, a.baseURL+path, bytes.NewReader(rawBody))
	if err != nil {
		return fmt.Errorf("%w: %v", errPreDispatchTransport, err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")

	resp, err := a.client.Do(req)
	if err != nil {
		var netErr net.Error
		if errors.Is(err, context.DeadlineExceeded) || (errors.As(err, &netErr) && netErr.Timeout()) {
			return err
		}
		var opErr *net.OpError
		if errors.As(err, &opErr) && opErr.Op == "dial" {
			return fmt.Errorf("%w: %v", errPreDispatchTransport, err)
		}
		return err
	}
	defer resp.Body.Close()

	respBytes, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return err
	}

	var envelope metaEnvelope
	if err := json.Unmarshal(respBytes, &envelope); err != nil {
		if resp.StatusCode >= 500 {
			return &APIError{HTTPStatus: resp.StatusCode, MetaStatus: resp.StatusCode, Message: "upstream 5xx non-json response"}
		}
		return fmt.Errorf("decode asanak response: %w", err)
	}

	metaStatus := envelope.Meta.Status.Int()
	if resp.StatusCode >= 400 || (metaStatus != 0 && metaStatus != 200) {
		return &APIError{
			HTTPStatus: resp.StatusCode,
			MetaStatus: metaStatus,
			Message:    envelope.Meta.Message,
		}
	}

	if out != nil {
		if err := json.Unmarshal(respBytes, out); err != nil {
			return fmt.Errorf("decode asanak response data: %w", err)
		}
	}
	return nil
}

func withBoundedTimeout(ctx context.Context, reqTimeout, defaultTimeout time.Duration) (context.Context, context.CancelFunc) {
	t := reqTimeout
	if t <= 0 {
		t = defaultTimeout
	}
	if deadline, ok := ctx.Deadline(); ok {
		if rem := time.Until(deadline); rem < t {
			return ctx, func() {}
		}
	}
	return context.WithTimeout(ctx, t)
}

func parsePositiveInt64(s string) (int64, bool) {
	v, err := strconv.ParseInt(strings.TrimSpace(s), 10, 64)
	return v, err == nil && v > 0
}

func renderFallbackTokenString(tokens map[string]string) string {
	if len(tokens) == 0 {
		return ""
	}
	if code, ok := tokens["code"]; ok && code != "" {
		return code
	}
	for _, v := range tokens {
		if v != "" {
			return v
		}
	}
	return ""
}

func mapAsanakDLRStatus(status, deliverTime string) (string, bool) {
	trimmed := strings.TrimSpace(status)
	if trimmed == "6" || (deliverTime != "" && deliverTime != "0000-00-00 00:00:00") {
		return "DELIVERED", true
	}
	if trimmed == "5" || trimmed == "1" || trimmed == "2" {
		return "SENT_TO_OPERATOR", false
	}
	return "QUEUED_AT_PROVIDER", false
}

// flexInt parses JSON integers whether Asanak returns 200 or "1012".
type flexInt int

func (f *flexInt) UnmarshalJSON(data []byte) error {
	trimmed := strings.TrimSpace(string(data))
	if trimmed == "" || trimmed == "null" {
		*f = 0
		return nil
	}
	if strings.HasPrefix(trimmed, `"`) && strings.HasSuffix(trimmed, `"`) {
		unq, err := strconv.Unquote(trimmed)
		if err != nil {
			return err
		}
		trimmed = unq
	}
	v, err := strconv.Atoi(trimmed)
	if err != nil {
		return err
	}
	*f = flexInt(v)
	return nil
}

func (f flexInt) Int() int {
	return int(f)
}

type metaHeader struct {
	Status  flexInt `json:"status"`
	Message string  `json:"message"`
}

type metaEnvelope struct {
	Meta metaHeader `json:"meta"`
}

type authOnlyRequest struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

type sendSMSRequest struct {
	Username        string `json:"username"`
	Password        string `json:"password"`
	Source          string `json:"source"`
	Destination     string `json:"destination"`
	Message         string `json:"message"`
	SendToBlacklist int    `json:"send_to_blacklist"`
}

type templateRequest struct {
	Username        string            `json:"username"`
	Password        string            `json:"password"`
	TemplateID      int64             `json:"template_id"`
	Destination     string            `json:"destination"`
	Parameters      map[string]string `json:"parameters"`
	SendToBlacklist int               `json:"send_to_blacklist"`
}

type sendSMSResponse struct {
	Meta metaHeader `json:"meta"`
	Data []int64    `json:"data"`
}

type msgStatusRequest struct {
	Username string `json:"username"`
	Password string `json:"password"`
	MsgID    string `json:"msgid"`
}

type msgStatusItem struct {
	MsgID       string `json:"MsgID"`
	Status      string `json:"Status"`
	SendTime    string `json:"SendTime"`
	DeliverTime string `json:"DeliverTime"`
}

type msgStatusResponse struct {
	Meta metaHeader      `json:"meta"`
	Data []msgStatusItem `json:"data"`
}

type creditResponse struct {
	Meta metaHeader `json:"meta"`
	Data struct {
		Credit int64 `json:"credit"`
	} `json:"data"`
}
