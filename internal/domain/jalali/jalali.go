// Package jalali implements exact 33-year cycle Iranian Solar Hijri (Jalali)
// calendar conversion, birth-date parsing, and Asia/Tehran dynamic age computation
// (SPEC-04A, SPEC-04E).
package jalali

import (
	"errors"
	"fmt"
	"strings"
	"time"
)

var (
	ErrInvalidJalaliDate = errors.New("invalid Jalali date")
	ErrFutureBirthDate   = errors.New("birth date cannot be in the future")
	ErrInvalidAge        = errors.New("supplied age out of valid range")
)

var tehranLoc = loadTehranLocation()

// TehranLocation returns the Asia/Tehran time.Location (falling back to fixed UTC+03:30).
func TehranLocation() *time.Location {
	return tehranLoc
}

func loadTehranLocation() *time.Location {
	if loc, err := time.LoadLocation("Asia/Tehran"); err == nil {
		return loc
	}
	return time.FixedZone("Asia/Tehran", 3*3600+30*60)
}

// BirthDateResult represents a parsed and normalized Jalali birth date.
type BirthDateResult struct {
	GregorianDate   time.Time
	ISODate         string
	BirthYear       int
	JalaliFormatted string
}

// IsLeapJalaliYear implements the canonical 33-year Iranian astronomical leap cycle.
func IsLeapJalaliYear(year int) bool {
	if year <= 0 {
		return false
	}
	switch year % 33 {
	case 1, 5, 9, 13, 17, 22, 26, 30:
		return true
	default:
		return false
	}
}

// DaysInJalaliMonth returns the number of days in the given Jalali year and 1-based month.
func DaysInJalaliMonth(year, month int) int {
	switch {
	case month >= 1 && month <= 6:
		return 31
	case month >= 7 && month <= 11:
		return 30
	case month == 12:
		if IsLeapJalaliYear(year) {
			return 30
		}
		return 29
	default:
		return 0
	}
}

// ParseBirthDate parses raw Jalali YYYYMMDD / YYYY/MM/DD / YYYY-MM-DD (including Persian/Arabic
// digits and ASCII commas from DBeaver exports) and validates against the Asia/Tehran calendar date at now.
func ParseBirthDate(raw string, now time.Time) (BirthDateResult, error) {
	digits, ok := normalizeDateInput(raw)
	if !ok || len(digits) != 8 {
		return BirthDateResult{}, ErrInvalidJalaliDate
	}

	jy := parse4(digits[0:4])
	jm := parse2(digits[4:6])
	jd := parse2(digits[6:8])

	if jy < 1250 || jy > 1500 {
		return BirthDateResult{}, ErrInvalidJalaliDate
	}
	maxDay := DaysInJalaliMonth(jy, jm)
	if maxDay == 0 || jd < 1 || jd > maxDay {
		return BirthDateResult{}, ErrInvalidJalaliDate
	}

	gy, gm, gd := jalaliToGregorian(jy, jm, jd)
	gDate := time.Date(gy, gm, gd, 0, 0, 0, 0, time.UTC)

	todayTehran := now.In(tehranLoc)
	todayCal := time.Date(todayTehran.Year(), todayTehran.Month(), todayTehran.Day(), 0, 0, 0, 0, time.UTC)
	if gDate.After(todayCal) {
		return BirthDateResult{}, ErrFutureBirthDate
	}

	return BirthDateResult{
		GregorianDate:   gDate,
		ISODate:         fmt.Sprintf("%04d-%02d-%02d", gy, gm, gd),
		BirthYear:       gy,
		JalaliFormatted: fmt.Sprintf("%04d/%02d/%02d", jy, jm, jd),
	}, nil
}

// ComputeAge computes completed age in years according to the Asia/Tehran calendar date at now.
func ComputeAge(birthDate time.Time, now time.Time) int {
	tehranNow := now.In(tehranLoc)
	nowY, nowM, nowD := tehranNow.Year(), tehranNow.Month(), tehranNow.Day()
	bY, bM, bD := birthDate.Year(), birthDate.Month(), birthDate.Day()

	age := nowY - bY
	if nowM < bM || (nowM == bM && nowD < bD) {
		age--
	}
	if age < 0 {
		return 0
	}
	return age
}

// BirthYearFromSuppliedAge converts a supplied numeric age into approximate Gregorian birth_year
// and recorded timestamp (SPEC-04A/04E: static age is never stored).
func BirthYearFromSuppliedAge(age int, now time.Time) (int, time.Time, error) {
	if age < 0 || age > 130 {
		return 0, time.Time{}, ErrInvalidAge
	}
	tehranNow := now.In(tehranLoc)
	return tehranNow.Year() - age, now.UTC(), nil
}

func jalaliToGregorian(jy, jm, jd int) (int, time.Month, int) {
	jyAdj := jy + 1595
	days := -355668 + (365 * jyAdj) + ((jyAdj / 33) * 8) + (((jyAdj % 33) + 3) / 4) + jd
	if jm < 7 {
		days += (jm - 1) * 31
	} else {
		days += ((jm - 7) * 30) + 186
	}
	gy := 400 * (days / 146097)
	days %= 146097
	if days > 36524 {
		days--
		gy += 100 * (days / 36524)
		days %= 36524
		if days >= 365 {
			days++
		}
	}
	gy += 4 * (days / 1461)
	days %= 1461
	if days > 365 {
		gy += (days - 1) / 365
		days = (days - 1) % 365
	}
	gd := days + 1
	salA := [13]int{0, 31, 28, 31, 30, 31, 30, 31, 31, 30, 31, 30, 31}
	if (gy%4 == 0 && gy%100 != 0) || (gy%400 == 0) {
		salA[2] = 29
	}
	gm := 1
	for gm <= 12 && gd > salA[gm] {
		gd -= salA[gm]
		gm++
	}
	return gy, time.Month(gm), gd
}

func normalizeDateInput(raw string) (string, bool) {
	var b strings.Builder
	b.Grow(len(raw))
	for _, r := range raw {
		switch {
		case r == '\ufeff' || r == '\u200c' || r == '\u200e' || r == '\u200f':
			continue
		case r == ' ' || r == '\t' || r == '/' || r == '-' || r == ',':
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

func parse4(s string) int {
	return int(s[0]-'0')*1000 + int(s[1]-'0')*100 + int(s[2]-'0')*10 + int(s[3]-'0')
}

func parse2(s string) int {
	return int(s[0]-'0')*10 + int(s[1]-'0')
}
