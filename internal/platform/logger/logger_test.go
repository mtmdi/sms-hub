package logger

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"strings"
	"testing"
)

func TestLoggerRedactsPIIAndSecrets(t *testing.T) {
	var buf bytes.Buffer
	log := New(&buf, "worker-otp", "otp-plane", slog.LevelInfo)

	log.Info("otp dispatch",
		slog.String("trace_id", "tr-123"),
		slog.String("request_id", "req-456"),
		slog.String("actor_id", "app-01"),
		slog.String("error_code", ""),
		slog.String("recipient", "+989123456789"),
		slog.String("otp_code", "948271"),
		slog.String("api_key", "sk_live_secret_xyz"),
		slog.String("authorization", "Bearer super-secret-jwt"),
		slog.String("note", "local number 09121112233 processed"),
	)

	raw := buf.String()
	for _, forbidden := range []string{"9123456789", "09121112233", "948271", "sk_live_secret_xyz", "super-secret-jwt"} {
		if strings.Contains(raw, forbidden) {
			t.Fatalf("sensitive string %q leaked into log output: %s", forbidden, raw)
		}
	}

	var parsed map[string]any
	if err := json.Unmarshal(buf.Bytes(), &parsed); err != nil {
		t.Fatalf("log line is not valid JSON: %v", err)
	}
	for _, requiredKey := range []string{"timestamp", "level", "service", "plane", "trace_id", "request_id", "actor_id", "error_code"} {
		if _, ok := parsed[requiredKey]; !ok {
			t.Fatalf("missing SPEC-05 log field %q in %s", requiredKey, raw)
		}
	}
	if parsed["recipient"] != "+989***6789" {
		t.Fatalf("unexpected masked recipient: %v", parsed["recipient"])
	}
	if parsed["otp_code"] != "[REDACTED]" || parsed["api_key"] != "[REDACTED]" || parsed["authorization"] != "[REDACTED]" {
		t.Fatalf("expected [REDACTED] for sensitive fields, got %v", parsed)
	}
}
