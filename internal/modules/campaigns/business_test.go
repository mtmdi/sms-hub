package campaigns

import (
	"context"
	"github.com/jackc/pgx/v5"
	"github.com/mtmdi/sms-hub/internal/domain/smsparts"
	db "github.com/mtmdi/sms-hub/internal/platform/db/sqlcgen"
	"strings"
	"testing"
)

type scopeDB struct {
	db.Querier
	line, domain, destination bool
}

func (scopeDB) BusinessActive(context.Context, string) (bool, error) { return true, nil }
func (s scopeDB) BusinessLine(context.Context, db.BusinessLineParams) (bool, error) {
	return s.line, nil
}
func (s scopeDB) BusinessDestination(_ context.Context, arg db.BusinessDestinationParams) (bool, error) {
	return s.destination && arg.Hostname == "shop.ir", nil
}
func (s scopeDB) BusinessRoute(context.Context, db.BusinessRouteParams) (db.BusinessRouteRow, error) {
	if !s.domain {
		return db.BusinessRouteRow{}, pgx.ErrNoRows
	}
	return db.BusinessRouteRow{DomainID: newUUIDv7(), Hostname: "anmd.ir"}, nil
}
func TestBusinessBrand(t *testing.T) {
	id, line, u := newUUIDv7(), newUUIDv7(), "https://shop.ir/"
	c := Campaign{BusinessID: &id, LineID: &line, LandingURL: &u, AttachOpaqueClickToken: true}
	q := scopeDB{}
	for i, code := range []string{"ERR-BIZ-004", "ERR-BIZ-003", "ERR-BIZ-003"} {
		q.line = i > 0
		q.domain = i > 1
		_, e := brand(context.Background(), q, &c)
		if f, ok := asFault(e); !ok || f.ErrorCode != code || f.Status != 422 {
			t.Fatal(e)
		}
	}
	q.destination = true
	host, e := brand(context.Background(), q, &c)
	if e != nil || host != "anmd.ir" {
		t.Fatal(e)
	}
	parsed, e := ParseTemplate(strings.Repeat("ش", 41)+"{{short_link}}", nil)
	if e != nil {
		t.Fatal(e)
	}
	msg := parsed.Render(nil, nil, "https://"+host+"/1234567", DefaultOptOutSuffix)
	if smsparts.Analyze(msg).PartCount != 1 || smsparts.Analyze(strings.Replace(msg, host, "long.example.org", 1)).PartCount != 2 {
		t.Fatal("part boundary")
	}
}
