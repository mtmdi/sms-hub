package mock

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/mtmdi/sms-hub/internal/ports"
)

func TestMockAdapterOutcomesAndLocalIDLookup(t *testing.T) {
	m := New(ports.ProviderKavenegar, true, 500000)
	if !m.SupportsLocalIDLookup() {
		t.Fatal("expected SupportsLocalIDLookup() == true")
	}

	// Promotional line rejected
	_, err := m.SendPatternOTP(context.Background(), ports.PatternOTPRequest{
		LineType: ports.LineTypePromotional,
	})
	if !errors.Is(err, ports.ErrPromotionalLineForbiddenForOTP) {
		t.Fatalf("expected promotional line error, got %v", err)
	}

	// Queue scripted error then default accept
	m.EnqueueLineOutcome("svc-1", ScriptedOutcome{
		Normalized: &ports.NormalizedProviderError{
			Class:                ports.ProviderErrRateLimited,
			ConfirmedNotEnqueued: true,
			Message:              "throttle",
		},
	})

	_, err = m.SendPatternOTP(context.Background(), ports.PatternOTPRequest{
		LineNumber:    "svc-1",
		LineType:      ports.LineTypeServicePattern,
		LocalID:       "loc-1",
		RecipientE164: "+989123456789",
	})
	norm := m.NormalizeError(err)
	if norm.Class != ports.ProviderErrRateLimited || !norm.ConfirmedNotEnqueued {
		t.Fatalf("unexpected norm error: %+v", norm)
	}

	res, err := m.SendPatternOTP(context.Background(), ports.PatternOTPRequest{
		LineNumber:    "svc-2",
		LineType:      ports.LineTypeServicePattern,
		LocalID:       "loc-2",
		RecipientE164: "+989123456789",
	})
	if err != nil || !res.Accepted {
		t.Fatalf("expected fallback accept, got (%+v, %v)", res, err)
	}

	// Scripted lookup found vs not-found
	m.SetLookupOutcome("loc-1", LocalIDLookupOutcome{
		Result: ports.DeliveryStatusResult{
			ProviderMessageID: "prov-111",
			NormalizedStatus:  "SENT_TO_OPERATOR",
			Conclusive:        true,
		},
	})
	lr, err := m.LookupByLocalID(context.Background(), "cred", "loc-1")
	if err != nil || lr.ProviderMessageID != "prov-111" {
		t.Fatalf("unexpected lookup result: %+v, %v", lr, err)
	}
	if _, err := m.LookupByLocalID(context.Background(), "cred", "unknown"); !errors.Is(err, ports.ErrLocalIDNotFound) {
		t.Fatalf("expected ErrLocalIDNotFound, got %v", err)
	}

	// Timeout delay obeys context deadline
	m.SetDefaultOutcome(ScriptedOutcome{Delay: 80 * time.Millisecond, Accepted: true})
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Millisecond)
	defer cancel()
	_, err = m.SendPatternOTP(ctx, ports.PatternOTPRequest{
		LineNumber: "svc-1",
		LineType:   ports.LineTypeServicePattern,
		LocalID:    "loc-timeout",
	})
	if normT := m.NormalizeError(err); normT.Class != ports.ProviderErrTimeout || !normT.Ambiguous {
		t.Fatalf("expected timeout ambiguous error, got %+v", normT)
	}

	bal, err := m.GetAccountBalance(context.Background(), "cred")
	if err != nil || bal.BalanceIRR != 500000 {
		t.Fatalf("unexpected balance: %+v, %v", bal, err)
	}
}
