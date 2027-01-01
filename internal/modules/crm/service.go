package crm

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"net/url"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	db "github.com/mtmdi/sms-hub/internal/platform/db/sqlcgen"
	"github.com/mtmdi/sms-hub/internal/platform/httpx"
)

const (
	contacts   = "contacts"
	attributes = "custom-attributes"
	segments   = "segments"
	optout     = "opt-out"
	previewOp  = "preview"
)

type request struct {
	business                            string
	kind, method, actor, id, key, match string
	body                                object
	query                               url.Values
}

func identity(m object) string {
	for _, k := range []string{"tag_id", "contact_id", "attribute_key", "segment_id"} {
		if s := str(m[k]); s != "" {
			return s
		}
	}
	return ""
}
func etag(m object) string {
	at, e := time.Parse(time.RFC3339Nano, str(m["updated_at"]))
	if e != nil {
		return ""
	}
	return httpx.StrongETag(identity(m)+":"+strconv.FormatInt(integer(m["row_version"]), 10), at)
}
func current(ctx context.Context, q *db.Queries, kind, id string, lock bool) (raw, error) {
	switch kind {
	case contacts:
		if lock {
			return q.CRMLockContact(ctx, id)
		}
		return q.CRMContact(ctx, id)
	case attributes:
		return q.CRMAttribute(ctx, id)
	case segments:
		if lock {
			return q.CRMLockSegment(ctx, id)
		}
		return q.CRMSegment(ctx, id)
	}
	return nil, bad
}
func (s *Service) execute(ctx context.Context, r request) (raw, error) {
	opts := pgx.TxOptions{}
	if r.kind == previewOp {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, 2*time.Second)
		defer cancel()
		opts.IsoLevel = pgx.RepeatableRead
	}
	var result raw
	e := pgx.BeginTxFunc(ctx, s.pool, opts, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "SET LOCAL TIME ZONE 'UTC'"); err != nil {
			return err
		}
		var err error
		if r.business != "" {
			var exists bool
			if err = tx.QueryRow(ctx, "SELECT EXISTS(SELECT FROM businesses WHERE business_id=$1)", r.business).Scan(&exists); err != nil {
				return err
			}
			if !exists {
				return fault("ERR-BIZ-001")
			}
		}
		result, err = s.apply(ctx, tx, r)
		if err == nil && r.business != "" && r.kind == optout {
			err = tx.QueryRow(ctx, "SELECT $1::jsonb || jsonb_build_object('business_id',business_id,'opt_out_marketing',event_type='OPT_OUT','opt_out_at',occurred_at) FROM consent_audit_logs WHERE consent_event_id=($1::jsonb->>'consent_event_id')::uuid AND business_id=$2", []byte(result), r.business).Scan(&result)
		}
		if err == nil && r.business != "" && r.kind == contacts && r.method == "GET" {
			list := r.id == ""
			err = tx.QueryRow(ctx, `WITH src AS (SELECT value AS c,ordinality FROM jsonb_array_elements(CASE WHEN $3 THEN $1::jsonb->'data' ELSE jsonb_build_array($1::jsonb) END) WITH ORDINALITY),
 data AS (SELECT jsonb_agg(c||jsonb_build_object('business_id',$2::uuid,'effective_opt_out_marketing',(c->>'opt_out_marketing')::boolean OR coalesce(b.opted_out,false)) ORDER BY ordinality) a FROM src LEFT JOIN contact_business_consents b ON b.contact_id=(c->>'contact_id')::uuid AND b.business_id=$2)
 SELECT CASE WHEN $3 THEN jsonb_set($1::jsonb,'{data}',coalesce(a,'[]')) ELSE a->0 END FROM data`, []byte(result), r.business, list).Scan(&result)
		}
		return err
	})
	if errors.Is(e, pgx.ErrNoRows) {
		switch r.kind {
		case attributes:
			e = fault("ERR-CRM-002")
		case segments:
			e = fault("ERR-CRM-007")
		default:
			e = fault("ERR-CRM-005")
		}
	}
	return result, e
}
func (s *Service) apply(ctx context.Context, tx pgx.Tx, r request) (raw, error) {
	q := db.New(tx)
	if r.kind == "tags" || r.kind == "contact_tags" {
		return s.tags(ctx, q, r)
	}
	if r.method == "GET" {
		if r.id != "" {
			return current(ctx, q, r.kind, r.id, false)
		}
		return s.list(ctx, q, r, "", "")
	}
	if r.kind == previewOp {
		reg, e := registry(ctx, q)
		if e != nil {
			return nil, e
		}
		c, e := compile(r.body["filter_ast"], reg, time.Now())
		if e != nil {
			return nil, e
		}
		return preview(ctx, tx, c, r.business)
	}
	id := r.id
	var old object
	var keys [][]byte
	if r.method == "POST" {
		key := mac(s.key, "POST", r.kind, r.actor, r.id, r.key)
		fp := mac(s.key, "match", string(key), string(encode(r.body)))
		prior, e := marker(ctx, q, key, fp)
		if e != nil {
			return nil, e
		}
		if prior != "" {
			if r.kind == optout {
				return q.CRMReceipt(ctx, db.CRMReceiptParams{SourceEventKey: key, ContactID: prior})
			}
			return current(ctx, q, r.kind, prior, false)
		}
		keys = [][]byte{key, fp}
		if r.kind == attributes {
			id = str(r.body["attribute_key"])
		} else if r.kind != optout {
			id = uuid()
		}
	} else {
		b, e := current(ctx, q, r.kind, id, true)
		if e != nil {
			return nil, e
		}
		old, e = decode(b)
		if e != nil {
			return nil, e
		}
		if r.match != etag(old) {
			return nil, stale
		}
		keys = [][]byte{mac(s.key, "patch", uuid())}
	}
	var result raw
	var err error
	if r.kind == optout {
		result, err = consent(ctx, q, db.CRMConsentParams{BusinessID: uid(r.business), ContactID: id, ConsentEventID: uuid(), OccurredAt: time.Now().UTC(), ActorUserID: uid(r.actor), Source: "ADMIN", EventType: "OPT_OUT", SourceEventKey: keys[0]})
	} else {
		result, err = save(ctx, q, r, id, old)
	}
	if err != nil {
		return nil, err
	}
	return result, audit(ctx, q, r.actor, id, r.method+" "+r.kind, keys...)
}
func save(ctx context.Context, q *db.Queries, r request, id string, old object) (raw, error) {
	m := object{"gender": "UNKNOWN", "custom_attributes": object{}, "is_active": true}
	maps.Copy(m, old)
	maps.Copy(m, r.body)
	switch r.kind {
	case attributes:
		a, e := attribute(m, old)
		if e != nil {
			return nil, e
		}
		if old == nil {
			return q.CRMCreateAttribute(ctx, a)
		}
		changed := false
		for k, v := range r.body {
			if string(encode(old[k])) != string(encode(v)) {
				changed = true
			}
		}
		if !changed {
			return encode(old), nil
		}
		return q.CRMUpdateAttribute(ctx, db.CRMUpdateAttributeParams{AttributeKey: id, DisplayLabelFa: a.DisplayLabelFa, IsFilterable: a.IsFilterable, IsActive: a.IsActive, EnumOptions: a.EnumOptions})
	case contacts:
		m["contact_id"] = id
		if r.body["birth_date"] != nil {
			if _, ok := r.body["birth_year"]; !ok {
				delete(m, "birth_year")
			}
			if _, ok := r.body["age_recorded_at"]; !ok {
				delete(m, "age_recorded_at")
			}
		}
		a, e := profile(m, time.Now())
		if e != nil {
			return nil, e
		}
		if _, ok := r.body["custom_attributes"]; ok {
			reg, e := registry(ctx, q)
			if e != nil {
				return nil, e
			}
			if e = validateCustom(m["custom_attributes"].(object), reg); e != nil {
				return nil, e
			}
		}
		_, province := r.body["province_id"]
		_, city := r.body["city_id"]
		if a.ProvinceID.Valid && (province || city) {
			ok, e := q.CRMGeoValid(ctx, db.CRMGeoValidParams{Province: a.ProvinceID.Int16, City: a.CityID.Int32})
			if e != nil {
				return nil, e
			}
			if !ok {
				return nil, incompatible
			}
		}
		if old == nil {
			return q.CRMCreateContact(ctx, a)
		}
		return q.CRMUpdateContact(ctx, db.CRMUpdateContactParams{ContactID: id, PhoneE164: a.PhoneE164, FirstName: a.FirstName, LastName: a.LastName, Gender: a.Gender, BirthDate: a.BirthDate, BirthYear: a.BirthYear, AgeRecordedAt: a.AgeRecordedAt, ProvinceID: a.ProvinceID, CityID: a.CityID, CustomAttributes: a.CustomAttributes, RowVersion: integer(old["row_version"])})
	case segments:
		if str(m["name"]) == "" {
			return nil, invalid
		}
		reg, e := registry(ctx, q)
		if e != nil {
			return nil, e
		}
		if _, e = compile(m["filter_ast"], reg, time.Now()); e != nil {
			return nil, e
		}
		if old == nil {
			return q.CRMCreateSegment(ctx, db.CRMCreateSegmentParams{SegmentID: id, Name: str(m["name"]), CreatedBy: r.actor, FilterAst: encode(m["filter_ast"])})
		}
		return q.CRMUpdateSegment(ctx, db.CRMUpdateSegmentParams{SegmentID: id, Name: str(m["name"]), FilterAst: encode(m["filter_ast"])})
	}
	return nil, bad
}

func (s *Service) ListByTag(ctx context.Context, actor, tag, search, cursor string) (json.RawMessage, error) {
	if !slugPattern.MatchString(tag) {
		return nil, invalid
	}
	params := url.Values{}
	if cursor != "" {
		params.Set("cursor", cursor)
	}
	return s.list(ctx, db.New(s.pool), request{actor: actor, kind: contacts, query: params}, tag, clean(search))
}
func (s *Service) list(ctx context.Context, q *db.Queries, r request, tag, search string) (raw, error) {
	v := r.query
	limit := 20
	var opt pgtype.Bool
	var province, city int
	for k, values := range v {
		if len(values) != 1 || values[0] == "" {
			return nil, bad
		}
		value := values[0]
		switch k {
		case "limit":
			n, e := strconv.Atoi(value)
			if e != nil || n < 1 || n > 100 {
				return nil, bad
			}
			limit = n
		case "q":
			if r.kind != contacts || len([]rune(value)) > 100 {
				return nil, bad
			}
			search = normalizedQuery(value)
			if search == "" {
				return nil, bad
			}
		case "tag_id":
			if r.kind != contacts || !validID(value, '7') {
				return nil, bad
			}
			tag = value
		case "cursor":
		case "is_active", "opt_out_marketing":
			if !(r.kind == attributes && k == "is_active" || r.kind == contacts && k == "opt_out_marketing") || value != "true" && value != "false" {
				return nil, bad
			}
			opt = pgtype.Bool{Bool: value == "true", Valid: true}
		case "province_id", "city_id":
			n, e := strconv.Atoi(value)
			if r.kind != contacts || e != nil || n < 1 || n > 2147483647 {
				return nil, bad
			}
			if k == "province_id" {
				if n > 32767 {
					return nil, bad
				}
				province = n
			} else {
				city = n
			}
		case "gender":
			if r.kind != contacts {
				return nil, bad
			}
			switch value {
			case "MALE", "FEMALE", "OTHER", "UNKNOWN":
			default:
				return nil, bad
			}
		default:
			return nil, bad
		}
	}
	token := v.Get("cursor")
	v.Del("cursor")
	v.Del("limit")
	scope := string(encode([]string{r.actor, r.kind, v.Encode(), tag, search}))
	b := boundary{At: time.Date(9999, 12, 31, 23, 59, 59, 0, time.UTC), ID: "ffffffff-ffff-ffff-ffff-ffffffffffff"}
	if r.kind == attributes {
		b.ID = ""
	}
	var e error
	if token != "" {
		b, e = s.open(scope, token)
		if e != nil {
			return nil, e
		}
	}
	var rows []raw
	size := int32(limit + 1)
	switch r.kind {
	case attributes:
		rows, e = q.CRMAttributes(ctx, db.CRMAttributesParams{Active: opt, AfterKey: b.ID, PageSize: size})
	case segments:
		rows, e = q.CRMSegments(ctx, db.CRMSegmentsParams{BeforeAt: b.At, BeforeID: b.ID, PageSize: size})
	case contacts:
		rows, e = q.CRMContacts(ctx, db.CRMContactsParams{BeforeAt: b.At, BeforeID: b.ID, Province: int16(province), City: int32(city), Sex: v.Get("gender"), Suppressed: opt, Tag: tag, Search: search, PageSize: size})
	}
	if e != nil {
		return nil, e
	}
	var next any
	if len(rows) > limit {
		rows = rows[:limit]
		last, e := decode(rows[limit-1])
		if e != nil {
			return nil, e
		}
		field := "created_at"
		if r.kind == segments {
			field = "updated_at"
		}
		at, e := time.Parse(time.RFC3339Nano, str(last[field]))
		if e != nil {
			return nil, e
		}
		next = s.cursor(scope, boundary{identity(last), at})
	}
	return encode(object{"data": rows, "meta": object{"has_more": next != nil, "next_cursor": next}}), nil
}
