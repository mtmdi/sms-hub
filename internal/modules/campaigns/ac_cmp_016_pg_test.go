package campaigns

import (
	"context"
	"fmt"
	"net/url"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/mtmdi/sms-hub/internal/adapters/sms/mock"
	"github.com/mtmdi/sms-hub/internal/domain/jalali"
	"github.com/mtmdi/sms-hub/internal/platform/db"
	"github.com/mtmdi/sms-hub/internal/ports"
)

func resolveDisposablePGURL(t *testing.T) string {
	t.Helper()
	dsn := strings.TrimSpace(os.Getenv("SMSHUB_DISPOSABLE_PG_URL"))
	if dsn == "" {
		dsn = strings.TrimSpace(os.Getenv("AC_CMP_016_PG_URL"))
	}
	required := os.Getenv("AC_CMP_016_REQUIRED") == "1"
	if dsn == "" {
		if required {
			t.Fatal("AC_CMP_016_REQUIRED=1 but SMSHUB_DISPOSABLE_PG_URL is not set; refusing to skip Phase 5A AC-CMP-016 acceptance gate")
		}
		t.Skip("SMSHUB_DISPOSABLE_PG_URL not set; skipping local disposable PostgreSQL AC-CMP-016 test (enforced in CI)")
	}

	u, err := url.Parse(dsn)
	if err != nil {
		t.Fatalf("invalid SMSHUB_DISPOSABLE_PG_URL: %v", err)
	}
	host := strings.ToLower(u.Hostname())
	dbName := strings.TrimPrefix(u.Path, "/")
	if host == "192.168.1.27" || host == "postgress" {
		t.Fatalf("GUARD FAIL: refusing shared postgress host %q for disposable AC-CMP-016 test", host)
	}
	if host != "127.0.0.1" && host != "localhost" && host != "::1" && host != "postgres" {
		t.Fatalf("GUARD FAIL: AC-CMP-016 disposable DB host must be localhost/127.0.0.1, got %q", host)
	}
	lowerDB := strings.ToLower(dbName)
	if lowerDB == "" || lowerDB == "smshub_prod" || lowerDB == "smshub_dev" || lowerDB == "postgres" || strings.Contains(lowerDB, "prod") {
		t.Fatalf("GUARD FAIL: refusing non-disposable database %q for AC-CMP-016 test", dbName)
	}
	return dsn
}

type ac016Fixture struct {
	pool        *pgxpool.Pool
	aeadSecret  []byte
	aeadKey     []byte
	now         time.Time
	quietStart  string
	quietEnd    string
	adminID     string
	segmentID   string
	providerID  string
	lineID      string
	tariffUCS2  string
	tariffGSM7  string
	unitTariff  int64
}

func newAC016Fixture(t *testing.T, ctx context.Context, pool *pgxpool.Pool) *ac016Fixture {
	t.Helper()
	now := time.Now().UTC().Truncate(time.Second)
	loc := jalali.TehranLocation()
	// Place quiet window 6 hours away in Asia/Tehran so CI passes 24/7.
	qhStart := (now.In(loc).Hour() + 6) % 24
	qhEnd := (qhStart + 1) % 24

	aeadSecret := make([]byte, 32)
	for i := range aeadSecret {
		aeadSecret[i] = byte(0x41 + i)
	}

	f := &ac016Fixture{
		pool:       pool,
		aeadSecret: aeadSecret,
		aeadKey:    deriveCampaignAEADKey(aeadSecret),
		now:        now,
		quietStart: fmt.Sprintf("%02d:00:00", qhStart),
		quietEnd:   fmt.Sprintf("%02d:00:00", qhEnd),
		adminID:    newUUIDv7(),
		segmentID:  newUUIDv7(),
		providerID: newUUIDv7(),
		lineID:     newUUIDv7(),
		tariffUCS2: newUUIDv7(),
		tariffGSM7: newUUIDv7(),
		unitTariff: 890,
	}

	if _, err := pool.Exec(ctx, `
		INSERT INTO public.admin_users (admin_user_id, identity_issuer, identity_subject, display_name, roles, is_active, created_at, updated_at)
		VALUES ($1::uuid, 'ac-cmp-016', $2, 'Synthetic AC Admin', ARRAY['PLATFORM_ADMIN'], TRUE, $3, $3)
	`, f.adminID, "ac016-"+f.adminID, now.Add(-48*time.Hour)); err != nil {
		t.Fatalf("seed admin_users: %v", err)
	}

	if _, err := pool.Exec(ctx, `
		INSERT INTO public.segments (segment_id, name, filter_ast, ast_schema_version, segment_version, created_by, created_at, updated_at)
		VALUES ($1::uuid, $2, '{"type":"GROUP","op":"AND","children":[{"type":"PREDICATE","field":"opt_out_marketing","operator":"EQ","value":false}]}'::jsonb, 1, 1, $3::uuid, $4, $4)
	`, f.segmentID, "ac016-seg-"+f.segmentID[:8], f.adminID, now.Add(-48*time.Hour)); err != nil {
		t.Fatalf("seed segments: %v", err)
	}

	acctKey := "mock_promo_" + strings.ReplaceAll(f.providerID[:8], "-", "")
	if _, err := pool.Exec(ctx, `
		INSERT INTO public.sms_providers (
			provider_id, provider_code, account_key, account_line_type, credentials_ref,
			supports_deterministic_local_id_lookup, supports_signed_webhook, is_active,
			wallet_balance_irr, wallet_observed_at, low_balance_threshold_irr, created_at, updated_at
		) VALUES (
			$1::uuid, 'ASANAK', $2, 'PROMOTIONAL', 'MOCK:AC_CMP_016',
			FALSE, FALSE, TRUE, 100000000, $3, 100000, $3, $3
		)
	`, f.providerID, acctKey, now.Add(-48*time.Hour)); err != nil {
		t.Fatalf("seed sms_providers: %v", err)
	}

	if _, err := pool.Exec(ctx, `
		INSERT INTO public.sms_sender_lines (line_id, provider_id, line_number, line_type, is_active, created_at)
		VALUES ($1::uuid, $2::uuid, $3, 'PROMOTIONAL', TRUE, $4)
	`, f.lineID, f.providerID, "9821"+f.lineID[len(f.lineID)-6:], now.Add(-48*time.Hour)); err != nil {
		t.Fatalf("seed sms_sender_lines: %v", err)
	}

	effFrom := now.Add(-72 * time.Hour)
	for _, tf := range []struct {
		id, enc string
	}{{f.tariffUCS2, "UCS2"}, {f.tariffGSM7, "GSM7"}} {
		if _, err := pool.Exec(ctx, `
			INSERT INTO public.provider_tariffs (tariff_id, provider_id, encoding, operator_code, phone_prefix, effective_from, unit_tariff_irr, created_at)
			VALUES ($1::uuid, $2::uuid, $3::sms_encoding, '*', '', $4, $5, $4)
		`, tf.id, f.providerID, tf.enc, effFrom, f.unitTariff); err != nil {
			t.Fatalf("seed provider_tariffs (%s): %v", tf.enc, err)
		}
	}

	return f
}

func (f *ac016Fixture) seedContact(t *testing.T, ctx context.Context, phone string) string {
	t.Helper()
	cid := newUUIDv7()
	if _, err := f.pool.Exec(ctx, `
		INSERT INTO public.contacts (contact_id, phone_e164, first_name, opt_out_marketing, telecom_blacklisted, source_type, created_at, updated_at)
		VALUES ($1::uuid, $2, 'Synthetic', FALSE, FALSE, 'MANUAL', $3, $3)
	`, cid, phone, f.now.Add(-48*time.Hour)); err != nil {
		t.Fatalf("seed contact %s: %v", phone, err)
	}
	return cid
}

func (f *ac016Fixture) seedCampaign(t *testing.T, ctx context.Context, name, status string) Campaign {
	t.Helper()
	cmpID := newUUIDv7()
	base := f.now.Add(-24 * time.Hour)
	if _, err := f.pool.Exec(ctx, `
		INSERT INTO public.campaigns (
			campaign_id, segment_id, segment_version, filter_ast_snapshot, name, message_template, opt_out_suffix,
			provider_id, line_id, line_type, quiet_start_local, quiet_end_local, timezone,
			scheduled_at, budget_cap_irr, exclude_known_blacklisted, override_frequency_cap,
			attach_opaque_click_token, snapshot_revision, snapshot_at, snapshot_recipient_count,
			snapshot_part_count, estimated_cost_irr, approval_revision, approval_mode, approved_by, approved_at,
			balance_at_approval_irr, balance_observed_at, status, row_version, created_by, created_at, updated_at
		) VALUES (
			$1::uuid, $2::uuid, 1, '{"type":"GROUP","op":"AND","children":[{"type":"PREDICATE","field":"opt_out_marketing","operator":"EQ","value":false}]}'::jsonb,
			$3, 'سلام {{first_name|کاربر}}', 'لغو 11',
			$4::uuid, $5::uuid, 'PROMOTIONAL', $6::time, $7::time, 'Asia/Tehran',
			$8, 10000000, TRUE, FALSE,
			FALSE, 1, $8, 1,
			1, $9, 1, 'STANDARD', $10::uuid, $8,
			100000000, $8, $11::campaign_status, 1, $10::uuid, $8, $8
		)
	`, cmpID, f.segmentID, name, f.providerID, f.lineID, f.quietStart, f.quietEnd, base, f.unitTariff, f.adminID, status); err != nil {
		t.Fatalf("seed campaign %s: %v", name, err)
	}
	prov := f.providerID
	line := f.lineID
	return Campaign{
		CampaignID:      cmpID,
		SegmentID:       f.segmentID,
		Name:            name,
		ProviderID:      &prov,
		LineID:          &line,
		LineType:        string(ports.LineTypePromotional),
		Timezone:        "Asia/Tehran",
		QuietStartLocal: f.quietStart,
		QuietEndLocal:   f.quietEnd,
		BudgetCapIRR:    10_000_000,
		Status:          status,
		RowVersion:      1,
		CreatedBy:       f.adminID,
	}
}

func (f *ac016Fixture) seedRecipient(t *testing.T, ctx context.Context, recipientID, campaignID, contactID, phone, dispatchStatus string) string {
	t.Helper()
	if recipientID == "" {
		recipientID = newUUIDv7()
	}
	plain := "AC-CMP-016 synthetic test"
	ct, hash, err := sealRenderedText(f.aeadKey, campaignID, recipientID, plain)
	if err != nil {
		t.Fatalf("sealRenderedText: %v", err)
	}
	dlr := "QUEUED"
	var dispAt *time.Time
	if dispatchStatus == "ACCEPTED" {
		dlr = "ACCEPTED_BY_PROVIDER"
		ts := f.now.Add(-24 * time.Hour)
		dispAt = &ts
	}
	if _, err := f.pool.Exec(ctx, `
		INSERT INTO public.campaign_recipients (
			campaign_recipient_id, campaign_id, contact_id, snapshot_revision, profile_snapshot,
			phone_e164, rendered_text_ciphertext, rendered_text_hash, rendered_text_length,
			encoding, part_count, estimated_cost_irr, estimated_tariff_id,
			dispatch_status, dlr_status, dispatched_at, created_at, updated_at
		) VALUES (
			$1::uuid, $2::uuid, $3::uuid, 1, '{}'::jsonb,
			$4, $5, $6, $7,
			'GSM7'::sms_encoding, 1, $8, $9::uuid,
			$10, $11::sms_delivery_status, $12, $13, $13
		)
	`, recipientID, campaignID, contactID, phone, ct, hash, len(plain), f.unitTariff, f.tariffGSM7, dispatchStatus, dlr, dispAt, f.now.Add(-24*time.Hour)); err != nil {
		t.Fatalf("seed campaign_recipients: %v", err)
	}
	return recipientID
}

func (f *ac016Fixture) seedPriorCountedAttempt(t *testing.T, ctx context.Context, contactID, phone string, at time.Time) {
	t.Helper()
	priorCmp := f.seedCampaign(t, ctx, "prior-counted-"+newUUIDv7()[:8], "COMPLETED")
	priorRec := f.seedRecipient(t, ctx, "", priorCmp.CampaignID, contactID, phone, "ACCEPTED")
	attID := newUUIDv7()
	if _, err := f.pool.Exec(ctx, `
		INSERT INTO public.sms_dispatch_attempts (
			attempt_id, traffic_type, campaign_recipient_id, campaign_id, attempt_no,
			provider_id, line_id, line_type, tariff_id, local_id, outcome, delivery_status,
			accepted_at, attempt_started_at, created_at, updated_at
		) VALUES (
			$1::uuid, 'CAMPAIGN', $2::uuid, $3::uuid, 1,
			$4::uuid, $5::uuid, 'PROMOTIONAL', $6::uuid, $7, 'ACCEPTED', 'ACCEPTED_BY_PROVIDER',
			$8, $8, $8, $8
		)
	`, attID, priorRec, priorCmp.CampaignID, f.providerID, f.lineID, f.tariffGSM7, "prior-"+attID[:16], at); err != nil {
		t.Fatalf("seed prior sms_dispatch_attempts: %v", err)
	}
}

func countContactStats(t *testing.T, ctx context.Context, pool *pgxpool.Pool, contactID string, campaignIDs ...string) (attempts int, estimates int, acceptedRecs int, suppressedRecs int) {
	t.Helper()
	if err := pool.QueryRow(ctx, `
		SELECT COUNT(*) FROM public.sms_dispatch_attempts a
		JOIN public.campaign_recipients r ON r.campaign_recipient_id = a.campaign_recipient_id
		WHERE a.traffic_type = 'CAMPAIGN'
		  AND r.contact_id = $1::uuid
		  AND a.outcome IN ('IN_FLIGHT', 'AMBIGUOUS', 'ACCEPTED')
	`, contactID).Scan(&attempts); err != nil {
		t.Fatalf("count attempts: %v", err)
	}
	if len(campaignIDs) > 0 {
		if err := pool.QueryRow(ctx, `
			SELECT COUNT(*) FROM public.sms_cost_ledger l
			JOIN public.campaign_recipients r ON r.campaign_recipient_id = l.reference_dispatch_id
			WHERE l.traffic_type = 'CAMPAIGN'
			  AND l.entry_type = 'ESTIMATE'
			  AND r.contact_id = $1::uuid
			  AND l.campaign_id = ANY($2::uuid[])
		`, contactID, campaignIDs).Scan(&estimates); err != nil {
			t.Fatalf("count estimates: %v", err)
		}
		if err := pool.QueryRow(ctx, `
			SELECT
				COUNT(*) FILTER (WHERE dispatch_status IN ('CLAIMED', 'ACCEPTED')),
				COUNT(*) FILTER (WHERE dispatch_status = 'SUPPRESSED')
			FROM public.campaign_recipients
			WHERE contact_id = $1::uuid
			  AND campaign_id = ANY($2::uuid[])
		`, contactID, campaignIDs).Scan(&acceptedRecs, &suppressedRecs); err != nil {
			t.Fatalf("count recipient statuses: %v", err)
		}
	}
	return attempts, estimates, acceptedRecs, suppressedRecs
}

func TestACCMP016ConcurrentFrequencyCapSerialization(t *testing.T) {
	dsn := resolveDisposablePGURL(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	pool, err := db.NewAppPool(ctx, dsn, "smshub-ac-cmp-016", 12)
	if err != nil {
		t.Fatalf("connect disposable postgres: %v", err)
	}
	defer pool.Close()

	fx := newAC016Fixture(t, ctx, pool)
	repo := NewPostgresRepository(pool, nil)

	t.Run("LockBlockingAndPostLockVisibility", func(t *testing.T) {
		phone := "+989120000016"
		contactID := fx.seedContact(t, ctx, phone)
		// 1 pre-existing counted send inside rolling 7-day window.
		fx.seedPriorCountedAttempt(t, ctx, contactID, phone, fx.now.Add(-24*time.Hour))

		cmpA := fx.seedCampaign(t, ctx, "ac016-lock-A", "RUNNING")
		recA := fx.seedRecipient(t, ctx, "", cmpA.CampaignID, contactID, phone, "ACCEPTED")
		cmpB := fx.seedCampaign(t, ctx, "ac016-lock-B", "RUNNING")
		fx.seedRecipient(t, ctx, "", cmpB.CampaignID, contactID, phone, "PENDING")

		// Hold exclusive contact lock on conn1 simulating Campaign A mid-reservation.
		txHold, err := pool.Begin(ctx)
		if err != nil {
			t.Fatalf("begin txHold: %v", err)
		}
		defer func() { _ = txHold.Rollback(ctx) }()

		var lockedID string
		if err := txHold.QueryRow(ctx, `SELECT contact_id::text FROM public.contacts WHERE contact_id = $1::uuid FOR UPDATE`, contactID).Scan(&lockedID); err != nil {
			t.Fatalf("txHold lock contact: %v", err)
		}

		type claimResult struct {
			items []ClaimedDispatchItem
			err   error
		}
		doneCh := make(chan claimResult, 1)
		go func() {
			items, _, cErr := repo.ClaimRecipientsAndLedgerEstimates(ctx, cmpB, fx.aeadKey, 10, fx.now)
			doneCh <- claimResult{items: items, err: cErr}
		}()

		// Prove Campaign B genuinely blocks on the contact-level lock in PostgreSQL.
		deadline := time.Now().Add(5 * time.Second)
		sawLockWait := false
		for time.Now().Before(deadline) {
			var waiting int
			if qErr := pool.QueryRow(ctx, `
				SELECT COUNT(*)
				FROM pg_stat_activity
				WHERE datname = current_database()
				  AND wait_event_type = 'Lock'
				  AND state = 'active'
				  AND query LIKE '%FROM public.contacts%'
			`).Scan(&waiting); qErr == nil && waiting > 0 {
				sawLockWait = true
				break
			}
			select {
			case res := <-doneCh:
				t.Fatalf("Campaign B bypassed contact-level lock without waiting! items=%d err=%v", len(res.items), res.err)
			default:
				time.Sleep(15 * time.Millisecond)
			}
		}
		if !sawLockWait {
			t.Fatal("expected PostgreSQL pg_stat_activity to show Campaign B waiting on contact FOR UPDATE lock")
		}

		// Commit Campaign A's 2nd counted send while holding the contact lock, then release.
		attA := newUUIDv7()
		attATs := fx.now.Add(2 * time.Second) // strictly after Campaign B's input timestamp to prove post-lock visibility
		if _, err := txHold.Exec(ctx, `
			INSERT INTO public.sms_dispatch_attempts (
				attempt_id, traffic_type, campaign_recipient_id, campaign_id, attempt_no,
				provider_id, line_id, line_type, tariff_id, local_id, outcome, delivery_status,
				accepted_at, attempt_started_at, created_at, updated_at
			) VALUES (
				$1::uuid, 'CAMPAIGN', $2::uuid, $3::uuid, 1,
				$4::uuid, $5::uuid, 'PROMOTIONAL', $6::uuid, $7, 'ACCEPTED', 'ACCEPTED_BY_PROVIDER',
				$8, $8, $8, $8
			)
		`, attA, recA, cmpA.CampaignID, fx.providerID, fx.lineID, fx.tariffGSM7, "cmpa-"+attA[:16], attATs); err != nil {
			t.Fatalf("insert Campaign A attempt under txHold: %v", err)
		}
		if err := txHold.Commit(ctx); err != nil {
			t.Fatalf("commit txHold: %v", err)
		}

		// Campaign B MUST now unblock, observe count=2 post-lock, and suppress with 0 new attempts & 0 ESTIMATES.
		res := <-doneCh
		if res.err != nil {
			t.Fatalf("Campaign B ClaimRecipientsAndLedgerEstimates failed: %v", res.err)
		}
		if len(res.items) != 0 {
			t.Fatalf("Campaign B MUST suppress recipient after seeing committed count=2 post-lock, got %d claimed items", len(res.items))
		}

		attempts, estimates, _, suppressed := countContactStats(t, ctx, pool, contactID, cmpB.CampaignID)
		if attempts != 2 {
			t.Fatalf("expected total counted attempts=2 (prior + Campaign A), got %d", attempts)
		}
		if estimates != 0 || suppressed != 1 {
			t.Fatalf("expected Campaign B estimates=0 suppressed=1, got estimates=%d suppressed=%d", estimates, suppressed)
		}
	})

	t.Run("ConcurrentTwoCampaignMockWorkerRounds", func(t *testing.T) {
		const rounds = 10
		mockAdapter := mock.New(ports.ProviderAsanak, false, 100_000_000)
		adapters := map[ports.ProviderCode]ports.SmsProviderPort{ports.ProviderAsanak: mockAdapter}
		svc := NewService(ServiceConfig{
			AEADSecret: fx.aeadSecret,
			NowFn:      func() time.Time { return time.Now().UTC() },
		}, repo, adapters)
		worker := NewBulkWorker(BulkWorkerConfig{BatchSize: 10, DefaultTPS: 10000}, svc, repo, adapters, &InMemoryCoreQueue{}, nil)

		for round := 0; round < rounds; round++ {
			phone := fmt.Sprintf("+98912001%04d", round)
			contactID := fx.seedContact(t, ctx, phone)
			fx.seedPriorCountedAttempt(t, ctx, contactID, phone, fx.now.Add(-12*time.Hour))

			cmpA := fx.seedCampaign(t, ctx, fmt.Sprintf("ac016-race-A-%d", round), "RUNNING")
			cmpB := fx.seedCampaign(t, ctx, fmt.Sprintf("ac016-race-B-%d", round), "RUNNING")
			fx.seedRecipient(t, ctx, "", cmpA.CampaignID, contactID, phone, "PENDING")
			fx.seedRecipient(t, ctx, "", cmpB.CampaignID, contactID, phone, "PENDING")

			prevCalls := len(mockAdapter.Calls())
			start := make(chan struct{})
			errs := make([]error, 2)
			sent := make([]int, 2)
			var wg sync.WaitGroup
			wg.Add(2)
			go func() {
				defer wg.Done()
				<-start
				sent[0], _, errs[0] = worker.ExecuteCampaignBatch(ctx, cmpA.CampaignID)
			}()
			go func() {
				defer wg.Done()
				<-start
				sent[1], _, errs[1] = worker.ExecuteCampaignBatch(ctx, cmpB.CampaignID)
			}()
			close(start)
			wg.Wait()

			if errs[0] != nil || errs[1] != nil {
				t.Fatalf("round %d unexpected worker error: errA=%v errB=%v", round, errs[0], errs[1])
			}
			if sent[0]+sent[1] != 1 {
				t.Fatalf("round %d expected combined mock sends=1, got A=%d B=%d", round, sent[0], sent[1])
			}
			newCalls := len(mockAdapter.Calls()) - prevCalls
			if newCalls != 1 {
				t.Fatalf("round %d expected exactly 1 mock SendBulk call, got %d", round, newCalls)
			}

			attempts, estimates, accepted, suppressed := countContactStats(t, ctx, pool, contactID, cmpA.CampaignID, cmpB.CampaignID)
			if attempts != 2 {
				t.Fatalf("round %d expected total counted attempts=2 (1 prior + 1 new), got %d", round, attempts)
			}
			if estimates != 1 {
				t.Fatalf("round %d expected exactly 1 new ESTIMATE ledger entry, got %d", round, estimates)
			}
			if accepted != 1 || suppressed != 1 {
				t.Fatalf("round %d expected 1 accepted & 1 suppressed recipient, got accepted=%d suppressed=%d", round, accepted, suppressed)
			}
		}
		if got := len(mockAdapter.Calls()); got != rounds {
			t.Fatalf("expected exactly %d total mock SendBulk calls across %d rounds, got %d", rounds, rounds, got)
		}
	})

	t.Run("ReverseOrderMultiContactDeadlockFreedom", func(t *testing.T) {
		for round := 0; round < 5; round++ {
			p1 := fmt.Sprintf("+98912002%04d", round*2)
			p2 := fmt.Sprintf("+98912002%04d", round*2+1)
			c1 := fx.seedContact(t, ctx, p1)
			c2 := fx.seedContact(t, ctx, p2)
			fx.seedPriorCountedAttempt(t, ctx, c1, p1, fx.now.Add(-6*time.Hour))
			fx.seedPriorCountedAttempt(t, ctx, c2, p2, fx.now.Add(-6*time.Hour))

			cmpA := fx.seedCampaign(t, ctx, fmt.Sprintf("ac016-dl-A-%d", round), "RUNNING")
			cmpB := fx.seedCampaign(t, ctx, fmt.Sprintf("ac016-dl-B-%d", round), "RUNNING")
			// Reverse recipient-ID order across overlapping contacts to force deadlocks if lock ordering is unsorted.
			fx.seedRecipient(t, ctx, fmt.Sprintf("018f0000-0000-7000-8000-%012x", round*10+1), cmpA.CampaignID, c1, p1, "PENDING")
			fx.seedRecipient(t, ctx, fmt.Sprintf("018f0000-0000-7000-8000-%012x", round*10+2), cmpA.CampaignID, c2, p2, "PENDING")
			fx.seedRecipient(t, ctx, fmt.Sprintf("018f0000-0000-7000-8000-%012x", round*10+3), cmpB.CampaignID, c2, p2, "PENDING")
			fx.seedRecipient(t, ctx, fmt.Sprintf("018f0000-0000-7000-8000-%012x", round*10+4), cmpB.CampaignID, c1, p1, "PENDING")

			start := make(chan struct{})
			errs := make([]error, 2)
			var wg sync.WaitGroup
			wg.Add(2)
			go func() {
				defer wg.Done()
				<-start
				_, _, errs[0] = repo.ClaimRecipientsAndLedgerEstimates(ctx, cmpA, fx.aeadKey, 10, time.Now().UTC())
			}()
			go func() {
				defer wg.Done()
				<-start
				_, _, errs[1] = repo.ClaimRecipientsAndLedgerEstimates(ctx, cmpB, fx.aeadKey, 10, time.Now().UTC())
			}()
			close(start)
			wg.Wait()

			if errs[0] != nil || errs[1] != nil {
				t.Fatalf("deadlock round %d failed (expected 0 deadlocks): errA=%v errB=%v", round, errs[0], errs[1])
			}
			for _, cid := range []string{c1, c2} {
				attempts, estimates, accepted, suppressed := countContactStats(t, ctx, pool, cid, cmpA.CampaignID, cmpB.CampaignID)
				if attempts != 2 || estimates != 1 || accepted != 1 || suppressed != 1 {
					t.Fatalf("deadlock round %d contact %s invariant violated: attempts=%d estimates=%d accepted=%d suppressed=%d",
						round, cid, attempts, estimates, accepted, suppressed)
				}
			}
		}
	})
}
