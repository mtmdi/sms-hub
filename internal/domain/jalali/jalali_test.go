package jalali

import (
	"encoding/json"
	"errors"
	"os"
	"testing"
	"time"
)

type vector struct {
	ID        string `json:"id"`
	Input     string `json:"input"`
	ISODate   string `json:"iso_date"`
	BirthYear int    `json:"birth_year"`
	Error     string `json:"error"`
}

func TestParseBirthDateVectors(t *testing.T) {
	raw, err := os.ReadFile("testdata/vectors.json")
	if err != nil {
		t.Fatalf("read vectors.json: %v", err)
	}
	var vectors []vector
	if err := json.Unmarshal(raw, &vectors); err != nil {
		t.Fatalf("decode vectors.json: %v", err)
	}

	now := time.Date(2026, 12, 18, 12, 0, 0, 0, TehranLocation())
	errMap := map[string]error{
		"invalid": ErrInvalidJalaliDate,
		"future":  ErrFutureBirthDate,
	}

	for _, tc := range vectors {
		t.Run(tc.ID, func(t *testing.T) {
			res, err := ParseBirthDate(tc.Input, now)
			if tc.Error == "" {
				if err != nil {
					t.Fatalf("ParseBirthDate(%q) unexpected error: %v", tc.Input, err)
				}
				if res.ISODate != tc.ISODate || res.BirthYear != tc.BirthYear {
					t.Fatalf("ParseBirthDate(%q) = %+v, want ISO=%s Year=%d", tc.Input, res, tc.ISODate, tc.BirthYear)
				}
				return
			}
			want := errMap[tc.Error]
			if !errors.Is(err, want) {
				t.Fatalf("ParseBirthDate(%q) error = %v, want %v", tc.Input, err, want)
			}
		})
	}
}

func TestComputeAgeTehranBoundaryAndLeap(t *testing.T) {
	birth := time.Date(1991, 8, 12, 0, 0, 0, 0, time.UTC)

	beforeMidnightTehran := time.Date(2026, 8, 11, 20, 29, 59, 0, time.UTC)
	if got := ComputeAge(birth, beforeMidnightTehran); got != 34 {
		t.Fatalf("before Tehran birthday midnight expected 34, got %d", got)
	}

	afterMidnightTehran := time.Date(2026, 8, 11, 20, 30, 1, 0, time.UTC)
	if got := ComputeAge(birth, afterMidnightTehran); got != 35 {
		t.Fatalf("after Tehran birthday midnight expected 35, got %d", got)
	}

	if got := ComputeAge(time.Date(2030, 1, 1, 0, 0, 0, 0, time.UTC), afterMidnightTehran); got != 0 {
		t.Fatalf("future birth date age should clamp to 0, got %d", got)
	}

	if IsLeapJalaliYear(0) || IsLeapJalaliYear(1400) || IsLeapJalaliYear(1404) {
		t.Fatal("non-leap Jalali years flagged true")
	}
	if !IsLeapJalaliYear(1370) || !IsLeapJalaliYear(1399) || !IsLeapJalaliYear(1403) {
		t.Fatal("leap Jalali years flagged false")
	}
	if DaysInJalaliMonth(1403, 13) != 0 {
		t.Fatal("invalid month 13 should return 0 days")
	}

	now := time.Date(2026, 8, 12, 10, 0, 0, 0, TehranLocation())
	y, recordedAt, err := BirthYearFromSuppliedAge(35, now)
	if err != nil || y != 1991 || recordedAt.Location() != time.UTC {
		t.Fatalf("unexpected BirthYearFromSuppliedAge: (%d, %v, %v)", y, recordedAt, err)
	}
	if _, _, err := BirthYearFromSuppliedAge(-1, now); !errors.Is(err, ErrInvalidAge) {
		t.Fatalf("negative age expected ErrInvalidAge, got %v", err)
	}
	if _, err := ParseBirthDate("\ufeff ٠٤٠٠٠١٠١ ", now); err == nil {
		t.Fatal("year 0400 out of range should fail")
	}
	if _, err := ParseBirthDate("1370/01/ab", now); !errors.Is(err, ErrInvalidJalaliDate) {
		t.Fatalf("non-digit date expected ErrInvalidJalaliDate, got %v", err)
	}
}
