// Package filterast parses, validates, and compiles CRM Filter AST v1 trees into
// parameterized PostgreSQL 16 WHERE predicates (SPEC-04A, FR-CRM-006, FR-CRM-007, ADR-002).
package filterast

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strings"
	"time"
)

const (
	DefaultMaxDepth         = 5
	DefaultMaxPredicates    = 30
	DefaultMaxINItems       = 100
	DefaultMaxGroupChildren = 20
)

var (
	ErrInvalidJSON             = errors.New("invalid filter AST JSON")
	ErrDuplicateJSONKey        = errors.New("duplicate JSON key in filter AST")
	ErrInvalidNodeShape        = errors.New("invalid filter AST node shape")
	ErrUnknownField            = errors.New("unknown or disallowed core filter field")
	ErrInvalidCustomKey        = errors.New("invalid custom attribute key format")
	ErrUnknownCustomAttribute  = errors.New("unknown custom attribute key")
	ErrAttributeNotFilterable  = errors.New("custom attribute is not filterable")
	ErrInactiveCustomAttribute = errors.New("custom attribute is deactivated")
	ErrInvalidOperatorForType  = errors.New("operator is incompatible with field data type")
	ErrInvalidValue            = errors.New("invalid literal value for field or operator")
	ErrInvalidBetweenRange     = errors.New("invalid between bounds: min must be <= max")
	ErrEmptyLogicalGroup       = errors.New("logical group must have at least one child")
	ErrMaxDepthExceeded        = errors.New("filter AST exceeded maximum nesting depth")
	ErrMaxPredicatesExceeded   = errors.New("filter AST exceeded maximum predicate count")
	ErrDisallowedInWireMode    = errors.New("internal predicate is disallowed in public wire AST mode")
)

var (
	customKeyPattern = regexp.MustCompile(`^[a-z][a-z0-9_]{1,63}$`)
	tagSlugPattern   = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,63}$`)
	uuidPattern      = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)
	isoDatePattern   = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)
)

// AttributeDataType mirrors the PostgreSQL attribute_type enum in SPEC-02.
type AttributeDataType string

const (
	TypeString      AttributeDataType = "STRING"
	TypeNumber      AttributeDataType = "NUMBER"
	TypeBoolean     AttributeDataType = "BOOLEAN"
	TypeDate        AttributeDataType = "DATE"
	TypeEnum        AttributeDataType = "ENUM"
	TypeStringArray AttributeDataType = "STRING_ARRAY"
)

// CustomAttributeDef describes a registered custom attribute from customer_attribute_defs.
type CustomAttributeDef struct {
	Key          string
	DataType     AttributeDataType
	IsFilterable bool
	IsActive     bool
	EnumValues   []string
}

// Registry looks up custom attribute definitions by key (without the "custom." prefix).
type Registry interface {
	LookupCustomAttribute(key string) (CustomAttributeDef, bool)
}

// MapRegistry is an in-memory Registry implementation suitable for unit tests and preloaded snapshots.
type MapRegistry map[string]CustomAttributeDef

// LookupCustomAttribute returns the attribute definition if registered.
func (m MapRegistry) LookupCustomAttribute(key string) (CustomAttributeDef, bool) {
	if m == nil {
		return CustomAttributeDef{}, false
	}
	def, ok := m[key]
	return def, ok
}

// Warning captures non-blocking segment diagnostics (e.g., FR-CRM-007 deactivated attribute).
type Warning struct {
	Code    string `json:"code"`
	Field   string `json:"field"`
	Message string `json:"message"`
}

// CompileOptions configures structural limits and validation modes.
type CompileOptions struct {
	MaxDepth                       int
	MaxPredicates                  int
	MaxINItems                     int
	MaxGroupChildren               int
	StrictWireOnly                 bool
	AllowDeactivatedOnSavedSegment bool
}

// NormalizedOptions returns CompileOptions populated with spec defaults.
func (o CompileOptions) withDefaults() CompileOptions {
	if o.MaxDepth <= 0 {
		o.MaxDepth = DefaultMaxDepth
	}
	if o.MaxPredicates <= 0 {
		o.MaxPredicates = DefaultMaxPredicates
	}
	if o.MaxINItems <= 0 {
		o.MaxINItems = DefaultMaxINItems
	}
	if o.MaxGroupChildren <= 0 {
		o.MaxGroupChildren = DefaultMaxGroupChildren
	}
	return o
}

// CompiledQuery holds the parameterized PostgreSQL WHERE expression and ordered arguments.
type CompiledQuery struct {
	WhereSQL        string
	Args            []any
	Warnings        []Warning
	PredicateCount  int
	MaxDepthReached int
}

// Node represents a decoded Filter AST node.
type Node struct {
	Op         string `json:"op,omitempty"`
	Children   []Node `json:"children,omitempty"`
	Field      string `json:"field,omitempty"`
	Operator   string `json:"operator,omitempty"`
	Value      any    `json:"value,omitempty"`
	Predicate  string `json:"predicate,omitempty"`
	Slug       string `json:"slug,omitempty"`
	CampaignID string `json:"campaign_id,omitempty"`
	Days       *int   `json:"days,omitempty"`
}

// Parse decodes raw JSON bytes into a Node while rejecting duplicate JSON keys and unknown node properties.
func Parse(raw []byte) (Node, error) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 {
		return Node{}, ErrInvalidJSON
	}
	dec := json.NewDecoder(bytes.NewReader(trimmed))
	dec.UseNumber()

	val, err := decodeStrictJSONValue(dec)
	if err != nil {
		return Node{}, err
	}
	if _, err := dec.Token(); err != io.EOF {
		return Node{}, ErrInvalidJSON
	}
	obj, ok := val.(map[string]any)
	if !ok {
		return Node{}, ErrInvalidNodeShape
	}
	return mapToNode(obj)
}

func decodeStrictJSONValue(dec *json.Decoder) (any, error) {
	tok, err := dec.Token()
	if err != nil {
		return nil, ErrInvalidJSON
	}
	switch t := tok.(type) {
	case json.Delim:
		switch t {
		case '{':
			obj := make(map[string]any)
			for dec.More() {
				keyTok, err := dec.Token()
				if err != nil {
					return nil, ErrInvalidJSON
				}
				key, ok := keyTok.(string)
				if !ok {
					return nil, ErrInvalidJSON
				}
				if _, exists := obj[key]; exists {
					return nil, fmt.Errorf("%w: %s", ErrDuplicateJSONKey, key)
				}
				val, err := decodeStrictJSONValue(dec)
				if err != nil {
					return nil, err
				}
				obj[key] = val
			}
			endTok, err := dec.Token()
			if err != nil || endTok != json.Delim('}') {
				return nil, ErrInvalidJSON
			}
			return obj, nil
		case '[':
			arr := make([]any, 0)
			for dec.More() {
				item, err := decodeStrictJSONValue(dec)
				if err != nil {
					return nil, err
				}
				arr = append(arr, item)
			}
			endTok, err := dec.Token()
			if err != nil || endTok != json.Delim(']') {
				return nil, ErrInvalidJSON
			}
			return arr, nil
		default:
			return nil, ErrInvalidJSON
		}
	default:
		return t, nil
	}
}

func mapToNode(obj map[string]any) (Node, error) {
	_, hasOp := obj["op"]
	_, hasField := obj["field"]
	_, hasPred := obj["predicate"]

	kindCount := 0
	for _, present := range []bool{hasOp, hasField, hasPred} {
		if present {
			kindCount++
		}
	}
	if kindCount != 1 {
		return Node{}, ErrInvalidNodeShape
	}

	if hasOp {
		if err := requireAllowedKeys(obj, "op", "children"); err != nil {
			return Node{}, err
		}
		op, ok := obj["op"].(string)
		if !ok {
			return Node{}, ErrInvalidNodeShape
		}
		rawChildren, ok := obj["children"].([]any)
		if !ok {
			return Node{}, ErrInvalidNodeShape
		}
		children := make([]Node, len(rawChildren))
		for i, rc := range rawChildren {
			childMap, ok := rc.(map[string]any)
			if !ok {
				return Node{}, ErrInvalidNodeShape
			}
			child, err := mapToNode(childMap)
			if err != nil {
				return Node{}, err
			}
			children[i] = child
		}
		return Node{Op: op, Children: children}, nil
	}

	if hasField {
		if err := requireAllowedKeys(obj, "field", "operator", "value"); err != nil {
			return Node{}, err
		}
		field, okF := obj["field"].(string)
		operator, okOp := obj["operator"].(string)
		val, hasVal := obj["value"]
		if !okF || !okOp || !hasVal {
			return Node{}, ErrInvalidNodeShape
		}
		return Node{Field: field, Operator: operator, Value: val}, nil
	}

	pred, ok := obj["predicate"].(string)
	if !ok {
		return Node{}, ErrInvalidNodeShape
	}
	switch pred {
	case "has_tag":
		if err := requireAllowedKeys(obj, "predicate", "slug", "tag_id"); err != nil {
			return Node{}, err
		}
		slug, ok := obj["slug"].(string)
		if id, exists := obj["tag_id"]; exists {
			value, valid := id.(string)
			if _, both := obj["slug"]; both || !valid || !uuidPattern.MatchString(value) {
				return Node{}, ErrInvalidNodeShape
			}
			return Node{Predicate: pred, Slug: value}, nil
		}
		if !ok {
			return Node{}, ErrInvalidNodeShape
		}
		return Node{Predicate: pred, Slug: slug}, nil
	case "clicked_campaign":
		if err := requireAllowedKeys(obj, "predicate", "campaign_id"); err != nil {
			return Node{}, err
		}
		cid, ok := obj["campaign_id"].(string)
		if !ok {
			return Node{}, ErrInvalidNodeShape
		}
		return Node{Predicate: pred, CampaignID: cid}, nil
	case "not_sent_sms_in_last_days":
		if err := requireAllowedKeys(obj, "predicate", "days"); err != nil {
			return Node{}, err
		}
		days, ok := parseIntValue(obj["days"])
		if !ok {
			return Node{}, ErrInvalidValue
		}
		return Node{Predicate: pred, Days: &days}, nil
	default:
		return Node{}, ErrInvalidNodeShape
	}
}

func requireAllowedKeys(obj map[string]any, allowed ...string) error {
	allowedSet := make(map[string]struct{}, len(allowed))
	for _, k := range allowed {
		allowedSet[k] = struct{}{}
	}
	for k := range obj {
		if _, ok := allowedSet[k]; !ok {
			return fmt.Errorf("%w: unexpected key %q", ErrInvalidNodeShape, k)
		}
	}
	return nil
}

func parseIntValue(v any) (int, bool) {
	switch n := v.(type) {
	case int:
		return n, true
	case int64:
		return int(n), true
	case float64:
		if n != float64(int64(n)) {
			return 0, false
		}
		return int(n), true
	case json.Number:
		if strings.ContainsAny(n.String(), ".eE") {
			return 0, false
		}
		i, err := n.Int64()
		if err != nil {
			return 0, false
		}
		return int(i), true
	default:
		return 0, false
	}
}

func parseFloatValue(v any) (float64, string, bool) {
	switch n := v.(type) {
	case int:
		return float64(n), fmt.Sprintf("%d", n), true
	case int64:
		return float64(n), fmt.Sprintf("%d", n), true
	case float64:
		return n, fmt.Sprintf("%v", n), true
	case json.Number:
		f, err := n.Float64()
		if err != nil {
			return 0, "", false
		}
		return f, n.String(), true
	default:
		return 0, "", false
	}
}

func parseISODateStrict(v any) (string, bool) {
	s, ok := v.(string)
	if !ok || !isoDatePattern.MatchString(s) {
		return "", false
	}
	t, err := time.Parse("2006-01-02", s)
	if err != nil || t.Year() == 0 {
		return "", false
	}
	return s, true
}
