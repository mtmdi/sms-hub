package otp

import (
	"context"
	"errors"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/mtmdi/sms-hub/internal/adapters/sms/mock"
	"github.com/mtmdi/sms-hub/internal/platform/db/sqlcgen"
	"github.com/mtmdi/sms-hub/internal/ports"
	"strings"
	"testing"
	"time"
)

type tariffFixture struct {
	t        *testing.T
	provider string
	at       time.Time
	gsm, ucs string
}

func (f tariffFixture) GetEffectiveProviderTariff(_ context.Context, p sqlcgen.GetEffectiveProviderTariffParams) (sqlcgen.ProviderTariff, error) {
	if p.ProviderID != f.provider || p.AtTime != f.at || p.NormalizedDigits != "989" {
		f.t.Fatal("tariff lookup scope")
	}
	if p.Encoding == "GSM7" {
		return sqlcgen.ProviderTariff{TariffID: f.gsm, UnitTariffIrr: 123}, nil
	}
	if p.Encoding != "UCS2" || f.ucs == "" {
		return sqlcgen.ProviderTariff{}, pgx.ErrNoRows
	}
	return sqlcgen.ProviderTariff{TariffID: f.ucs, UnitTariffIrr: 456}, nil
}
func TestEffectiveRouteTariffs(t *testing.T) {
	if routeRank("asanak_service_primary") >= routeRank("asanak_service_secondary") {
		t.Fatal("route order")
	}
	for _, body := range []string{"Code {{code}}", "کد {{code}}", "missing کد {{code}}"} {
		t.Run(body, func(t *testing.T) {
			ctx := context.Background()
			a := mock.New(ports.ProviderAsanak, false, 10000)
			h := newHarness(t, a, a, "first", "second")
			primary, tpl, secondary, st, err := h.repo.ResolveRoutePair(ctx, "login_code", "+989", h.now)
			if err != nil || secondary == nil {
				t.Fatal("missing routes")
			}
			for i, r := range []ProviderRoute{primary, *secondary} {
				if i == 1 {
					tpl = *st
				}
				tpl.TemplateBody = body
				f := tariffFixture{t, r.ProviderID, h.now, newUUIDv7String(), newUUIDv7String()}
				if strings.HasPrefix(body, "missing") {
					f.ucs = ""
				}
				r.TariffIDGSM7 = ""
				r.TariffIDUCS2 = ""
				if err := loadTariffs(ctx, f, &r, "+989", h.now); err != nil {
					t.Fatal(err)
				}
				rec := DispatchRecord{DispatchID: newUUIDv7String(), PhoneE164: "+989"}
				_, _, _, err = h.svc.executeRouteAttempt(ctx, rec, int16(i+1), r, tpl, map[string]string{"code": "123456"})
				if f.ucs == "" {
					if !errors.Is(err, ErrMissingTariff) || len(a.Calls()) != 0 || len(h.repo.AttemptsSnapshot()) != 0 {
						t.Fatal("missing tariff did not block")
					}
					continue
				}
				if err != nil {
					t.Fatal(err)
				}
				id, cost := f.gsm, int64(123)
				if strings.Contains(body, "کد") {
					id, cost = f.ucs, 456
				}
				e := h.repo.CostLedgerSnapshot()[i]
				if e.TariffID != id || e.UnitTariffIRR != cost || e.EstimatedCostIRR != cost || h.repo.attempts[e.AttemptID].TariffID != id {
					t.Fatal("attempt and ledger mismatch")
				}
			}
		})
	}
}

type failingWriter struct {
	Repository
	err error
}

func (f failingWriter) InsertAttemptWithEstimate(context.Context, AttemptRecord, CostLedgerEstimateRecord) error {
	return f.err
}
func TestLedgerFailureStopsSendAndRedacts(t *testing.T) {
	ctx := context.Background()
	a := mock.New(ports.ProviderAsanak, false, 10000)
	h := newHarness(t, a, nil, "first", "")
	route, tpl, _, _, _ := h.repo.ResolveRoutePair(ctx, "login_code", "", h.now)
	failure := errors.New("sensitive 123456")
	h.svc.repo = failingWriter{h.repo, failure}
	rec := DispatchRecord{DispatchID: "dispatch-test", PhoneE164: "+989" + strings.Repeat("0", 9)}
	_, _, _, err := h.svc.executeRouteAttempt(ctx, rec, 1, route, tpl, map[string]string{"code": "123456"})
	logs := h.logBuf.String()
	if !errors.Is(err, failure) || len(a.Calls()) != 0 || strings.Contains(logs, "123456") || strings.Contains(logs, rec.PhoneE164) || !strings.Contains(logs, "dispatch-test") || !strings.Contains(logs, "ASANAK") || !strings.Contains(logs, "masked_phone") {
		t.Fatal("unsafe ledger failure")
	}
}

type outcomeDB struct {
	pgx.Tx
	t      *testing.T
	winner string
}

func (db *outcomeDB) Exec(_ context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	if !strings.Contains(sql, "final_provider_id=$8::uuid") {
		db.t.Fatal("missing final ID assignment")
	}
	db.winner = *args[7].(*string)
	return pgconn.NewCommandTag("UPDATE 1"), nil
}
func (db *outcomeDB) QueryRow(_ context.Context, sql string, args ...any) pgx.Row {
	if !strings.Contains(sql, "p.provider_id=d.final_provider_id") || !strings.Contains(sql, "d.client_app_id = $2") {
		db.t.Fatal("incorrect provider join or ownership")
	}
	return db
}
func (db *outcomeDB) Scan(dest ...any) error {
	*dest[18].(**string) = &db.winner
	*dest[19].(*pgtype.Text) = pgtype.Text{Valid: true, String: "ASANAK"}
	return nil
}
func TestPostgresWinningAccountReadback(t *testing.T) {
	ctx := context.Background()
	db := &outcomeDB{t: t}
	repo := PostgresRepository{pool: db}
	for _, secondary := range []bool{false, true} {
		winner := ProviderRoute{ProviderCode: ports.ProviderAsanak, ProviderID: newUUIDv7String()}
		_, err := repo.UpdateDispatchOutcome(ctx, "dispatch", "ACCEPTED_BY_PROVIDER", &winner, nil, secondary, false, 100, time.Now())
		if err != nil {
			t.Fatal(err)
		}
		rec, err := repo.GetDispatch(ctx, "dispatch", "app")
		if err != nil || rec.FinalProviderID == nil || *rec.FinalProviderID != winner.ProviderID || rec.FinalProviderCode == nil || *rec.FinalProviderCode != ports.ProviderAsanak {
			t.Fatal("wrong winning account")
		}
	}
}
