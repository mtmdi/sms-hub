// Package nationalcode implements Iranian National ID (Code Melli) normalization,
// DBeaver 8-9 digit zero left-padding, and Mod-11 checksum validation (SPEC-04E).
package nationalcode

import (
	"errors"
	"strings"
)

var (
	ErrInvalidNationalCodeFormat   = errors.New("invalid Iranian national code format")
	ErrInvalidNationalCodeLength   = errors.New("Iranian national code must be 8 to 10 digits")
	ErrRepeatedDigitsNationalCode  = errors.New("national code cannot consist of identical repeated digits")
	ErrInvalidNationalCodeChecksum = errors.New("invalid Iranian national code Mod-11 checksum")
)

// NormalizeAndValidate cleans digits/formatting, left-pads 8-9 digit numeric grid
// values with leading '0' to 10 digits, rejects repeated-digit sentinels, and verifies Mod-11.
func NormalizeAndValidate(raw string) (string, error) {
	digits, ok := extractDigits(raw)
	if !ok || digits == "" {
		return "", ErrInvalidNationalCodeFormat
	}
	if len(digits) < 8 || len(digits) > 10 {
		return "", ErrInvalidNationalCodeLength
	}
	if len(digits) < 10 {
		digits = strings.Repeat("0", 10-len(digits)) + digits
	}

	allSame := true
	for i := 1; i < 10; i++ {
		if digits[i] != digits[0] {
			allSame = false
			break
		}
	}
	if allSame {
		return "", ErrRepeatedDigitsNationalCode
	}

	sum := 0
	for i := 0; i < 9; i++ {
		sum += int(digits[i]-'0') * (10 - i)
	}
	rem := sum % 11
	expected := rem
	if rem >= 2 {
		expected = 11 - rem
	}
	if int(digits[9]-'0') != expected {
		return "", ErrInvalidNationalCodeChecksum
	}
	return digits, nil
}

func extractDigits(raw string) (string, bool) {
	var b strings.Builder
	b.Grow(len(raw))
	for _, r := range raw {
		switch {
		case r == '\ufeff' || r == '\u200c' || r == '\u200e' || r == '\u200f':
			continue
		case r >= '\u202a' && r <= '\u202e':
			continue
		case r == ' ' || r == '\t' || r == '-' || r == ',':
			continue
		case r >= '0' && r <= '9':
			b.WriteRune(r)
		case r >= '۰' && r <= '۹':
			b.WriteRune('0' + (r - '۰'))
		case r >= '٠' && r <= '٩':
			b.WriteRune('0' + (r - '٠'))
		default:
			return "", false
		}
	}
	return b.String(), true
}
