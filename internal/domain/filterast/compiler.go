package filterast

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

var tehranLoc = loadTehranLocation()

func loadTehranLocation() *time.Location {
	if loc, err := time.LoadLocation("Asia/Tehran"); err == nil {
		return loc
	}
	return time.FixedZone("Asia/Tehran", 3*3600+30*60)
}

// CompileJSON parses raw JSON Filter AST bytes and compiles them into a parameterized SQL predicate.
func CompileJSON(raw []byte, registry Registry, now time.Time, opts CompileOptions) (CompiledQuery, error) {
	node, err := Parse(raw)
	if err != nil {
		return CompiledQuery{}, err
	}
	return Compile(node, registry, now, opts)
}

// Compile validates a decoded Filter AST node and compiles it into parameterized PostgreSQL 16 SQL.
func Compile(root Node, registry Registry, now time.Time, opts CompileOptions) (CompiledQuery, error) {
	cfg := opts.withDefaults()
	c := &compiler{
		registry:    registry,
		now:         now.UTC(),
		tehranToday: now.In(tehranLoc).Format("2006-01-02"),
		opts:        cfg,
		args:        make([]any, 0, 8),
		warnings:    make([]Warning, 0),
	}

	whereSQL, err := c.compileNode(root, 1)
	if err != nil {
		return CompiledQuery{}, err
	}
	return CompiledQuery{
		WhereSQL:        whereSQL,
		Args:            c.args,
		Warnings:        c.warnings,
		PredicateCount:  c.predicates,
		MaxDepthReached: c.maxDepthSeen,
	}, nil
}

type compiler struct {
	registry     Registry
	now          time.Time
	tehranToday  string
	opts         CompileOptions
	args         []any
	warnings     []Warning
	predicates   int
	maxDepthSeen int
}

func (c *compiler) bind(v any) string {
	c.args = append(c.args, v)
	return fmt.Sprintf("$%d", len(c.args))
}

func (c *compiler) compileNode(n Node, depth int) (string, error) {
	if depth > c.opts.MaxDepth {
		return "", ErrMaxDepthExceeded
	}
	if depth > c.maxDepthSeen {
		c.maxDepthSeen = depth
	}

	switch {
	case n.Op != "":
		return c.compileGroup(n, depth)
	case n.Field != "":
		return c.compileLeaf(n)
	case n.Predicate != "":
		return c.compilePredicate(n)
	default:
		return "", ErrInvalidNodeShape
	}
}

func (c *compiler) compileGroup(n Node, depth int) (string, error) {
	switch n.Op {
	case "AND", "OR":
		if len(n.Children) == 0 {
			return "", ErrEmptyLogicalGroup
		}
		if len(n.Children) > c.opts.MaxGroupChildren {
			return "", ErrInvalidNodeShape
		}
		parts := make([]string, 0, len(n.Children))
		for _, child := range n.Children {
			frag, err := c.compileNode(child, depth+1)
			if err != nil {
				return "", err
			}
			parts = append(parts, frag)
		}
		if len(parts) == 1 {
			return "(" + parts[0] + ")", nil
		}
		return "(" + strings.Join(parts, " "+n.Op+" ") + ")", nil

	case "NOT":
		if len(n.Children) != 1 {
			return "", ErrInvalidNodeShape
		}
		frag, err := c.compileNode(n.Children[0], depth+1)
		if err != nil {
			return "", err
		}
		// Leaf expressions always coerce UNKNOWN to FALSE, making NOT(leaf) safe under 3-valued logic.
		return "NOT (" + frag + ")", nil

	default:
		return "", ErrInvalidNodeShape
	}
}

func (c *compiler) recordPredicate() error {
	c.predicates++
	if c.predicates > c.opts.MaxPredicates {
		return ErrMaxPredicatesExceeded
	}
	return nil
}

func (c *compiler) compilePredicate(n Node) (string, error) {
	if err := c.recordPredicate(); err != nil {
		return "", err
	}

	switch n.Predicate {
	case "has_tag":
		if uuidPattern.MatchString(n.Slug) {
			return fmt.Sprintf("EXISTS (SELECT 1 FROM public.contact_tags ct JOIN public.tags t USING(tag_id) WHERE ct.contact_id=c.contact_id AND t.tag_id=%s::uuid AND t.deleted_at IS NULL)", c.bind(n.Slug)), nil
		}
		if !tagSlugPattern.MatchString(n.Slug) {
			return "", ErrInvalidValue
		}
		p := c.bind(n.Slug)
		return fmt.Sprintf(
			"EXISTS (SELECT 1 FROM contact_tags AS ct JOIN tags AS t ON t.tag_id = ct.tag_id WHERE ct.contact_id = c.contact_id AND t.slug = %s::varchar AND t.deleted_at IS NULL)",
			p,
		), nil

	case "clicked_campaign":
		if !uuidPattern.MatchString(strings.ToLower(n.CampaignID)) {
			return "", ErrInvalidValue
		}
		pID := c.bind(strings.ToLower(n.CampaignID))
		pAt := c.bind(c.now)
		return fmt.Sprintf(
			"EXISTS (SELECT 1 FROM click_events AS ce WHERE ce.contact_id = c.contact_id AND ce.campaign_id = %s::uuid AND ce.is_suspected_bot = FALSE AND ce.clicked_at <= %s::timestamptz)",
			pID, pAt,
		), nil

	case "not_sent_sms_in_last_days":
		if n.Days == nil || *n.Days < 1 || *n.Days > 365 {
			return "", ErrInvalidValue
		}
		windowStart := c.now.Add(-time.Duration(*n.Days) * 24 * time.Hour)
		pStart := c.bind(windowStart)
		pEnd := c.bind(c.now)
		return fmt.Sprintf(
			"NOT EXISTS (SELECT 1 FROM campaign_recipients AS cr JOIN sms_dispatch_attempts AS a ON a.campaign_recipient_id = cr.campaign_recipient_id WHERE cr.contact_id = c.contact_id AND a.traffic_type = 'CAMPAIGN' AND a.outcome = 'ACCEPTED' AND a.accepted_at BETWEEN %s::timestamptz AND %s::timestamptz)",
			pStart, pEnd,
		), nil

	default:
		return "", ErrInvalidNodeShape
	}
}

func (c *compiler) compileLeaf(n Node) (string, error) {
	if err := c.recordPredicate(); err != nil {
		return "", err
	}
	if strings.HasPrefix(n.Field, "custom.") {
		return c.compileCustomLeaf(strings.TrimPrefix(n.Field, "custom."), n.Operator, n.Value)
	}
	return c.compileCoreLeaf(n.Field, n.Operator, n.Value)
}

func (c *compiler) compileCoreLeaf(field, operator string, val any) (string, error) {
	switch field {
	case "gender":
		if operator == "EXISTS" {
			want, ok := val.(bool)
			if !ok {
				return "", ErrInvalidValue
			}
			if want {
				return "(c.gender IS NOT NULL)", nil
			}
			return "(c.gender IS NULL)", nil
		}
		switch operator {
		case "EQ", "NE":
			g, ok := parseGender(val)
			if !ok {
				return "", ErrInvalidValue
			}
			p := c.bind(g)
			if operator == "EQ" {
				return fmt.Sprintf("COALESCE(c.gender = %s::contact_gender, FALSE)", p), nil
			}
			return fmt.Sprintf("COALESCE(c.gender IS NOT NULL AND c.gender <> %s::contact_gender, FALSE)", p), nil
		case "IN":
			items, err := parseUniqueSlice(val, c.opts.MaxINItems, parseGender)
			if err != nil {
				return "", err
			}
			p := c.bind(items)
			return fmt.Sprintf("COALESCE(c.gender = ANY(%s::contact_gender[]), FALSE)", p), nil
		default:
			return "", ErrInvalidOperatorForType
		}

	case "province_id", "city_id":
		col := "c." + field
		if operator == "EXISTS" {
			want, ok := val.(bool)
			if !ok {
				return "", ErrInvalidValue
			}
			if want {
				return fmt.Sprintf("(%s IS NOT NULL)", col), nil
			}
			return fmt.Sprintf("(%s IS NULL)", col), nil
		}
		switch operator {
		case "EQ", "NE":
			idVal, ok := parsePositiveInt(val)
			if !ok {
				return "", ErrInvalidValue
			}
			p := c.bind(idVal)
			if operator == "EQ" {
				return fmt.Sprintf("COALESCE(%s = %s::integer, FALSE)", col, p), nil
			}
			return fmt.Sprintf("COALESCE(%s IS NOT NULL AND %s <> %s::integer, FALSE)", col, col, p), nil
		case "IN":
			items, err := parseUniqueSlice(val, c.opts.MaxINItems, parsePositiveInt)
			if err != nil {
				return "", err
			}
			p := c.bind(items)
			return fmt.Sprintf("COALESCE(%s = ANY(%s::integer[]), FALSE)", col, p), nil
		default:
			return "", ErrInvalidOperatorForType
		}

	case "birth_year":
		if operator == "EXISTS" {
			want, ok := val.(bool)
			if !ok {
				return "", ErrInvalidValue
			}
			if want {
				return "(c.birth_year IS NOT NULL)", nil
			}
			return "(c.birth_year IS NULL)", nil
		}
		return compileNumericColumn("c.birth_year", "smallint", operator, val, 1900, 2100, c)

	case "birth_date":
		if operator == "EXISTS" {
			want, ok := val.(bool)
			if !ok {
				return "", ErrInvalidValue
			}
			if want {
				return "(c.birth_date IS NOT NULL)", nil
			}
			return "(c.birth_date IS NULL)", nil
		}
		return compileDateColumn("c.birth_date", operator, val, c)

	case "computed_age":
		todayParam := c.bind(c.tehranToday)
		ageExpr := fmt.Sprintf(
			"CASE "+
				"WHEN c.birth_date IS NOT NULL AND c.birth_date <= %s::date THEN "+
				"(EXTRACT(YEAR FROM %s::date)::int - EXTRACT(YEAR FROM c.birth_date)::int - CASE WHEN (EXTRACT(MONTH FROM c.birth_date)::int, EXTRACT(DAY FROM c.birth_date)::int) > (EXTRACT(MONTH FROM %s::date)::int, EXTRACT(DAY FROM %s::date)::int) THEN 1 ELSE 0 END) "+
				"WHEN c.birth_date IS NULL AND c.birth_year IS NOT NULL AND c.birth_year <= EXTRACT(YEAR FROM %s::date)::int THEN "+
				"(EXTRACT(YEAR FROM %s::date)::int - c.birth_year::int) "+
				"ELSE NULL END",
			todayParam, todayParam, todayParam, todayParam, todayParam, todayParam,
		)
		if operator == "EXISTS" {
			want, ok := val.(bool)
			if !ok {
				return "", ErrInvalidValue
			}
			if want {
				return fmt.Sprintf("((%s) IS NOT NULL)", ageExpr), nil
			}
			return fmt.Sprintf("((%s) IS NULL)", ageExpr), nil
		}
		return compileComputedAge(ageExpr, operator, val, c)

	default:
		return "", fmt.Errorf("%w: %s", ErrUnknownField, field)
	}
}

func compileNumericColumn(col, sqlType, operator string, val any, minBound, maxBound int, c *compiler) (string, error) {
	switch operator {
	case "EQ", "NE", "GT", "GTE", "LT", "LTE":
		iv, ok := parseBoundedInt(val, minBound, maxBound)
		if !ok {
			return "", ErrInvalidValue
		}
		p := c.bind(iv)
		if operator == "NE" {
			return fmt.Sprintf("COALESCE(%s IS NOT NULL AND %s <> %s::%s, FALSE)", col, col, p, sqlType), nil
		}
		return fmt.Sprintf("COALESCE(%s %s %s::%s, FALSE)", col, sqlCompOp(operator), p, sqlType), nil
	case "IN":
		items, err := parseUniqueSlice(val, c.opts.MaxINItems, func(x any) (int, bool) {
			return parseBoundedInt(x, minBound, maxBound)
		})
		if err != nil {
			return "", err
		}
		p := c.bind(items)
		return fmt.Sprintf("COALESCE(%s = ANY(%s::%s[]), FALSE)", col, p, sqlType), nil
	case "BETWEEN":
		lo, hi, err := parseIntBounds(val, minBound, maxBound)
		if err != nil {
			return "", err
		}
		pLo := c.bind(lo)
		pHi := c.bind(hi)
		return fmt.Sprintf("COALESCE(%s >= %s::%s AND %s <= %s::%s, FALSE)", col, pLo, sqlType, col, pHi, sqlType), nil
	default:
		return "", ErrInvalidOperatorForType
	}
}

func compileDateColumn(col, operator string, val any, c *compiler) (string, error) {
	switch operator {
	case "EQ", "NE", "GT", "GTE", "LT", "LTE":
		d, ok := parseISODateStrict(val)
		if !ok {
			return "", ErrInvalidValue
		}
		p := c.bind(d)
		if operator == "NE" {
			return fmt.Sprintf("COALESCE(%s IS NOT NULL AND %s <> %s::date, FALSE)", col, col, p), nil
		}
		return fmt.Sprintf("COALESCE(%s %s %s::date, FALSE)", col, sqlCompOp(operator), p), nil
	case "BETWEEN":
		lo, hi, err := parseDateBounds(val)
		if err != nil {
			return "", err
		}
		pLo := c.bind(lo)
		pHi := c.bind(hi)
		return fmt.Sprintf("COALESCE(%s >= %s::date AND %s <= %s::date, FALSE)", col, pLo, col, pHi), nil
	default:
		return "", ErrInvalidOperatorForType
	}
}

func compileComputedAge(ageExpr, operator string, val any, c *compiler) (string, error) {
	switch operator {
	case "EQ", "NE", "GT", "GTE", "LT", "LTE":
		age, ok := parseBoundedInt(val, 0, 130)
		if !ok {
			return "", ErrInvalidValue
		}
		p := c.bind(age)
		if operator == "NE" {
			return fmt.Sprintf("COALESCE((%s) IS NOT NULL AND (%s) <> %s::int, FALSE)", ageExpr, ageExpr, p), nil
		}
		return fmt.Sprintf("COALESCE((%s) %s %s::int, FALSE)", ageExpr, sqlCompOp(operator), p), nil
	case "IN":
		items, err := parseUniqueSlice(val, c.opts.MaxINItems, func(x any) (int, bool) {
			return parseBoundedInt(x, 0, 130)
		})
		if err != nil {
			return "", err
		}
		p := c.bind(items)
		return fmt.Sprintf("COALESCE((%s) = ANY(%s::int[]), FALSE)", ageExpr, p), nil
	case "BETWEEN":
		lo, hi, err := parseIntBounds(val, 0, 130)
		if err != nil {
			return "", err
		}
		pLo := c.bind(lo)
		pHi := c.bind(hi)
		return fmt.Sprintf("COALESCE((%s) >= %s::int AND (%s) <= %s::int, FALSE)", ageExpr, pLo, ageExpr, pHi), nil
	default:
		return "", ErrInvalidOperatorForType
	}
}

func (c *compiler) compileCustomLeaf(key, operator string, val any) (string, error) {
	if !customKeyPattern.MatchString(key) {
		return "", ErrInvalidCustomKey
	}
	if c.registry == nil {
		return "", ErrUnknownCustomAttribute
	}
	def, ok := c.registry.LookupCustomAttribute(key)
	if !ok {
		return "", fmt.Errorf("%w: %s", ErrUnknownCustomAttribute, key)
	}
	if !def.IsFilterable {
		return "", fmt.Errorf("%w: %s", ErrAttributeNotFilterable, key)
	}
	if !def.IsActive {
		if !c.opts.AllowDeactivatedOnSavedSegment {
			return "", fmt.Errorf("%w: %s", ErrInactiveCustomAttribute, key)
		}
		c.warnings = append(c.warnings, Warning{
			Code:    "DEACTIVATED_CUSTOM_ATTRIBUTE",
			Field:   "custom." + key,
			Message: "custom attribute definition is deactivated",
		})
	}

	if operator == "EXISTS" {
		want, ok := val.(bool)
		if !ok {
			return "", ErrInvalidValue
		}
		presenceExpr := customValidPresenceExpr(key, def.DataType, c)
		if want {
			return presenceExpr, nil
		}
		return "NOT (" + presenceExpr + ")", nil
	}

	switch def.DataType {
	case TypeString, TypeEnum:
		return compileCustomStringOrEnum(key, def, operator, val, c)
	case TypeNumber:
		return compileCustomNumber(key, operator, val, c)
	case TypeDate:
		return compileCustomDate(key, operator, val, c)
	case TypeBoolean:
		if operator != "EQ" && operator != "NE" {
			return "", ErrInvalidOperatorForType
		}
		bVal, ok := val.(bool)
		if !ok {
			return "", ErrInvalidValue
		}
		payload, _ := json.Marshal(map[string]bool{key: bVal})
		pJSON := c.bind(string(payload))
		pKey := c.bind(key)
		if operator == "EQ" {
			return fmt.Sprintf("(c.custom_attributes @> %s::jsonb AND COALESCE(jsonb_typeof(c.custom_attributes -> %s::text) = 'boolean', FALSE))", pJSON, pKey), nil
		}
		return fmt.Sprintf("COALESCE(jsonb_typeof(c.custom_attributes -> %s::text) = 'boolean' AND NOT (c.custom_attributes @> %s::jsonb), FALSE)", pKey, pJSON), nil
	case TypeStringArray:
		if operator != "CONTAINS" {
			return "", ErrInvalidOperatorForType
		}
		s, ok := val.(string)
		if !ok || s == "" {
			return "", ErrInvalidValue
		}
		payload, _ := json.Marshal(map[string][]string{key: {s}})
		pJSON := c.bind(string(payload))
		pKey := c.bind(key)
		return fmt.Sprintf("(c.custom_attributes @> %s::jsonb AND COALESCE(jsonb_typeof(c.custom_attributes -> %s::text) = 'array', FALSE))", pJSON, pKey), nil
	default:
		return "", ErrInvalidOperatorForType
	}
}

func customValidPresenceExpr(key string, dt AttributeDataType, c *compiler) string {
	pKey := c.bind(key)
	switch dt {
	case TypeString, TypeEnum:
		return fmt.Sprintf("COALESCE(jsonb_typeof(c.custom_attributes -> %s::text) = 'string' AND (c.custom_attributes ->> %s::text) <> '', FALSE)", pKey, pKey)
	case TypeNumber:
		return fmt.Sprintf("COALESCE(jsonb_typeof(c.custom_attributes -> %s::text) = 'number', FALSE)", pKey)
	case TypeBoolean:
		return fmt.Sprintf("COALESCE(jsonb_typeof(c.custom_attributes -> %s::text) = 'boolean', FALSE)", pKey)
	case TypeDate:
		return fmt.Sprintf(
			"COALESCE(jsonb_typeof(c.custom_attributes -> %s::text) = 'string' AND (c.custom_attributes ->> %s::text) ~ '^[0-9]{4}-(0[1-9]|1[0-2])-(0[1-9]|[12][0-9]|3[01])$' AND pg_input_is_valid(c.custom_attributes ->> %s::text, 'date'), FALSE)",
			pKey, pKey, pKey,
		)
	case TypeStringArray:
		return fmt.Sprintf("COALESCE(jsonb_typeof(c.custom_attributes -> %s::text) = 'array' AND jsonb_array_length(c.custom_attributes -> %s::text) > 0, FALSE)", pKey, pKey)
	default:
		return "FALSE"
	}
}

func compileCustomStringOrEnum(key string, def CustomAttributeDef, operator string, val any, c *compiler) (string, error) {
	validateEnum := func(v any) (string, bool) {
		s, ok := v.(string)
		if !ok || s == "" {
			return "", false
		}
		if def.DataType == TypeEnum && len(def.EnumValues) > 0 {
			for _, allowed := range def.EnumValues {
				if allowed == s {
					return s, true
				}
			}
			return "", false
		}
		return s, true
	}

	switch operator {
	case "EQ", "NE":
		s, ok := validateEnum(val)
		if !ok {
			return "", ErrInvalidValue
		}
		payload, _ := json.Marshal(map[string]string{key: s})
		pJSON := c.bind(string(payload))
		pKey := c.bind(key)
		if operator == "EQ" {
			return fmt.Sprintf("(c.custom_attributes @> %s::jsonb AND COALESCE(jsonb_typeof(c.custom_attributes -> %s::text) = 'string', FALSE))", pJSON, pKey), nil
		}
		return fmt.Sprintf("COALESCE(jsonb_typeof(c.custom_attributes -> %s::text) = 'string' AND (c.custom_attributes ->> %s::text) <> '' AND NOT (c.custom_attributes @> %s::jsonb), FALSE)", pKey, pKey, pJSON), nil

	case "IN":
		items, err := parseUniqueSlice(val, c.opts.MaxINItems, validateEnum)
		if err != nil {
			return "", err
		}
		pKey := c.bind(key)
		clauses := make([]string, 0, len(items))
		for _, item := range items {
			payload, _ := json.Marshal(map[string]string{key: item})
			pJSON := c.bind(string(payload))
			clauses = append(clauses, fmt.Sprintf("c.custom_attributes @> %s::jsonb", pJSON))
		}
		return fmt.Sprintf("((%s) AND COALESCE(jsonb_typeof(c.custom_attributes -> %s::text) = 'string', FALSE))", strings.Join(clauses, " OR "), pKey), nil

	default:
		return "", ErrInvalidOperatorForType
	}
}

func compileCustomNumber(key, operator string, val any, c *compiler) (string, error) {
	numExpr := func(pKey string) string {
		return fmt.Sprintf("CASE WHEN jsonb_typeof(c.custom_attributes -> %s::text) = 'number' THEN (c.custom_attributes ->> %s::text)::numeric ELSE NULL END", pKey, pKey)
	}

	switch operator {
	case "EQ", "NE", "GT", "GTE", "LT", "LTE":
		_, numStr, ok := parseFloatValue(val)
		if !ok {
			return "", ErrInvalidValue
		}
		pKey := c.bind(key)
		pVal := c.bind(numStr)
		expr := numExpr(pKey)
		if operator == "NE" {
			return fmt.Sprintf("COALESCE((%s) IS NOT NULL AND (%s) <> %s::numeric, FALSE)", expr, expr, pVal), nil
		}
		return fmt.Sprintf("COALESCE((%s) %s %s::numeric, FALSE)", expr, sqlCompOp(operator), pVal), nil

	case "BETWEEN":
		arr, ok := val.([]any)
		if !ok || len(arr) != 2 {
			return "", ErrInvalidValue
		}
		fLo, sLo, okLo := parseFloatValue(arr[0])
		fHi, sHi, okHi := parseFloatValue(arr[1])
		if !okLo || !okHi {
			return "", ErrInvalidValue
		}
		if fLo > fHi {
			return "", ErrInvalidBetweenRange
		}
		pKey := c.bind(key)
		pLo := c.bind(sLo)
		pHi := c.bind(sHi)
		expr := numExpr(pKey)
		return fmt.Sprintf("COALESCE((%s) >= %s::numeric AND (%s) <= %s::numeric, FALSE)", expr, pLo, expr, pHi), nil

	default:
		return "", ErrInvalidOperatorForType
	}
}

func compileCustomDate(key, operator string, val any, c *compiler) (string, error) {
	dateExpr := func(pKey string) string {
		return fmt.Sprintf(
			"CASE WHEN jsonb_typeof(c.custom_attributes -> %s::text) = 'string' AND (c.custom_attributes ->> %s::text) ~ '^[0-9]{4}-(0[1-9]|1[0-2])-(0[1-9]|[12][0-9]|3[01])$' AND pg_input_is_valid(c.custom_attributes ->> %s::text, 'date') THEN (c.custom_attributes ->> %s::text)::date ELSE NULL END",
			pKey, pKey, pKey, pKey,
		)
	}

	switch operator {
	case "EQ", "NE", "GT", "GTE", "LT", "LTE":
		d, ok := parseISODateStrict(val)
		if !ok {
			return "", ErrInvalidValue
		}
		pKey := c.bind(key)
		pVal := c.bind(d)
		expr := dateExpr(pKey)
		if operator == "NE" {
			return fmt.Sprintf("COALESCE((%s) IS NOT NULL AND (%s) <> %s::date, FALSE)", expr, expr, pVal), nil
		}
		return fmt.Sprintf("COALESCE((%s) %s %s::date, FALSE)", expr, sqlCompOp(operator), pVal), nil

	case "BETWEEN":
		lo, hi, err := parseDateBounds(val)
		if err != nil {
			return "", err
		}
		pKey := c.bind(key)
		pLo := c.bind(lo)
		pHi := c.bind(hi)
		expr := dateExpr(pKey)
		return fmt.Sprintf("COALESCE((%s) >= %s::date AND (%s) <= %s::date, FALSE)", expr, pLo, expr, pHi), nil

	default:
		return "", ErrInvalidOperatorForType
	}
}

func sqlCompOp(operator string) string {
	switch operator {
	case "EQ":
		return "="
	case "NE":
		return "<>"
	case "GT":
		return ">"
	case "GTE":
		return ">="
	case "LT":
		return "<"
	case "LTE":
		return "<="
	default:
		return ""
	}
}

func parseGender(v any) (string, bool) {
	s, ok := v.(string)
	if !ok {
		return "", false
	}
	switch s {
	case "MALE", "FEMALE", "OTHER", "UNKNOWN":
		return s, true
	default:
		return "", false
	}
}

func parsePositiveInt(v any) (int, bool) {
	n, ok := parseIntValue(v)
	return n, ok && n > 0
}

func parseBoundedInt(v any, minVal, maxVal int) (int, bool) {
	n, ok := parseIntValue(v)
	return n, ok && n >= minVal && n <= maxVal
}

func parseUniqueSlice[T comparable](v any, maxItems int, elemFn func(any) (T, bool)) ([]T, error) {
	arr, ok := v.([]any)
	if !ok || len(arr) == 0 || len(arr) > maxItems {
		return nil, ErrInvalidValue
	}
	seen := make(map[T]struct{}, len(arr))
	out := make([]T, 0, len(arr))
	for _, raw := range arr {
		item, ok := elemFn(raw)
		if !ok {
			return nil, ErrInvalidValue
		}
		if _, dup := seen[item]; dup {
			return nil, ErrInvalidValue
		}
		seen[item] = struct{}{}
		out = append(out, item)
	}
	return out, nil
}

func parseIntBounds(v any, minAllowed, maxAllowed int) (int, int, error) {
	arr, ok := v.([]any)
	if !ok || len(arr) != 2 {
		return 0, 0, ErrInvalidValue
	}
	lo, okLo := parseBoundedInt(arr[0], minAllowed, maxAllowed)
	hi, okHi := parseBoundedInt(arr[1], minAllowed, maxAllowed)
	if !okLo || !okHi {
		return 0, 0, ErrInvalidValue
	}
	if lo > hi {
		return 0, 0, ErrInvalidBetweenRange
	}
	return lo, hi, nil
}

func parseDateBounds(v any) (string, string, error) {
	arr, ok := v.([]any)
	if !ok || len(arr) != 2 {
		return "", "", ErrInvalidValue
	}
	lo, okLo := parseISODateStrict(arr[0])
	hi, okHi := parseISODateStrict(arr[1])
	if !okLo || !okHi {
		return "", "", ErrInvalidValue
	}
	if lo > hi {
		return "", "", ErrInvalidBetweenRange
	}
	return lo, hi, nil
}
