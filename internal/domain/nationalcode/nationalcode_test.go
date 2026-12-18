package nationalcode

import (
	"encoding/json"
	"errors"
	"os"
	"testing"
)

type vector struct {
	ID       string `json:"id"`
	Input    string `json:"input"`
	Expected string `json:"expected"`
	Error    string `json:"error"`
}

func TestNormalizeAndValidateVectors(t *testing.T) {
	raw, err := os.ReadFile("testdata/vectors.json")
	if err != nil {
		t.Fatalf("read vectors.json: %v", err)
	}
	var vectors []vector
	if err := json.Unmarshal(raw, &vectors); err != nil {
		t.Fatalf("decode vectors.json: %v", err)
	}

	errMap := map[string]error{
		"format":   ErrInvalidNationalCodeFormat,
		"length":   ErrInvalidNationalCodeLength,
		"repeated": ErrRepeatedDigitsNationalCode,
		"checksum": ErrInvalidNationalCodeChecksum,
	}

	for _, tc := range vectors {
		t.Run(tc.ID, func(t *testing.T) {
			got, err := NormalizeAndValidate(tc.Input)
			if tc.Error == "" {
				if err != nil || got != tc.Expected {
					t.Fatalf("NormalizeAndValidate(%q) = (%q, %v), want (%q, nil)", tc.Input, got, err, tc.Expected)
				}
				return
			}
			want := errMap[tc.Error]
			if !errors.Is(err, want) {
				t.Fatalf("NormalizeAndValidate(%q) error = %v, want %v", tc.Input, err, want)
			}
		})
	}
}

func TestInvisibleAndEmptyInputs(t *testing.T) {
	got, err := NormalizeAndValidate("\ufeff\u200f ٠٤٩٩٣٧٠٨٩٩ \u202c")
	if err != nil || got != "0499370899" {
		t.Fatalf("expected 0499370899, got (%q, %v)", got, err)
	}
	if _, err := NormalizeAndValidate(""); !errors.Is(err, ErrInvalidNationalCodeFormat) {
		t.Fatalf("empty input expected format error, got %v", err)
	}
	if _, err := NormalizeAndValidate("0000000019"); err != nil {
		t.Fatalf("expected rem<2 case 0000000019 valid, got %v", err)
	}
}
