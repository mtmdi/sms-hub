package httpx

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"strings"
	"time"
)

// StrongETag computes a deterministic RFC 9110 strong entity tag.
func StrongETag(id string, updatedAt time.Time) string {
	sum := sha256.Sum256([]byte(fmt.Sprintf("%s:%d", id, updatedAt.UTC().UnixNano())))
	return fmt.Sprintf(`"%s"`, hex.EncodeToString(sum[:16]))
}

// RequireIfMatch enforces strong ETag preconditions per SPEC-03 (428 missing / 412 mismatch).
func RequireIfMatch(w http.ResponseWriter, r *http.Request, currentETag, traceID string) bool {
	ifMatch := strings.TrimSpace(r.Header.Get("If-Match"))
	if ifMatch == "" {
		WriteProblem(w, r, ProblemDetails{
			Type:      "urn:crm:problem:sys:007",
			Title:     "Precondition Required",
			Status:    http.StatusPreconditionRequired,
			Detail:    "If-Match header is required",
			ErrorCode: "ERR-SYS-007",
			TraceID:   traceID,
		})
		return false
	}
	if strings.HasPrefix(ifMatch, "W/") || ifMatch == "*" || ifMatch != currentETag {
		WriteProblem(w, r, ProblemDetails{
			Type:      "urn:crm:problem:sys:004",
			Title:     "Precondition Failed",
			Status:    http.StatusPreconditionFailed,
			Detail:    "resource ETag does not match If-Match precondition",
			ErrorCode: "ERR-SYS-004",
			TraceID:   traceID,
		})
		return false
	}
	return true
}

// IsUUID validates standard 36-char RFC 4122/9562 UUID syntax without extra dependencies.
func IsUUID(s string) bool {
	if len(s) != 36 {
		return false
	}
	for i := 0; i < 36; i++ {
		if i == 8 || i == 13 || i == 18 || i == 23 {
			if s[i] != '-' {
				return false
			}
			continue
		}
		c := s[i]
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')) {
			return false
		}
	}
	return true
}
