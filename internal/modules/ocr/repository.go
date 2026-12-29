package ocr

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	db "github.com/mtmdi/sms-hub/internal/platform/db/sqlcgen"
	"github.com/mtmdi/sms-hub/internal/ports"
	"slices"
	"time"
)

type Store interface {
	Put(context.Context, string, []byte) error
	Get(context.Context, string) ([]byte, error)
	Purge(context.Context, string) error
}
type Service struct {
	Pool   *pgxpool.Pool
	Store  Store
	Broker string
}
type problem string

func (p problem) Error() string { return string(p) }

const (
	bad        problem = "ERR-SYS-001"
	invalid    problem = "ERR-SYS-006"
	stale      problem = "ERR-SYS-004"
	geometry   problem = "ERR-OCR-001"
	retired    problem = "ERR-OCR-002"
	large      problem = "ERR-OCR-003"
	absent     problem = "ERR-OCR-004"
	gone       problem = "ERR-OCR-005"
	conflict   problem = "ERR-OCR-006"
	unresolved problem = "ERR-OCR-007"
)

func hash(s string) []byte { h := sha256.Sum256([]byte(s)); return h[:] }
func audit(ctx context.Context, tx pgx.Tx, actor, action, id string, key []byte, details object) error {
	_, e := tx.Exec(ctx, `INSERT INTO audit_logs(audit_log_id,actor_user_id,action,resource_type,resource_id,operation_key,outcome,safe_details)
 VALUES($1,$2,$3,'OCR',$4,$5,'SUCCEEDED',$6)`, ports.NewEventID(), actor, action, id, key, encode(details))
	return e
}
func dictionary(ctx context.Context, tx pgx.Tx) (catalog, error) {
	var c catalog
	e := tx.QueryRow(ctx, `SELECT
 (SELECT jsonb_object_agg(attribute_key,to_jsonb(d)) FROM custom_attribute_definitions d WHERE is_active),
 (SELECT jsonb_agg(to_jsonb(p)) FROM iran_provinces p WHERE is_active),
 (SELECT jsonb_agg(to_jsonb(i)) FROM iran_cities i WHERE is_active),
 public.ocr_lookup_dictionaries()`).Scan(&c.Definitions, &c.Provinces, &c.Cities, &c.Codes)
	return c, e
}

const stagedSQL = `SELECT to_jsonb(s),b.created_at FROM staged_contacts s JOIN import_source_images i USING(source_image_id,import_batch_id)
 JOIN import_batches b USING(import_batch_id) WHERE s.import_batch_id=$1 ORDER BY i.created_at,i.source_image_id,s.source_row_index`

type staged struct {
	data                 object
	at                   time.Time
	normalized, existing object
	issues               []object
	class                string
}

func (s staged) id() string       { return str(s.data["staged_contact_id"]) }
func (s staged) decision() string { return str(s.data["approval_decision"]) }
func (s staged) changed() bool {
	if s.class != s.data["row_classification"] || str(s.data["matched_contact_version"]) != str(s.existing["row_version"]) || s.data["matched_contact_id"] != s.existing["contact_id"] {
		return true
	}
	for _, k := range append(slices.Clone(core), "custom_attributes") {
		if k == "age_recorded_at" && s.data[k] != nil && s.normalized[k] != nil {
			a, e := time.Parse(time.RFC3339Nano, str(s.data[k]))
			b, err := time.Parse(time.RFC3339Nano, str(s.normalized[k]))
			if e == nil && err == nil && a.Equal(b) {
				continue
			}
		}
		if string(encode(s.data[k])) != string(encode(s.normalized[k])) {
			return true
		}
	}
	return false
}
func evaluate(ctx context.Context, tx pgx.Tx, batch string) ([]staged, error) {
	c, e := dictionary(ctx, tx)
	if e != nil {
		return nil, e
	}
	rows, e := tx.Query(ctx, stagedSQL, batch)
	if e != nil {
		return nil, e
	}
	all, e := pgx.CollectRows(rows, func(r pgx.CollectableRow) (staged, error) { var s staged; e := r.Scan(&s.data, &s.at); return s, e })
	if e != nil {
		return nil, e
	}
	phones, ids := []string{}, []string{}
	for i := range all {
		s := &all[i]
		s.normalized, s.issues = normalize(obj(s.data["raw_extracted_payload"]), obj(s.data["reviewer_edits"]), obj(s.data["field_confidence"]), c, s.at)
		phones = append(phones, str(s.normalized["phone_e164"]))
		if n := str(obj(s.normalized["custom_attributes"])["national_code"]); n != "" {
			ids = append(ids, n)
		}
	}
	existing := map[string]object{}
	national := map[string]string{}
	rs, e := tx.Query(ctx, `SELECT to_jsonb(c) FROM contacts c WHERE phone_e164=ANY($1::text[]) OR custom_attributes->>'national_code'=ANY($2::text[]) ORDER BY contact_id FOR UPDATE`, phones, ids)
	if e != nil {
		return nil, e
	}
	defer rs.Close()
	for rs.Next() {
		var m object
		if e = rs.Scan(&m); e != nil {
			return nil, e
		}
		p := str(m["phone_e164"])
		existing[p] = m
		if n := str(obj(m["custom_attributes"])["national_code"]); n != "" {
			if national[n] != "" {
				national[n] = "conflict"
			} else {
				national[n] = p
			}
		}
	}
	if e = rs.Err(); e != nil {
		return nil, e
	}
	seen := map[string]bool{}
	owners := map[string]string{}
	for _, s := range all {
		if s.decision() == "REJECTED" {
			continue
		}
		n := str(obj(s.normalized["custom_attributes"])["national_code"])
		p := str(s.normalized["phone_e164"])
		if n != "" && p != "" {
			if owners[n] != "" && owners[n] != p {
				owners[n] = "conflict"
			} else {
				owners[n] = p
			}
		}
	}
	for i := range all {
		s := &all[i]
		p := str(s.normalized["phone_e164"])
		old := existing[p]
		s.existing = old
		n := str(obj(s.normalized["custom_attributes"])["national_code"])
		other := str(obj(old["custom_attributes"])["national_code"])
		if old["deleted_at"] != nil || n != "" && (national[n] != "" && national[n] != p || owners[n] == "conflict" || other != "" && other != n) {
			s.issues = append(s.issues, object{"field": "phone_e164", "severity": "ERROR", "code": "IDENTITY_CONFLICT"})
		}
		s.class = classify(s.normalized, old, seen[p], blocked(s.issues))
		if s.decision() != "REJECTED" && s.class != "INVALID" {
			seen[p] = true
		}
	}
	return all, nil
}
func save(ctx context.Context, tx pgx.Tx, s staged, rev int64, actor, decision string) error {
	_, e := tx.Exec(ctx, `UPDATE staged_contacts s SET phone_e164=n.phone_e164,first_name=n.first_name,last_name=n.last_name,gender=n.gender,
 birth_date=n.birth_date,birth_year=n.birth_year,age_recorded_at=n.age_recorded_at,province_id=n.province_id,city_id=n.city_id,custom_attributes=n.custom_attributes,
 row_classification=$3,validation_errors=$4,matched_contact_id=$5,matched_contact_version=$6,
 approval_decision=$7,reviewed_by=$8,reviewed_revision=$9,reviewed_at=CASE WHEN $8::uuid IS NOT NULL THEN clock_timestamp() END,updated_at=clock_timestamp()
 FROM jsonb_populate_record(NULL::staged_contacts,$2) n WHERE s.staged_contact_id=$1`, s.id(), encode(s.normalized), s.class, encode(s.issues), s.existing["contact_id"], version(s.existing["row_version"]), decision, nullString(actor), rev)
	return e
}
func nullString(s string) any {
	if s == "" {
		return nil
	}
	return s
}
func refresh(ctx context.Context, tx pgx.Tx, batch string, rev int64, selected, actor, choice string, reset bool) error {
	all, e := evaluate(ctx, tx, batch)
	if e != nil {
		return e
	}
	if len(all) == 0 {
		return unresolved
	}
	approved := 0
	for _, s := range all {
		d, by := s.decision(), str(s.data["reviewed_by"])
		if reset || s.changed() {
			d, by = "PENDING", ""
		}
		if s.id() == selected {
			d, by = choice, actor
		}
		if d == "APPROVED" {
			if s.class == "INVALID" || s.class == "IN_BATCH_DUPLICATE" || blocked(s.issues) {
				return unresolved
			}
			approved++
		}
		if e = save(ctx, tx, s, rev, by, d); e != nil {
			return e
		}
	}
	_, e = tx.Exec(ctx, `UPDATE import_batches SET status='READY_FOR_REVIEW',review_revision=$2,approved_row_count=$3,staged_row_count=$4,approved_by=NULL,approved_revision=NULL,commit_key=NULL,merge_policy=NULL,updated_at=greatest(updated_at+interval '1 microsecond',clock_timestamp()) WHERE import_batch_id=$1`, batch, rev, approved, len(all))
	return e
}

// This is the only path that can mutate master contacts. It runs after the
// asynchronous claim, in one serializable transaction with the audit record.
func finalize(ctx context.Context, tx pgx.Tx, id string) error {
	var policy, actor string
	var rev int64
	if e := tx.QueryRow(ctx, `SELECT merge_policy,approved_by,approved_revision FROM import_batches WHERE import_batch_id=$1 AND status='COMMITTING' FOR UPDATE`, id).Scan(&policy, &actor, &rev); e != nil {
		return e
	}
	all, e := evaluate(ctx, tx, id)
	if e != nil {
		return e
	}
	var approved []staged
	for _, s := range all {
		if s.decision() == "REJECTED" {
			continue
		}
		if s.decision() != "APPROVED" || s.changed() || blocked(s.issues) || s.class == "IN_BATCH_DUPLICATE" || str(s.data["reviewed_revision"]) != fmt.Sprint(rev) {
			return refresh(ctx, tx, id, rev+1, "", "", "", true)
		}
		approved = append(approved, s)
	}
	if len(approved) == 0 {
		return unresolved
	}
	for _, s := range approved {
		values, changed := merge(s.existing, s.normalized, policy)
		if !changed {
			continue
		}
		// Allowlist the fields so consent, suppression, and existing phone remain untouched.
		var sql string
		cid := str(s.existing["contact_id"])
		if cid == "" {
			cid = ports.NewEventID()
			sql = `INSERT INTO contacts(contact_id,phone_e164,first_name,last_name,gender,birth_date,birth_year,age_recorded_at,province_id,city_id,custom_attributes,source_type,source_batch_id)
 SELECT $1,n.phone_e164,n.first_name,n.last_name,coalesce(n.gender,'UNKNOWN'),n.birth_date,n.birth_year,n.age_recorded_at,n.province_id,n.city_id,n.custom_attributes,'IMAGE_OCR',$3
 FROM jsonb_populate_record(NULL::contacts,$2) n`
		} else {
			sql = `UPDATE contacts c SET first_name=n.first_name,last_name=n.last_name,gender=n.gender,birth_date=n.birth_date,birth_year=n.birth_year,age_recorded_at=n.age_recorded_at,
 province_id=n.province_id,city_id=n.city_id,custom_attributes=n.custom_attributes,source_type='IMAGE_OCR',source_batch_id=$3,row_version=c.row_version+1,updated_at=clock_timestamp()
 FROM jsonb_populate_record(NULL::contacts,$2) n WHERE c.contact_id=$1 AND c.deleted_at IS NULL`
		}
		tag, e := tx.Exec(ctx, sql, cid, encode(values), id)
		if e != nil {
			return e
		}
		if tag.RowsAffected() != 1 {
			return conflict
		}
		if e = audit(ctx, tx, actor, "OCR_MERGE", cid, hash("merge:"+s.id()), object{"batch_id": id, "policy": policy}); e != nil {
			return e
		}
	}
	q := db.New(tx)
	n, e := q.OCRComplete(ctx, id)
	if e != nil {
		return e
	}
	if n != 1 {
		return conflict
	}
	if e = audit(ctx, tx, actor, "OCR_COMPLETED", id, hash("complete:"+id), object{"count": len(approved)}); e != nil {
		return e
	}
	return q.OCRMarkPurge(ctx, id)
}
func terminal(ctx context.Context, tx pgx.Tx, id, status, reason string) error {
	if status != "CANCELLED" && status != "FAILED" {
		return errors.New("invalid terminal decision")
	}
	tag, e := tx.Exec(ctx, `UPDATE import_batches SET status=$2,failure_reason_code=$3,purge_status='PENDING',updated_at=clock_timestamp() WHERE import_batch_id=$1 AND status IN ('UPLOADED','PREPROCESSING','EXTRACTING','READY_FOR_REVIEW')`, id, status, nullString(reason))
	if e != nil {
		return e
	}
	if tag.RowsAffected() != 1 {
		return conflict
	}
	return db.New(tx).OCRMarkPurge(ctx, id)
}
func version(v any) any {
	if f, ok := v.(float64); ok {
		return int64(f)
	}
	return v
}
