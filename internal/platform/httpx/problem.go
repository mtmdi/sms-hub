// Package httpx provides shared RFC 7807 ProblemDetails error serialization,
// OWASP security headers (NFR-SEC-005), and health/readiness HTTP helpers.
package httpx

import (
	"encoding/json"
	"net/http"
)

// ContentTypeProblemJSON is the canonical RFC 7807 media type from SPEC-03.
const ContentTypeProblemJSON = "application/problem+json; charset=utf-8"

// FieldError describes field-level validation failures attached to ProblemDetails.
type FieldError struct {
	Field   string `json:"field"`
	Message string `json:"message"`
}

// ProblemDetails matches the RFC 7807 schema defined in SPEC-03 and contracts/openapi.yaml.
type ProblemDetails struct {
	Type      string       `json:"type"`
	Title     string       `json:"title"`
	Status    int          `json:"status"`
	Detail    string       `json:"detail"`
	Instance  string       `json:"instance"`
	ErrorCode string       `json:"error_code"`
	TraceID   string       `json:"trace_id"`
	Errors    []FieldError `json:"errors,omitempty"`
}

// WriteProblem writes an RFC 7807 response with application/problem+json content type.
func WriteProblem(w http.ResponseWriter, r *http.Request, problem ProblemDetails) {
	if problem.Type == "" {
		problem.Type = "https://sms-hub.internal/errors/" + problem.ErrorCode
	}
	if problem.Instance == "" && r != nil {
		problem.Instance = r.URL.Path
	}
	if problem.Status == 0 {
		problem.Status = http.StatusInternalServerError
	}

	w.Header().Set("Content-Type", ContentTypeProblemJSON)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(problem.Status)
	_ = json.NewEncoder(w).Encode(problem)
}

// WriteJSON writes a JSON payload with safe security headers.
func WriteJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

// SecurityHeaders applies baseline API/Edge HTTP hardening headers per NFR-SEC-005.
func SecurityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Cache-Control", "no-store")
		next.ServeHTTP(w, r)
	})
}
