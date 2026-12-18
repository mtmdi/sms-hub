// Package logger provides structured JSON logging conforming to SPEC-05 (NFR-OBS-001)
// with automatic PII phone masking and credential/OTP secret redaction.
package logger

import (
	"io"
	"log/slog"
	"os"
	"regexp"
	"strings"
)

var (
	iranE164Pattern  = regexp.MustCompile(`\+989\d{5}(\d{4})`)
	iranLocalPattern = regexp.MustCompile(`\b09\d{5}(\d{4})\b`)
)

// New constructs a JSON slog.Logger with service/plane base fields and PII redaction.
func New(out io.Writer, service, plane string, level slog.Level) *slog.Logger {
	if out == nil {
		out = os.Stdout
	}
	handler := slog.NewJSONHandler(out, &slog.HandlerOptions{
		Level: level,
		ReplaceAttr: func(_ []string, a slog.Attr) slog.Attr {
			if a.Key == slog.TimeKey {
				a.Key = "timestamp"
				return a
			}
			if a.Key == slog.LevelKey {
				return slog.String("level", strings.ToLower(a.Value.String()))
			}
			return sanitizeAttr(a)
		},
	})
	return slog.New(handler).With(
		slog.String("service", service),
		slog.String("plane", plane),
	)
}

// MaskPhone masks Iranian mobile numbers while preserving operator visibility and last 4 digits.
func MaskPhone(input string) string {
	masked := iranE164Pattern.ReplaceAllString(input, "+989***$1")
	masked = iranLocalPattern.ReplaceAllString(masked, "09***$1")
	return masked
}

func sanitizeAttr(a slog.Attr) slog.Attr {
	keyLower := strings.ToLower(a.Key)
	if isSensitiveKey(keyLower) {
		return slog.String(a.Key, "[REDACTED]")
	}
	switch a.Value.Kind() {
	case slog.KindString:
		return slog.String(a.Key, MaskPhone(a.Value.String()))
	case slog.KindGroup:
		group := a.Value.Group()
		cleaned := make([]slog.Attr, len(group))
		for i, item := range group {
			cleaned[i] = sanitizeAttr(item)
		}
		return slog.Attr{Key: a.Key, Value: slog.GroupValue(cleaned...)}
	default:
		return a
	}
}

func isSensitiveKey(key string) bool {
	sensitive := []string{
		"otp_code",
		"otp",
		"token",
		"api_key",
		"authorization",
		"password",
		"secret",
		"credentials_ref",
		"dsn",
	}
	for _, needle := range sensitive {
		if key == needle || strings.Contains(key, needle) {
			return true
		}
	}
	return false
}
