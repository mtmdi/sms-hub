package filterast

import (
	"encoding/json"
	"errors"
	"os"
	"strings"
	"testing"
	"time"
)

func testRegistry() MapRegistry {
	return MapRegistry{
		"loyalty_tier": {
			Key:          "loyalty_tier",
			DataType:     TypeEnum,
			IsFilterable: true,
			IsActive:     true,
			EnumValues:   []string{"BRONZE", "SILVER", "GOLD"},
		},
		"loyalty_points": {
			Key:          "loyalty_points",
			DataType:     TypeNumber,
			IsFilterable: true,
			IsActive:     true,
		},
		"signup_date": {
			Key:          "signup_date",
			DataType:     TypeDate,
			IsFilterable: true,
			IsActive:     true,
		},
		"interests": {
			Key:          "interests",
			DataType:     TypeStringArray,
			IsFilterable: true,
			IsActive:     true,
		},
		"vip_optin": {
			Key:          "vip_optin",
			DataType:     TypeBoolean,
			IsFilterable: true,
			IsActive:     true,
		},
		"city_note": {
			Key:          "city_note",
			DataType:     TypeString,
			IsFilterable: true,
			IsActive:     true,
		},
		"retired_code": {
			Key:          "retired_code",
			DataType:     TypeString,
			IsFilterable: true,
			IsActive:     false,
		},
		"internal_note": {
			Key:          "internal_note",
			DataType:     TypeString,
			IsFilterable: false,
			IsActive:     true,
		},
	}
}

type validVector struct {
	ID                string          `json:"id"`
	AST               json.RawMessage `json:"ast"`
	MustContainSQL    []string        `json:"must_contain_sql"`
	MustNotContainSQL []string        `json:"must_not_contain_sql"`
	ExpectedArgCount  int             `json:"expected_arg_count"`
}

type invalidVector struct {
	ID      string `json:"id"`
	RawJSON string `json:"raw_json"`
	Options struct {
		MaxPredicates int `json:"max_predicates"`
	} `json:"options"`
	Error string `json:"error"`
}

func TestCompileValidVectors(t *testing.T) {
	raw, err := os.ReadFile("testdata/valid_vectors.json")
	if err != nil {
		t.Fatalf("read valid_vectors.json: %v", err)
	}
	var vectors []validVector
	if err := json.Unmarshal(raw, &vectors); err != nil {
		t.Fatalf("decode valid_vectors.json: %v", err)
	}
	if len(vectors) != 12 {
		t.Fatalf("expected 12 valid vectors, got %d", len(vectors))
	}

	now := time.Date(2026, 8, 12, 10, 0, 0, 0, time.UTC)
	reg := testRegistry()

	for _, tc := range vectors {
		t.Run(tc.ID, func(t *testing.T) {
			res, err := CompileJSON(tc.AST, reg, now, CompileOptions{})
			if err != nil {
				t.Fatalf("CompileJSON failed: %v", err)
			}
			for _, sub := range tc.MustContainSQL {
				if !strings.Contains(res.WhereSQL, sub) {
					t.Fatalf("WhereSQL %q missing %q", res.WhereSQL, sub)
				}
			}
			for _, bad := range tc.MustNotContainSQL {
				if strings.Contains(res.WhereSQL, bad) {
					t.Fatalf("WhereSQL %q contains forbidden %q", res.WhereSQL, bad)
				}
			}
			if len(res.Args) != tc.ExpectedArgCount {
				t.Fatalf("Args len = %d (%v), want %d", len(res.Args), res.Args, tc.ExpectedArgCount)
			}
		})
	}
}

func TestCompileInvalidVectors(t *testing.T) {
	raw, err := os.ReadFile("testdata/invalid_vectors.json")
	if err != nil {
		t.Fatalf("read invalid_vectors.json: %v", err)
	}
	var vectors []invalidVector
	if err := json.Unmarshal(raw, &vectors); err != nil {
		t.Fatalf("decode invalid_vectors.json: %v", err)
	}
	if len(vectors) != 10 {
		t.Fatalf("expected 10 invalid vectors, got %d", len(vectors))
	}

	errMap := map[string]error{
		"invalid_value":      ErrInvalidValue,
		"max_depth":          ErrMaxDepthExceeded,
		"max_predicates":     ErrMaxPredicatesExceeded,
		"empty_group":        ErrEmptyLogicalGroup,
		"inactive_attr":      ErrInactiveCustomAttribute,
		"not_filterable":     ErrAttributeNotFilterable,
		"invalid_operator":   ErrInvalidOperatorForType,
		"invalid_between":    ErrInvalidBetweenRange,
		"duplicate_key":      ErrDuplicateJSONKey,
		"invalid_custom_key": ErrInvalidCustomKey,
	}

	now := time.Date(2026, 8, 12, 10, 0, 0, 0, time.UTC)
	reg := testRegistry()

	for _, tc := range vectors {
		t.Run(tc.ID, func(t *testing.T) {
			opts := CompileOptions{MaxPredicates: tc.Options.MaxPredicates}
			_, err := CompileJSON([]byte(tc.RawJSON), reg, now, opts)
			want := errMap[tc.Error]
			if !errors.Is(err, want) {
				t.Fatalf("CompileJSON error = %v, want %v", err, want)
			}
		})
	}
}

func TestFilterASTSafetyEdgeCasesAndDeactivatedWarning(t *testing.T) {
	now := time.Date(2026, 8, 11, 20, 30, 1, 0, time.UTC)
	reg := testRegistry()

	// 1. Deactivated custom attribute allowed ONLY on saved segment reads with non-blocking warning (FR-CRM-007).
	res, err := CompileJSON(
		[]byte(`{"field":"custom.retired_code","operator":"EQ","value":"GOLD"}`),
		reg, now, CompileOptions{AllowDeactivatedOnSavedSegment: true},
	)
	if err != nil {
		t.Fatalf("expected saved segment warning mode to succeed, got %v", err)
	}
	if len(res.Warnings) != 1 || res.Warnings[0].Code != "DEACTIVATED_CUSTOM_ATTRIBUTE" {
		t.Fatalf("expected DEACTIVATED_CUSTOM_ATTRIBUTE warning, got %+v", res.Warnings)
	}

	for _, input := range []string{`{"predicate":"has_tag","slug":"vip"}`, `{"predicate":"has_tag","tag_id":"01940000-0000-7000-8000-000000000001"}`} {
		result, e := CompileJSON([]byte(input), reg, now, CompileOptions{StrictWireOnly: true})
		if e != nil || len(result.Args) != 1 || !strings.Contains(result.WhereSQL, "$1") || strings.Contains(result.WhereSQL, "vip") {
			t.Fatal("tag binding", e)
		}
	}
	// 3. SQL injection string in free-form STRING custom attribute stays strictly in Args (zero SQL interpolation).
	sqli := `'; DROP TABLE contacts; --`
	sqliRes, err := Compile(
		Node{Field: "custom.city_note", Operator: "EQ", Value: sqli},
		reg, now, CompileOptions{},
	)
	if err != nil {
		t.Fatalf("valid string literal with SQL chars failed: %v", err)
	}
	if strings.Contains(sqliRes.WhereSQL, "DROP TABLE") {
		t.Fatalf("SQLi string leaked into SQL query: %s", sqliRes.WhereSQL)
	}
	if len(sqliRes.Args) != 2 {
		t.Fatalf("expected 2 bound args, got %d", len(sqliRes.Args))
	}

	// 4. Reject unknown core field such as static age or phone_e164.
	for _, field := range []string{"age", "phone_e164"} {
		if _, err := Compile(Node{Field: field, Operator: "EQ", Value: 25}, reg, now, CompileOptions{}); !errors.Is(err, ErrUnknownField) {
			t.Fatalf("field %q expected ErrUnknownField, got %v", field, err)
		}
	}

	// 5. Additional operator & custom type coverage (EXISTS false, IN on ENUM, NUMBER BETWEEN, DATE GT/NE, BOOL NE, etc.).
	extraASTs := []string{
		`{"op":"AND","children":[{"field":"gender","operator":"EXISTS","value":false}]}`,
		`{"field":"gender","operator":"IN","value":["MALE","FEMALE"]}`,
		`{"field":"province_id","operator":"EXISTS","value":true}`,
		`{"field":"city_id","operator":"EXISTS","value":false}`,
		`{"field":"birth_year","operator":"EXISTS","value":true}`,
		`{"field":"birth_year","operator":"BETWEEN","value":[1980,2000]}`,
		`{"field":"birth_date","operator":"EXISTS","value":false}`,
		`{"field":"birth_date","operator":"BETWEEN","value":["1990-01-01","2000-01-01"]}`,
		`{"field":"computed_age","operator":"EXISTS","value":true}`,
		`{"field":"computed_age","operator":"IN","value":[20,30]}`,
		`{"field":"custom.loyalty_tier","operator":"IN","value":["SILVER","GOLD"]}`,
		`{"field":"custom.loyalty_tier","operator":"EXISTS","value":false}`,
		`{"field":"custom.loyalty_points","operator":"BETWEEN","value":[10.5,99.5]}`,
		`{"field":"custom.loyalty_points","operator":"NE","value":0}`,
		`{"field":"custom.loyalty_points","operator":"EXISTS","value":true}`,
		`{"field":"custom.signup_date","operator":"NE","value":"2025-05-05"}`,
		`{"field":"custom.signup_date","operator":"EXISTS","value":true}`,
		`{"field":"custom.vip_optin","operator":"NE","value":false}`,
		`{"field":"custom.interests","operator":"EXISTS","value":false}`,
	}
	for i, raw := range extraASTs {
		out, err := CompileJSON([]byte(raw), reg, now, CompileOptions{})
		if err != nil {
			t.Fatalf("extraAST[%d] failed (%s): %v", i, raw, err)
		}
		if out.WhereSQL == "" {
			t.Fatalf("extraAST[%d] produced empty SQL", i)
		}
	}

	// 6. Selected negative edge checks.
	badInputs := []struct {
		raw  string
		want error
	}{
		{``, ErrInvalidJSON},
		{`[]`, ErrInvalidNodeShape},
		{`{"op":"AND","field":"gender","operator":"EQ","value":"MALE","children":[]}`, ErrInvalidNodeShape},
		{`{"op":"NOT","children":[]}`, ErrInvalidNodeShape},
		{`{"field":"custom.unknown_attr","operator":"EQ","value":"x"}`, ErrUnknownCustomAttribute},
		{`{"field":"custom.loyalty_tier","operator":"EQ","value":"PLATINUM"}`, ErrInvalidValue},
		{`{"field":"custom.signup_date","operator":"GT","value":"2025-02-30"}`, ErrInvalidValue},
		{`{"field":"custom.signup_date","operator":"BETWEEN","value":["2026-01-01","2025-01-01"]}`, ErrInvalidBetweenRange},
		{`{"field":"custom.loyalty_points","operator":"BETWEEN","value":[10,5]}`, ErrInvalidBetweenRange},
		{`{"field":"custom.interests","operator":"EQ","value":"vip"}`, ErrInvalidOperatorForType},
		{`{"predicate":"not_sent_sms_in_last_days","days":0}`, ErrInvalidValue},
		{`{"predicate":"clicked_campaign","campaign_id":"not-a-uuid"}`, ErrInvalidValue},
		{`{"predicate":"has_tag","slug":"INVALID SLUG"}`, ErrInvalidValue},
		{`{"predicate":"bogus"}`, ErrInvalidNodeShape},
		{`{"field":"gender","operator":"IN","value":["MALE","MALE"]}`, ErrInvalidValue},
	}
	for i, b := range badInputs {
		if _, err := CompileJSON([]byte(b.raw), reg, now, CompileOptions{}); !errors.Is(err, b.want) {
			t.Fatalf("badInputs[%d] (%s) error = %v, want %v", i, b.raw, err, b.want)
		}
	}
}

func TestCompileDirectNodesAndAllBranches(t *testing.T) {
	now := time.Date(2026, 8, 12, 10, 0, 0, 0, time.UTC)
	reg := testRegistry()

	intDays := 30
	directValid := []Node{
		{Op: "AND", Children: []Node{{Field: "birth_year", Operator: "IN", Value: []any{int(1990), int64(1995), float64(2000)}}}},
		{Field: "birth_year", Operator: "NE", Value: 1990},
		{Field: "birth_year", Operator: "LT", Value: 2005},
		{Field: "birth_date", Operator: "NE", Value: "1990-01-01"},
		{Field: "birth_date", Operator: "LTE", Value: "2000-01-01"},
		{Field: "computed_age", Operator: "EQ", Value: 30},
		{Field: "computed_age", Operator: "NE", Value: 25},
		{Field: "computed_age", Operator: "GT", Value: 18},
		{Field: "computed_age", Operator: "LT", Value: 65},
		{Field: "province_id", Operator: "NE", Value: 8},
		{Field: "gender", Operator: "NE", Value: "OTHER"},
		{Field: "custom.loyalty_points", Operator: "EQ", Value: float64(10.5)},
		{Field: "custom.loyalty_points", Operator: "LT", Value: int64(99)},
		{Field: "custom.vip_optin", Operator: "EQ", Value: true},
		{Predicate: "not_sent_sms_in_last_days", Days: &intDays},
	}
	for i, n := range directValid {
		out, err := Compile(n, reg, now, CompileOptions{})
		if err != nil || out.WhereSQL == "" {
			t.Fatalf("directValid[%d] failed (%+v): err=%v", i, n, err)
		}
	}

	// Empty MapRegistry lookup + nil registry error
	var nilReg MapRegistry
	if _, err := Compile(Node{Field: "custom.loyalty_tier", Operator: "EQ", Value: "GOLD"}, nilReg, now, CompileOptions{}); !errors.Is(err, ErrUnknownCustomAttribute) {
		t.Fatalf("nil registry expected ErrUnknownCustomAttribute, got %v", err)
	}

	// Malformed JSON / wrong field types / excess children / unknown operator errors
	moreInvalid := []struct {
		raw  string
		want error
	}{
		{`{"field":"gender"}`, ErrInvalidNodeShape},
		{`{"op":123,"children":[]}`, ErrInvalidNodeShape},
		{`{"op":"AND","children":"bad"}`, ErrInvalidNodeShape},
		{`{"op":"AND","children":[123]}`, ErrInvalidNodeShape},
		{`{"op":"XOR","children":[{"field":"gender","operator":"EQ","value":"MALE"}]}`, ErrInvalidNodeShape},
		{`{"op":"NOT","children":[{"field":"gender","operator":"GT","value":"MALE"}]}`, ErrInvalidOperatorForType},
		{`{"predicate":123}`, ErrInvalidNodeShape},
		{`{"predicate":"has_tag","slug":123}`, ErrInvalidNodeShape},
		{`{"predicate":"clicked_campaign","campaign_id":123}`, ErrInvalidNodeShape},
		{`{"predicate":"not_sent_sms_in_last_days","days":1.5}`, ErrInvalidValue},
		{`{"field":"gender","operator":"EXISTS","value":"yes"}`, ErrInvalidValue},
		{`{"field":"gender","operator":"EQ","value":1}`, ErrInvalidValue},
		{`{"field":"province_id","operator":"EXISTS","value":"yes"}`, ErrInvalidValue},
		{`{"field":"province_id","operator":"GT","value":1}`, ErrInvalidOperatorForType},
		{`{"field":"province_id","operator":"IN","value":[0]}`, ErrInvalidValue},
		{`{"field":"birth_year","operator":"EXISTS","value":"yes"}`, ErrInvalidValue},
		{`{"field":"birth_year","operator":"EQ","value":1800}`, ErrInvalidValue},
		{`{"field":"birth_year","operator":"CONTAINS","value":"1990"}`, ErrInvalidOperatorForType},
		{`{"field":"birth_year","operator":"BETWEEN","value":[2000,1990]}`, ErrInvalidBetweenRange},
		{`{"field":"birth_date","operator":"EXISTS","value":"yes"}`, ErrInvalidValue},
		{`{"field":"birth_date","operator":"EQ","value":"not-a-date"}`, ErrInvalidValue},
		{`{"field":"birth_date","operator":"IN","value":["1990-01-01"]}`, ErrInvalidOperatorForType},
		{`{"field":"birth_date","operator":"BETWEEN","value":["2000-01-01","1990-01-01"]}`, ErrInvalidBetweenRange},
		{`{"field":"computed_age","operator":"EXISTS","value":"yes"}`, ErrInvalidValue},
		{`{"field":"computed_age","operator":"EQ","value":999}`, ErrInvalidValue},
		{`{"field":"computed_age","operator":"IN","value":[999]}`, ErrInvalidValue},
		{`{"field":"computed_age","operator":"CONTAINS","value":"20"}`, ErrInvalidOperatorForType},
		{`{"field":"custom.vip_optin","operator":"EXISTS","value":"yes"}`, ErrInvalidValue},
		{`{"field":"custom.vip_optin","operator":"GT","value":true}`, ErrInvalidOperatorForType},
		{`{"field":"custom.vip_optin","operator":"EQ","value":"true"}`, ErrInvalidValue},
		{`{"field":"custom.loyalty_tier","operator":"GT","value":"GOLD"}`, ErrInvalidOperatorForType},
		{`{"field":"custom.loyalty_tier","operator":"IN","value":[]}`, ErrInvalidValue},
		{`{"field":"custom.loyalty_points","operator":"CONTAINS","value":"5"}`, ErrInvalidOperatorForType},
		{`{"field":"custom.loyalty_points","operator":"EQ","value":"NaN"}`, ErrInvalidValue},
		{`{"field":"custom.signup_date","operator":"IN","value":["2025-01-01"]}`, ErrInvalidOperatorForType},
		{`{"field":"custom.interests","operator":"CONTAINS","value":""}`, ErrInvalidValue},
		{`{"field":"gender","operator":"EQ","value":"MALE"} trailing`, ErrInvalidJSON},
		{`{bad`, ErrInvalidJSON},
	}
	for i, tc := range moreInvalid {
		if _, err := CompileJSON([]byte(tc.raw), reg, now, CompileOptions{}); !errors.Is(err, tc.want) {
			t.Fatalf("moreInvalid[%d] (%s) error = %v, want %v", i, tc.raw, err, tc.want)
		}
	}

	// Test MaxGroupChildren limit
	if _, err := Compile(
		Node{Op: "AND", Children: []Node{{Field: "gender", Operator: "EQ", Value: "MALE"}, {Field: "gender", Operator: "EQ", Value: "FEMALE"}}},
		reg, now, CompileOptions{MaxGroupChildren: 1},
	); !errors.Is(err, ErrInvalidNodeShape) {
		t.Fatalf("expected ErrInvalidNodeShape for group size > MaxGroupChildren, got %v", err)
	}
	// Empty Node
	if _, err := Compile(Node{}, reg, now, CompileOptions{}); !errors.Is(err, ErrInvalidNodeShape) {
		t.Fatalf("empty Node expected ErrInvalidNodeShape, got %v", err)
	}
	// Direct bad float/int bounds in Compile
	if _, err := Compile(Node{Field: "birth_year", Operator: "IN", Value: []any{1990.5}}, reg, now, CompileOptions{}); !errors.Is(err, ErrInvalidValue) {
		t.Fatalf("float in birth_year IN expected ErrInvalidValue, got %v", err)
	}
}

func FuzzCompileFilterAST(f *testing.F) {
	f.Add(`{"predicate":"has_tag","slug":"vip"}`)
	f.Add(`{"field":"gender","operator":"EQ","value":"FEMALE"}`)
	f.Add(`{"op":"AND","children":[{"field":"computed_age","operator":"BETWEEN","value":[20,40]}]}`)
	f.Add(`{"predicate":"clicked_campaign","campaign_id":"01941234-5678-7abc-8def-0123456789ab"}`)
	f.Add(`{"field":"custom.city_note","operator":"EQ","value":"' OR 1=1--"}`)
	f.Add(`{"op":"NOT","children":[{"field":"custom.loyalty_tier","operator":"IN","value":["GOLD"]}]}`)
	f.Add(`{malformed`)

	reg := testRegistry()
	now := time.Date(2026, 8, 12, 10, 0, 0, 0, time.UTC)

	f.Fuzz(func(t *testing.T, raw string) {
		res, err := CompileJSON([]byte(raw), reg, now, CompileOptions{})
		if err != nil {
			return
		}
		if res.WhereSQL == "" {
			t.Fatalf("empty WhereSQL for valid input %q", raw)
		}
		if res.PredicateCount > DefaultMaxPredicates {
			t.Fatalf("predicate count exceeded %d", res.PredicateCount)
		}
		if res.MaxDepthReached > DefaultMaxDepth {
			t.Fatalf("depth exceeded %d", res.MaxDepthReached)
		}
	})
}
