package campaigns

import (
	"context"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/mtmdi/sms-hub/internal/domain/jalali"
	"github.com/mtmdi/sms-hub/internal/modules/crm"
	"github.com/mtmdi/sms-hub/internal/platform/db"
	"github.com/mtmdi/sms-hub/internal/platform/db/sqlcgen"
)

func TestPostgresHelpersAndCursorRoundTrips(t *testing.T) {
	id := "018f0000-0000-7000-8000-000000000999"
	u := pgUUID(id)
	if !u.Valid {
		t.Fatal("expected valid pgtype.UUID")
	}
	got := uuidString(u)
	if got == nil || *got != id {
		t.Fatalf("uuid roundtrip mismatch: got=%v want=%s", got, id)
	}
	if uuidString(pgUUIDPtr(nil)) != nil {
		t.Fatal("expected nil uuidString for nil ptr")
	}

	pgClk := pgTimeFromClock("22:30:15")
	if !pgClk.Valid || clockFromPgTime(pgClk) != "22:30:15" {
		t.Fatalf("clock roundtrip mismatch: %s", clockFromPgTime(pgClk))
	}
	if pgTimeFromClock("invalid").Valid {
		t.Fatal("expected invalid pgtype.Time")
	}

	now := time.Date(2026, 6, 15, 10, 20, 30, 0, time.UTC)
	cEnc := encodeCampaignCursor(now, id)
	cAt, cID, err := decodeCampaignCursor(cEnc)
	if err != nil || !cAt.Equal(now) || cID != id {
		t.Fatalf("campaign cursor roundtrip mismatch: at=%v id=%s err=%v", cAt, cID, err)
	}
	pEnc := encodeProviderCursor("ASANAK", "asanak_promotional_1", id)
	pc, pk, pid, err := decodeProviderCursor(pEnc)
	if err != nil || pc != "ASANAK" || pk != "asanak_promotional_1" || pid != id {
		t.Fatalf("provider cursor roundtrip mismatch: %s/%s/%s err=%v", pc, pk, pid, err)
	}

	if dlr := DeriveDLRReconcileAMQPURL("amqp://core_runtime:secret@rabbitmq:5672/campaign.bulk"); dlr != "amqp://core_runtime:secret@rabbitmq:5672/dlr.reconcile" {
		t.Fatalf("unexpected Derived DLR AMQP URL: %s", dlr)
	}

	// Verify campaignFromSQL handles nullable/jsonb fields safely.
	row := sqlcgen.Campaign{
		CampaignID:              id,
		SegmentID:               id,
		Name:                    "PG Row Test",
		MessageTemplate:         "سلام {{first_name|دوست عزیز}}",
		OptOutSuffix:            DefaultOptOutSuffix,
		UtmConfig:               []byte(`{"utm_campaign":"cmp1"}`),
		ExcludeKnownBlacklisted: true,
		LineType:                sqlcgen.SmsLineTypePROMOTIONAL,
		Timezone:                "Asia/Tehran",
		QuietStartLocal:         pgTimeFromClock("22:00:00"),
		QuietEndLocal:           pgTimeFromClock("08:00:00"),
		Status:                  sqlcgen.CampaignStatusDRAFT,
		CreatedAt:               now,
		UpdatedAt:               now,
		SnapshotRevision:        1,
		ApprovalRevision:        pgtype.Int4{Int32: 1, Valid: true},
	}
	mapped := campaignFromSQL(row)
	if mapped.UtmConfig == nil || mapped.UtmConfig.UtmCampaign == nil || *mapped.UtmConfig.UtmCampaign != "cmp1" {
		t.Fatalf("expected unmarshaled utm_config, got %+v", mapped.UtmConfig)
	}
	if mapped.ApprovalRevision == nil || *mapped.ApprovalRevision != 1 {
		t.Fatalf("expected ApprovalRevision=1, got %v", mapped.ApprovalRevision)
	}

	// Verify Asia/Tehran quiet hours wraparound edge cases.
	inQuiet, err := IsQuietHour(time.Date(2026, 6, 15, 23, 59, 0, 0, jalali.TehranLocation()), "22:00:00", "08:00:00")
	if err != nil || !inQuiet {
		t.Fatalf("expected 23:59 Asia/Tehran inside quiet window, got %v err=%v", inQuiet, err)
	}
	nextWin, err := NextAllowedWindowUTC(time.Date(2026, 6, 15, 23, 30, 0, 0, jalali.TehranLocation()), "22:00:00", "08:00:00")
	if err != nil || nextWin.In(jalali.TehranLocation()).Hour() != 8 {
		t.Fatalf("expected next allowed window 08:00 Tehran, got %v err=%v", nextWin.In(jalali.TehranLocation()), err)
	}
}

func TestPostgresRepositoryDevSmokeOptional(t *testing.T) {
	dsn := strings.TrimSpace(os.Getenv("SMSHUB_DB_TEST_URL"))
	if dsn == "" {
		t.Skip("SMSHUB_DB_TEST_URL not set; skipping live PostgreSQL repository test")
	}
	u, err := url.Parse(dsn)
	if err != nil {
		t.Fatalf("invalid SMSHUB_DB_TEST_URL: %v", err)
	}
	dbName := strings.TrimPrefix(u.Path, "/")
	if dbName != "smshub_dev" && !strings.HasSuffix(dbName, "_test") {
		t.Fatalf("refusing non-dev/test database target %q (shared postgress guardrail)", dbName)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	pool, err := db.NewAppPool(ctx, dsn, "smshub-campaigns-test", 2)
	if err != nil {
		t.Fatalf("connect smshub_dev failed: %v", err)
	}
	defer pool.Close()

	repo := NewPostgresRepository(pool, crm.NewService(pool, nil))
	if _, _, err := repo.ListProviders(ctx, nil, nil, "", "", "", 10); err != nil {
		t.Fatalf("ListProviders on smshub_dev failed: %v", err)
	}
}
