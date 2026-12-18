package httpx

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestStrongETagAndRequireIfMatch(t *testing.T) {
	ts := time.Date(2026, 12, 18, 10, 0, 0, 0, time.UTC)
	tag := StrongETag("app-1", ts)
	if len(tag) < 10 || tag[0] != '"' {
		t.Fatalf("expected quoted strong ETag, got %q", tag)
	}

	// Missing If-Match -> 428
	reqMissing := httptest.NewRequest(http.MethodPatch, "/api/v1/otp/client-apps/app-1", nil)
	recMissing := httptest.NewRecorder()
	if RequireIfMatch(recMissing, reqMissing, tag, "tr-1") {
		t.Fatal("expected false on missing If-Match")
	}
	if recMissing.Code != http.StatusPreconditionRequired {
		t.Fatalf("expected 428, got %d", recMissing.Code)
	}

	// Mismatched or weak ETag -> 412
	for _, headerVal := range []string{`"stale"`, `W/` + tag, `*`} {
		reqBad := httptest.NewRequest(http.MethodPatch, "/api/v1/otp/client-apps/app-1", nil)
		reqBad.Header.Set("If-Match", headerVal)
		recBad := httptest.NewRecorder()
		if RequireIfMatch(recBad, reqBad, tag, "tr-2") {
			t.Fatalf("expected false for %q", headerVal)
		}
		if recBad.Code != http.StatusPreconditionFailed {
			t.Fatalf("expected 412 for %q, got %d", headerVal, recBad.Code)
		}
	}

	// Matching strong ETag -> true
	reqOK := httptest.NewRequest(http.MethodPatch, "/api/v1/otp/client-apps/app-1", nil)
	reqOK.Header.Set("If-Match", tag)
	recOK := httptest.NewRecorder()
	if !RequireIfMatch(recOK, reqOK, tag, "tr-3") {
		t.Fatal("expected true for matching strong ETag")
	}

	if !IsUUID("01941234-5678-7abc-8def-0123456789ab") || IsUUID("not-a-uuid") {
		t.Fatal("unexpected IsUUID behavior")
	}
}
