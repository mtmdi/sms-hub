// Package mock provides a thread-safe programmable ports.SmsProviderPort adapter
// for offline unit and race-testing of all ADR-004 OTP failover scenarios.
package mock

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/mtmdi/sms-hub/internal/ports"
)

// ScriptedOutcome configures the behavior of one SendPatternOTP call.
type ScriptedOutcome struct {
	Delay       time.Duration
	ProviderID  string
	Accepted    bool
	Ambiguous   bool
	Err         error
	Normalized  *ports.NormalizedProviderError
}

// LocalIDLookupOutcome configures LookupByLocalID behavior for a local_id.
type LocalIDLookupOutcome struct {
	Delay  time.Duration
	Result ports.DeliveryStatusResult
	Err    error
}

// RecordedCall stores safe metadata for test assertions without leaking plaintext secrets.
type RecordedCall struct {
	Method        string
	LineNumber    string
	LineType      ports.LineType
	LocalID       string
	RecipientE164 string
	PatternCode   string
}

type mockError struct {
	norm ports.NormalizedProviderError
}

func (e *mockError) Error() string {
	return fmt.Sprintf("mock provider error (%s): %s", e.norm.Class, e.norm.Message)
}

// NewNormalizedError wraps a NormalizedProviderError as an error returned by mock outcomes.
func NewNormalizedError(norm ports.NormalizedProviderError) error {
	return &mockError{norm: norm}
}

// Adapter implements ports.SmsProviderPort deterministically in memory.
type Adapter struct {
	mu                  sync.Mutex
	provider            ports.ProviderCode
	supportsLocalLookup bool
	balanceIRR          int64
	defaultOutcome      ScriptedOutcome
	outcomesByLine      map[string][]ScriptedOutcome
	bulkOutcomesByLocal map[string]ScriptedOutcome
	lookupByLocalID     map[string]LocalIDLookupOutcome
	fetchDLRByMsgID     map[string]LocalIDLookupOutcome
	calls               []RecordedCall
	seq                 int
}

// New creates a mock SmsProviderPort adapter.
func New(provider ports.ProviderCode, supportsLocalIDLookup bool, initialBalanceIRR int64) *Adapter {
	return &Adapter{
		provider:            provider,
		supportsLocalLookup: supportsLocalIDLookup,
		balanceIRR:          initialBalanceIRR,
		defaultOutcome: ScriptedOutcome{
			Accepted: true,
		},
		outcomesByLine:      make(map[string][]ScriptedOutcome),
		bulkOutcomesByLocal: make(map[string]ScriptedOutcome),
		lookupByLocalID:     make(map[string]LocalIDLookupOutcome),
		fetchDLRByMsgID:     make(map[string]LocalIDLookupOutcome),
	}
}

// EnqueueLineOutcome queues a scripted outcome for subsequent SendPatternOTP calls on lineNumber.
func (a *Adapter) EnqueueLineOutcome(lineNumber string, outcome ScriptedOutcome) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.outcomesByLine[lineNumber] = append(a.outcomesByLine[lineNumber], outcome)
}

// SetBulkOutcome scripts SendBulk outcome for a specific local_id.
func (a *Adapter) SetBulkOutcome(localID string, outcome ScriptedOutcome) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.bulkOutcomesByLocal[localID] = outcome
}

// SetFetchDeliveryOutcome scripts FetchDeliveryStatus outcome for a specific provider_message_id.
func (a *Adapter) SetFetchDeliveryOutcome(providerMsgID string, outcome LocalIDLookupOutcome) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.fetchDLRByMsgID[providerMsgID] = outcome
}

// SetDefaultOutcome sets fallback behavior when a line has no queued scripted outcomes.
func (a *Adapter) SetDefaultOutcome(outcome ScriptedOutcome) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.defaultOutcome = outcome
}

// SetLookupOutcome scripts LookupByLocalID for a specific local_id.
func (a *Adapter) SetLookupOutcome(localID string, outcome LocalIDLookupOutcome) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.lookupByLocalID[localID] = outcome
}

// SetBalanceIRR updates the mock IRR wallet balance.
func (a *Adapter) SetBalanceIRR(balanceIRR int64) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.balanceIRR = balanceIRR
}

// Calls returns a snapshot copy of recorded calls.
func (a *Adapter) Calls() []RecordedCall {
	a.mu.Lock()
	defer a.mu.Unlock()
	out := make([]RecordedCall, len(a.calls))
	copy(out, a.calls)
	return out
}

func (a *Adapter) Provider() ports.ProviderCode {
	return a.provider
}

func (a *Adapter) SupportsLocalIDLookup() bool {
	return a.supportsLocalLookup
}

func (a *Adapter) SendBulk(_ context.Context, req ports.BulkDispatchRequest) ([]ports.BulkDispatchResult, error) {
	if req.LineType == ports.LineTypeServicePattern {
		return nil, ports.ErrServiceLineForbiddenForBulk
	}
	a.mu.Lock()
	defer a.mu.Unlock()

	results := make([]ports.BulkDispatchResult, 0, len(req.Items))
	for _, item := range req.Items {
		a.seq++
		a.calls = append(a.calls, RecordedCall{
			Method:        "SendBulk",
			LineNumber:    req.LineNumber,
			LineType:      req.LineType,
			LocalID:       item.LocalID,
			RecipientE164: item.RecipientE164,
		})
		if sc, ok := a.bulkOutcomesByLocal[item.LocalID]; ok {
			if sc.Normalized != nil {
				norm := *sc.Normalized
				results = append(results, ports.BulkDispatchResult{
					LocalID:   item.LocalID,
					Accepted:  false,
					Ambiguous: norm.Ambiguous,
					Error:     &norm,
				})
				continue
			}
			msgID := sc.ProviderID
			if msgID == "" && sc.Accepted {
				msgID = fmt.Sprintf("mock-bulk-%d", a.seq)
			}
			results = append(results, ports.BulkDispatchResult{
				LocalID:           item.LocalID,
				ProviderMessageID: msgID,
				Accepted:          sc.Accepted,
				Ambiguous:         sc.Ambiguous,
			})
			continue
		}
		results = append(results, ports.BulkDispatchResult{
			LocalID:           item.LocalID,
			ProviderMessageID: fmt.Sprintf("mock-bulk-%d", a.seq),
			Accepted:          true,
		})
	}
	return results, nil
}

func (a *Adapter) SendPatternOTP(ctx context.Context, req ports.PatternOTPRequest) (ports.PatternOTPResult, error) {
	if req.LineType != ports.LineTypeServicePattern {
		return ports.PatternOTPResult{}, ports.ErrPromotionalLineForbiddenForOTP
	}

	a.mu.Lock()
	a.seq++
	callSeq := a.seq
	a.calls = append(a.calls, RecordedCall{
		Method:        "SendPatternOTP",
		LineNumber:    req.LineNumber,
		LineType:      req.LineType,
		LocalID:       req.LocalID,
		RecipientE164: req.RecipientE164,
		PatternCode:   req.PatternCode,
	})
	var outcome ScriptedOutcome
	if q := a.outcomesByLine[req.LineNumber]; len(q) > 0 {
		outcome = q[0]
		a.outcomesByLine[req.LineNumber] = q[1:]
	} else {
		outcome = a.defaultOutcome
	}
	a.mu.Unlock()

	if outcome.Delay > 0 {
		timer := time.NewTimer(outcome.Delay)
		select {
		case <-ctx.Done():
			timer.Stop()
			return ports.PatternOTPResult{}, ctx.Err()
		case <-timer.C:
		}
	}

	if outcome.Normalized != nil {
		return ports.PatternOTPResult{}, NewNormalizedError(*outcome.Normalized)
	}
	if outcome.Err != nil {
		return ports.PatternOTPResult{}, outcome.Err
	}

	msgID := outcome.ProviderID
	if msgID == "" {
		msgID = fmt.Sprintf("mock-otp-%d", callSeq)
	}
	return ports.PatternOTPResult{
		LocalID:           req.LocalID,
		ProviderMessageID: msgID,
		Accepted:          outcome.Accepted,
		Ambiguous:         outcome.Ambiguous,
	}, nil
}

func (a *Adapter) LookupByLocalID(ctx context.Context, _ string, localID string) (ports.DeliveryStatusResult, error) {
	if !a.supportsLocalLookup {
		return ports.DeliveryStatusResult{}, ports.ErrLocalIDLookupUnsupported
	}

	a.mu.Lock()
	a.calls = append(a.calls, RecordedCall{
		Method:  "LookupByLocalID",
		LocalID: localID,
	})
	outcome, ok := a.lookupByLocalID[localID]
	a.mu.Unlock()

	if !ok {
		return ports.DeliveryStatusResult{}, ports.ErrLocalIDNotFound
	}
	if outcome.Delay > 0 {
		timer := time.NewTimer(outcome.Delay)
		select {
		case <-ctx.Done():
			timer.Stop()
			return ports.DeliveryStatusResult{}, ctx.Err()
		case <-timer.C:
		}
	}
	if outcome.Err != nil {
		return ports.DeliveryStatusResult{}, outcome.Err
	}
	return outcome.Result, nil
}

func (a *Adapter) FetchDeliveryStatus(_ context.Context, query ports.DeliveryStatusQuery) (ports.DeliveryStatusResult, error) {
	a.mu.Lock()
	outcome, ok := a.fetchDLRByMsgID[query.ProviderMessageID]
	a.mu.Unlock()
	if ok {
		if outcome.Err != nil {
			return ports.DeliveryStatusResult{}, outcome.Err
		}
		res := outcome.Result
		if res.ProviderMessageID == "" {
			res.ProviderMessageID = query.ProviderMessageID
		}
		if res.ObservedAt.IsZero() {
			res.ObservedAt = time.Now().UTC()
		}
		return res, nil
	}
	return ports.DeliveryStatusResult{
		ProviderMessageID: query.ProviderMessageID,
		NormalizedStatus:  "DELIVERED",
		ObservedAt:        time.Now().UTC(),
		Conclusive:        true,
	}, nil
}

func (a *Adapter) GetAccountBalance(_ context.Context, _ string) (ports.AccountBalanceResult, error) {
	a.mu.Lock()
	bal := a.balanceIRR
	a.mu.Unlock()
	return ports.AccountBalanceResult{
		Currency:   "IRR",
		BalanceIRR: bal,
		CheckedAt:  time.Now().UTC(),
	}, nil
}

func (a *Adapter) NormalizeError(err error) ports.NormalizedProviderError {
	if err == nil {
		return ports.NormalizedProviderError{}
	}
	if errors.Is(err, ports.ErrPromotionalLineForbiddenForOTP) {
		return ports.NormalizedProviderError{
			Class:                 ports.ProviderErrInvalidRecipient,
			ConfirmedNotEnqueued:  true,
			DeterministicRejected: true,
			Message:               err.Error(),
		}
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return ports.NormalizedProviderError{
			Class:     ports.ProviderErrTimeout,
			Ambiguous: true,
			Message:   err.Error(),
		}
	}
	var mErr *mockError
	if errors.As(err, &mErr) {
		return mErr.norm
	}
	return ports.NormalizedProviderError{
		Class:     ports.ProviderErrProviderUnavailable,
		Ambiguous: true,
		Message:   err.Error(),
	}
}
