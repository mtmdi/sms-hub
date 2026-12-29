package ocr

import (
	"encoding/json"
	"fmt"
	"github.com/mtmdi/sms-hub/internal/domain/jalali"
	"github.com/mtmdi/sms-hub/internal/domain/nationalcode"
	"github.com/mtmdi/sms-hub/internal/domain/phone"
	"maps"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

type object = map[string]any

func obj(v any) object {
	m, _ := v.(object)
	if m == nil {
		return object{}
	}
	return m
}
func str(v any) string {
	if v == nil {
		return ""
	}
	return fmt.Sprint(v)
}
func encode(v any) []byte { b, _ := json.Marshal(v); return b }
func clean(v string) string {
	return strings.Join(strings.Fields(strings.NewReplacer("ي", "ی", "ك", "ک").Replace(v)), " ")
}
func digits(v string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case r >= '۰' && r <= '۹':
			return r - '۰' + '0'
		case r >= '٠' && r <= '٩':
			return r - '٠' + '0'
		case r == ',':
			return -1
		}
		return r
	}, strings.TrimSpace(v))
}

var numeric = regexp.MustCompile("^[0-9]+$")
var attrs = regexp.MustCompile("^[a-z][a-z0-9_]{0,63}$")
var core = []string{"phone_e164", "first_name", "last_name", "gender", "birth_date", "birth_year", "age_recorded_at", "province_id", "city_id"}

type catalog struct {
	Definitions map[string]object
	Cities      []object
	Provinces   []object
	Codes       object
}

func validCustom(v any, d object) bool {
	if d["is_active"] != true {
		return false
	}
	s, text := v.(string)
	switch d["data_type"] {
	case "STRING":
		return text && strings.TrimSpace(s) != "" && utf8.RuneCountInString(s) <= 1024
	case "NUMBER":
		_, ok := v.(float64)
		return ok
	case "BOOLEAN":
		_, ok := v.(bool)
		return ok
	case "DATE":
		_, e := time.Parse(time.DateOnly, s)
		return e == nil
	case "ENUM":
		a, _ := d["enum_options"].([]any)
		return text && slices.Contains(a, v)
	case "STRING_ARRAY":
		a, ok := v.([]any)
		for _, x := range a {
			if _, ok := x.(string); !ok {
				return false
			}
		}
		return ok
	}
	return false
}
func resolve(rows []object, key string, v any, province any) object {
	var found object
	for _, r := range rows {
		if province != nil && r["province_id"] != province {
			continue
		}
		name := clean(str(v))
		match := str(r[key]) == name || clean(str(r["name_fa"])) == name
		if a, ok := r["aliases_fa"].([]any); ok {
			for _, alias := range a {
				match = match || clean(str(alias)) == name
			}
		}
		if match {
			if found != nil {
				return nil
			}
			found = r
		}
	}
	return found
}
func normalize(raw, edits, scores object, c catalog, now time.Time) (object, []object) {
	m := maps.Clone(raw)
	if m == nil {
		m = object{}
	}
	for k, v := range map[string]string{"raw_phone": "phone_e164", "raw_first_name": "first_name", "raw_last_name": "last_name", "raw_gender": "gender", "raw_age_or_birth": "birth_date", "raw_city": "city_id", "raw_province": "province_id"} {
		if m[k] != nil {
			m[v] = m[k]
		}
	}
	extra := maps.Clone(obj(m["raw_extra_attributes"]))
	maps.Copy(extra, obj(m["custom_attributes"]))
	for k, v := range edits {
		if key, ok := strings.CutPrefix(k, "custom."); ok {
			extra[key] = v
		} else if k == "custom_attributes" {
			maps.Copy(extra, obj(v))
		} else {
			m[k] = v
		}
	}
	issues := []object{}
	flag := func(k, code, level string) {
		issues = append(issues, object{"field": k, "code": code, "severity": level})
	}
	for k, v := range scores {
		if score, ok := v.(float64); !ok || score < 0.85 {
			flag(k, "LOW_CONFIDENCE", "WARNING")
		}
	}
	out := object{}
	for _, k := range core {
		out[k] = nil
	}
	if p, e := phone.Normalize(digits(str(m["phone_e164"]))); e != nil {
		flag("phone_e164", "INVALID_PHONE", "ERROR")
	} else {
		out["phone_e164"] = p
	}
	for _, k := range []string{"first_name", "last_name"} {
		if s := clean(str(m[k])); s != "" {
			if utf8.RuneCountInString(s) > 100 {
				flag(k, "TOO_LONG", "ERROR")
			} else {
				out[k] = s
			}
		}
	}
	g := digits(str(m["gender"]))
	if g == "0" {
		g = "MALE"
	} else if g == "1" {
		g = "FEMALE"
	}
	if g != "" {
		if slices.Contains([]string{"MALE", "FEMALE", "OTHER", "UNKNOWN"}, g) {
			out["gender"] = g
		} else {
			flag("gender", "INVALID_GENDER", "ERROR")
		}
	}
	birth := digits(str(m["birth_date"]))
	age := digits(str(m["age"]))
	if len(birth) <= 3 && numeric.MatchString(birth) && m["raw_age_or_birth"] != nil && !isGrid(raw) {
		age = birth
		birth = ""
	}
	if birth != "" {
		if !isGrid(raw) && len(birth) >= 3 && (birth[2] == '/' || birth[2] == '-') {
			birth = "13" + birth
		}
		if t, e := time.Parse(time.DateOnly, birth); e == nil && t.Year() >= 1900 && !t.After(now) {
			out["birth_date"] = birth
			out["birth_year"] = t.Year()
		} else if d, e := jalali.ParseBirthDate(birth, now); e == nil && (!isGrid(raw) || len(birth) == 8 && numeric.MatchString(birth)) {
			out["birth_date"] = d.ISODate
			out["birth_year"] = d.BirthYear
		} else {
			flag("birth_date", "INVALID_DATE", "ERROR")
		}
	} else if age != "" {
		a, e := strconv.Atoi(age)
		year, at, err := jalali.BirthYearFromSuppliedAge(a, now)
		if e != nil || err != nil {
			flag("birth_year", "INVALID_AGE", "ERROR")
		} else {
			out["birth_year"] = year
			out["age_recorded_at"] = at.UTC().Format(time.RFC3339Nano)
		}
	} else if m["birth_year"] != nil {
		y, e := strconv.Atoi(digits(str(m["birth_year"])))
		if e != nil || y < 1900 || y > now.Year() {
			flag("birth_year", "INVALID_YEAR", "ERROR")
		} else {
			out["birth_year"] = y
		}
	}
	if v := m["province_id"]; str(v) != "" {
		out["province_id"] = resolve(c.Provinces, "province_id", v, nil)["province_id"]
		if out["province_id"] == nil {
			flag("province_id", "UNKNOWN_PROVINCE", "ERROR")
		}
	}
	if v := m["city_id"]; str(v) != "" {
		if isGrid(raw) && edits["city_id"] == nil {
			v = obj(c.Codes["TRNSCT"])[digits(str(v))]
		}
		r := resolve(c.Cities, "city_id", v, out["province_id"])
		if r == nil {
			flag("city_id", "UNKNOWN_CITY", "WARNING")
		} else {
			out["province_id"] = r["province_id"]
			out["city_id"] = r["city_id"]
		}
	}
	custom := object{}
	for k, v := range extra {
		f := "custom." + k
		if v == nil {
			continue
		}
		s := digits(str(v))
		if k == "postal_code" {
			s = strings.Map(func(r rune) rune {
				if unicode.IsSpace(r) {
					return -1
				}
				return r
			}, s)
		}
		if k == "national_code" {
			n, e := nationalcode.NormalizeAndValidate(s)
			if e != nil {
				flag(f, "CHECKSUM", "WARNING")
				continue
			}
			v = n
		} else if k == "postal_code" || k == "landline" {
			if !numeric.MatchString(s) || len(s) != 10 && !(k == "landline" && len(s) == 11) {
				flag(f, "INVALID_LENGTH", "WARNING")
				continue
			}
			v = s
		} else if isGrid(raw) {
			if !numeric.MatchString(s) {
				flag(f, "INVALID_CODE", "WARNING")
				continue
			}
			v = s
			if code := map[string]string{"job_code": "JBCD", "education_code": "EDU", "birth_city_code": "BTHCTY"}[k]; code != "" && obj(c.Codes[code])[s] == nil {
				flag(f, "UNMAPPED_CODE", "WARNING")
				continue
			}
		}
		def := c.Definitions[k]
		if def["data_type"] == "NUMBER" && numeric.MatchString(s) {
			if n, e := strconv.ParseFloat(s, 64); e == nil {
				v = n
			}
		}
		if !validCustom(v, def) {
			flag(f, "ATTRIBUTE_INVALID", "ERROR")
			continue
		}
		custom[k] = v
	}
	out["custom_attributes"] = custom
	slices.SortFunc(issues, func(a, b object) int {
		return strings.Compare(str(a["field"])+str(a["code"]), str(b["field"])+str(b["code"]))
	})
	return out, issues
}
func isGrid(m object) bool { return m["grid"] == true }
func blocked(issues []object) bool {
	for _, i := range issues {
		if i["severity"] == "ERROR" {
			return true
		}
	}
	return false
}
func differences(n, old object) []object {
	d := []object{}
	if old == nil {
		return d
	}
	compare := func(k string, a, b any) {
		if b != nil && str(b) != "" && string(encode(a)) != string(encode(b)) {
			d = append(d, object{"field": k, "current_value": a, "staged_value": b})
		}
	}
	for _, k := range core {
		compare(k, old[k], n[k])
	}
	for k, v := range obj(n["custom_attributes"]) {
		compare("custom."+k, obj(old["custom_attributes"])[k], v)
	}
	slices.SortFunc(d, func(a, b object) int { return strings.Compare(str(a["field"]), str(b["field"])) })
	return d
}
func classify(n, old object, dup, invalid bool) string {
	switch {
	case invalid || n["phone_e164"] == nil:
		return "INVALID"
	case dup:
		return "IN_BATCH_DUPLICATE"
	case old == nil:
		return "NEW"
	case len(differences(n, old)) == 0:
		return "EXACT_DUPLICATE"
	default:
		return "CONFLICT_UPDATE"
	}
}

// Birth and geography are coupled fields. Never combine a city with another
// province, or an inferred year with an unrelated exact date.
func merge(old, n object, policy string) (object, bool) {
	if old == nil {
		return n, true
	}
	if policy == "SKIP_EXISTING" {
		return old, false
	}
	result := maps.Clone(old)
	custom := maps.Clone(obj(old["custom_attributes"]))
	result["custom_attributes"] = custom
	overwrite := policy == "OVERWRITE_WITH_NEW"
	apply := func(m object, k string, v any) {
		if str(v) != "" && (overwrite || strings.TrimSpace(str(m[k])) == "") {
			m[k] = v
		}
	}
	for _, k := range []string{"first_name", "last_name", "gender"} {
		apply(result, k, n[k])
	}
	for k, v := range obj(n["custom_attributes"]) {
		apply(custom, k, v)
	}
	if n["birth_year"] != nil && (overwrite || old["birth_year"] == nil && old["birth_date"] == nil || old["birth_date"] == nil && n["birth_date"] != nil && str(old["birth_year"]) == str(n["birth_year"])) {
		for _, k := range []string{"birth_year", "birth_date", "age_recorded_at"} {
			result[k] = n[k]
		}
	}
	if n["province_id"] != nil && (overwrite || old["province_id"] == nil || old["province_id"] == n["province_id"] && old["city_id"] == nil) {
		if old["province_id"] != n["province_id"] || n["city_id"] != nil {
			result["city_id"] = n["city_id"]
		}
		result["province_id"] = n["province_id"]
	}
	return result, !reflect.DeepEqual(result, old)
}
