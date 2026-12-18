package httpx

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestWriteProblemFormatsRFC7807(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "/api/v1/otp/send", nil)
	rec := httptest.NewRecorder()

	WriteProblem(rec, req, ProblemDetails{
		Title:     "Validation Error",
		Status:    http.StatusUnprocessableEntity,
		Detail:    "recipient_phone must match +989XXXXXXXXX",
		ErrorCode: "ERR-OTP-001",
		TraceID:   "tr-abc-123",
		Errors: []FieldError{
			{Field: "recipient_phone", Message: "invalid Iranian mobile prefix"},
		},
	})

	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422, got %d", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "application/problem+json") {
		t.Fatalf("unexpected content-type: %q", ct)
	}
	if rec.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Fatal("missing nosniff header")
	}

	var decoded ProblemDetails
	if err := json.Unmarshal(rec.Body.Bytes(), &decoded); err != nil {
		t.Fatalf("invalid JSON body: %v", err)
	}
	if decoded.ErrorCode != "ERR-OTP-001" || decoded.Instance != "/api/v1/otp/send" || len(decoded.Errors) != 1 {
		t.Fatalf("unexpected decoded ProblemDetails: %+v", decoded)
	}
}
