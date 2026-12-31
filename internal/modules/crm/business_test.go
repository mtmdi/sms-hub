package crm

import (
	"context"
	"encoding/json"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/mtmdi/sms-hub/internal/domain/filterast"
	db "github.com/mtmdi/sms-hub/internal/platform/db/sqlcgen"
	"os"
	"testing"
	"time"
)

func TestBusinessConsent(t *testing.T) {
	ctx := context.Background()
	d := os.Getenv("SMSHUB_DISPOSABLE_PG_URL")
	if d == "" {
		t.Skip("disposable only")
	}
	cfg, e := pgxpool.ParseConfig(d)
	if e != nil || cfg.ConnConfig.Host != "127.0.0.1" || cfg.ConnConfig.Database != "smshub_ac_cmp_016" {
		t.Fatal("disposable only")
	}
	p, e := pgxpool.NewWithConfig(ctx, cfg)
	if e != nil {
		t.Fatal(e)
	}
	defer p.Close()
	tx, e := p.Begin(ctx)
	if e != nil {
		t.Fatal(e)
	}
	defer tx.Rollback(ctx)
	a, b, id := uuid(), uuid(), uuid()
	if _, e = tx.Exec(ctx, "INSERT INTO businesses(business_id,code,name_fa) VALUES($1,'mamanchin','A'),($2,'aniramed','B')", a, b); e != nil {
		t.Fatal(e)
	}
	if _, e = tx.Exec(ctx, "INSERT INTO contacts(contact_id,phone_e164,source_type) VALUES($1,'+989000000019','MANUAL')", id); e != nil {
		t.Fatal(e)
	}
	for i, kind := range []string{"OPT_OUT", "OPT_IN"} {
		_, e = consent(ctx, db.New(tx), db.CRMConsentParams{BusinessID: uid(a), ContactID: id, ConsentEventID: uuid(), Source: "INTERNAL_API", EventType: kind, SourceEventKey: mac([]byte("test"), id, kind), OccurredAt: time.Now().UTC()})
		if e != nil {
			t.Fatal(e)
		}
		for _, scope := range []string{a, b, ""} {
			raw, e := preview(ctx, tx, filterast.CompiledQuery{WhereSQL: "c.contact_id=$1", Args: []any{id}}, scope)
			if e != nil {
				t.Fatal(e)
			}
			var result Preview
			if json.Unmarshal(raw, &result) != nil || result.Matched != 1 || (result.Excluded == 1) != (scope == a && i == 0) {
				t.Fatal(result)
			}
		}
	}
}
