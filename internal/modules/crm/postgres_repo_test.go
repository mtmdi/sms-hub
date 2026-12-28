package crm

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	db "github.com/mtmdi/sms-hub/internal/platform/db/sqlcgen"
)

type scanFunc func(...any) error

func (f scanFunc) Scan(dest ...any) error { return f(dest...) }

type resultRows struct {
	pgx.Rows
	items []raw
}

func (r *resultRows) Next() bool { return len(r.items) > 0 }
func (r *resultRows) Err() error { return nil }
func (r *resultRows) Close()     {}
func (r *resultRows) Scan(dest ...any) error {
	*dest[0].(*raw) = r.items[0]
	r.items = r.items[1:]
	return nil
}

type fixture struct {
	pgx.Tx
	t               *testing.T
	queries         []string
	events, applied int
	items           []raw
	id              string
}

func (f *fixture) QueryRow(_ context.Context, sql string, args ...any) pgx.Row {
	f.queries = append(f.queries, sql)
	return scanFunc(func(dest ...any) error {
		switch {
		case strings.Contains(sql, "SHOW transaction"):
			*dest[0].(*string) = "repeatable read"
		case strings.Contains(sql, "CRMSegment"):
			*dest[0].(*raw) = raw(`{"segment_version":1,"filter_ast":{"field":"gender","operator":"EQ","value":"MALE"}}`)
		case strings.Contains(sql, "count(*)"):
			if !strings.Contains(sql, "NOT c.opt_out_marketing AND c.telecom_blacklisted") || !strings.Contains(sql, "c.deleted_at IS NULL") || len(args) != 1 {
				f.t.Fatal("preview SQL")
			}
			for i, n := range []int64{11, 4, 2} {
				*dest[i].(*int64) = n
			}
		case strings.Contains(sql, "CRMLockContact"):
			*dest[0].(*raw) = encode(object{"contact_id": f.id, "updated_at": "2025-01-01T00:00:00Z"})
		case strings.Contains(sql, "CRMReceipt"):
			*dest[0].(*raw) = raw(`{"opt_out_marketing":true}`)
		case strings.Contains(sql, "CRMReserve"):
			*dest[0].(*bool) = true
		case strings.Contains(sql, "CRMMarker"):
			if string(args[0].([]byte)) == "different" {
				return pgx.ErrNoRows
			}
			*dest[0].(*raw) = encode(object{"id": f.id})
		default:
			f.t.Fatal(sql)
		}
		return nil
	})
}
func (f *fixture) Query(_ context.Context, sql string, args ...any) (pgx.Rows, error) {
	f.queries = append(f.queries, sql)
	if strings.Contains(sql, "CRMRegistry") {
		return &resultRows{}, nil
	}
	if strings.Contains(sql, "CRMContacts") {
		if !strings.Contains(sql, "c.created_at,c.contact_id") || strings.Contains(sql, "OFFSET") {
			f.t.Fatal("keyset")
		}
	} else if !strings.Contains(sql, "NOT c.opt_out_marketing") || !strings.Contains(sql, "ORDER BY c.contact_id ASC") {
		f.t.Fatal("snapshot SQL")
	}
	return &resultRows{items: f.items}, nil
}
func (f *fixture) Exec(_ context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	f.queries = append(f.queries, sql)
	switch {
	case strings.Contains(sql, "CRMConsent"):
		if !strings.Contains(sql, "ON CONFLICT(source_event_key) DO NOTHING") {
			f.t.Fatal("replay")
		}
		f.events++
		if f.events > 1 {
			return pgconn.NewCommandTag("INSERT 0 0"), nil
		}
	case strings.Contains(sql, "CRMApplyConsent"):
		if !strings.Contains(sql, "occurred_at DESC,(event_type='OPT_OUT') DESC") {
			f.t.Fatal("consent order")
		}
		f.applied++
	case strings.Contains(sql, "CRMAttach"):
		if !strings.Contains(sql, "ON CONFLICT DO NOTHING") {
			f.t.Fatal("attachment")
		}
	case strings.Contains(sql, "CRMDetach"):
		if !strings.Contains(sql, "DELETE FROM contact_tags") {
			f.t.Fatal("detach")
		}
	default:
		f.t.Fatal(sql)
	}
	return pgconn.NewCommandTag("INSERT 0 1"), nil
}
func TestConsentReplayAndTagQueries(t *testing.T) {
	ctx := context.Background()
	tx := &fixture{t: t, id: uuid()}
	q := db.New(tx)
	event := db.CRMConsentParams{ContactID: tx.id, ConsentEventID: uuid(), EventType: "OPT_OUT", Source: "ADMIN", ActorUserID: uid(uuid()), SourceEventKey: make([]byte, 32)}
	tag := uuid()
	for i := 0; i < 2; i++ {
		if _, e := consent(ctx, q, event); e != nil {
			t.Fatal(e)
		}
		if e := q.CRMAttach(ctx, db.CRMAttachParams{TagID: tag, ContactID: tx.id}); e != nil {
			t.Fatal(e)
		}
		if e := q.CRMDetach(ctx, db.CRMDetachParams{TagID: tag, ContactID: tx.id}); e != nil {
			t.Fatal(e)
		}
	}
	if tx.applied != 1 {
		t.Fatal("duplicate update")
	}
	for _, sql := range tx.queries {
		if strings.Contains(sql, "otp_") || strings.Contains(sql, "UPDATE consent_audit_logs") {
			t.Fatal("isolation")
		}
	}
}
func TestStaleETagAndReplayConflict(t *testing.T) {
	s := NewService(nil, nil)
	tx := &fixture{t: t, id: uuid()}
	ctx := context.Background()
	if _, e := s.apply(ctx, tx, request{kind: contacts, id: tx.id, method: "PATCH", match: "old"}); e != stale {
		t.Fatal(e)
	}
	q := db.New(tx)
	if id, e := marker(ctx, q, make([]byte, 32), []byte("same")); e != nil || id != tx.id {
		t.Fatal(e)
	}
	if _, e := marker(ctx, q, make([]byte, 32), []byte("different")); e != conflict {
		t.Fatal(e)
	}
}
func TestPreviewAndSnapshot(t *testing.T) {
	ctx := context.Background()
	s := NewService(nil, nil)
	tx := &fixture{t: t, id: uuid()}
	data, e := s.apply(ctx, tx, request{kind: previewOp, method: "POST", body: object{"filter_ast": object{"field": "gender", "operator": "EQ", "value": "MALE"}}})
	if e != nil || string(data) != `{"matched_total":11,"opted_out_excluded":4,"known_blacklisted_count":2,"reachable_estimate":5}` {
		t.Fatal(string(data), e)
	}
	tx.items = []raw{encode(object{"contact_id": tx.id, "telecom_blacklisted": true, "first_name": "test", "custom_attributes": object{"private": true}, "birth_year": 2000, "created_at": "2025-01-01T00:00:00Z"}), encode(object{"contact_id": uuid()})}
	skip := false
	r := SnapshotRequest{CampaignID: uuid(), SegmentID: uuid(), Revision: 1, SegmentVersion: 1, At: time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC), ExcludeBlacklisted: &skip}
	a, e := s.MaterializeSegmentAudience(ctx, tx, r)
	if e != nil || len(a.Recipients) != 2 || a.KnownBlacklistedCount != 1 || a.Recipients[0].Profile["age_bucket"] != "25-34" || strings.Contains(string(encode(a)), "private") {
		t.Fatal(e)
	}
	skip = true
	a, e = s.MaterializeSegmentAudience(ctx, tx, r)
	if e != nil || len(a.Recipients) != 1 || a.KnownBlacklistedCount != 1 {
		t.Fatal(e)
	}
	r.SegmentVersion = 2
	if _, e = s.MaterializeSegmentAudience(ctx, tx, r); e != stale {
		t.Fatal(e)
	}
	page, e := s.list(ctx, db.New(tx), request{kind: contacts, query: map[string][]string{"limit": {"1"}}}, "", "")
	if e != nil || !strings.Contains(string(page), `"has_more":true`) {
		t.Fatal(e)
	}
}

func TestVersionsAndUniqueViolations(t *testing.T) {
	for name, want := range map[string]string{"ux_contacts_phone_e164": "ERR-CRM-004", "custom_attribute_definitions_pkey": "ERR-CRM-001"} {
		w := httptest.NewRecorder()
		problem(w, httptest.NewRequest("POST", "/", nil), &pgconn.PgError{Code: "23505", ConstraintName: name})
		if w.Code != 409 || !strings.Contains(w.Body.String(), want) {
			t.Fatal(name)
		}
	}
	now := "2025-01-01T00:00:00Z"
	if etag(object{"updated_at": now, "row_version": json.Number("1")}) == etag(object{"updated_at": now, "row_version": json.Number("2")}) {
		t.Fatal("stale etag")
	}
}
func TestSegmentUpdateInvalidatesPreview(t *testing.T) {
	tx := &segmentTx{t: t}
	m := object{"name": "updated", "filter_ast": object{"field": "gender", "operator": "EQ", "value": "MALE"}}
	_, err := save(context.Background(), db.New(tx), request{kind: segments, body: m}, uuid(), object{"name": "old"})
	if err != nil || !tx.updated {
		t.Fatal(err)
	}
}

type segmentTx struct {
	fixture
	t       *testing.T
	updated bool
}

func (tx *segmentTx) QueryRow(_ context.Context, sql string, args ...any) pgx.Row {
	if !strings.Contains(sql, "segment_version+CASE WHEN filter_ast<>$3") || !strings.Contains(sql, "last_preview_stats=CASE WHEN filter_ast=$3") || !strings.Contains(sql, "last_preview_at=CASE WHEN filter_ast=$3") {
		tx.t.Fatal("segment version")
	}
	tx.updated = true
	return scanFunc(func(d ...any) error { *d[0].(*raw) = raw("{}"); return nil })
}
