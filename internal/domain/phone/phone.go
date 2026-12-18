// Package phone implements canonical Iranian mobile normalization (+989XXXXXXXXX)
// and provider adapter boundary formatters (SPEC-04A, SPEC-04E, INV-002).
package phone

import (
	"errors"
	"strings"
)

var (
	ErrLandlineNotAllowed = errors.New("landline phone numbers are not permitted")
	ErrInvalidPhoneLength = errors.New("invalid Iranian mobile phone length")
	ErrNonIranianPrefix   = errors.New("non-Iranian country code prefix")
	ErrInvalidPhoneFormat = errors.New("invalid phone format")
)

// Normalize converts raw Iranian mobile inputs (+989..., 00989..., 989..., 09...,
// or 10-digit 9...) containing Persian/Arabic digits or whitelisted ASCII commas
// into canonical E.164 +989XXXXXXXXX.
func Normalize(raw string) (string, error) {
	cleaned, ok := stripAndMapDigits(raw)
	if !ok || cleaned == "" {
		return "", ErrInvalidPhoneFormat
	}

	hasPlus := false
	if strings.HasPrefix(cleaned, "+") {
		hasPlus = true
		cleaned = cleaned[1:]
		if cleaned == "" {
			return "", ErrInvalidPhoneFormat
		}
		// Reject malformed "+0..." sequences such as "+09123456789".
		if strings.HasPrefix(cleaned, "0") {
			return "", ErrInvalidPhoneFormat
		}
	}

	if strings.Contains(cleaned, "+") {
		return "", ErrInvalidPhoneFormat
	}
	for i := 0; i < len(cleaned); i++ {
		if cleaned[i] < '0' || cleaned[i] > '9' {
			return "", ErrInvalidPhoneFormat
		}
	}

	var national string
	switch {
	case hasPlus:
		if !strings.HasPrefix(cleaned, "98") {
			return "", ErrNonIranianPrefix
		}
		national = cleaned[2:]
	case strings.HasPrefix(cleaned, "00"):
		if !strings.HasPrefix(cleaned, "0098") {
			return "", ErrNonIranianPrefix
		}
		national = cleaned[4:]
	case strings.HasPrefix(cleaned, "98") && len(cleaned) >= 11:
		national = cleaned[2:]
	case strings.HasPrefix(cleaned, "0"):
		national = cleaned[1:]
	default:
		national = cleaned
	}

	if national == "" {
		return "", ErrInvalidPhoneLength
	}

	// Reject explicit Iranian fixed-line area prefixes (national first digit 1..8)
	// when length matches an Iranian geographic subscriber number (8..10 digits).
	if national[0] >= '1' && national[0] <= '8' && len(national) >= 9 && len(national) <= 10 {
		return "", ErrLandlineNotAllowed
	}

	if national[0] != '9' {
		if len(national) == 10 {
			return "", ErrLandlineNotAllowed
		}
		return "", ErrInvalidPhoneLength
	}

	if len(national) != 10 {
		return "", ErrInvalidPhoneLength
	}

	return "+98" + national, nil
}

// ToLocal09 converts canonical +989XXXXXXXXX into provider-facing 09XXXXXXXXX.
func ToLocal09(canonical string) (string, error) {
	if !isCanonical(canonical) {
		return "", ErrInvalidPhoneFormat
	}
	return "0" + canonical[3:], nil
}

// To989 converts canonical +989XXXXXXXXX into provider-facing 989XXXXXXXXX.
func To989(canonical string) (string, error) {
	if !isCanonical(canonical) {
		return "", ErrInvalidPhoneFormat
	}
	return canonical[1:], nil
}

func isCanonical(s string) bool {
	if len(s) != 13 || !strings.HasPrefix(s, "+989") {
		return false
	}
	for i := 4; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

func stripAndMapDigits(raw string) (string, bool) {
	var b strings.Builder
	b.Grow(len(raw))
	for _, r := range raw {
		switch {
		case r == '\ufeff' || r == '\u200c' || r == '\u200e' || r == '\u200f':
			continue
		case r >= '\u202a' && r <= '\u202e':
			continue
		case r >= '\u2066' && r <= '\u2069':
			continue
		case r == ' ' || r == '\t' || r == '\n' || r == '\r' || r == '-' || r == '.' || r == '(' || r == ')' || r == ',':
			continue
		case r >= '0' && r <= '9':
			b.WriteRune(r)
		case r >= '۰' && r <= '۹':
			b.WriteRune('0' + (r - '۰'))
		case r >= '٠' && r <= '٩':
			b.WriteRune('0' + (r - '٠'))
		case r == '+':
			b.WriteRune(r)
		default:
			// Reject non-whitelisted separators such as Arabic thousands separator U+066C.
			return "", false
		}
	}
	return b.String(), true
}
