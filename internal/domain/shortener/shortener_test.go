package shortener

import (
	"bytes"
	"errors"
	"net/url"
	"regexp"
	"strings"
	"testing"
)

func TestGenerateShortCodeAndOpaqueToken(t *testing.T) {
	base62Re := regexp.MustCompile(`^[0-9A-Za-z]+$`)
	for _, length := range []int{6, 7, 8} {
		code, err := GenerateShortCode(length)
		if err != nil {
			t.Fatalf("GenerateShortCode(%d) failed: %v", length, err)
		}
		if len(code) != length || !base62Re.MatchString(code) {
			t.Fatalf("unexpected short code %q for length %d", code, length)
		}
	}
	for _, badLen := range []int{0, 5, 9, -1} {
		if _, err := GenerateShortCode(badLen); !errors.Is(err, ErrInvalidShortCodeLength) {
			t.Fatalf("GenerateShortCode(%d) expected ErrInvalidShortCodeLength, got %v", badLen, err)
		}
	}

	// Verify rejection sampling skips biased byte values >= 248.
	biased := bytes.NewReader([]byte{255, 250, 248, 0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12})
	biasedCode, err := generateShortCodeWithReader(biased, 6)
	if err != nil || biasedCode != "012345" {
		t.Fatalf("expected biased skip yielding 012345, got (%q, %v)", biasedCode, err)
	}

	// Verify CSPRNG error propagation.
	if _, err := generateShortCodeWithReader(bytes.NewReader(nil), 6); err == nil {
		t.Fatal("expected EOF error on empty reader")
	}

	tokenRe := regexp.MustCompile(`^[A-Za-z0-9_-]{32}$`)
	tok1, err := GenerateOpaqueClickToken()
	if err != nil || !tokenRe.MatchString(tok1) {
		t.Fatalf("unexpected opaque token %q (%v)", tok1, err)
	}
	tok2, _ := GenerateOpaqueClickToken()
	if tok1 == tok2 {
		t.Fatal("CSPRNG generated duplicate opaque click tokens")
	}
	if _, err := generateOpaqueTokenWithReader(bytes.NewReader(nil)); err == nil {
		t.Fatal("expected EOF error on empty token reader")
	}
}

func TestValidateDestinationURL(t *testing.T) {
	validCases := []string{
		"https://shop.example.ir/promo",
		"http://cdn.example.ir/landing?campaign=norooz",
		"https://93.184.216.34/offer",
	}
	for _, raw := range validCases {
		u, err := ValidateDestinationURL(raw)
		if err != nil || u == nil {
			t.Fatalf("ValidateDestinationURL(%q) unexpected error: %v", raw, err)
		}
	}

	badCases := []struct {
		raw  string
		want error
	}{
		{"", ErrInvalidDestinationURL},
		{"https://user:pass@example.ir/p", ErrInvalidDestinationURL},
		{"://bad-url", ErrInvalidDestinationURL},
		{"https:///nohost", ErrInvalidDestinationURL},
		{"javascript:alert(1)", ErrDisallowedURLScheme},
		{"data:text/html,hi", ErrDisallowedURLScheme},
		{"file:///etc/passwd", ErrDisallowedURLScheme},
		{"https://localhost/admin", ErrDisallowedSSRFTarget},
		{"https://sub.localhost/x", ErrDisallowedSSRFTarget},
		{"https://127.0.0.1/metrics", ErrDisallowedSSRFTarget},
		{"http://10.0.0.5/internal", ErrDisallowedSSRFTarget},
		{"http://172.16.10.2/internal", ErrDisallowedSSRFTarget},
		{"http://192.168.1.27:5432/", ErrDisallowedSSRFTarget},
		{"http://169.254.169.254/latest/meta-data/", ErrDisallowedSSRFTarget},
		{"http://[::1]/local", ErrDisallowedSSRFTarget},
		{"http://[fc00::1]/ula", ErrDisallowedSSRFTarget},
		{"http://[fe80::1]/ll", ErrDisallowedSSRFTarget},
		{"http://[::ffff:127.0.0.1]/v4mapped", ErrDisallowedSSRFTarget},
		{"http://0.0.0.0/", ErrDisallowedSSRFTarget},
	}
	for _, tc := range badCases {
		if _, err := ValidateDestinationURL(tc.raw); !errors.Is(err, tc.want) {
			t.Fatalf("ValidateDestinationURL(%q) error = %v, want %v", tc.raw, err, tc.want)
		}
	}
}

func TestBuildRedirectURLAndAllowlistAndPII(t *testing.T) {
	allow := map[string]struct{}{
		"shop.example.ir": {},
	}
	dest, err := ValidateDestinationURL("https://shop.example.ir/norooz?ref=sms")
	if err != nil {
		t.Fatalf("unexpected parse err: %v", err)
	}
	tok, _ := GenerateOpaqueClickToken()

	out, err := BuildRedirectURL(dest, map[string]string{
		"utm_source":   "sms-hub",
		"utm_campaign": "cmp-1405",
		" ":            "ignored",
	}, true, tok, allow)
	if err != nil {
		t.Fatalf("BuildRedirectURL failed: %v", err)
	}
	if !strings.Contains(out, "sms_cid="+tok) || !strings.Contains(out, "utm_campaign=cmp-1405") {
		t.Fatalf("unexpected built URL: %s", out)
	}

	// Non-allowlisted host cannot receive sms_cid even when flag=true
	other, _ := ValidateDestinationURL("https://other-vendor.ir/deal")
	if _, err := BuildRedirectURL(other, nil, true, tok, allow); !errors.Is(err, ErrDomainNotAllowlistedForClickToken) {
		t.Fatalf("expected ErrDomainNotAllowlistedForClickToken, got %v", err)
	}
	// Plain http allowlisted host disallowed for opaque click token
	httpDest, _ := ValidateDestinationURL("http://shop.example.ir/deal")
	if _, err := BuildRedirectURL(httpDest, nil, true, tok, allow); !errors.Is(err, ErrDomainNotAllowlistedForClickToken) {
		t.Fatalf("http scheme expected ErrDomainNotAllowlistedForClickToken, got %v", err)
	}
	// Invalid opaque token format rejected
	if _, err := BuildRedirectURL(dest, nil, true, "short", allow); !errors.Is(err, ErrInvalidOpaqueClickToken) {
		t.Fatalf("expected ErrInvalidOpaqueClickToken, got %v", err)
	}
	// Raw PII in UTMs or destination query rejected
	if _, err := BuildRedirectURL(dest, map[string]string{"phone": "+989123456789"}, false, "", allow); !errors.Is(err, ErrPIIInRedirectURL) {
		t.Fatalf("expected ErrPIIInRedirectURL for UTM phone, got %v", err)
	}
	piiQueryDest, _ := ValidateDestinationURL("https://shop.example.ir/p?contact_id=123")
	if _, err := BuildRedirectURL(piiQueryDest, nil, false, "", allow); !errors.Is(err, ErrPIIInRedirectURL) {
		t.Fatalf("expected ErrPIIInRedirectURL for query contact_id, got %v", err)
	}
	if _, err := BuildRedirectURL(&url.URL{}, nil, false, "", allow); !errors.Is(err, ErrInvalidDestinationURL) {
		t.Fatalf("expected ErrInvalidDestinationURL for empty host, got %v", err)
	}
}
