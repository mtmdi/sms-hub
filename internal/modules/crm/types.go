package crm

import (
	"bytes"
	"crypto/rand"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/mtmdi/sms-hub/internal/domain/filterast"
	"github.com/mtmdi/sms-hub/internal/domain/jalali"
	"github.com/mtmdi/sms-hub/internal/domain/phone"
	"github.com/mtmdi/sms-hub/internal/platform/httpx"
	"golang.org/x/text/unicode/norm"
)

type object = map[string]any
type raw = json.RawMessage
type fault string

func (f fault) Error() string { return string(f) }

const (
	bad          fault = "ERR-SYS-001"
	conflict     fault = "ERR-SYS-002"
	busy         fault = "ERR-SYS-003"
	stale        fault = "ERR-SYS-004"
	invalid      fault = "ERR-SYS-006"
	missing      fault = "ERR-SYS-007"
	incompatible fault = "ERR-CRM-003"
	badAST       fault = "ERR-CRM-006"
)

var keyPattern = regexp.MustCompile("^[a-z][a-z0-9_]{0,63}$")
var slugPattern = regexp.MustCompile("^[a-z0-9][a-z0-9_-]{0,63}$")

func uuid() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic(err)
	}
	binary.BigEndian.PutUint64(b[:8], uint64(time.Now().UnixMilli())<<16|0x7000|uint64(b[6]&15)<<8|uint64(b[7]))
	b[8] = b[8]&63 | 128
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[:4], b[4:6], b[6:8], b[8:10], b[10:])
}
func validID(s string, v byte) bool {
	return httpx.IsUUID(s) && s == strings.ToLower(s) && s[14] == v && strings.ContainsRune("89ab", rune(s[19]))
}
func uid(s string) pgtype.UUID {
	var id pgtype.UUID
	if s != "" {
		_ = id.Scan(s)
	}
	return id
}
func text(s string) pgtype.Text { return pgtype.Text{String: s, Valid: s != ""} }
func clean(s string) string {
	s = strings.Map(func(r rune) rune {
		switch r {
		case 'ي':
			return 'ی'
		case 'ك':
			return 'ک'
		}
		if r == 0x200e || r == 0x200f || r >= 0x202a && r <= 0x202e || r >= 0x2066 && r <= 0x2069 || r == 0xfeff {
			return -1
		}
		return r
	}, s)
	return norm.NFC.String(strings.Join(strings.Fields(s), " "))
}
func str(v any) string    { s, _ := v.(string); return s }
func integer(v any) int64 { n, _ := v.(json.Number); i, _ := n.Int64(); return i }
func encode(v any) raw {
	b, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return b
}

// Reject duplicate keys at every depth before a map can discard them.
func readValue(d *json.Decoder, depth int) (any, error) {
	if depth > 32 {
		return nil, invalid
	}
	t, err := d.Token()
	if err != nil {
		return nil, bad
	}
	switch t {
	case json.Delim('{'):
		m := object{}
		for d.More() {
			k, e := d.Token()
			if e != nil {
				return nil, bad
			}
			name, ok := k.(string)
			if !ok {
				return nil, bad
			}
			if _, exists := m[name]; exists {
				return nil, invalid
			}
			v, e := readValue(d, depth+1)
			if e != nil {
				return nil, e
			}
			m[name] = v
		}
		if _, e := d.Token(); e != nil {
			return nil, bad
		}
		return m, nil
	case json.Delim('['):
		a := []any{}
		for d.More() {
			v, e := readValue(d, depth+1)
			if e != nil {
				return nil, e
			}
			a = append(a, v)
		}
		if _, e := d.Token(); e != nil {
			return nil, bad
		}
		return a, nil
	}
	return t, nil
}
func decode(b []byte) (object, error) {
	if !utf8.Valid(b) {
		return nil, bad
	}
	d := json.NewDecoder(bytes.NewReader(b))
	d.UseNumber()
	v, e := readValue(d, 0)
	if e != nil {
		return nil, e
	}
	if _, e = d.Token(); !errors.Is(e, io.EOF) {
		return nil, bad
	}
	m, ok := v.(object)
	if !ok {
		return nil, invalid
	}
	return m, nil
}
func fields(m object, allowed string) error {
	for k := range m {
		if !slices.Contains(strings.Fields(allowed), k) {
			return invalid
		}
	}
	return nil
}
func normalize(m object) error {
	for k, v := range m {
		switch k {
		case "first_name", "last_name", "name", "display_label_fa":
			max := 120
			if k == "first_name" || k == "last_name" {
				if v == nil {
					continue
				}
				max = 100
			}
			s := clean(str(v))
			if s == "" || utf8.RuneCountInString(s) > max {
				return invalid
			}
			m[k] = s
		case "phone_e164":
			s, e := phone.Normalize(str(v))
			if e != nil || utf8.RuneCountInString(str(v)) > 64 {
				return incompatible
			}
			m[k] = s
		case "is_filterable", "is_active":
			if _, ok := v.(bool); !ok {
				return invalid
			}
		case "age_recorded_at":
			if v != nil && (!strings.HasSuffix(str(v), "Z") || len(str(v)) > 27) {
				return incompatible
			}
		case "ast_schema_version":
			if integer(v) != 1 {
				return invalid
			}
		}
	}
	return nil
}
func validateCustom(m object, reg filterast.MapRegistry) error {
	for k, v := range m {
		d, ok := reg[k]
		if !ok || !d.IsActive {
			return incompatible
		}
		switch d.DataType {
		case "STRING":
			_, ok = v.(string)
		case "BOOLEAN":
			_, ok = v.(bool)
		case "NUMBER":
			_, ok = v.(json.Number)
		case "DATE":
			dt, e := time.Parse(time.DateOnly, str(v))
			ok = e == nil && dt.Year() > 0
		case "ENUM":
			ok = slices.Contains(d.EnumValues, str(v))
		case "STRING_ARRAY":
			var arr []any
			arr, ok = v.([]any)
			for _, item := range arr {
				if _, yes := item.(string); !yes {
					return incompatible
				}
			}
		default:
			return incompatible
		}
		if !ok {
			return incompatible
		}
	}
	return nil
}
func attribute(m, old object) (dbAttribute, error) {
	var a dbAttribute
	a.AttributeKey = str(m["attribute_key"])
	a.DisplayLabelFa = str(m["display_label_fa"])
	kind := str(m["data_type"])
	if !keyPattern.MatchString(a.AttributeKey) || a.DisplayLabelFa == "" || !slices.Contains(strings.Fields("STRING NUMBER BOOLEAN DATE ENUM STRING_ARRAY"), kind) {
		return a, invalid
	}
	if old != nil && kind != old["data_type"] {
		return a, incompatible
	}
	a.DataType = attributeType(kind)
	a.IsActive, _ = m["is_active"].(bool)
	a.IsFilterable, _ = m["is_filterable"].(bool)
	if kind == "ENUM" {
		opts, ok := m["enum_options"].([]any)
		if !ok || len(opts) == 0 {
			return a, incompatible
		}
		seen := map[string]bool{}
		for _, v := range opts {
			s := str(v)
			if s == "" || seen[s] {
				return a, incompatible
			}
			seen[s] = true
		}
		previous, _ := old["enum_options"].([]any)
		for _, v := range previous {
			if !seen[str(v)] {
				return a, incompatible
			}
		}
		a.EnumOptions = encode(opts)
	} else if m["enum_options"] != nil {
		return a, incompatible
	}
	return a, nil
}
func profile(m object, now time.Time) (dbContact, error) {
	var a dbContact
	a.ContactID = str(m["contact_id"])
	a.PhoneE164 = str(m["phone_e164"])
	a.FirstName = text(str(m["first_name"]))
	a.LastName = text(str(m["last_name"]))
	a.Gender = gender(str(m["gender"]))
	if a.PhoneE164 == "" || !slices.Contains(strings.Fields("MALE FEMALE OTHER UNKNOWN"), string(a.Gender)) {
		return a, invalid
	}
	if m["birth_date"] != nil {
		date, e := time.Parse(time.DateOnly, str(m["birth_date"]))
		if e != nil || date.Year() == 0 || str(m["birth_date"]) > now.In(jalali.TehranLocation()).Format(time.DateOnly) {
			return a, incompatible
		}
		a.BirthDate = pgtype.Date{Time: date, Valid: true}
		if m["birth_year"] == nil {
			m["birth_year"] = json.Number(strconv.Itoa(date.Year()))
		} else if int(integer(m["birth_year"])) != date.Year() {
			return a, incompatible
		}
	}
	for k, max := range map[string]int64{"birth_year": 9999, "province_id": 32767, "city_id": 2147483647} {
		if m[k] != nil && (integer(m[k]) < 1 || integer(m[k]) > max) {
			return a, incompatible
		}
	}
	a.BirthYear = pgtype.Int2{Int16: int16(integer(m["birth_year"])), Valid: m["birth_year"] != nil}
	if m["age_recorded_at"] != nil {
		s := str(m["age_recorded_at"])
		at, e := time.Parse(time.RFC3339Nano, s)
		if e != nil || at.After(now) || a.BirthDate.Valid || !a.BirthYear.Valid {
			return a, incompatible
		}
		a.AgeRecordedAt = pgtype.Timestamptz{Time: at, Valid: true}
	}
	a.ProvinceID = pgtype.Int2{Int16: int16(integer(m["province_id"])), Valid: m["province_id"] != nil}
	a.CityID = pgtype.Int4{Int32: int32(integer(m["city_id"])), Valid: m["city_id"] != nil}
	if a.CityID.Valid && !a.ProvinceID.Valid {
		return a, incompatible
	}
	if _, ok := m["custom_attributes"].(object); !ok {
		return a, incompatible
	}
	a.CustomAttributes = encode(m["custom_attributes"])
	return a, nil
}
