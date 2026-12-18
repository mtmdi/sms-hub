package phone

import (
	"encoding/json"
	"errors"
	"os"
	"regexp"
	"testing"
)

type vector struct {
	ID       string `json:"id"`
	Input    string `json:"input"`
	Expected string `json:"expected"`
	Error    string `json:"error"`
}

func TestNormalizeVectors(t *testing.T) {
	raw, err := os.ReadFile("testdata/vectors.json")
	if err != nil {
		t.Fatalf("read vectors.json: %v", err)
	}
	var vectors []vector
	if err := json.Unmarshal(raw, &vectors); err != nil {
		t.Fatalf("decode vectors.json: %v", err)
	}
	if len(vectors) < 14 {
		t.Fatalf("expected >= 14 vectors, got %d", len(vectors))
	}

	errByCode := map[string]error{
		"landline": ErrLandlineNotAllowed,
		"length":   ErrInvalidPhoneLength,
		"prefix":   ErrNonIranianPrefix,
		"format":   ErrInvalidPhoneFormat,
	}

	for _, tc := range vectors {
		t.Run(tc.ID, func(t *testing.T) {
			got, err := Normalize(tc.Input)
			if tc.Error == "" {
				if err != nil {
					t.Fatalf("Normalize(%q) unexpected error: %v", tc.Input, err)
				}
				if got != tc.Expected {
					t.Fatalf("Normalize(%q) = %q, want %q", tc.Input, got, tc.Expected)
				}
				return
			}
			wantErr := errByCode[tc.Error]
			if !errors.Is(err, wantErr) {
				t.Fatalf("Normalize(%q) error = %v, want %v", tc.Input, err, wantErr)
			}
		})
	}
}

func TestEdgeAndProviderHelpers(t *testing.T) {
	local, err := ToLocal09("+989123456789")
	if err != nil || local != "09123456789" {
		t.Fatalf("ToLocal09 unexpected result: %q, %v", local, err)
	}
	n989, err := To989("+989123456789")
	if err != nil || n989 != "989123456789" {
		t.Fatalf("To989 unexpected result: %q, %v", n989, err)
	}

	for _, bad := range []string{"09123456789", "+988123456789", "+98912345678a", "", "+"} {
		if _, err := ToLocal09(bad); !errors.Is(err, ErrInvalidPhoneFormat) {
			t.Fatalf("ToLocal09(%q) expected ErrInvalidPhoneFormat, got %v", bad, err)
		}
		if _, err := To989(bad); !errors.Is(err, ErrInvalidPhoneFormat) {
			t.Fatalf("To989(%q) expected ErrInvalidPhoneFormat, got %v", bad, err)
		}
	}

	for _, edge := range []struct {
		in      string
		wantErr error
	}{
		{"", ErrInvalidPhoneFormat},
		{"+", ErrInvalidPhoneFormat},
		{"+98", ErrInvalidPhoneLength},
		{"+989+123456789", ErrInvalidPhoneFormat},
		{"00447911123456", ErrNonIranianPrefix},
		{"+982188776655", ErrLandlineNotAllowed},
		{"0212345678", ErrLandlineNotAllowed},
		{"0912345678", ErrInvalidPhoneLength},
		{"+9891234567890", ErrInvalidPhoneLength},
		{"08123456789", ErrLandlineNotAllowed},
		{"912345678", ErrInvalidPhoneLength},
		{"1234567890", ErrLandlineNotAllowed},
		{"\ufeff\u2066\u2069", ErrInvalidPhoneFormat},
		{"0", ErrInvalidPhoneLength},
		{"12345", ErrInvalidPhoneLength},
		{"98912345678", ErrInvalidPhoneLength},
	} {
		if _, err := Normalize(edge.in); !errors.Is(err, edge.wantErr) {
			t.Fatalf("Normalize(%q) error = %v, want %v", edge.in, err, edge.wantErr)
		}
	}
}

func FuzzNormalizePhone(f *testing.F) {
	seeds := []string{
		"+989123456789",
		"09123456789",
		"9,120,001,234",
		"۰۹۱۲۳۴۵۶۷۸۹",
		"00989351112233",
		"02188776655",
		"+14155551234",
		"۹٬۱۲۰٬۰۰۱٬۲۳۴",
		"",
	}
	for _, s := range seeds {
		f.Add(s)
	}

	canonicalPattern := regexp.MustCompile(`^\+989[0-9]{9}$`)
	f.Fuzz(func(t *testing.T, raw string) {
		got, err := Normalize(raw)
		if err != nil {
			return
		}
		if !canonicalPattern.MatchString(got) {
			t.Fatalf("invalid canonical output %q for input %q", got, raw)
		}
		again, err := Normalize(got)
		if err != nil || again != got {
			t.Fatalf("Normalize not idempotent for %q -> %q (%v)", got, again, err)
		}
		if local, err := ToLocal09(got); err != nil || len(local) != 11 {
			t.Fatalf("ToLocal09 failed for %q: %q (%v)", got, local, err)
		}
		if n989, err := To989(got); err != nil || len(n989) != 12 {
			t.Fatalf("To989 failed for %q: %q (%v)", got, n989, err)
		}
	})
}
