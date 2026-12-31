package crm

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/mtmdi/sms-hub/internal/domain/filterast"
	"github.com/mtmdi/sms-hub/internal/domain/jalali"
	db "github.com/mtmdi/sms-hub/internal/platform/db/sqlcgen"
)

func compile(ast any, reg filterast.MapRegistry, at time.Time) (filterast.CompiledQuery, error) {
	root, e := filterast.Parse(encode(ast))
	count := 0
	var valid func(filterast.Node) bool
	valid = func(n filterast.Node) bool {
		count++
		if count > 100 || n.Operator == "BETWEEN" || n.Predicate == "clicked_campaign" && !validID(n.CampaignID, '7') {
			return false
		}
		for _, child := range n.Children {
			if !valid(child) {
				return false
			}
		}
		return true
	}
	if e != nil || !valid(root) {
		return filterast.CompiledQuery{}, badAST
	}
	c, e := filterast.Compile(root, reg, at, filterast.CompileOptions{MaxDepth: 8, MaxPredicates: 100, MaxGroupChildren: 20, MaxINItems: 100, StrictWireOnly: true})
	if e != nil {
		return filterast.CompiledQuery{}, badAST
	}
	return c, nil
}

type Preview struct {
	Matched     int64 `json:"matched_total"`
	Excluded    int64 `json:"opted_out_excluded"`
	Blacklisted int64 `json:"known_blacklisted_count"`
	Reachable   int64 `json:"reachable_estimate"`
}

func suppression(c *filterast.CompiledQuery, b string) string {
	if b == "" {
		return "c.opt_out_marketing"
	}
	c.Args = append(c.Args, b)
	return fmt.Sprintf("(c.opt_out_marketing OR EXISTS(SELECT FROM contact_business_consents bc WHERE bc.contact_id=c.contact_id AND bc.business_id=$%d AND bc.opted_out))", len(c.Args))
}
func preview(ctx context.Context, tx pgx.Tx, c filterast.CompiledQuery, b string) (raw, error) {
	excluded := suppression(&c, b)
	var p Preview
	e := tx.QueryRow(ctx, `SELECT count(*),count(*) FILTER(WHERE `+excluded+`),
 count(*) FILTER(WHERE NOT `+excluded+` AND c.telecom_blacklisted)
 FROM contacts c WHERE c.deleted_at IS NULL AND (`+c.WhereSQL+")", c.Args...).Scan(&p.Matched, &p.Excluded, &p.Blacklisted)
	p.Reachable = p.Matched - p.Excluded - p.Blacklisted
	return encode(p), e
}

type SnapshotRequest struct {
	BusinessID               string
	CampaignID, SegmentID    string
	Revision, SegmentVersion int64
	At                       time.Time
	ExcludeBlacklisted       *bool
	AttributeKeys            []string
}
type Recipient struct {
	ContactID           string         `json:"contact_id"`
	Phone               string         `json:"phone_e164"`
	Blacklisted         bool           `json:"telecom_blacklisted"`
	FirstName, LastName *string        `json:"-"`
	Profile             map[string]any `json:"profile_snapshot"`
}
type Audience struct {
	Recipients            []Recipient
	KnownBlacklistedCount int
}
type AudienceSnapshotMaterializer interface {
	MaterializeSegmentAudience(context.Context, pgx.Tx, SnapshotRequest) (Audience, error)
}

func bucket(date string, year int, at time.Time) any {
	if year < 1 && date == "" {
		return nil
	}
	age := at.In(jalali.TehranLocation()).Year() - year
	if date != "" {
		d, e := time.Parse(time.DateOnly, date)
		if e != nil {
			return nil
		}
		if date > at.In(jalali.TehranLocation()).Format(time.DateOnly) {
			return nil
		}
		age = jalali.ComputeAge(d, at)
	}
	if age < 0 {
		return nil
	}
	for i, end := range []int{17, 24, 34, 44, 54, 64} {
		if age <= end {
			return []string{"0-17", "18-24", "25-34", "35-44", "45-54", "55-64"}[i]
		}
	}
	return "65+"
}
func freeze(m object, r SnapshotRequest, reg filterast.MapRegistry) Recipient {
	attrs := object{}
	values, _ := m["custom_attributes"].(object)
	for k, v := range values {
		d := reg[k]
		if d.IsActive && d.IsFilterable && slices.Contains(r.AttributeKeys, k) {
			attrs[k] = v
		}
	}
	name := func(v any) *string {
		if s, ok := v.(string); ok {
			return &s
		}
		return nil
	}
	return Recipient{ContactID: str(m["contact_id"]), Phone: str(m["phone_e164"]), FirstName: name(m["first_name"]), LastName: name(m["last_name"]), Blacklisted: m["telecom_blacklisted"] == true,
		Profile: object{"schema_version": 1, "gender": m["gender"], "province_id": m["province_id"], "city_id": m["city_id"], "age_bucket": bucket(str(m["birth_date"]), int(integer(m["birth_year"])), r.At), "custom_attributes": attrs}}
}

// CMP owns the repeatable-read transaction, revision lock and publication.
func (s *Service) MaterializeSegmentAudience(ctx context.Context, tx pgx.Tx, r SnapshotRequest) (Audience, error) {
	if !validID(r.CampaignID, '7') || !validID(r.SegmentID, '7') || r.Revision < 1 || r.SegmentVersion < 1 || r.At.IsZero() || r.ExcludeBlacklisted == nil {
		return Audience{}, invalid
	}
	var isolation string
	if e := tx.QueryRow(ctx, "SHOW transaction_isolation").Scan(&isolation); e != nil {
		return Audience{}, e
	}
	if isolation != "repeatable read" && isolation != "serializable" {
		return Audience{}, invalid
	}
	q := db.New(tx)
	b, e := q.CRMSegment(ctx, r.SegmentID)
	if e != nil {
		return Audience{}, e
	}
	m, e := decode(b)
	if e != nil || integer(m["segment_version"]) != r.SegmentVersion {
		return Audience{}, stale
	}
	reg, e := registry(ctx, q)
	if e != nil {
		return Audience{}, e
	}
	c, e := compile(m["filter_ast"], reg, r.At)
	if e != nil {
		return Audience{}, e
	}
	excluded := suppression(&c, r.BusinessID)
	rows, e := tx.Query(ctx, `SELECT to_jsonb(c) FROM contacts c WHERE c.deleted_at IS NULL AND NOT `+excluded+` AND (`+c.WhereSQL+") ORDER BY c.contact_id ASC", c.Args...)
	if e != nil {
		return Audience{}, e
	}
	defer rows.Close()
	var out Audience
	for rows.Next() {
		var data raw
		if e = rows.Scan(&data); e != nil {
			return Audience{}, e
		}
		profile, e := decode(data)
		if e != nil {
			return Audience{}, e
		}
		item := freeze(profile, r, reg)
		if item.Blacklisted {
			out.KnownBlacklistedCount++
			if *r.ExcludeBlacklisted {
				continue
			}
		}
		out.Recipients = append(out.Recipients, item)
	}
	if e = rows.Err(); e != nil {
		return Audience{}, e
	}
	return out, nil
}
