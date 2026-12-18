package asanak

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/mtmdi/sms-hub/internal/ports"
)

func testCredsResolver(_ context.Context, ref string) (Credentials, error) {
	if ref == "missing-ref" {
		return Credentials{}, errors.New("missing secret")
	}
	return Credentials{
		Username:       "asanak-test-user",
		Password:       "asanak-test-pass",
		AccountGroupID: "asanak-acct-1",
	}, nil
}

func TestSendPatternOTPServiceLinesAndPromoGuard(t *testing.T) {
	var seenPath string
	var seenSource string
	var seenDest string
	var calls atomic.Int32

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		seenPath = r.URL.Path
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatalf("decode request: %v", err)
		}
		seenSource, _ = body["source"].(string)
		seenDest, _ = body["destination"].(string)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"meta":{"status":200,"message":"success"},"data":[987654321]}`))
	}))
	defer srv.Close()

	adapter, err := New(Config{
		BaseURL:      srv.URL,
		ResolveCreds: testCredsResolver,
	})
	if err != nil {
		t.Fatalf("New adapter failed: %v", err)
	}
	if adapter.Provider() != ports.ProviderAsanak {
		t.Fatalf("unexpected provider %s", adapter.Provider())
	}
	if adapter.SupportsLocalIDLookup() {
		t.Fatal("Asanak adapter must report SupportsLocalIDLookup() == false")
	}
	if _, err := adapter.LookupByLocalID(context.Background(), "asanak-secret", "loc-1"); !errors.Is(err, ports.ErrLocalIDLookupUnsupported) {
		t.Fatalf("LookupByLocalID expected ErrLocalIDLookupUnsupported, got %v", err)
	}

	// Promotional line MUST be rejected before any HTTP call.
	_, err = adapter.SendPatternOTP(context.Background(), ports.PatternOTPRequest{
		LocalID:        "loc-promo",
		LineNumber:     "982100001",
		LineType:       ports.LineTypePromotional,
		CredentialsRef: "asanak-secret",
		RecipientE164:  "+989123456789",
		RenderedText:   "کد تایید: 123456",
	})
	if !errors.Is(err, ports.ErrPromotionalLineForbiddenForOTP) {
		t.Fatalf("expected ErrPromotionalLineForbiddenForOTP, got %v", err)
	}
	if calls.Load() != 0 {
		t.Fatal("HTTP request must not be made for promotional OTP rejection")
	}

	// Primary Service Line 1 -> converts +989123456789 to 09123456789 strictly inside adapter.
	res, err := adapter.SendPatternOTP(context.Background(), ports.PatternOTPRequest{
		LocalID:        "loc-svc-1",
		LineNumber:     "982100011",
		LineType:       ports.LineTypeServicePattern,
		CredentialsRef: "asanak-secret",
		RecipientE164:  "+989123456789",
		RenderedText:   "کد ورود شما: 482910",
	})
	if err != nil {
		t.Fatalf("SendPatternOTP failed: %v", err)
	}
	if seenPath != "/sendsms" || seenSource != "982100011" || seenDest != "09123456789" {
		t.Fatalf("unexpected wire payload: path=%s source=%s dest=%s", seenPath, seenSource, seenDest)
	}
	if !res.Accepted || res.ProviderMessageID != "987654321" {
		t.Fatalf("unexpected result: %+v", res)
	}
}

func TestSendTemplateEndpointAndBalanceAndMsgStatus(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/template":
			var req templateRequest
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				t.Fatalf("decode /template: %v", err)
			}
			if req.TemplateID != 4201 || req.Destination != "09351112233" || req.Parameters["code"] != "778899" {
				t.Fatalf("unexpected /template req: %+v", req)
			}
			_, _ = w.Write([]byte(`{"meta":{"status":200,"message":"success"},"data":[123456]}`))
		case "/getrialcredit":
			_, _ = w.Write([]byte(`{"meta":{"status":200,"message":"success"},"data":{"credit":12928}}`))
		case "/msgstatus":
			_, _ = w.Write([]byte(`{"meta":{"status":200,"message":"success"},"data":[{"MsgID":"123456","Status":"6","SendTime":"2025-01-01 12:00:00","DeliverTime":"2025-01-01 12:00:03"}]}`))
		default:
			t.Fatalf("unexpected path %s", r.URL.Path)
		}
	}))
	defer srv.Close()

	adapter, _ := New(Config{
		BaseURL:        srv.URL,
		ResolveCreds:   testCredsResolver,
		UseTemplateAPI: true,
	})

	res, err := adapter.SendPatternOTP(context.Background(), ports.PatternOTPRequest{
		LocalID:        "loc-tpl",
		LineNumber:     "982100022",
		LineType:       ports.LineTypeServicePattern,
		CredentialsRef: "asanak-secret",
		RecipientE164:  "+989351112233",
		PatternCode:    "4201",
		Tokens:         map[string]string{"code": "778899"},
	})
	if err != nil || res.ProviderMessageID != "123456" {
		t.Fatalf("/template dispatch unexpected: %+v, %v", res, err)
	}

	bal, err := adapter.GetAccountBalance(context.Background(), "asanak-secret")
	if err != nil || bal.Currency != "IRR" || bal.BalanceIRR != 12928 {
		t.Fatalf("GetAccountBalance unexpected: %+v, %v", bal, err)
	}

	dlr, err := adapter.FetchDeliveryStatus(context.Background(), ports.DeliveryStatusQuery{
		CredentialsRef:    "asanak-secret",
		ProviderMessageID: "123456",
	})
	if err != nil || dlr.NormalizedStatus != "DELIVERED" || !dlr.Conclusive {
		t.Fatalf("FetchDeliveryStatus unexpected: %+v, %v", dlr, err)
	}
}

func TestAsanakErrorMappingAndTimeout(t *testing.T) {
	errorCases := []struct {
		name         string
		httpStatus   int
		payload      string
		wantClass    ports.NormalizedProviderErrorClass
		wantNotEnq   bool
		wantAmbig    bool
	}{
		{"invalid credentials string status", 401, `{"meta":{"status":"1012","message":"username or password is not valid."},"data":[]}`, ports.ProviderErrAuthError, true, false},
		{"expired password", 401, `{"meta":{"status":1015,"message":"The web service password needs to be updated"}}`, ports.ProviderErrAuthError, true, false},
		{"bad validation", 400, `{"meta":{"status":1008,"message":"Bad Request, Validation Data Error"}}`, ports.ProviderErrInvalidRecipient, true, false},
		{"cannot send link", 400, `{"meta":{"status":1014,"message":"This source number can not send link."}}`, ports.ProviderErrTemplateNotApproved, true, false},
		{"credit insufficient", 402, `{"meta":{"status":1006,"message":"Credit is not enough"}}`, ports.ProviderErrInsufficientCredit, true, false},
		{"reseller credit insufficient", 402, `{"meta":{"status":1005,"message":"Reseller Credit is not enough"}}`, ports.ProviderErrInsufficientCredit, true, false},
		{"promo quiet hours", 403, `{"meta":{"status":1013,"message":"promotional SMS messages is not permitted during this time period"}}`, ports.ProviderErrProviderUnavailable, true, false},
		{"source inactive", 406, `{"meta":{"status":1002,"message":"Source number is not active"}}`, ports.ProviderErrProviderUnavailable, true, false},
		{"destination invalid", 406, `{"meta":{"status":1010,"message":"Destination list is not valid."}}`, ports.ProviderErrInvalidRecipient, true, false},
		{"daily limit", 412, `{"meta":{"status":1009,"message":"Your webservice credit for this day is not enough."}}`, ports.ProviderErrRateLimited, true, false},
		{"rate limit 429", 429, `{"meta":{"status":429,"message":"Request limit reached."}}`, ports.ProviderErrRateLimited, true, false},
		{"internal 500/1004 ambiguous", 500, `{"meta":{"status":1004,"message":"Internal Server Error"}}`, ports.ProviderErrProviderUnavailable, false, true},
	}

	adapter, _ := New(Config{BaseURL: "https://example.invalid", ResolveCreds: testCredsResolver})

	for _, tc := range errorCases {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(tc.httpStatus)
				_, _ = w.Write([]byte(tc.payload))
			}))
			defer srv.Close()

			a, _ := New(Config{BaseURL: srv.URL, ResolveCreds: testCredsResolver})
			_, err := a.SendPatternOTP(context.Background(), ports.PatternOTPRequest{
				LocalID:        "loc-err",
				LineNumber:     "982100011",
				LineType:       ports.LineTypeServicePattern,
				CredentialsRef: "asanak-secret",
				RecipientE164:  "+989123456789",
				RenderedText:   "123456",
			})
			norm := a.NormalizeError(err)
			if norm.Class != tc.wantClass || norm.ConfirmedNotEnqueued != tc.wantNotEnq || norm.Ambiguous != tc.wantAmbig {
				t.Fatalf("NormalizeError(%v) = %+v, want class=%s notEnq=%v ambig=%v", err, norm, tc.wantClass, tc.wantNotEnq, tc.wantAmbig)
			}
		})
	}

	// Read timeout > bound -> TIMEOUT + Ambiguous: true
	slowSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		time.Sleep(120 * time.Millisecond)
		w.WriteHeader(http.StatusOK)
	}))
	defer slowSrv.Close()

	fastTimeoutAdapter, _ := New(Config{BaseURL: slowSrv.URL, Timeout: 25 * time.Millisecond, ResolveCreds: testCredsResolver})
	_, err := fastTimeoutAdapter.SendPatternOTP(context.Background(), ports.PatternOTPRequest{
		LocalID:        "loc-slow",
		LineNumber:     "982100011",
		LineType:       ports.LineTypeServicePattern,
		CredentialsRef: "asanak-secret",
		RecipientE164:  "+989123456789",
		RenderedText:   "123456",
	})
	normTimeout := adapter.NormalizeError(err)
	if normTimeout.Class != ports.ProviderErrTimeout || !normTimeout.Ambiguous || normTimeout.ConfirmedNotEnqueued {
		t.Fatalf("timeout expected TIMEOUT+Ambiguous, got %+v (err=%v)", normTimeout, err)
	}
}
