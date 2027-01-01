package otp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/mtmdi/sms-hub/internal/modules/auth"
	"github.com/mtmdi/sms-hub/internal/platform/db/sqlcgen"
	"github.com/mtmdi/sms-hub/internal/ports"
)

// PostgresRepository implements Repository against PostgreSQL 16 via sqlcgen.Queries.
type PostgresRepository struct {
	pool interface {
		sqlcgen.DBTX
		Begin(context.Context) (pgx.Tx, error)
	}
	q        *sqlcgen.Queries
	adapters map[ports.ProviderCode]ports.SmsProviderPort
}

// NewPostgresRepository constructs a PostgreSQL-backed OTP Repository.
func NewPostgresRepository(pool *pgxpool.Pool, adapters map[ports.ProviderCode]ports.SmsProviderPort) *PostgresRepository {
	return &PostgresRepository{
		pool:     pool,
		q:        sqlcgen.New(pool),
		adapters: adapters,
	}
}

// APIKeyLookup implements auth.APIKeyLookupFunc backed by PostgreSQL otp_client_apps.
func (r *PostgresRepository) APIKeyLookup(ctx context.Context, digest []byte, keyID string) (auth.OTPClientPrincipal, error) {
	row, err := r.q.GetOTPClientAppByAPIKeyHash(ctx, sqlcgen.GetOTPClientAppByAPIKeyHashParams{
		ApiKeyHash:      digest,
		ApiKeyHashKeyID: pgtype.Text{String: keyID, Valid: true},
	})
	if err != nil {
		return auth.OTPClientPrincipal{}, err
	}
	return auth.OTPClientPrincipal{
		ClientAppID:            row.ClientAppID,
		AppKey:                 row.AppKey,
		Scopes:                 row.Scopes,
		RPSLimit:               int(row.RpsLimit),
		PhoneCooldownSeconds:   int(row.PhoneCooldownSeconds.Int32),
		PhoneHourlyCap:         int(row.PhoneHourlyCap.Int32),
		PhoneDailyCap:          int(row.PhoneDailyCap.Int32),
		AmbiguousTimeoutPolicy: string(row.AmbiguousTimeoutPolicy),
		IsActive:               row.IsActive,
	}, nil
}

func (r *PostgresRepository) CreateClientApp(ctx context.Context, app ClientApp) (ClientApp, error) {
	row, err := r.q.CreateOTPClientApp(ctx, sqlcgen.CreateOTPClientAppParams{
		ClientAppID:            app.ClientAppID,
		AppKey:                 app.AppKey,
		ApiKeyHash:             app.APIKeyHash,
		ApiKeyHashKeyID:        pgtype.Text{String: app.APIKeyHashKeyID, Valid: app.APIKeyHashKeyID != ""},
		Scopes:                 app.Scopes,
		BusinessID:             businessUUID(app.BusinessID),
		RpsLimit:               int32(app.RPSLimit),
		PhoneCooldownSeconds:   toPgInt4(app.PhoneCooldownSeconds),
		PhoneHourlyCap:         toPgInt4(app.PhoneHourlyCap),
		PhoneDailyCap:          toPgInt4(app.PhoneDailyCap),
		AmbiguousTimeoutPolicy: sqlcgen.OtpTimeoutPolicy(app.AmbiguousTimeoutPolicy),
		IsActive:               app.IsActive,
		CreatedAt:              app.CreatedAt,
		UpdatedAt:              app.UpdatedAt,
	})
	if err != nil {
		return ClientApp{}, err
	}
	return clientAppFromSQL(row.BusinessID, row.ClientAppID, row.AppKey, row.Scopes, row.RpsLimit, row.PhoneCooldownSeconds, row.PhoneHourlyCap, row.PhoneDailyCap, row.AmbiguousTimeoutPolicy, row.IsActive, row.CreatedAt, row.UpdatedAt), nil
}

func (r *PostgresRepository) GetClientAppByID(ctx context.Context, clientAppID string) (ClientApp, error) {
	row, err := r.q.GetOTPClientAppByID(ctx, clientAppID)
	if errors.Is(err, pgx.ErrNoRows) {
		return ClientApp{}, ErrClientAppNotFound
	}
	if err != nil {
		return ClientApp{}, err
	}
	return clientAppFromSQL(row.BusinessID, row.ClientAppID, row.AppKey, row.Scopes, row.RpsLimit, row.PhoneCooldownSeconds, row.PhoneHourlyCap, row.PhoneDailyCap, row.AmbiguousTimeoutPolicy, row.IsActive, row.CreatedAt, row.UpdatedAt), nil
}

func (r *PostgresRepository) GetClientAppByAPIKeyHash(ctx context.Context, digest []byte, keyID string) (ClientApp, error) {
	row, err := r.q.GetOTPClientAppByAPIKeyHash(ctx, sqlcgen.GetOTPClientAppByAPIKeyHashParams{
		ApiKeyHash:      digest,
		ApiKeyHashKeyID: pgtype.Text{String: keyID, Valid: true},
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return ClientApp{}, ErrClientAppNotFound
	}
	if err != nil {
		return ClientApp{}, err
	}
	return clientAppFromSQL(row.BusinessID, row.ClientAppID, row.AppKey, row.Scopes, row.RpsLimit, row.PhoneCooldownSeconds, row.PhoneHourlyCap, row.PhoneDailyCap, row.AmbiguousTimeoutPolicy, row.IsActive, row.CreatedAt, row.UpdatedAt), nil
}

func (r *PostgresRepository) ListClientApps(ctx context.Context, activeFilter *bool, business *string, limit int) ([]ClientApp, error) {
	if limit <= 0 {
		limit = 50
	}
	var active pgtype.Bool
	if activeFilter != nil {
		active = pgtype.Bool{Bool: *activeFilter, Valid: true}
	}
	rows, err := r.q.ListOTPClientApps(ctx, sqlcgen.ListOTPClientAppsParams{
		BusinessID: businessUUID(business),
		IsActive:   active,
		LimitCount: int32(limit),
	})
	if err != nil {
		return nil, err
	}
	out := make([]ClientApp, 0, len(rows))
	for _, row := range rows {
		out = append(out, clientAppFromSQL(row.BusinessID, row.ClientAppID, row.AppKey, row.Scopes, row.RpsLimit, row.PhoneCooldownSeconds, row.PhoneHourlyCap, row.PhoneDailyCap, row.AmbiguousTimeoutPolicy, row.IsActive, row.CreatedAt, row.UpdatedAt))
	}
	return out, nil
}

func (r *PostgresRepository) UpdateClientAppWithETag(ctx context.Context, clientAppID string, expectedUpdatedAt time.Time, patch ClientAppPatch) (ClientApp, error) {
	var rps pgtype.Int4
	if patch.RPSLimit != nil {
		rps = pgtype.Int4{Int32: int32(*patch.RPSLimit), Valid: true}
	}
	var pol sqlcgen.NullOtpTimeoutPolicy
	if patch.AmbiguousTimeoutPolicy != nil {
		pol = sqlcgen.NullOtpTimeoutPolicy{OtpTimeoutPolicy: sqlcgen.OtpTimeoutPolicy(*patch.AmbiguousTimeoutPolicy), Valid: true}
	}
	var active pgtype.Bool
	if patch.IsActive != nil {
		active = pgtype.Bool{Bool: *patch.IsActive, Valid: true}
	}
	var keyID pgtype.Text
	if patch.NewAPIKeyHashKeyID != nil {
		keyID = pgtype.Text{String: *patch.NewAPIKeyHashKeyID, Valid: true}
	}

	row, err := r.q.UpdateOTPClientAppWithETag(ctx, sqlcgen.UpdateOTPClientAppWithETagParams{
		Scopes:                 patch.Scopes,
		BusinessID:             businessUUID(patch.BusinessID),
		RpsLimit:               rps,
		PhoneCooldownSeconds:   toPgInt4(patch.PhoneCooldownSeconds),
		PhoneHourlyCap:         toPgInt4(patch.PhoneHourlyCap),
		PhoneDailyCap:          toPgInt4(patch.PhoneDailyCap),
		AmbiguousTimeoutPolicy: pol,
		IsActive:               active,
		ApiKeyHash:             patch.NewAPIKeyHash,
		ApiKeyHashKeyID:        keyID,
		NewUpdatedAt:           patch.NewUpdatedAt,
		ClientAppID:            clientAppID,
		ExpectedUpdatedAt:      expectedUpdatedAt,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return ClientApp{}, ErrETagMismatch
	}
	if err != nil {
		return ClientApp{}, err
	}
	return clientAppFromSQL(row.BusinessID, row.ClientAppID, row.AppKey, row.Scopes, row.RpsLimit, row.PhoneCooldownSeconds, row.PhoneHourlyCap, row.PhoneDailyCap, row.AmbiguousTimeoutPolicy, row.IsActive, row.CreatedAt, row.UpdatedAt), nil
}

func (r *PostgresRepository) CreateTemplate(ctx context.Context, tpl Template) (Template, error) {
	line, err := r.q.GetSenderLineByID(ctx, tpl.LineID)
	if err != nil {
		return Template{}, err
	}
	if line.ProviderID != tpl.ProviderID || line.LineType != sqlcgen.SmsLineTypeSERVICEPATTERN || !line.IsActive || line.RetiredAt.Valid {
		return Template{}, ports.ErrPromotionalLineForbiddenForOTP
	}
	schemaJSON, err := json.Marshal(tpl.ParameterSchema)
	if err != nil {
		return Template{}, err
	}
	var approved pgtype.Timestamptz
	if tpl.ApprovedAt != nil {
		approved = pgtype.Timestamptz{Time: *tpl.ApprovedAt, Valid: true}
	}
	row, err := r.q.CreateOTPTemplate(ctx, sqlcgen.CreateOTPTemplateParams{
		TemplateID:        tpl.TemplateID,
		TemplateKey:       tpl.TemplateKey,
		TemplateVersion:   int32(tpl.TemplateVersion),
		ProviderID:        tpl.ProviderID,
		LineID:            tpl.LineID,
		ProviderPatternID: tpl.ProviderPatternID,
		TemplateBody:      tpl.TemplateBody,
		ParameterSchema:   schemaJSON,
		ApprovedAt:        approved,
		CreatedAt:         tpl.CreatedAt,
	})
	if err != nil {
		return Template{}, err
	}
	return templateFromSQL(row)
}

func (r *PostgresRepository) ListTemplates(ctx context.Context, limit int) ([]Template, error) {
	if limit <= 0 {
		limit = 50
	}
	rows, err := r.q.ListOTPTemplates(ctx, int32(limit))
	if err != nil {
		return nil, err
	}
	out := make([]Template, 0, len(rows))
	for _, row := range rows {
		t, err := templateFromSQL(row)
		if err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, nil
}

func (r *PostgresRepository) ResolveRoutePair(ctx context.Context, templateKey, phone string, at time.Time) (ProviderRoute, Template, *ProviderRoute, *Template, error) {
	providers, err := r.q.ListActiveSMSProvidersByLineType(ctx, sqlcgen.SmsLineTypeSERVICEPATTERN)
	if err != nil {
		return ProviderRoute{}, Template{}, nil, nil, err
	}
	// Account creation timestamps can be equal for a seeded pair.
	sort.SliceStable(providers, func(i, j int) bool { return routeRank(providers[i].AccountKey) < routeRank(providers[j].AccountKey) })
	var routes []ProviderRoute
	var tpls []Template
	for _, p := range providers {
		tplRow, err := r.q.GetActiveOTPTemplateByKeyAndProvider(ctx, sqlcgen.GetActiveOTPTemplateByKeyAndProviderParams{
			TemplateKey: templateKey,
			ProviderID:  p.ProviderID,
		})
		if errors.Is(err, pgx.ErrNoRows) {
			continue
		}
		if err != nil {
			return ProviderRoute{}, Template{}, nil, nil, err
		}
		lineRow, err := r.q.GetSenderLineByID(ctx, tplRow.LineID)
		if err != nil {
			return ProviderRoute{}, Template{}, nil, nil, err
		}
		if lineRow.ProviderID != p.ProviderID || lineRow.RetiredAt.Valid || !lineRow.IsActive || lineRow.LineType != sqlcgen.SmsLineTypeSERVICEPATTERN {
			continue
		}
		tpl, err := templateFromSQL(tplRow)
		if err != nil {
			return ProviderRoute{}, Template{}, nil, nil, err
		}
		credRef := p.CredentialsRef
		if lineRow.CredentialsRef.Valid && lineRow.CredentialsRef.String != "" {
			credRef = lineRow.CredentialsRef.String
		}
		provCode := ports.ProviderCode(p.ProviderCode)
		if r.adapters[provCode] == nil {
			continue
		}
		route := ProviderRoute{
			ProviderID:             p.ProviderID,
			ProviderCode:           provCode,
			LineID:                 lineRow.LineID,
			LineNumber:             lineRow.LineNumber,
			LineType:               ports.LineType(lineRow.LineType),
			AccountGroupID:         p.AccountKey,
			CredentialsRef:         credRef,
			LowBalanceThresholdIRR: p.LowBalanceThresholdIrr,
			SupportsLocalIDLookup:  p.SupportsDeterministicLocalIDLookup,
			ProviderAdapter:        r.adapters[provCode],
		}
		if err := loadTariffs(ctx, r.q, &route, phone, at); err != nil {
			return ProviderRoute{}, Template{}, nil, nil, err
		}
		routes = append(routes, route)
		tpls = append(tpls, tpl)
		if len(routes) == 2 {
			break
		}
	}
	if len(routes) == 0 {
		return ProviderRoute{}, Template{}, nil, nil, ErrTemplateNotFound
	}
	if len(routes) > 1 {
		sr := routes[1]
		st := tpls[1]
		return routes[0], tpls[0], &sr, &st, nil
	}
	return routes[0], tpls[0], nil, nil, nil
}

func (r *PostgresRepository) ListActiveRoutes(ctx context.Context) ([]ProviderRoute, error) {
	providers, err := r.q.ListActiveSMSProvidersByLineType(ctx, sqlcgen.SmsLineTypeSERVICEPATTERN)
	if err != nil {
		return nil, err
	}
	var out []ProviderRoute
	for _, p := range providers {
		lines, err := r.q.ListActiveSenderLinesByProvider(ctx, p.ProviderID)
		if err != nil {
			continue
		}
		provCode := ports.ProviderCode(p.ProviderCode)
		for _, ln := range lines {
			out = append(out, ProviderRoute{
				ProviderID:             p.ProviderID,
				ProviderCode:           provCode,
				LineID:                 ln.LineID,
				LineNumber:             ln.LineNumber,
				LineType:               ports.LineType(ln.LineType),
				AccountGroupID:         p.AccountKey,
				CredentialsRef:         p.CredentialsRef,
				LowBalanceThresholdIRR: p.LowBalanceThresholdIrr,
				ProviderAdapter:        r.adapters[provCode],
			})
		}
	}
	return out, nil
}

func (r *PostgresRepository) UpdateWalletBalance(ctx context.Context, providerID string, balanceIRR int64, observedAt time.Time) error {
	_, err := r.q.UpdateProviderWalletBalance(ctx, sqlcgen.UpdateProviderWalletBalanceParams{
		WalletBalanceIrr: pgtype.Int8{Int64: balanceIRR, Valid: true},
		WalletObservedAt: pgtype.Timestamptz{Time: observedAt, Valid: true},
		UpdatedAt:        time.Now().UTC(),
		ProviderID:       providerID,
	})
	return err
}

func (r *PostgresRepository) InsertDispatch(ctx context.Context, rec DispatchRecord) (DispatchRecord, error) {
	var secID pgtype.UUID
	if rec.SecondaryProviderID != nil && *rec.SecondaryProviderID != "" {
		_ = secID.Scan(*rec.SecondaryProviderID)
	}
	err := pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		q := r.q.WithTx(tx)
		_, err := q.InsertOTPDispatchKey(ctx, sqlcgen.InsertOTPDispatchKeyParams{DispatchID: rec.DispatchID, DispatchCreatedAt: rec.CreatedAt, ClientAppID: rec.ClientAppID, IdempotencyExpiresAt: rec.CreatedAt.Add(24 * time.Hour)})
		if err != nil {
			return fmt.Errorf("dispatch identity: %w", err)
		}
		_, err = q.InsertOTPDispatch(ctx, sqlcgen.InsertOTPDispatchParams{
			CreatedAt:              rec.CreatedAt,
			DispatchID:             rec.DispatchID,
			IdempotencyKey:         nil,
			ClientAppID:            rec.ClientAppID,
			PhoneE164:              rec.PhoneE164,
			TemplateID:             rec.TemplateID,
			Purpose:                rec.Purpose,
			PrimaryProviderID:      rec.PrimaryProviderID,
			SecondaryProviderID:    secID,
			AmbiguousTimeoutPolicy: sqlcgen.OtpTimeoutPolicy(rec.AmbiguousTimeoutPolicy),
			Status:                 sqlcgen.OtpDispatchStatus(rec.Status),
			ExpiresAt:              rec.ExpiresAt,
		})
		return err
	})
	return rec, err
}

func (r *PostgresRepository) GetDispatch(ctx context.Context, dispatchID, clientAppID string) (DispatchRecord, error) {
	row := r.pool.QueryRow(ctx, `
		SELECT d.created_at, d.dispatch_id, d.client_app_id, d.phone_e164::text, d.template_id,
		       t.template_key, t.template_version, d.purpose, d.primary_provider_id, d.secondary_provider_id::text,
		       d.provider_message_id, d.ambiguous_timeout_policy::text, d.failover_triggered,
		       d.ambiguous_duplicate_risk, d.status::text, d.latency_ms, d.expires_at, d.updated_at, d.final_provider_id::text, p.provider_code
		FROM public.otp_dispatches d
		LEFT JOIN public.sms_providers p ON p.provider_id=d.final_provider_id
		JOIN public.otp_templates t ON t.template_id = d.template_id
		WHERE d.dispatch_id = $1::uuid AND d.client_app_id = $2::uuid
		LIMIT 1`, dispatchID, clientAppID)

	var rec DispatchRecord
	var secID, code pgtype.Text
	var pmID pgtype.Text
	var lat pgtype.Int4
	err := row.Scan(
		&rec.CreatedAt, &rec.DispatchID, &rec.ClientAppID, &rec.PhoneE164, &rec.TemplateID,
		&rec.TemplateKey, &rec.TemplateVersion, &rec.Purpose, &rec.PrimaryProviderID, &secID,
		&pmID, &rec.AmbiguousTimeoutPolicy, &rec.FailoverTriggered,
		&rec.AmbiguousDuplicateRisk, &rec.Status, &lat, &rec.ExpiresAt, &rec.UpdatedAt, &rec.FinalProviderID, &code,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return DispatchRecord{}, ErrDispatchNotFound
	}
	if err != nil {
		return DispatchRecord{}, err
	}
	if code.Valid {
		v := ports.ProviderCode(code.String)
		rec.FinalProviderCode = &v
	}
	rec.MaskedPhone = maskWirePhone(rec.PhoneE164)
	if secID.Valid {
		s := secID.String
		rec.SecondaryProviderID = &s
	}
	if pmID.Valid {
		s := pmID.String
		rec.ProviderMessageID = &s
	}
	if lat.Valid {
		v := int(lat.Int32)
		rec.LatencyMs = &v
	}
	return rec, nil
}

func (r *PostgresRepository) UpdateDispatchOutcome(ctx context.Context, dispatchID string, status string, winner *ProviderRoute, providerMsgID *string, failover, ambiguousRisk bool, latencyMs int, now time.Time) (DispatchRecord, error) {
	var pm pgtype.Text
	if providerMsgID != nil {
		pm = pgtype.Text{String: *providerMsgID, Valid: true}
	}
	var id *string
	var code *ports.ProviderCode
	if winner != nil {
		id = &winner.ProviderID
		code = &winner.ProviderCode
	}
	tag, err := r.pool.Exec(ctx, `
		UPDATE public.otp_dispatches
		SET final_provider_id=$8::uuid, provider_message_id = $1,
		    failover_triggered = $2,
		    ambiguous_duplicate_risk = $3,
		    status = $4::otp_dispatch_status,
		    latency_ms = $5,
		    row_version = row_version + 1,
		    updated_at = $6
		WHERE dispatch_id = $7::uuid`,
		pm, failover, ambiguousRisk, status, latencyMs, now, dispatchID, id,
	)
	if err != nil {
		return DispatchRecord{}, err
	}
	if tag.RowsAffected() != 1 {
		return DispatchRecord{}, ErrDispatchNotFound
	}
	return DispatchRecord{FinalProviderID: id, FinalProviderCode: code, ProviderMessageID: providerMsgID,
		DispatchID:             dispatchID,
		Status:                 status,
		FailoverTriggered:      failover,
		AmbiguousDuplicateRisk: ambiguousRisk,
		UpdatedAt:              now,
	}, nil
}

func (r *PostgresRepository) InsertAttemptWithEstimate(ctx context.Context, att AttemptRecord, entry CostLedgerEstimateRecord) error {
	return pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		q := r.q.WithTx(tx)
		if err := insertAttempt(ctx, q, att); err != nil {
			return fmt.Errorf("insert attempt: %w", err)
		}
		_, err := tx.Exec(ctx, `INSERT INTO public.event_dedup_keys(namespace,dedup_key,event_at,expires_at) VALUES ('BILLING',$1,$2::timestamptz,'infinity')`, entry.DedupKey, entry.CreatedAt)
		if err != nil {
			return fmt.Errorf("billing identity: %w", err)
		}
		if err := insertCostEstimate(ctx, q, entry); err != nil {
			return fmt.Errorf("insert estimate: %w", err)
		}
		return nil
	})
}
func insertAttempt(ctx context.Context, q *sqlcgen.Queries, att AttemptRecord) error {
	var tplID pgtype.UUID
	_ = tplID.Scan(att.OTPTemplateID)
	_, err := q.InsertSMSDispatchAttempt(ctx, sqlcgen.InsertSMSDispatchAttemptParams{
		AttemptID:            att.AttemptID,
		OtpDispatchID:        pgtype.UUID{Valid: true, Bytes: uuidBytes(att.DispatchID)},
		OtpDispatchCreatedAt: pgtype.Timestamptz{Time: att.DispatchCreatedAt, Valid: true},
		ClientAppID:          pgtype.UUID{Valid: true, Bytes: uuidBytes(att.ClientAppID)},
		AttemptNo:            att.AttemptNo,
		ProviderID:           att.ProviderID,
		LineID:               att.LineID,
		OtpTemplateID:        tplID,
		TariffID:             att.TariffID,
		LocalID:              att.LocalID,
		AttemptStartedAt:     pgtype.Timestamptz{Time: att.AttemptStartedAt, Valid: true},
		CreatedAt:            att.AttemptStartedAt,
		UpdatedAt:            att.AttemptStartedAt,
	})
	return err
}

func (r *PostgresRepository) UpdateAttemptOutcome(ctx context.Context, attemptID, outcome, deliveryStatus string, providerMsgID, failureCode *string, ambiguousRisk bool, acceptedAt *time.Time) error {
	var pm, fc pgtype.Text
	if providerMsgID != nil {
		pm = pgtype.Text{String: *providerMsgID, Valid: true}
	}
	if failureCode != nil {
		fc = pgtype.Text{String: *failureCode, Valid: true}
	}
	var acc pgtype.Timestamptz
	if acceptedAt != nil {
		acc = pgtype.Timestamptz{Time: *acceptedAt, Valid: true}
	}
	_, err := r.q.UpdateSMSDispatchAttemptOutcome(ctx, sqlcgen.UpdateSMSDispatchAttemptOutcomeParams{
		ProviderMessageID:      pm,
		Outcome:                sqlcgen.SmsAttemptOutcome(outcome),
		AmbiguousDuplicateRisk: ambiguousRisk,
		FailureCode:            fc,
		DeliveryStatus:         sqlcgen.SmsDeliveryStatus(deliveryStatus),
		AcceptedAt:             acc,
		UpdatedAt:              time.Now().UTC(),
		AttemptID:              attemptID,
	})
	return err
}

func insertCostEstimate(ctx context.Context, q *sqlcgen.Queries, entry CostLedgerEstimateRecord) error {
	var appID pgtype.UUID
	_ = appID.Scan(entry.ClientAppID)
	_, err := q.InsertSMSCostLedgerEstimate(ctx, sqlcgen.InsertSMSCostLedgerEstimateParams{
		CreatedAt:           entry.CreatedAt,
		LedgerEntryID:       entry.LedgerEntryID,
		DedupKey:            entry.DedupKey,
		ClientAppID:         appID,
		ReferenceDispatchID: entry.ReferenceDispatchID,
		AttemptID:           entry.AttemptID,
		ProviderID:          entry.ProviderID,
		LineID:              entry.LineID,
		TariffID:            entry.TariffID,
		Encoding:            sqlcgen.SmsEncoding(entry.Encoding),
		PartCount:           int32(entry.PartCount),
		UnitTariffIrr:       entry.UnitTariffIRR,
		EstimatedCostIrr:    entry.EstimatedCostIRR,
		DeliveryStatus:      sqlcgen.SmsDeliveryStatus(entry.DeliveryStatus),
	})
	return err
}

func toPgInt4(v *int) pgtype.Int4 {
	if v == nil {
		return pgtype.Int4{}
	}
	return pgtype.Int4{Int32: int32(*v), Valid: true}
}

func clientAppFromSQL(biz pgtype.UUID,
	id, key string, scopes []string, rps int32,
	cd, hr, day pgtype.Int4, pol sqlcgen.OtpTimeoutPolicy, active bool,
	createdAt, updatedAt time.Time,
) ClientApp {
	app := ClientApp{
		ClientAppID:            id,
		AppKey:                 key,
		Scopes:                 scopes,
		RPSLimit:               int(rps),
		AmbiguousTimeoutPolicy: string(pol),
		IsActive:               active,
		CreatedAt:              createdAt,
		UpdatedAt:              updatedAt,
	}
	if biz.Valid {
		id := fmt.Sprintf("%x-%x-%x-%x-%x", biz.Bytes[:4], biz.Bytes[4:6], biz.Bytes[6:8], biz.Bytes[8:10], biz.Bytes[10:])
		app.BusinessID = &id
	}
	if cd.Valid {
		v := int(cd.Int32)
		app.PhoneCooldownSeconds = &v
	}
	if hr.Valid {
		v := int(hr.Int32)
		app.PhoneHourlyCap = &v
	}
	if day.Valid {
		v := int(day.Int32)
		app.PhoneDailyCap = &v
	}
	return app
}

func templateFromSQL(row sqlcgen.OtpTemplate) (Template, error) {
	var schema map[string]TemplateParamRule
	if err := json.Unmarshal(row.ParameterSchema, &schema); err != nil {
		return Template{}, err
	}
	t := Template{
		TemplateID:        row.TemplateID,
		TemplateKey:       row.TemplateKey,
		TemplateVersion:   int(row.TemplateVersion),
		ProviderID:        row.ProviderID,
		LineID:            row.LineID,
		LineType:          ports.LineType(row.LineType),
		ProviderPatternID: row.ProviderPatternID,
		TemplateBody:      row.TemplateBody,
		ParameterSchema:   schema,
		CreatedAt:         row.CreatedAt,
	}
	if row.ApprovedAt.Valid {
		v := row.ApprovedAt.Time
		t.ApprovedAt = &v
	}
	if row.RetiredAt.Valid {
		v := row.RetiredAt.Time
		t.RetiredAt = &v
	}
	return t, nil
}

func uuidBytes(u string) [16]byte {
	var uid pgtype.UUID
	_ = uid.Scan(u)
	return uid.Bytes
}

func routeRank(key string) int {
	switch key {
	case "asanak_service_primary":
		return 0
	case "asanak_service_secondary":
		return 1
	}
	return 2
}

type tariffReader interface {
	GetEffectiveProviderTariff(context.Context, sqlcgen.GetEffectiveProviderTariffParams) (sqlcgen.ProviderTariff, error)
}

func loadTariffs(ctx context.Context, q tariffReader, r *ProviderRoute, phone string, at time.Time) error {
	for _, enc := range []sqlcgen.SmsEncoding{sqlcgen.SmsEncodingGSM7, sqlcgen.SmsEncodingUCS2} {
		t, err := q.GetEffectiveProviderTariff(ctx, sqlcgen.GetEffectiveProviderTariffParams{ProviderID: r.ProviderID, Encoding: enc, AtTime: at, NormalizedDigits: strings.TrimPrefix(phone, "+")})
		if errors.Is(err, pgx.ErrNoRows) {
			continue
		}
		if err != nil {
			return fmt.Errorf("lookup %s tariff: %w", enc, err)
		}
		if enc == sqlcgen.SmsEncodingGSM7 {
			r.TariffIDGSM7, r.UnitTariffGSM7IRR = t.TariffID, t.UnitTariffIrr
		} else {
			r.TariffIDUCS2, r.UnitTariffUCS2IRR = t.TariffID, t.UnitTariffIrr
		}
	}
	return nil
}

// ClaimDispatch prevents concurrent broker redeliveries from sending twice.
func (r *PostgresRepository) ClaimDispatch(ctx context.Context, id string) (bool, error) {
	tag, err := r.pool.Exec(ctx, `UPDATE public.otp_dispatches SET status='DISPATCHING',
 row_version=row_version+1, updated_at=now() WHERE dispatch_id=$1::uuid AND status='QUEUED'`, id)
	return tag.RowsAffected() == 1, err
}

func businessUUID(v *string) pgtype.UUID {
	var u pgtype.UUID
	if v != nil {
		_ = u.Scan(*v)
	}
	return u
}
