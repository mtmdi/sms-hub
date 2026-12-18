// Package shortener implements CSPRNG Base62 short codes, 192-bit Base64url opaque click
// tokens, SSRF/open-redirect URL validation, and PII-safe First-Party Matomo redirect
// URL construction (SPEC-04D, FR-LNK-001, FR-LNK-002, API-OQ-01, INV-004).
package shortener

import (
	"crypto/rand"
	"encoding/base64"
	"errors"
	"io"
	"net/netip"
	"net/url"
	"regexp"
	"sort"
	"strings"
)

const (
	base62Alphabet = "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz"
	maxURLLength   = 2048
)

var (
	ErrInvalidShortCodeLength            = errors.New("short code length must be between 6 and 8")
	ErrInvalidDestinationURL             = errors.New("invalid destination URL")
	ErrDisallowedURLScheme               = errors.New("destination URL scheme must be http or https")
	ErrDisallowedSSRFTarget              = errors.New("destination URL host resolves to blocked loopback or private range")
	ErrDomainNotAllowlistedForClickToken = errors.New("destination domain is not allowlisted for opaque click token")
	ErrInvalidOpaqueClickToken           = errors.New("opaque click token must be 32 unpadded Base64url characters")
	ErrPIIInRedirectURL                  = errors.New("PII parameter keys are forbidden in redirect URLs")
)

var (
	opaqueTokenPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{32}$`)
	forbiddenPIIKeys   = map[string]struct{}{
		"phone":          {},
		"phone_e164":     {},
		"mobile":         {},
		"contact_id":     {},
		"national_code":  {},
		"email":          {},
		"full_name":      {},
		"first_name":     {},
		"last_name":      {},
	}
)

// GenerateShortCode produces a cryptographically random, non-sequential Base62 code
// with length in [6, 8], using rejection sampling to avoid modulo bias.
func GenerateShortCode(length int) (string, error) {
	if length < 6 || length > 8 {
		return "", ErrInvalidShortCodeLength
	}
	return generateShortCodeWithReader(rand.Reader, length)
}

func generateShortCodeWithReader(r io.Reader, length int) (string, error) {
	const maxUnbiased = 256 - (256 % len(base62Alphabet)) // 248
	out := make([]byte, 0, length)
	buf := make([]byte, 16)

	for len(out) < length {
		if _, err := io.ReadFull(r, buf); err != nil {
			return "", err
		}
		for _, b := range buf {
			if int(b) >= maxUnbiased {
				continue
			}
			out = append(out, base62Alphabet[int(b)%len(base62Alphabet)])
			if len(out) == length {
				break
			}
		}
	}
	return string(out), nil
}

// GenerateOpaqueClickToken produces a 24-byte (192-bit) CSPRNG token encoded with
// unpadded Base64url (strictly 32 chars matching ^[A-Za-z0-9_-]{32}$).
func GenerateOpaqueClickToken() (string, error) {
	return generateOpaqueTokenWithReader(rand.Reader)
}

func generateOpaqueTokenWithReader(r io.Reader) (string, error) {
	buf := make([]byte, 24)
	if _, err := io.ReadFull(r, buf); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(buf), nil
}

// ValidateDestinationURL enforces http/https scheme, absent credentials, valid host,
// and blocks loopback, link-local, private, and unspecified SSRF IP targets.
func ValidateDestinationURL(rawURL string) (*url.URL, error) {
	trimmed := strings.TrimSpace(rawURL)
	if trimmed == "" || len(trimmed) > maxURLLength {
		return nil, ErrInvalidDestinationURL
	}
	u, err := url.Parse(trimmed)
	if err != nil {
		return nil, ErrInvalidDestinationURL
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "http" && scheme != "https" {
		return nil, ErrDisallowedURLScheme
	}
	if u.User != nil {
		return nil, ErrInvalidDestinationURL
	}
	host := strings.ToLower(strings.TrimSuffix(u.Hostname(), "."))
	if host == "" {
		return nil, ErrInvalidDestinationURL
	}
	if host == "localhost" || strings.HasSuffix(host, ".localhost") || strings.HasSuffix(host, ".local") || strings.HasSuffix(host, ".internal") {
		return nil, ErrDisallowedSSRFTarget
	}
	if addr, err := netip.ParseAddr(host); err == nil {
		unmapped := addr.Unmap()
		if unmapped.IsLoopback() || unmapped.IsPrivate() || unmapped.IsLinkLocalUnicast() || unmapped.IsLinkLocalMulticast() || unmapped.IsUnspecified() || unmapped.IsMulticast() {
			return nil, ErrDisallowedSSRFTarget
		}
	}
	u.Scheme = scheme
	return u, nil
}

// BuildRedirectURL merges PII-free UTMs and (only when allowlisted on HTTPS) appends
// the opaque sms_cid click token without exposing any contact PII.
func BuildRedirectURL(
	dest *url.URL,
	utms map[string]string,
	attachOpaqueToken bool,
	opaqueToken string,
	allowlistedHosts map[string]struct{},
) (string, error) {
	if dest == nil || dest.Hostname() == "" {
		return "", ErrInvalidDestinationURL
	}
	cloned := *dest
	q := cloned.Query()

	for key := range q {
		if isForbiddenPIIKey(key) {
			return "", ErrPIIInRedirectURL
		}
	}

	keys := make([]string, 0, len(utms))
	for k := range utms {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		cleanKey := strings.TrimSpace(k)
		if cleanKey == "" {
			continue
		}
		if isForbiddenPIIKey(cleanKey) {
			return "", ErrPIIInRedirectURL
		}
		q.Set(cleanKey, utms[k])
	}

	if attachOpaqueToken {
		if strings.ToLower(cloned.Scheme) != "https" {
			return "", ErrDomainNotAllowlistedForClickToken
		}
		host := strings.ToLower(strings.TrimSuffix(cloned.Hostname(), "."))
		if _, ok := allowlistedHosts[host]; !ok {
			return "", ErrDomainNotAllowlistedForClickToken
		}
		if !opaqueTokenPattern.MatchString(opaqueToken) {
			return "", ErrInvalidOpaqueClickToken
		}
		q.Set("sms_cid", opaqueToken)
	}

	cloned.RawQuery = q.Encode()
	return cloned.String(), nil
}

func isForbiddenPIIKey(key string) bool {
	_, forbidden := forbiddenPIIKeys[strings.ToLower(strings.TrimSpace(key))]
	return forbidden
}
