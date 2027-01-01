package campaigns

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/mtmdi/sms-hub/internal/domain/filterast"
	"github.com/mtmdi/sms-hub/internal/domain/shortener"
	"github.com/mtmdi/sms-hub/internal/domain/smsparts"
	"github.com/mtmdi/sms-hub/internal/modules/crm"
	"github.com/mtmdi/sms-hub/internal/platform/db/sqlcgen"
	"github.com/mtmdi/sms-hub/internal/ports"
)

// PostgresRepository implements Repository against PostgreSQL 16 via sqlcgen.Queries and crm.AudienceSnapshotMaterializer.
type PostgresRepository struct {
	pool         *pgxpool.Pool
	q            *sqlcgen.Queries
	materializer crm.AudienceSnapshotMaterializer
}

// NewPostgresRepository constructs a PostgreSQL-backed Campaign & SMS Repository.
func NewPostgresRepository(pool *pgxpool.Pool, materializer crm.AudienceSnapshotMaterializer) *PostgresRepository {
	return &PostgresRepository{
		pool:         pool,
		q:            sqlcgen.New(pool),
		materializer: materializer,
	}
}

func pgUUID(s string) pgtype.UUID {
	var u pgtype.UUID
	if strings.TrimSpace(s) != "" {
		_ = u.Scan(s)
	}
	return u
}

func pgUUIDPtr(s *string) pgtype.UUID {
	if s == nil || strings.TrimSpace(*s) == "" {
		return pgtype.UUID{}
	}
	return pgUUID(*s)
}

func pgText(s string) pgtype.Text {
	return pgtype.Text{String: s, Valid: s != ""}
}

func pgTextPtr(s *string) pgtype.Text {
	if s == nil {
		return pgtype.Text{}
	}
	return pgtype.Text{String: *s, Valid: true}
}

func pgInt8Ptr(v *int64) pgtype.Int8 {
	if v == nil {
		return pgtype.Int8{}
	}
	return pgtype.Int8{Int64: *v, Valid: true}
}

func pgTimeFromClock(hhmmss string) pgtype.Time {
	sec, err := parseClockSec(hhmmss)
	if err != nil {
		return pgtype.Time{}
	}
	return pgtype.Time{Microseconds: int64(sec) * 1_000_000, Valid: true}
}

func clockFromPgTime(t pgtype.Time) string {
	if !t.Valid {
		return "00:00:00"
	}
	totalSec := t.Microseconds / 1_000_000
	h := totalSec / 3600
	m := (totalSec % 3600) / 60
	s := totalSec % 60
	return fmt.Sprintf("%02d:%02d:%02d", h, m, s)
}

func pgTsPtr(t *time.Time) pgtype.Timestamptz {
	if t == nil {
		return pgtype.Timestamptz{}
	}
	return pgtype.Timestamptz{Time: t.UTC(), Valid: true}
}

func uuidString(u pgtype.UUID) *string {
	if !u.Valid {
		return nil
	}
	b := u.Bytes
	s := fmt.Sprintf("%08x-%04x-%04x-%04x-%012x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
	return &s
}

func campaignFromSQL(row sqlcgen.Campaign) Campaign {
	var utm *UtmConfig
	if len(row.UtmConfig) > 0 && string(row.UtmConfig) != "{}" {
		var u UtmConfig
		if err := json.Unmarshal(row.UtmConfig, &u); err == nil && (u.UtmCampaign != nil || u.UtmContent != nil) {
			utm = &u
		}
	}
	c := Campaign{BusinessID: uuidString(row.BusinessID), ShortDomainID: uuidString(row.ShortDomainID),
		CampaignID:              row.CampaignID,
		SegmentID:               row.SegmentID,
		Name:                    row.Name,
		MessageTemplate:         row.MessageTemplate,
		OptOutSuffix:            row.OptOutSuffix,
		UtmConfig:               utm,
		ExcludeKnownBlacklisted: row.ExcludeKnownBlacklisted,
		OverrideFrequencyCap:    row.OverrideFrequencyCap,
		AttachOpaqueClickToken:  row.AttachOpaqueClickToken,
		ProviderID:              uuidString(row.ProviderID),
		LineID:                  uuidString(row.LineID),
		LineType:                string(row.LineType),
		Timezone:                row.Timezone,
		QuietStartLocal:         clockFromPgTime(row.QuietStartLocal),
		QuietEndLocal:           clockFromPgTime(row.QuietEndLocal),
		BudgetCapIRR:            row.BudgetCapIrr,
		Status:                  string(row.Status),
		RowVersion:              row.RowVersion,
		CreatedBy:               row.CreatedBy,
		CreatedAt:               row.CreatedAt.UTC(),
		UpdatedAt:               row.UpdatedAt.UTC(),
		SnapshotRevision:        int(row.SnapshotRevision),
	}
	if row.LandingUrl.Valid {
		v := row.LandingUrl.String
		c.LandingURL = &v
	}
	if row.OverrideReason.Valid {
		v := row.OverrideReason.String
		c.OverrideReason = &v
	}
	if row.ScheduledAt.Valid {
		v := row.ScheduledAt.Time.UTC()
		c.ScheduledAt = &v
	}
	if row.NextRunAt.Valid {
		v := row.NextRunAt.Time.UTC()
		c.NextRunAt = &v
	}
	if row.PauseReason.Valid {
		v := row.PauseReason.String
		c.PauseReason = &v
	}
	if row.SnapshotAt.Valid {
		v := row.SnapshotAt.Time.UTC()
		c.SnapshotAt = &v
	}
	if row.SnapshotRecipientCount.Valid {
		v := int(row.SnapshotRecipientCount.Int32)
		c.SnapshotRecipientCount = &v
	}
	if row.SnapshotPartCount.Valid {
		v := row.SnapshotPartCount.Int64
		c.SnapshotPartCount = &v
	}
	if row.EstimatedCostIrr.Valid {
		v := row.EstimatedCostIrr.Int64
		c.EstimatedCostIRR = &v
	}
	if row.SegmentVersion.Valid {
		v := row.SegmentVersion.Int64
		c.SegmentVersion = &v
	}
	if row.ApprovalRevision.Valid {
		v := int(row.ApprovalRevision.Int32)
		c.ApprovalRevision = &v
	}
	if row.ApprovalMode.Valid {
		v := row.ApprovalMode.String
		c.ApprovalMode = &v
	}
	if row.ApprovedAt.Valid {
		v := row.ApprovedAt.Time.UTC()
		c.ApprovedAt = &v
	}
	if row.ProjectionReadyAt.Valid {
		v := row.ProjectionReadyAt.Time.UTC()
		c.ProjectionReadyAt = &v
	}
	return c
}

func (r *PostgresRepository) GetCustomAttributeRegistry(ctx context.Context) (filterast.MapRegistry, error) {
	rows, err := r.q.CRMRegistry(ctx)
	if err != nil {
		return nil, err
	}
	reg := filterast.MapRegistry{}
	for _, row := range rows {
		d := filterast.CustomAttributeDef{
			Key:          row.AttributeKey,
			DataType:     filterast.AttributeDataType(row.DataType),
			IsActive:     row.IsActive,
			IsFilterable: row.IsFilterable,
		}
		if len(row.EnumOptions) > 0 {
			if err := json.Unmarshal(row.EnumOptions, &d.EnumValues); err != nil {
				return nil, err
			}
		}
		reg[d.Key] = d
	}
	return reg, nil
}

func (r *PostgresRepository) CheckSegmentActive(ctx context.Context, segmentID string) (bool, error) {
	_, err := r.q.CRMSegment(ctx, segmentID)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, nil
}

func (r *PostgresRepository) IsFirstPartyTrackingDomainActive(ctx context.Context, host string) (bool, error) {
	return r.q.IsFirstPartyTrackingDomainActive(ctx, strings.ToLower(strings.TrimSpace(host)))
}

func (r *PostgresRepository) GetDefaultPromotionalRoute(ctx context.Context) (string, string, error) {
	row, err := r.q.GetDefaultPromotionalProviderAndLine(ctx)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", "", newFault("ERR-CMP-001", "no active PROMOTIONAL provider line available")
	}
	if err != nil {
		return "", "", err
	}
	return row.ProviderID, row.LineID, nil
}

func (r *PostgresRepository) GetProviderRouteByIDs(ctx context.Context, providerID, lineID string) (ProviderAccount, ProviderSenderLine, error) {
	p, err := r.q.GetSMSProviderByID(ctx, providerID)
	if errors.Is(err, pgx.ErrNoRows) {
		return ProviderAccount{}, ProviderSenderLine{}, newFault("ERR-CMP-001", "provider_id not found", FieldError{Field: "/provider_id", Reason: "unknown provider_id", Code: "UNKNOWN_PROVIDER"})
	}
	if err != nil {
		return ProviderAccount{}, ProviderSenderLine{}, err
	}
	l, err := r.q.GetSenderLineByID(ctx, lineID)
	if errors.Is(err, pgx.ErrNoRows) || l.ProviderID != p.ProviderID || l.RetiredAt.Valid {
		return ProviderAccount{}, ProviderSenderLine{}, newFault("ERR-CMP-001", "line_id does not belong to provider_id", FieldError{Field: "/line_id", Reason: "invalid line_id", Code: "UNKNOWN_LINE"})
	}
	if err != nil {
		return ProviderAccount{}, ProviderSenderLine{}, err
	}
	pa := providerFromSQL(p, []ProviderSenderLine{lineFromSQL(l)})
	return pa, pa.SenderLines[0], nil
}

func providerFromSQL(p sqlcgen.SmsProvider, lines []ProviderSenderLine) ProviderAccount {
	out := ProviderAccount{
		ProviderID:                         p.ProviderID,
		ProviderCode:                       ports.ProviderCode(p.ProviderCode),
		AccountKey:                         p.AccountKey,
		AccountLineType:                    ports.LineType(p.AccountLineType),
		IsActive:                           p.IsActive,
		SupportsDeterministicLocalIDLookup: p.SupportsDeterministicLocalIDLookup,
		SupportsSignedWebhook:              p.SupportsSignedWebhook,
		LowBalanceThresholdIRR:             p.LowBalanceThresholdIrr,
		SenderLines:                        lines,
		CredentialsRef:                     p.CredentialsRef,
	}
	if p.WalletBalanceIrr.Valid {
		v := p.WalletBalanceIrr.Int64
		out.WalletBalanceIRR = &v
	}
	if p.WalletObservedAt.Valid {
		v := p.WalletObservedAt.Time.UTC()
		out.WalletObservedAt = &v
	}
	return out
}

func lineFromSQL(l sqlcgen.SmsSenderLine) ProviderSenderLine {
	var lbl *string
	if l.SenderLabel.Valid {
		s := l.SenderLabel.String
		lbl = &s
	}
	return ProviderSenderLine{
		LineID:      l.LineID,
		LineNumber:  l.LineNumber,
		LineType:    string(l.LineType),
		SenderLabel: lbl,
		IsActive:    l.IsActive,
	}
}

func (r *PostgresRepository) ListProviders(ctx context.Context, lineType *ports.LineType, isActive *bool, afterCode, afterKey, afterID string, limit int) ([]ProviderAccount, bool, error) {
	var lt sqlcgen.NullSmsLineType
	if lineType != nil {
		lt = sqlcgen.NullSmsLineType{SmsLineType: sqlcgen.SmsLineType(*lineType), Valid: true}
	}
	var act pgtype.Bool
	if isActive != nil {
		act = pgtype.Bool{Bool: *isActive, Valid: true}
	}
	afterIDStr := afterID
	if afterIDStr == "" {
		afterIDStr = "00000000-0000-0000-0000-000000000000"
	}
	rows, err := r.q.ListSMSProvidersFiltered(ctx, sqlcgen.ListSMSProvidersFilteredParams{
		AccountLineType: lt,
		IsActive:        act,
		AfterCode:       afterCode,
		AfterKey:        afterKey,
		AfterID:         afterIDStr,
		PageSize:        int32(limit + 1),
	})
	if err != nil {
		return nil, false, err
	}
	hasMore := len(rows) > limit
	if hasMore {
		rows = rows[:limit]
	}
	out := make([]ProviderAccount, 0, len(rows))
	for _, row := range rows {
		lineRows, err := r.q.ListAllSenderLinesByProvider(ctx, row.ProviderID)
		if err != nil {
			return nil, false, err
		}
		lines := make([]ProviderSenderLine, 0, len(lineRows))
		for _, lr := range lineRows {
			var lbl *string
			if lr.SenderLabel.Valid {
				s := lr.SenderLabel.String
				lbl = &s
			}
			lines = append(lines, ProviderSenderLine{
				LineID:      lr.LineID,
				LineNumber:  lr.LineNumber,
				LineType:    string(lr.LineType),
				SenderLabel: lbl,
				IsActive:    lr.IsActive,
			})
		}
		pa := ProviderAccount{
			ProviderID:                         row.ProviderID,
			ProviderCode:                       ports.ProviderCode(row.ProviderCode),
			AccountKey:                         row.AccountKey,
			AccountLineType:                    ports.LineType(row.AccountLineType),
			IsActive:                           row.IsActive,
			SupportsDeterministicLocalIDLookup: row.SupportsDeterministicLocalIDLookup,
			SupportsSignedWebhook:              row.SupportsSignedWebhook,
			LowBalanceThresholdIRR:             row.LowBalanceThresholdIrr,
			SenderLines:                        lines,
		}
		if row.WalletBalanceIrr.Valid {
			v := row.WalletBalanceIrr.Int64
			pa.WalletBalanceIRR = &v
		}
		if row.WalletObservedAt.Valid {
			v := row.WalletObservedAt.Time.UTC()
			pa.WalletObservedAt = &v
		}
		out = append(out, pa)
	}
	return out, hasMore, nil
}

func (r *PostgresRepository) GetProviderBalance(ctx context.Context, providerID string) (ProviderAccount, ProviderBalance, error) {
	p, err := r.q.GetSMSProviderByID(ctx, providerID)
	if errors.Is(err, pgx.ErrNoRows) {
		return ProviderAccount{}, ProviderBalance{}, newFault("ERR-SMS-002", "provider not found")
	}
	if err != nil {
		return ProviderAccount{}, ProviderBalance{}, err
	}
	pa := providerFromSQL(p, nil)
	var low *bool
	if pa.WalletBalanceIRR != nil {
		b := *pa.WalletBalanceIRR <= pa.LowBalanceThresholdIRR
		low = &b
	}
	return pa, ProviderBalance{
		ProviderID:             pa.ProviderID,
		WalletBalanceIRR:       pa.WalletBalanceIRR,
		WalletObservedAt:       pa.WalletObservedAt,
		LowBalanceThresholdIRR: pa.LowBalanceThresholdIRR,
		LowBalance:             low,
	}, nil
}

func (r *PostgresRepository) UpdateProviderWallet(ctx context.Context, providerID string, balanceIRR int64, observedAt time.Time) error {
	_, err := r.q.UpdateProviderWalletBalance(ctx, sqlcgen.UpdateProviderWalletBalanceParams{
		WalletBalanceIrr: pgtype.Int8{Int64: balanceIRR, Valid: true},
		WalletObservedAt: pgtype.Timestamptz{Time: observedAt.UTC(), Valid: true},
		UpdatedAt:        time.Now().UTC(),
		ProviderID:       providerID,
	})
	return err
}

func (r *PostgresRepository) CreateProviderTariff(ctx context.Context, req CreateProviderTariffRequest, idempotencyKey, actorID string, now time.Time) (ProviderTariff, bool, error) {
	opKey := sha256OpKey("TARIFF", idempotencyKey)
	if prev, err := r.q.GetCampaignAuditByOperationKey(ctx, opKey); err == nil {
		var out ProviderTariff
		if json.Unmarshal(prev.SafeDetails, &out) == nil {
			return out, true, nil
		}
	}
	var out ProviderTariff
	err := pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		q := sqlcgen.New(tx)
		if _, err := q.GetSMSProviderByID(ctx, req.ProviderID); errors.Is(err, pgx.ErrNoRows) {
			return newFault("ERR-SMS-002", "provider not found")
		} else if err != nil {
			return err
		}
		effFrom := req.EffectiveFrom.UTC()
		if err := q.CloseOpenTariffWindow(ctx, sqlcgen.CloseOpenTariffWindowParams{
			ProviderID:       req.ProviderID,
			Encoding:         sqlcgen.SmsEncoding(req.Encoding),
			OperatorCode:     req.OperatorCode,
			PhonePrefix:      req.PhonePrefix,
			NewEffectiveFrom: pgTsPtr(&effFrom),
		}); err != nil {
			return err
		}
		row, err := q.InsertProviderTariff(ctx, sqlcgen.InsertProviderTariffParams{
			TariffID:      newUUIDv7(),
			ProviderID:    req.ProviderID,
			Encoding:      sqlcgen.SmsEncoding(req.Encoding),
			OperatorCode:  req.OperatorCode,
			PhonePrefix:   req.PhonePrefix,
			EffectiveFrom: req.EffectiveFrom.UTC(),
			EffectiveTo:   pgTsPtr(req.EffectiveTo),
			UnitTariffIrr: req.UnitTariffIRR,
			CreatedAt:     now.UTC(),
		})
		if err != nil {
			var pgErr *pgconn.PgError
			if errors.As(err, &pgErr) && pgErr.Code == "23P01" {
				return newFault("ERR-SMS-003", "overlapping provider tariff effective interval")
			}
			return err
		}
		out = ProviderTariff{
			TariffID:      row.TariffID,
			ProviderID:    row.ProviderID,
			Encoding:      string(row.Encoding),
			OperatorCode:  row.OperatorCode,
			PhonePrefix:   row.PhonePrefix,
			EffectiveFrom: row.EffectiveFrom.UTC(),
			UnitTariffIRR: row.UnitTariffIrr,
			CreatedAt:     row.CreatedAt.UTC(),
		}
		if row.EffectiveTo.Valid {
			v := row.EffectiveTo.Time.UTC()
			out.EffectiveTo = &v
		}
		safe, _ := json.Marshal(out)
		_, err = q.InsertAuditLog(ctx, sqlcgen.InsertAuditLogParams{
			AuditLogID:   newUUIDv7(),
			ActorUserID:  pgUUID(actorID),
			Action:       "SMS_TARIFF_CREATED",
			ResourceType: "SMS_TARIFF",
			ResourceID:   pgUUID(out.TariffID),
			OperationKey: opKey,
			Outcome:      "SUCCEEDED",
			SafeDetails:  safe,
			CreatedAt:    now.UTC(),
		})
		return err
	})
	return out, false, err
}

func (r *PostgresRepository) GetCostReport(ctx context.Context, from, to time.Time, trafficType, campaignID, clientAppID, providerID, businessID *string) (CostReport, error) {
	var tt sqlcgen.NullTrafficType
	if trafficType != nil {
		tt = sqlcgen.NullTrafficType{TrafficType: sqlcgen.TrafficType(*trafficType), Valid: true}
	}
	row, err := r.q.AggregateCostReport(ctx, sqlcgen.AggregateCostReportParams{BusinessID: pgUUIDPtr(businessID),
		FromTs:      from.UTC(),
		ToTs:        to.UTC(),
		TrafficType: tt,
		CampaignID:  pgUUIDPtr(campaignID),
		ClientAppID: pgUUIDPtr(clientAppID),
		ProviderID:  pgUUIDPtr(providerID),
	})
	if err != nil {
		return CostReport{}, err
	}
	return CostReport{
		Daily:                   row.Daily,
		From:                    from.UTC(),
		To:                      to.UTC(),
		TrafficType:             trafficType,
		CampaignID:              campaignID,
		ClientAppID:             clientAppID,
		ProviderID:              providerID,
		EstimatedCostIRR:        row.EstimatedCostIrr,
		ReconciledBilledCostIRR: row.ReconciledBilledCostIrr,
		RefundedCostIRR:         row.RefundedCostIrr,
		NetBilledCostIRR:        row.EstimatedCostIrr + row.ReconciledBilledCostIrr - row.RefundedCostIrr,
		TotalParts:              row.TotalParts,
		LedgerEntryCount:        row.LedgerEntryCount,
		BusinessID:              businessID,
		GSM7Parts:               row.Gsm7Parts,
		GSM7CostIRR:             row.Gsm7CostIrr,
		UCS2Parts:               row.Ucs2Parts,
		UCS2CostIRR:             row.Ucs2CostIrr,
	}, nil
}

func (r *PostgresRepository) CreateCampaign(ctx context.Context, c Campaign, idempotencyKey string) (Campaign, bool, error) {
	opKey := sha256OpKey("CREATE_CMP", idempotencyKey)
	if prev, err := r.q.GetCampaignAuditByOperationKey(ctx, opKey); err == nil && prev.ResourceID.Valid {
		if existing, gErr := r.GetCampaign(ctx, *uuidString(prev.ResourceID)); gErr == nil {
			return existing, true, nil
		}
	}
	utmJSON := []byte("{}")
	if c.UtmConfig != nil {
		utmJSON, _ = json.Marshal(c.UtmConfig)
	}
	var out Campaign
	err := pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		q := sqlcgen.New(tx)
		if _, e := brand(ctx, q, &c); e != nil {
			return e
		}
		row, err := q.CreateCampaign(ctx, sqlcgen.CreateCampaignParams{BusinessID: pgUUIDPtr(c.BusinessID), ShortDomainID: pgUUIDPtr(c.ShortDomainID),
			CampaignID:              c.CampaignID,
			SegmentID:               c.SegmentID,
			Name:                    c.Name,
			MessageTemplate:         c.MessageTemplate,
			OptOutSuffix:            c.OptOutSuffix,
			LandingUrl:              pgTextPtr(c.LandingURL),
			UtmConfig:               utmJSON,
			ProviderID:              pgUUIDPtr(c.ProviderID),
			LineID:                  pgUUIDPtr(c.LineID),
			QuietStartLocal:         pgTimeFromClock(c.QuietStartLocal),
			QuietEndLocal:           pgTimeFromClock(c.QuietEndLocal),
			BudgetCapIrr:            c.BudgetCapIRR,
			ExcludeKnownBlacklisted: c.ExcludeKnownBlacklisted,
			OverrideFrequencyCap:    c.OverrideFrequencyCap,
			OverrideReason:          pgTextPtr(c.OverrideReason),
			AttachOpaqueClickToken:  c.AttachOpaqueClickToken,
			CreatedBy:               c.CreatedBy,
			CreatedAt:               c.CreatedAt,
			UpdatedAt:               c.UpdatedAt,
		})
		if err != nil {
			return err
		}
		out = campaignFromSQL(row)
		_, err = q.InsertAuditLog(ctx, sqlcgen.InsertAuditLogParams{
			AuditLogID:   newUUIDv7(),
			ActorUserID:  pgUUID(c.CreatedBy),
			Action:       "CAMPAIGN_CREATED",
			ResourceType: "CAMPAIGN",
			ResourceID:   pgUUID(out.CampaignID),
			OperationKey: opKey,
			Outcome:      "SUCCEEDED",
			SafeDetails:  []byte(`{"status":"DRAFT"}`),
			CreatedAt:    c.CreatedAt,
		})
		return err
	})
	return out, false, err
}

func (r *PostgresRepository) GetCampaign(ctx context.Context, campaignID string) (Campaign, error) {
	row, err := r.q.GetCampaignByID(ctx, campaignID)
	if errors.Is(err, pgx.ErrNoRows) {
		return Campaign{}, newFault("ERR-CMP-002", "campaign not found")
	}
	if err != nil {
		return Campaign{}, err
	}
	return campaignFromSQL(row), nil
}

func (r *PostgresRepository) ListCampaigns(ctx context.Context, status, segmentID, businessID *string, beforeAt *time.Time, beforeID string, limit int) ([]Campaign, error) {
	var st sqlcgen.NullCampaignStatus
	if status != nil {
		st = sqlcgen.NullCampaignStatus{CampaignStatus: sqlcgen.CampaignStatus(*status), Valid: true}
	}
	bat := time.Date(9999, 12, 31, 0, 0, 0, 0, time.UTC)
	if beforeAt != nil {
		bat = beforeAt.UTC()
	}
	bid := "ffffffff-ffff-ffff-ffff-ffffffffffff"
	if beforeID != "" {
		bid = beforeID
	}
	rows, err := r.q.ListCampaigns(ctx, sqlcgen.ListCampaignsParams{
		Status:     st,
		SegmentID:  pgUUIDPtr(segmentID),
		BusinessID: pgUUIDPtr(businessID),
		BeforeAt:   bat,
		BeforeID:   bid,
		PageSize:   int32(limit),
	})
	if err != nil {
		return nil, err
	}
	out := make([]Campaign, 0, len(rows))
	for _, row := range rows {
		out = append(out, campaignFromSQL(row))
	}
	return out, nil
}

func (r *PostgresRepository) UpdateCampaign(ctx context.Context, campaignID string, expectedVersion int64, patch CampaignPatch) (Campaign, error) {
	var utmBytes []byte
	if patch.UtmConfig != nil {
		utmBytes, _ = json.Marshal(patch.UtmConfig)
	}
	var excl, ovr, tok pgtype.Bool
	if patch.ExcludeKnownBlacklisted != nil {
		excl = pgtype.Bool{Bool: *patch.ExcludeKnownBlacklisted, Valid: true}
	}
	if patch.OverrideFrequencyCap != nil {
		ovr = pgtype.Bool{Bool: *patch.OverrideFrequencyCap, Valid: true}
	}
	if patch.AttachOpaqueClickToken != nil {
		tok = pgtype.Bool{Bool: *patch.AttachOpaqueClickToken, Valid: true}
	}
	var qStart, qEnd pgtype.Time
	if patch.QuietStartLocal != nil {
		qStart = pgTimeFromClock(*patch.QuietStartLocal)
	}
	if patch.QuietEndLocal != nil {
		qEnd = pgTimeFromClock(*patch.QuietEndLocal)
	}

	row, err := r.q.UpdateCampaignWithVersion(ctx, sqlcgen.UpdateCampaignWithVersionParams{BusinessID: pgUUIDPtr(patch.BusinessID), ShortDomainID: pgUUIDPtr(patch.ShortDomainID),
		SegmentID:               pgUUIDPtr(patch.SegmentID),
		Name:                    pgTextPtr(patch.Name),
		MessageTemplate:         pgTextPtr(patch.MessageTemplate),
		SetLandingUrl:           patch.SetLandingURL,
		LandingUrl:              pgTextPtr(patch.LandingURL),
		UtmConfig:               utmBytes,
		SetRoute:                patch.SetRoute,
		ProviderID:              pgUUIDPtr(patch.ProviderID),
		LineID:                  pgUUIDPtr(patch.LineID),
		QuietStartLocal:         qStart,
		QuietEndLocal:           qEnd,
		BudgetCapIrr:            pgInt8Ptr(patch.BudgetCapIRR),
		ExcludeKnownBlacklisted: excl,
		OverrideFrequencyCap:    ovr,
		SetOverrideReason:       patch.SetOverrideReason,
		OverrideReason:          pgTextPtr(patch.OverrideReason),
		AttachOpaqueClickToken:  tok,
		ScheduledAt:             pgTsPtr(patch.ScheduledAt),
		SetNextRunAt:            patch.SetNextRunAt,
		NextRunAt:               pgTsPtr(patch.NextRunAt),
		NewStatus:               sqlcgen.CampaignStatus(patch.NewStatus),
		ClearApproval:           patch.ClearApproval,
		UpdatedAt:               patch.Now.UTC(),
		CampaignID:              campaignID,
		ExpectedVersion:         expectedVersion,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		if _, gErr := r.GetCampaign(ctx, campaignID); gErr != nil {
			return Campaign{}, gErr
		}
		return Campaign{}, newFault("ERR-SYS-004", "stale ETag / row_version")
	}
	if err != nil {
		return Campaign{}, err
	}
	return campaignFromSQL(row), nil
}

func (r *PostgresRepository) PrepareSnapshotTx(ctx context.Context, params PrepareSnapshotParams) (Campaign, error) {
	if r.materializer == nil {
		return Campaign{}, errors.New("AudienceSnapshotMaterializer is required for PostgresRepository")
	}
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead})
	if err != nil {
		return Campaign{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	q := sqlcgen.New(tx)

	claimedRow, err := q.ClaimCampaignForPrepareSnapshot(ctx, sqlcgen.ClaimCampaignForPrepareSnapshotParams{
		UpdatedAt:       params.Now.UTC(),
		CampaignID:      params.CampaignID,
		ExpectedVersion: params.ExpectedVersion,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		existing, gErr := r.GetCampaign(ctx, params.CampaignID)
		if gErr != nil {
			return Campaign{}, gErr
		}
		if existing.RowVersion != params.ExpectedVersion {
			return Campaign{}, newFault("ERR-SYS-004", "stale ETag / row_version")
		}
		return Campaign{}, newFault("ERR-CMP-003", "campaign status must be SCHEDULED or READY_FOR_APPROVAL to prepare snapshot")
	}
	if err != nil {
		return Campaign{}, err
	}
	c := campaignFromSQL(claimedRow)
	if c.ProviderID == nil || c.LineID == nil {
		return Campaign{}, newFault("ERR-CMP-001", "promotional provider and line must be configured before preparing snapshot")
	}
	host, e := brand(ctx, q, &c)
	if e != nil {
		return Campaign{}, e
	}
	if host != "" {
		params.ShortLinkBaseURL = "https://" + host
	}
	if c.BusinessID == nil && c.AttachOpaqueClickToken && c.LandingURL != nil {
		if parsedURL, pErr := url.Parse(*c.LandingURL); pErr == nil {
			active, aErr := q.IsFirstPartyTrackingDomainActive(ctx, strings.ToLower(parsedURL.Hostname()))
			if aErr != nil {
				return Campaign{}, aErr
			}
			if !active {
				return Campaign{}, newFault("ERR-CMP-001", "landing_url domain is not in active first_party_tracking_domains allowlist", FieldError{Field: "/attach_opaque_click_token", Reason: "domain not allowlisted", Code: "DISALLOWED_CLICK_TOKEN_DOMAIN"})
			}
		}
	}

	segRow, err := q.CRMSegment(ctx, c.SegmentID)
	if err != nil {
		return Campaign{}, newFault("ERR-CMP-001", "active segment not found")
	}
	var segMeta struct {
		SegmentVersion int64           `json:"segment_version"`
		FilterAST      json.RawMessage `json:"filter_ast"`
	}
	if err := json.Unmarshal(segRow, &segMeta); err != nil {
		return Campaign{}, err
	}

	excl := c.ExcludeKnownBlacklisted
	audience, err := r.materializer.MaterializeSegmentAudience(ctx, tx, crm.SnapshotRequest{BusinessID: businessKey(c),
		CampaignID:         c.CampaignID,
		SegmentID:          c.SegmentID,
		Revision:           int64(c.SnapshotRevision),
		SegmentVersion:     segMeta.SegmentVersion,
		At:                 params.Now.UTC(),
		ExcludeBlacklisted: &excl,
		AttributeKeys:      params.Parsed.CustomAttributeKeys(),
	})
	if err != nil {
		return Campaign{}, err
	}

	var totalParts int64
	var estCost int64
	var recCount int
	var wasteIRR int64
	var eligibleKnownBlacklisted int

	winStart := params.Now.UTC().Add(-DefaultFrequencyWindow)
	winEnd := params.Now.UTC()
	for _, rec := range audience.Recipients {
		if !c.OverrideFrequencyCap {
			cnt, fErr := q.CountContactPromotionalFrequencyInWindow(ctx, sqlcgen.CountContactPromotionalFrequencyInWindowParams{
				ContactID:   rec.ContactID,
				WindowStart: pgTsPtr(&winStart),
				WindowEnd:   pgTsPtr(&winEnd),
			})
			if fErr != nil {
				return Campaign{}, fErr
			}
			if cnt >= DefaultFrequencyCap {
				continue
			}
		}
		if rec.Blacklisted {
			eligibleKnownBlacklisted++
		}
		recID := newUUIDv7()
		existingShort := ""
		if existingIDBytes, scanErr := func() (string, error) {
			var existing string
			e := tx.QueryRow(ctx, `SELECT campaign_recipient_id FROM public.campaign_recipients WHERE campaign_id = $1 AND contact_id = $2`, c.CampaignID, rec.ContactID).Scan(&existing)
			return existing, e
		}(); scanErr == nil && existingIDBytes != "" {
			recID = existingIDBytes
			if sl, slErr := q.GetShortLinkByRecipient(ctx, pgUUID(recID)); slErr == nil {
				existingShort = sl.ShortCode
			}
		}

		shortURL := ""
		if params.Parsed.HasShortLink() && c.LandingURL != nil {
			code := existingShort
			if code == "" {
				code, err = shortener.GenerateShortCode(DefaultShortCodeLength)
				if err != nil {
					return Campaign{}, err
				}
			}
			var opaque pgtype.Text
			if c.AttachOpaqueClickToken {
				tok, err := shortener.GenerateOpaqueClickToken()
				if err != nil {
					return Campaign{}, err
				}
				opaque = pgtype.Text{String: tok, Valid: true}
			}
			utmMap := map[string]string{"utm_source": "sms", "utm_medium": "campaign"}
			if c.UtmConfig != nil {
				if c.UtmConfig.UtmCampaign != nil && *c.UtmConfig.UtmCampaign != "" {
					utmMap["utm_campaign"] = *c.UtmConfig.UtmCampaign
				}
				if c.UtmConfig.UtmContent != nil && *c.UtmConfig.UtmContent != "" {
					utmMap["utm_content"] = *c.UtmConfig.UtmContent
				}
			}
			utmJSON, _ := json.Marshal(utmMap)
			if err := q.UpsertShortLink(ctx, sqlcgen.UpsertShortLinkParams{ShortDomainHost: host,
				ShortCode:           code,
				CampaignID:          pgUUID(c.CampaignID),
				CampaignRecipientID: pgUUID(recID),
				ContactID:           pgUUID(rec.ContactID),
				DestinationUrl:      pgText(*c.LandingURL),
				UtmParams:           utmJSON,
				OpaqueClickToken:    opaque,
				ProjectionRevision:  int64(c.SnapshotRevision),
				CreatedAt:           params.Now.UTC(),
			}); err != nil {
				return Campaign{}, err
			}
			shortURL = strings.TrimRight(params.ShortLinkBaseURL, "/") + "/" + code
		}

		base := map[string]string{}
		if rec.FirstName != nil {
			base["first_name"] = *rec.FirstName
		}
		if rec.LastName != nil {
			base["last_name"] = *rec.LastName
		}
		if g, ok := rec.Profile["gender"].(string); ok {
			base["gender"] = g
		}
		if ab, ok := rec.Profile["age_bucket"].(string); ok {
			base["age_bucket"] = ab
		}
		customMap, _ := rec.Profile["custom_attributes"].(map[string]any)
		rendered := params.Parsed.Render(base, customMap, shortURL, c.OptOutSuffix)
		analysis := smsparts.Analyze(rendered)
		parts := analysis.PartCount
		if parts < 1 {
			parts = 1
		}
		tariff, err := q.GetEffectiveProviderTariff(ctx, sqlcgen.GetEffectiveProviderTariffParams{
			ProviderID:       *c.ProviderID,
			Encoding:         sqlcgen.SmsEncoding(analysis.Encoding),
			AtTime:           params.Now.UTC(),
			NormalizedDigits: strings.TrimPrefix(rec.Phone, "+"),
		})
		if err != nil {
			return Campaign{}, newFault("ERR-CMP-001", "no effective provider tariff configured for snapshot encoding")
		}
		cost := int64(parts) * tariff.UnitTariffIrr
		cipherBytes, hashBytes, err := sealRenderedText(params.AEADKey, c.CampaignID, recID, rendered)
		if err != nil {
			return Campaign{}, err
		}
		profileJSON, _ := json.Marshal(rec.Profile)
		if _, err := q.UpsertCampaignRecipientSnapshot(ctx, sqlcgen.UpsertCampaignRecipientSnapshotParams{
			CampaignRecipientID:    recID,
			CampaignID:             c.CampaignID,
			ContactID:              rec.ContactID,
			SnapshotRevision:       int32(c.SnapshotRevision),
			ProfileSnapshot:        profileJSON,
			PhoneE164:              rec.Phone,
			RenderedTextCiphertext: cipherBytes,
			RenderedTextHash:       hashBytes,
			RenderedTextLength:     int32(analysis.RenderedLength),
			Encoding:               sqlcgen.SmsEncoding(analysis.Encoding),
			PartCount:              int32(parts),
			EstimatedCostIrr:       cost,
			EstimatedTariffID:      tariff.TariffID,
			CreatedAt:              params.Now.UTC(),
			UpdatedAt:              params.Now.UTC(),
		}); err != nil {
			return Campaign{}, err
		}
		recCount++
		totalParts += int64(parts)
		estCost += cost
		if rec.Blacklisted {
			wasteIRR += cost
		}
	}

	if err := q.CancelStaleCampaignRecipients(ctx, sqlcgen.CancelStaleCampaignRecipientsParams{
		UpdatedAt:       params.Now.UTC(),
		CampaignID:      c.CampaignID,
		CurrentRevision: int32(c.SnapshotRevision),
	}); err != nil {
		return Campaign{}, err
	}
	if err := q.RevokeStaleShortLinksForCampaign(ctx, sqlcgen.RevokeStaleShortLinksForCampaignParams{
		RevokedAt:       pgTsPtr(&params.Now),
		CampaignID:      pgUUID(c.CampaignID),
		CurrentRevision: int32(c.SnapshotRevision),
	}); err != nil {
		return Campaign{}, err
	}

	finalRow, err := q.FinalizeCampaignSnapshot(ctx, sqlcgen.FinalizeCampaignSnapshotParams{
		SegmentVersion:         pgtype.Int8{Int64: segMeta.SegmentVersion, Valid: true},
		FilterAstSnapshot:      segMeta.FilterAST,
		SnapshotAt:             pgTsPtr(&params.Now),
		SnapshotRecipientCount: pgtype.Int4{Int32: int32(recCount), Valid: true},
		SnapshotPartCount:      pgtype.Int8{Int64: totalParts, Valid: true},
		EstimatedCostIrr:       pgtype.Int8{Int64: estCost, Valid: true},
		UpdatedAt:              params.Now.UTC(),
		CampaignID:             c.CampaignID,
		SnapshotRevision:       int32(c.SnapshotRevision),
	})
	if err != nil {
		return Campaign{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Campaign{}, err
	}
	out := campaignFromSQL(finalRow)
	if !c.ExcludeKnownBlacklisted && (audience.KnownBlacklistedCount > 0 || eligibleKnownBlacklisted > 0) {
		cnt := audience.KnownBlacklistedCount
		if eligibleKnownBlacklisted > 0 {
			cnt = eligibleKnownBlacklisted
		}
		out.BlacklistWarning = &BlacklistWarning{
			SnapshotRevision:      out.SnapshotRevision,
			KnownBlacklistedCount: cnt,
			ProjectedWasteIRR:     wasteIRR,
		}
	}
	return out, nil
}

func (r *PostgresRepository) ApproveAndLaunchTx(ctx context.Context, params ApproveLaunchParams) (Campaign, bool, error) {
	opKey := sha256OpKey("LAUNCH", params.CampaignID, params.IdempotencyKey)
	if prev, err := r.q.GetCampaignAuditByOperationKey(ctx, opKey); err == nil && prev.ResourceID.Valid {
		if existing, gErr := r.GetCampaign(ctx, params.CampaignID); gErr == nil {
			return existing, true, nil
		}
	}
	var out Campaign
	err := pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		q := sqlcgen.New(tx)
		lockedRow, err := q.GetCampaignByIDForUpdate(ctx, params.CampaignID)
		if errors.Is(err, pgx.ErrNoRows) {
			return newFault("ERR-CMP-002", "campaign not found")
		}
		if err != nil {
			return err
		}
		scoped := campaignFromSQL(lockedRow)
		if _, e := brand(ctx, q, &scoped); e != nil {
			return e
		}
		if lockedRow.RowVersion != params.ExpectedVersion {
			return newFault("ERR-SYS-004", "stale ETag / row_version")
		}
		if lockedRow.Status != sqlcgen.CampaignStatusREADYFORAPPROVAL {
			return newFault("ERR-CMP-003", "campaign must be in READY_FOR_APPROVAL to launch")
		}
		if int(lockedRow.SnapshotRevision) != params.SnapshotRevision {
			return newFault("ERR-CMP-004", "snapshot_revision mismatch")
		}
		if !lockedRow.ExcludeKnownBlacklisted && !params.AcknowledgeBlacklistWarning {
			var blCount int64
			if sErr := tx.QueryRow(ctx, `
				SELECT count(*) FROM public.campaign_recipients cr
				JOIN public.contacts ct ON ct.contact_id = cr.contact_id
				WHERE cr.campaign_id = $1 AND cr.snapshot_revision = $2 AND ct.telecom_blacklisted = TRUE`,
				params.CampaignID, lockedRow.SnapshotRevision,
			).Scan(&blCount); sErr != nil {
				return sErr
			}
			if blCount > 0 {
				return newFault("ERR-CMP-003", "blacklist_warning acknowledgment is required before launch")
			}
		}

		ts := params.Now.UTC()
		if err := q.ActivateShortLinksForCampaignRevision(ctx, sqlcgen.ActivateShortLinksForCampaignRevisionParams{
			ActivatedAt:      pgTsPtr(&ts),
			CampaignID:       pgUUID(params.CampaignID),
			SnapshotRevision: lockedRow.SnapshotRevision,
		}); err != nil {
			return err
		}
		if err := q.PublishEdgeShortLinksForCampaignRevision(ctx, sqlcgen.PublishEdgeShortLinksForCampaignRevisionParams{
			CampaignID:       pgUUID(params.CampaignID),
			SnapshotRevision: lockedRow.SnapshotRevision,
		}); err != nil {
			return err
		}

		rev := int32(params.SnapshotRevision)
		mode := params.ApprovalMode
		if mode == "" {
			mode = "STANDARD"
		}
		row, err := q.ApproveAndLaunchCampaign(ctx, sqlcgen.ApproveAndLaunchCampaignParams{
			ApprovalRevision:         pgtype.Int4{Int32: rev, Valid: true},
			ApprovalMode:             pgText(mode),
			ApprovedBy:               pgUUID(params.ActorID),
			ApprovedAt:               pgTsPtr(&ts),
			BalanceAtApprovalIrr:     pgtype.Int8{Int64: params.WalletBalanceIRR, Valid: true},
			BalanceObservedAt:        pgTsPtr(&params.WalletObservedAt),
			BudgetOverrideReasonCode: pgtype.Text{},
			ProjectionReadyAt:        pgTsPtr(&ts),
			UpdatedAt:                ts,
			CampaignID:               params.CampaignID,
			ExpectedVersion:          params.ExpectedVersion,
		})
		if err != nil {
			return err
		}
		out = campaignFromSQL(row)
		eventKey := sha256OpKey("BULK_DISPATCH", params.CampaignID, fmt.Sprintf("%d", rev))
		if err := q.InsertMessageOutboxEvent(ctx, sqlcgen.InsertMessageOutboxEventParams{
			Lane:        "BULK_DISPATCH",
			OutboxID:    newUUIDv7(),
			ReferenceID: params.CampaignID,
			ReferenceAt: pgTsPtr(&ts),
			EventKey:    eventKey,
			AvailableAt: ts,
			CreatedAt:   ts,
		}); err != nil {
			return err
		}
		_, err = q.InsertAuditLog(ctx, sqlcgen.InsertAuditLogParams{
			AuditLogID:   newUUIDv7(),
			ActorUserID:  pgUUID(params.ActorID),
			Action:       "CAMPAIGN_LAUNCHED",
			ResourceType: "CAMPAIGN",
			ResourceID:   pgUUID(params.CampaignID),
			OperationKey: opKey,
			Outcome:      "SUCCEEDED",
			SafeDetails:  []byte(`{"status":"RUNNING"}`),
			CreatedAt:    ts,
		})
		return err
	})
	return out, false, err
}

func (r *PostgresRepository) PauseCampaignTx(ctx context.Context, campaignID string, expectedVersion int64, reason string, nextRunAt *time.Time, actorID, idempotencyKey string, now time.Time) (Campaign, bool, error) {
	opKey := sha256OpKey("PAUSE", campaignID, idempotencyKey)
	if prev, err := r.q.GetCampaignAuditByOperationKey(ctx, opKey); err == nil && prev.ResourceID.Valid {
		if existing, gErr := r.GetCampaign(ctx, campaignID); gErr == nil {
			return existing, true, nil
		}
	}
	var out Campaign
	err := pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		q := sqlcgen.New(tx)
		row, err := q.PauseCampaign(ctx, sqlcgen.PauseCampaignParams{
			PauseReason:     pgText(reason),
			NextRunAt:       pgTsPtr(nextRunAt),
			UpdatedAt:       now.UTC(),
			CampaignID:      campaignID,
			ExpectedVersion: expectedVersion,
		})
		if errors.Is(err, pgx.ErrNoRows) {
			existing, gErr := r.GetCampaign(ctx, campaignID)
			if gErr != nil {
				return gErr
			}
			if existing.RowVersion != expectedVersion {
				return newFault("ERR-SYS-004", "stale ETag / row_version")
			}
			return newFault("ERR-CMP-003", "campaign must be RUNNING to pause")
		}
		if err != nil {
			return err
		}
		out = campaignFromSQL(row)
		_, err = q.InsertAuditLog(ctx, sqlcgen.InsertAuditLogParams{
			AuditLogID:   newUUIDv7(),
			ActorUserID:  pgUUID(actorID),
			Action:       "CAMPAIGN_PAUSED",
			ResourceType: "CAMPAIGN",
			ResourceID:   pgUUID(campaignID),
			OperationKey: opKey,
			Outcome:      "SUCCEEDED",
			SafeDetails:  []byte(`{"status":"PAUSED"}`),
			CreatedAt:    now.UTC(),
		})
		return err
	})
	return out, false, err
}

func (r *PostgresRepository) ResumeCampaignTx(ctx context.Context, campaignID string, expectedVersion int64, actorID, idempotencyKey string, now time.Time) (Campaign, bool, error) {
	opKey := sha256OpKey("RESUME", campaignID, idempotencyKey)
	if prev, err := r.q.GetCampaignAuditByOperationKey(ctx, opKey); err == nil && prev.ResourceID.Valid {
		if existing, gErr := r.GetCampaign(ctx, campaignID); gErr == nil {
			return existing, true, nil
		}
	}
	var out Campaign
	err := pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		q := sqlcgen.New(tx)
		cur, err := q.GetCampaignByIDForUpdate(ctx, campaignID)
		if errors.Is(err, pgx.ErrNoRows) {
			return newFault("ERR-CMP-002", "campaign not found")
		}
		if err != nil {
			return err
		}
		if cur.RowVersion != expectedVersion {
			return newFault("ERR-SYS-004", "stale ETag / row_version")
		}
		if cur.Status != sqlcgen.CampaignStatusPAUSED {
			return newFault("ERR-CMP-003", "campaign must be PAUSED to resume")
		}
		if cur.PauseReason.Valid && cur.PauseReason.String == "OPERATIONAL" {
			return newFault("ERR-CMP-007", "operational pause blocker must be resolved before resuming")
		}
		quiet, err := IsQuietHour(now, clockFromPgTime(cur.QuietStartLocal), clockFromPgTime(cur.QuietEndLocal))
		if err != nil {
			return err
		}
		if quiet {
			return newFault("ERR-CMP-007", "cannot resume campaign inside Asia/Tehran quiet hours")
		}
		row, err := q.ResumeCampaign(ctx, sqlcgen.ResumeCampaignParams{
			UpdatedAt:       now.UTC(),
			CampaignID:      campaignID,
			ExpectedVersion: expectedVersion,
		})
		if err != nil {
			return err
		}
		out = campaignFromSQL(row)
		_, err = q.InsertAuditLog(ctx, sqlcgen.InsertAuditLogParams{
			AuditLogID:   newUUIDv7(),
			ActorUserID:  pgUUID(actorID),
			Action:       "CAMPAIGN_RESUMED",
			ResourceType: "CAMPAIGN",
			ResourceID:   pgUUID(campaignID),
			OperationKey: opKey,
			Outcome:      "SUCCEEDED",
			SafeDetails:  []byte(`{"status":"RUNNING"}`),
			CreatedAt:    now.UTC(),
		})
		return err
	})
	return out, false, err
}

func (r *PostgresRepository) CancelCampaignTx(ctx context.Context, campaignID string, expectedVersion int64, actorID, idempotencyKey string, now time.Time) (Campaign, bool, error) {
	opKey := sha256OpKey("CANCEL", campaignID, idempotencyKey)
	if prev, err := r.q.GetCampaignAuditByOperationKey(ctx, opKey); err == nil && prev.ResourceID.Valid {
		if existing, gErr := r.GetCampaign(ctx, campaignID); gErr == nil {
			return existing, true, nil
		}
	}
	var out Campaign
	err := pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		q := sqlcgen.New(tx)
		row, err := q.CancelCampaign(ctx, sqlcgen.CancelCampaignParams{
			UpdatedAt:       now.UTC(),
			CampaignID:      campaignID,
			ExpectedVersion: expectedVersion,
		})
		if errors.Is(err, pgx.ErrNoRows) {
			existing, gErr := r.GetCampaign(ctx, campaignID)
			if gErr != nil {
				return gErr
			}
			if existing.RowVersion != expectedVersion {
				return newFault("ERR-SYS-004", "stale ETag / row_version")
			}
			return newFault("ERR-CMP-003", "cannot cancel terminal campaign")
		}
		if err != nil {
			return err
		}
		if err := q.CancelPendingCampaignRecipients(ctx, sqlcgen.CancelPendingCampaignRecipientsParams{
			UpdatedAt:  now.UTC(),
			CampaignID: campaignID,
		}); err != nil {
			return err
		}
		out = campaignFromSQL(row)
		_, err = q.InsertAuditLog(ctx, sqlcgen.InsertAuditLogParams{
			AuditLogID:   newUUIDv7(),
			ActorUserID:  pgUUID(actorID),
			Action:       "CAMPAIGN_CANCELLED",
			ResourceType: "CAMPAIGN",
			ResourceID:   pgUUID(campaignID),
			OperationKey: opKey,
			Outcome:      "SUCCEEDED",
			SafeDetails:  []byte(`{"status":"CANCELLED"}`),
			CreatedAt:    now.UTC(),
		})
		return err
	})
	return out, false, err
}

func (r *PostgresRepository) ListDueCampaigns(ctx context.Context, now time.Time, limit int) ([]Campaign, error) {
	rows, err := r.q.ListDueScheduledCampaigns(ctx, sqlcgen.ListDueScheduledCampaignsParams{
		NowTs:      pgTsPtr(&now),
		LimitCount: int32(limit),
	})
	if err != nil {
		return nil, err
	}
	out := make([]Campaign, 0, len(rows))
	for _, row := range rows {
		out = append(out, campaignFromSQL(row))
	}
	return out, nil
}

func (r *PostgresRepository) ListRunningCampaigns(ctx context.Context, limit int) ([]Campaign, error) {
	rows, err := r.q.ListRunningCampaigns(ctx, int32(limit))
	if err != nil {
		return nil, err
	}
	out := make([]Campaign, 0, len(rows))
	for _, row := range rows {
		out = append(out, campaignFromSQL(row))
	}
	return out, nil
}

func (r *PostgresRepository) TryCompleteCampaign(ctx context.Context, campaignID string, now time.Time) (bool, error) {
	_, err := r.q.CompleteCampaign(ctx, sqlcgen.CompleteCampaignParams{
		UpdatedAt:        now.UTC(),
		TargetCampaignID: campaignID,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, nil
}

func (r *PostgresRepository) MarkCampaignFailed(ctx context.Context, campaignID string, now time.Time) error {
	_, err := r.q.MarkCampaignFailed(ctx, sqlcgen.MarkCampaignFailedParams{
		UpdatedAt:  now.UTC(),
		CampaignID: campaignID,
	})
	return err
}

func (r *PostgresRepository) ClaimRecipientsAndLedgerEstimates(ctx context.Context, campaign Campaign, aeadKey []byte, batchSize int, now time.Time) ([]ClaimedDispatchItem, int64, error) {
	var items []ClaimedDispatchItem
	var totalParts int64

	// Explicitly run under READ COMMITTED so post-lock frequency-cap counts observe
	// promotional reservations committed by concurrent transactions that held the lock first.
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.ReadCommitted})
	if err != nil {
		return nil, 0, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	q := sqlcgen.New(tx)
	cRow, err := q.GetCampaignByIDForUpdate(ctx, campaign.CampaignID)
	if err != nil {
		return nil, 0, err
	}
	if cRow.Status != sqlcgen.CampaignStatusRUNNING || !cRow.ProviderID.Valid || !cRow.LineID.Valid {
		return nil, 0, tx.Commit(ctx)
	}
	scoped := campaignFromSQL(cRow)
	if _, e := brand(ctx, q, &scoped); e != nil {
		return nil, 0, e
	}
	provID := *uuidString(cRow.ProviderID)
	lineID := *uuidString(cRow.LineID)
	prov, err := q.GetSMSProviderByID(ctx, provID)
	if err != nil {
		return nil, 0, err
	}
	line, err := q.GetSenderLineByID(ctx, lineID)
	if err != nil {
		return nil, 0, err
	}
	if !prov.IsActive || prov.AccountLineType != sqlcgen.SmsLineTypePROMOTIONAL || !line.IsActive || line.LineType != sqlcgen.SmsLineTypePROMOTIONAL {
		return nil, 0, newFault("ERR-CMP-001", "campaign provider/line must be active PROMOTIONAL")
	}
	committed, err := q.GetCampaignCommittedCostIRR(ctx, pgUUID(cRow.CampaignID))
	if err != nil {
		return nil, 0, err
	}
	picked, err := q.ClaimCampaignRecipientsBatch(ctx, sqlcgen.ClaimCampaignRecipientsBatchParams{
		UpdatedAt:        now.UTC(),
		TargetCampaignID: cRow.CampaignID,
		SnapshotRevision: cRow.SnapshotRevision,
		NowTs:            pgTsPtr(&now),
		BatchLimit:       int32(batchSize),
	})
	if err != nil {
		return nil, 0, err
	}
	if len(picked) == 0 {
		return nil, 0, tx.Commit(ctx)
	}

	// Acquire exclusive contact-level FOR UPDATE locks strictly in ascending contact_id order
	// BEFORE checking consent or counting promotional sends (AC-CMP-016 deadlock & race freedom).
	seenContacts := make(map[string]struct{}, len(picked))
	sortedContactIDs := make([]string, 0, len(picked))
	for _, rec := range picked {
		cid := strings.ToLower(rec.ContactID)
		if _, exists := seenContacts[cid]; exists {
			continue
		}
		seenContacts[cid] = struct{}{}
		sortedContactIDs = append(sortedContactIDs, cid)
	}
	sort.Strings(sortedContactIDs)

	lockedContacts := make(map[string]sqlcgen.LockContactForDispatchRow, len(sortedContactIDs))
	for _, cid := range sortedContactIDs {
		ct, lErr := q.LockContactForDispatch(ctx, cid)
		if errors.Is(lErr, pgx.ErrNoRows) {
			continue
		}
		if lErr != nil {
			return nil, 0, lErr
		}
		lockedContacts[cid] = ct
	}

	winStart := now.UTC().Add(-DefaultFrequencyWindow)
	for _, rec := range picked {
		ct, ok := lockedContacts[strings.ToLower(rec.ContactID)]
		var blocked bool
		if scoped.BusinessID != nil {
			if e := tx.QueryRow(ctx, "SELECT EXISTS(SELECT FROM contact_business_consents WHERE business_id=$1 AND contact_id=$2 AND opted_out)", *scoped.BusinessID, rec.ContactID).Scan(&blocked); e != nil {
				return nil, 0, e
			}
		}
		if blocked || !ok || ct.OptOutMarketing || ct.PhoneE164 != rec.PhoneE164 || (cRow.ExcludeKnownBlacklisted && ct.TelecomBlacklisted) {
			if uErr := q.UpdateCampaignRecipientAfterDispatch(ctx, sqlcgen.UpdateCampaignRecipientAfterDispatchParams{
				DispatchStatus:      "SUPPRESSED",
				DlrStatus:           sqlcgen.SmsDeliveryStatusEXPIRED,
				UpdatedAt:           now.UTC(),
				CampaignRecipientID: rec.CampaignRecipientID,
			}); uErr != nil {
				return nil, 0, uErr
			}
			continue
		}
		if !cRow.OverrideFrequencyCap {
			recentCnt, fErr := q.CountContactPromotionalFrequencySince(ctx, sqlcgen.CountContactPromotionalFrequencySinceParams{
				ContactID:   rec.ContactID,
				WindowStart: pgTsPtr(&winStart),
			})
			if fErr != nil {
				return nil, 0, fErr
			}
			if recentCnt >= DefaultFrequencyCap {
				if uErr := q.UpdateCampaignRecipientAfterDispatch(ctx, sqlcgen.UpdateCampaignRecipientAfterDispatchParams{
					DispatchStatus:      "SUPPRESSED",
					DlrStatus:           sqlcgen.SmsDeliveryStatusEXPIRED,
					UpdatedAt:           now.UTC(),
					CampaignRecipientID: rec.CampaignRecipientID,
				}); uErr != nil {
					return nil, 0, uErr
				}
				continue
			}
		}
		tariff, err := q.GetEffectiveProviderTariff(ctx, sqlcgen.GetEffectiveProviderTariffParams{
			ProviderID:       provID,
			Encoding:         rec.Encoding,
			AtTime:           now.UTC(),
			NormalizedDigits: strings.TrimPrefix(rec.PhoneE164, "+"),
		})
		if err != nil {
			return nil, 0, err
		}
		estCost := int64(rec.PartCount) * tariff.UnitTariffIrr
		if committed+estCost > cRow.BudgetCapIrr {
			if _, pErr := q.PauseCampaign(ctx, sqlcgen.PauseCampaignParams{
				PauseReason:     pgText("OPERATIONAL"),
				UpdatedAt:       now.UTC(),
				CampaignID:      cRow.CampaignID,
				ExpectedVersion: cRow.RowVersion,
			}); pErr != nil {
				return nil, 0, pErr
			}
			break
		}
		plain, err := openRenderedText(aeadKey, cRow.CampaignID, rec.CampaignRecipientID, rec.RenderedTextCiphertext)
		if err != nil {
			return nil, 0, err
		}
		attNo, err := q.NextCampaignAttemptNumber(ctx, pgUUID(rec.CampaignRecipientID))
		if err != nil {
			return nil, 0, err
		}
		attID := newUUIDv7()
		localID := fmt.Sprintf("cmp-%s-%d", rec.CampaignRecipientID, attNo)
		if _, err := q.InsertCampaignDispatchAttempt(ctx, sqlcgen.InsertCampaignDispatchAttemptParams{
			AttemptID:           attID,
			CampaignRecipientID: pgUUID(rec.CampaignRecipientID),
			CampaignID:          pgUUID(cRow.CampaignID),
			AttemptNo:           int16(attNo),
			ProviderID:          provID,
			LineID:              lineID,
			TariffID:            tariff.TariffID,
			LocalID:             localID,
			AttemptStartedAt:    pgTsPtr(&now),
			CreatedAt:           now.UTC(),
			UpdatedAt:           now.UTC(),
		}); err != nil {
			return nil, 0, err
		}
		dedup := sha256OpKey("BILLING", attID, "ESTIMATE")
		if _, err := q.InsertEventDedupKey(ctx, sqlcgen.InsertEventDedupKeyParams{
			Namespace: "BILLING",
			DedupKey:  dedup,
			EventAt:   now.UTC(),
			ExpiresAt: now.UTC().Add(365 * 24 * time.Hour),
		}); err != nil {
			return nil, 0, err
		}
		if err := q.InsertCampaignCostLedgerEntry(ctx, sqlcgen.InsertCampaignCostLedgerEntryParams{
			CreatedAt:           now.UTC(),
			LedgerEntryID:       newUUIDv7(),
			DedupKey:            dedup,
			CampaignID:          pgUUID(cRow.CampaignID),
			ReferenceDispatchID: rec.CampaignRecipientID,
			AttemptID:           attID,
			ProviderID:          provID,
			LineID:              lineID,
			TariffID:            tariff.TariffID,
			Encoding:            rec.Encoding,
			PartCount:           rec.PartCount,
			UnitTariffIrr:       tariff.UnitTariffIrr,
			EstimatedCostIrr:    estCost,
			BilledDeltaIrr:      0,
			EntryType:           sqlcgen.CostEntryTypeESTIMATE,
			DeliveryStatus:      sqlcgen.SmsDeliveryStatusDISPATCHING,
		}); err != nil {
			return nil, 0, err
		}
		committed += estCost
		totalParts += int64(rec.PartCount)
		items = append(items, ClaimedDispatchItem{
			CampaignRecipientID: rec.CampaignRecipientID,
			CampaignID:          cRow.CampaignID,
			ContactID:           rec.ContactID,
			PhoneE164:           rec.PhoneE164,
			RenderedText:        plain,
			PartCount:           int(rec.PartCount),
			AttemptID:           attID,
			ProviderID:          provID,
			LineID:              lineID,
			LineNumber:          line.LineNumber,
			CredentialsRef:      prov.CredentialsRef,
			TariffID:            tariff.TariffID,
			LocalID:             localID,
			EstimatedCostIRR:    estCost,
		})
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, 0, err
	}
	return items, totalParts, nil
}

func (r *PostgresRepository) RecordBulkAttemptOutcome(ctx context.Context, item ClaimedDispatchItem, res ports.BulkDispatchResult, now time.Time) error {
	return pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		q := sqlcgen.New(tx)
		if res.Accepted {
			nextPoll := now.UTC().Add(dlrPollSchedule[0])
			if err := q.UpdateCampaignAttemptOutcome(ctx, sqlcgen.UpdateCampaignAttemptOutcomeParams{
				ProviderMessageID:      pgText(res.ProviderMessageID),
				Outcome:                sqlcgen.SmsAttemptOutcomeACCEPTED,
				AmbiguousDuplicateRisk: false,
				DeliveryStatus:         sqlcgen.SmsDeliveryStatusACCEPTEDBYPROVIDER,
				AcceptedAt:             pgTsPtr(&now),
				NextDlrPollAt:          pgTsPtr(&nextPoll),
				DlrPollStep:            0,
				UpdatedAt:              now.UTC(),
				AttemptID:              item.AttemptID,
			}); err != nil {
				return err
			}
			return q.UpdateCampaignRecipientAfterDispatch(ctx, sqlcgen.UpdateCampaignRecipientAfterDispatchParams{
				DispatchStatus:      "ACCEPTED",
				ProviderMessageID:   pgText(res.ProviderMessageID),
				DlrStatus:           sqlcgen.SmsDeliveryStatusACCEPTEDBYPROVIDER,
				DispatchedAt:        pgTsPtr(&now),
				UpdatedAt:           now.UTC(),
				CampaignRecipientID: item.CampaignRecipientID,
			})
		}
		if res.Ambiguous || (res.Error != nil && res.Error.Ambiguous) {
			nextPoll := now.UTC().Add(dlrPollSchedule[0])
			if err := q.UpdateCampaignAttemptOutcome(ctx, sqlcgen.UpdateCampaignAttemptOutcomeParams{
				Outcome:                sqlcgen.SmsAttemptOutcomeAMBIGUOUS,
				AmbiguousDuplicateRisk: true,
				FailureCode:            pgText("PROVIDER_AMBIGUOUS"),
				DeliveryStatus:         sqlcgen.SmsDeliveryStatusDISPATCHING,
				NextDlrPollAt:          pgTsPtr(&nextPoll),
				DlrPollStep:            0,
				UpdatedAt:              now.UTC(),
				AttemptID:              item.AttemptID,
			}); err != nil {
				return err
			}
			return q.UpdateCampaignRecipientAfterDispatch(ctx, sqlcgen.UpdateCampaignRecipientAfterDispatchParams{
				DispatchStatus:      "ACCEPTED",
				DlrStatus:           sqlcgen.SmsDeliveryStatusDISPATCHING,
				UpdatedAt:           now.UTC(),
				CampaignRecipientID: item.CampaignRecipientID,
			})
		}

		failCode := "PROVIDER_REJECTED"
		delivStatus := sqlcgen.SmsDeliveryStatusFAILEDPROVIDER
		recStatus := "RETRYABLE"
		var nextAttempt *time.Time
		nt := now.UTC().Add(15 * time.Second)
		nextAttempt = &nt
		if res.Error != nil {
			failCode = string(res.Error.Class)
			switch res.Error.Class {
			case ports.ProviderErrTelecomBlacklisted:
				delivStatus = sqlcgen.SmsDeliveryStatusFAILEDBLACKLIST
				recStatus = "FAILED"
				nextAttempt = nil
				_ = q.MarkContactTelecomBlacklistedFromDLR(ctx, sqlcgen.MarkContactTelecomBlacklistedFromDLRParams{
					BlacklistedAt:     pgTsPtr(&now),
					UpdatedAt:         now.UTC(),
					ContactID:         item.ContactID,
					ExpectedPhoneE164: item.PhoneE164,
				})
			case ports.ProviderErrInvalidRecipient:
				delivStatus = sqlcgen.SmsDeliveryStatusFAILEDINVALIDNUMBER
				recStatus = "FAILED"
				nextAttempt = nil
			}
		}
		if err := q.UpdateCampaignAttemptOutcome(ctx, sqlcgen.UpdateCampaignAttemptOutcomeParams{
			Outcome:        sqlcgen.SmsAttemptOutcomeNOTACCEPTED,
			FailureCode:    pgText(failCode),
			DeliveryStatus: delivStatus,
			UpdatedAt:      now.UTC(),
			AttemptID:      item.AttemptID,
		}); err != nil {
			return err
		}
		return q.UpdateCampaignRecipientAfterDispatch(ctx, sqlcgen.UpdateCampaignRecipientAfterDispatchParams{
			DispatchStatus:      recStatus,
			DlrStatus:           delivStatus,
			NextAttemptAt:       pgTsPtr(nextAttempt),
			UpdatedAt:           now.UTC(),
			CampaignRecipientID: item.CampaignRecipientID,
		})
	})
}

func (r *PostgresRepository) ClaimOutboxBulkDispatch(ctx context.Context, now time.Time, limit int) ([]OutboxItem, error) {
	claimToken := newUUIDv7()
	lockedUntil := now.UTC().Add(30 * time.Second)
	rows, err := r.q.ClaimMessageOutboxBatch(ctx, sqlcgen.ClaimMessageOutboxBatchParams{
		LockedUntil: pgTsPtr(&lockedUntil),
		ClaimToken:  pgUUID(claimToken),
		TargetLane:  "BULK_DISPATCH",
		NowTs:       now.UTC(),
		LimitCount:  int32(limit),
	})
	if err != nil {
		return nil, err
	}
	out := make([]OutboxItem, 0, len(rows))
	for _, row := range rows {
		it := OutboxItem{
			Lane:        row.Lane,
			OutboxID:    row.OutboxID,
			ReferenceID: row.ReferenceID,
			ClaimToken:  claimToken,
		}
		if row.ReferenceAt.Valid {
			v := row.ReferenceAt.Time.UTC()
			it.ReferenceAt = &v
		}
		out = append(out, it)
	}
	return out, nil
}

func (r *PostgresRepository) MarkOutboxPublished(ctx context.Context, lane, outboxID, claimToken string, now time.Time) error {
	return r.q.MarkMessageOutboxPublished(ctx, sqlcgen.MarkMessageOutboxPublishedParams{
		PublishedAt: pgTsPtr(&now),
		Lane:        lane,
		OutboxID:    outboxID,
		ClaimToken:  pgUUID(claimToken),
	})
}

func (r *PostgresRepository) GetWebhookProvider(ctx context.Context, slug, accountKey string) (ProviderAccount, WebhookConfig, error) {
	code, ok := slugToProviderCode(slug)
	if !ok {
		return ProviderAccount{}, WebhookConfig{}, newFault("ERR-SMS-007", "unknown provider_slug")
	}
	p, err := r.q.GetSMSProviderByCodeAndKey(ctx, sqlcgen.GetSMSProviderByCodeAndKeyParams{
		ProviderCode: string(code),
		AccountKey:   accountKey,
	})
	if errors.Is(err, pgx.ErrNoRows) || !p.IsActive || !p.SupportsSignedWebhook {
		return ProviderAccount{}, WebhookConfig{}, newFault("ERR-SMS-006", "DLR webhook is not active for this provider account")
	}
	if err != nil {
		return ProviderAccount{}, WebhookConfig{}, err
	}
	envName := "DLR_WEBHOOK_SECRET_" + strings.ToUpper(strings.ReplaceAll(p.AccountKey, "-", "_"))
	secret := strings.TrimSpace(os.Getenv(envName))
	if secret == "" {
		secret = strings.TrimSpace(os.Getenv("DLR_WEBHOOK_SECRET"))
	}
	if secret == "" {
		return ProviderAccount{}, WebhookConfig{}, newFault("ERR-SMS-006", "DLR webhook signing secret is not configured")
	}
	var allowedIPs []string
	if raw := strings.TrimSpace(os.Getenv("DLR_WEBHOOK_ALLOWED_IPS")); raw != "" {
		for _, ip := range strings.Split(raw, ",") {
			if s := strings.TrimSpace(ip); s != "" {
				allowedIPs = append(allowedIPs, s)
			}
		}
	}
	return providerFromSQL(p, nil), WebhookConfig{HMACSecret: secret, AllowedIPs: allowedIPs}, nil
}

func (r *PostgresRepository) ReconcileDLR(ctx context.Context, input DLRReconcileInput) (DlrReceipt, error) {
	dedupHex := computeDLRDedupHex(input)
	dedupBytes := sha256OpKey(dedupHex)
	var receipt DlrReceipt
	err := pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		q := sqlcgen.New(tx)
		inserted, err := q.InsertEventDedupKey(ctx, sqlcgen.InsertEventDedupKeyParams{
			Namespace: "DLR_CAMPAIGN",
			DedupKey:  dedupBytes,
			EventAt:   input.ObservedAt.UTC(),
			ExpiresAt: input.ObservedAt.UTC().Add(365 * 24 * time.Hour),
		})
		if err != nil {
			return err
		}
		if inserted == 0 {
			prev, gErr := q.GetExistingCampaignDLREventByDedup(ctx, dedupBytes)
			if gErr == nil {
				if string(prev.ReportedStatus) != input.NormalizedStatus {
					return newFault("ERR-SMS-008", "conflicting status for replayed DLR event identity")
				}
				receipt = DlrReceipt{
					DLREventID:       prev.DlrEventID,
					ReportedStatus:   string(prev.ReportedStatus),
					ProcessingStatus: prev.ProcessingStatus,
					Duplicate:        true,
				}
				return nil
			}
		}

		var attemptID pgtype.UUID
		procStatus := "QUARANTINED"
		var matched *sqlcgen.GetCampaignAttemptForDLRByVendorIDRow
		if input.ProviderMessageID != nil && *input.ProviderMessageID != "" {
			if row, err := q.GetCampaignAttemptForDLRByVendorID(ctx, sqlcgen.GetCampaignAttemptForDLRByVendorIDParams{
				ProviderID:        input.ProviderID,
				ProviderMessageID: pgText(*input.ProviderMessageID),
			}); err == nil {
				matched = &row
			}
		}
		if matched == nil && input.LocalID != nil && *input.LocalID != "" {
			if row, err := q.GetCampaignAttemptForDLRByLocalID(ctx, sqlcgen.GetCampaignAttemptForDLRByLocalIDParams{
				ProviderID: input.ProviderID,
				LocalID:    *input.LocalID,
			}); err == nil {
				converted := sqlcgen.GetCampaignAttemptForDLRByVendorIDRow(row)
				matched = &converted
			}
		}

		eventID := newUUIDv7()
		var processedAt *time.Time
		if matched != nil {
			procStatus = "APPLIED"
			attemptID = pgUUID(matched.AttemptID)
			ts := input.ObservedAt.UTC()
			processedAt = &ts

			curStatus := string(matched.DeliveryStatus)
			if isTerminalDLRStatus(curStatus) && isTerminalDLRStatus(input.NormalizedStatus) && curStatus != input.NormalizedStatus {
				return newFault("ERR-SMS-008", "conflicting terminal DLR status for delivery attempt")
			}
			if !isTerminalDLRStatus(curStatus) || curStatus == "ACCEPTED_BY_PROVIDER" {
				if _, err := tx.Exec(ctx, `UPDATE public.sms_dispatch_attempts SET delivery_status = $1::sms_delivery_status, next_dlr_poll_at = NULL, updated_at = $2 WHERE attempt_id = $3::uuid`,
					input.NormalizedStatus, input.ObservedAt.UTC(), matched.AttemptID); err != nil {
					return err
				}
				if _, err := tx.Exec(ctx, `UPDATE public.campaign_recipients SET dlr_status = $1::sms_delivery_status, updated_at = $2 WHERE campaign_recipient_id = $3::uuid`,
					input.NormalizedStatus, input.ObservedAt.UTC(), *uuidString(matched.CampaignRecipientID)); err != nil {
					return err
				}
			}
			if input.NormalizedStatus == "FAILED_BLACKLIST" {
				blkAt := input.ObservedAt.UTC()
				if input.ProviderReportedAt != nil {
					blkAt = input.ProviderReportedAt.UTC()
				}
				if err := q.MarkContactTelecomBlacklistedFromDLR(ctx, sqlcgen.MarkContactTelecomBlacklistedFromDLRParams{
					BlacklistedAt:     pgTsPtr(&blkAt),
					UpdatedAt:         input.ObservedAt.UTC(),
					ContactID:         matched.ContactID,
					ExpectedPhoneE164: matched.PhoneE164,
				}); err != nil {
					return err
				}
			}
			if input.FinalBilledCostIRR != nil {
				priorNet, err := q.GetAttemptLedgerNetIRR(ctx, matched.AttemptID)
				if err != nil {
					return err
				}
				delta := *input.FinalBilledCostIRR - priorNet
				entryType := sqlcgen.CostEntryTypeRECONCILIATIONADJUSTMENT
				if delta < 0 {
					entryType = sqlcgen.CostEntryTypeREFUND
				}
				factRef := fmt.Sprintf("dlr:%s", eventID)
				if input.ProviderFactRef != nil {
					factRef = *input.ProviderFactRef
				}
				billDedup := sha256OpKey("BILLING", matched.AttemptID, factRef)
				if insBill, bErr := q.InsertEventDedupKey(ctx, sqlcgen.InsertEventDedupKeyParams{
					Namespace: "BILLING",
					DedupKey:  billDedup,
					EventAt:   input.ObservedAt.UTC(),
					ExpiresAt: input.ObservedAt.UTC().Add(365 * 24 * time.Hour),
				}); bErr != nil {
					return bErr
				} else if insBill > 0 {
					if err := q.InsertCampaignCostLedgerEntry(ctx, sqlcgen.InsertCampaignCostLedgerEntryParams{
						CreatedAt:           input.ObservedAt.UTC(),
						LedgerEntryID:       newUUIDv7(),
						DedupKey:            billDedup,
						CampaignID:          matched.CampaignID,
						ReferenceDispatchID: *uuidString(matched.CampaignRecipientID),
						AttemptID:           matched.AttemptID,
						ProviderID:          matched.ProviderID,
						LineID:              matched.LineID,
						TariffID:            matched.TariffID,
						Encoding:            matched.Encoding,
						PartCount:           matched.PartCount,
						UnitTariffIrr:       matched.EstimatedCostIrr / int64(matched.PartCount),
						EstimatedCostIrr:    matched.EstimatedCostIrr,
						FinalBilledCostIrr:  pgInt8Ptr(input.FinalBilledCostIRR),
						BilledDeltaIrr:      delta,
						EntryType:           entryType,
						ProviderFactRef:     pgText(factRef),
						DeliveryStatus:      sqlcgen.SmsDeliveryStatus(input.NormalizedStatus),
					}); err != nil {
						return err
					}
				}
			}
		} else {
			ts := input.ObservedAt.UTC()
			processedAt = &ts
		}

		dlrRow, err := q.InsertSMSDLREvent(ctx, sqlcgen.InsertSMSDLREventParams{
			ReceivedAt:         input.ObservedAt.UTC(),
			DlrEventID:         eventID,
			DedupKey:           dedupBytes,
			ProviderID:         input.ProviderID,
			AttemptID:          attemptID,
			LocalID:            pgTextPtr(input.LocalID),
			ProviderMessageID:  pgTextPtr(input.ProviderMessageID),
			IngestSource:       input.IngestSource,
			ProviderEventID:    pgTextPtr(input.ProviderEventID),
			ProviderReportedAt: pgTsPtr(input.ProviderReportedAt),
			ReportedStatus:     sqlcgen.SmsDeliveryStatus(input.NormalizedStatus),
			ProviderStatusCode: pgText(input.ProviderStatusCode),
			ProcessingStatus:   procStatus,
			ProcessedAt:        pgTsPtr(processedAt),
		})
		if err != nil {
			return err
		}
		receipt = DlrReceipt{
			DLREventID:       dlrRow.DlrEventID,
			ReportedStatus:   string(dlrRow.ReportedStatus),
			ProcessingStatus: dlrRow.ProcessingStatus,
			Duplicate:        false,
		}
		return nil
	})
	return receipt, err
}

func (r *PostgresRepository) ListDueDLRAttempts(ctx context.Context, now time.Time, limit int) ([]DueDLRAttempt, error) {
	rows, err := r.q.ListDueCampaignAttemptsForDLRPoll(ctx, sqlcgen.ListDueCampaignAttemptsForDLRPollParams{
		NowTs:      pgTsPtr(&now),
		LimitCount: int32(limit),
	})
	if err != nil {
		return nil, err
	}
	out := make([]DueDLRAttempt, 0, len(rows))
	for _, row := range rows {
		it := DueDLRAttempt{
			AttemptID:         row.AttemptID,
			CampaignID:        *uuidString(row.CampaignID),
			ProviderID:        row.ProviderID,
			ProviderCode:      ports.ProviderCode(row.ProviderCode),
			CredentialsRef:    row.CredentialsRef,
			ProviderMessageID: row.ProviderMessageID.String,
			LocalID:           row.LocalID,
			DeliveryStatus:    string(row.DeliveryStatus),
			AttemptStartedAt:  row.AttemptStartedAt.Time.UTC(),
			PollStep:          row.DlrPollStep,
		}
		if row.AcceptedAt.Valid {
			v := row.AcceptedAt.Time.UTC()
			it.AcceptedAt = &v
		}
		out = append(out, it)
	}
	return out, nil
}

func (r *PostgresRepository) AdvanceDLRAttemptSchedule(ctx context.Context, attemptID, deliveryStatus string, nextPollAt *time.Time, nextStep int16, now time.Time) error {
	return r.q.AdvanceCampaignAttemptPollSchedule(ctx, sqlcgen.AdvanceCampaignAttemptPollScheduleParams{
		NextDlrPollAt:  pgTsPtr(nextPollAt),
		DlrPollStep:    nextStep,
		DeliveryStatus: sqlcgen.SmsDeliveryStatus(deliveryStatus),
		UpdatedAt:      now.UTC(),
		AttemptID:      attemptID,
	})
}

func sha256OpKey(parts ...string) []byte {
	h := sha256.New()
	for _, p := range parts {
		_, _ = h.Write([]byte(p))
		_, _ = h.Write([]byte{0})
	}
	return h.Sum(nil)
}

func businessKey(c Campaign) string {
	if c.BusinessID == nil {
		return ""
	}
	return *c.BusinessID
}
func (r *PostgresRepository) ValidateBrand(ctx context.Context, c *Campaign) error {
	_, e := brand(ctx, r.q, c)
	return e
}
func brand(ctx context.Context, q sqlcgen.Querier, c *Campaign) (string, error) {
	invalid := newFault("ERR-BIZ-003", "invalid business domain")
	if c.BusinessID == nil {
		if c.ShortDomainID != nil {
			return "", invalid
		}
		return "", nil
	}
	b := *c.BusinessID
	if !pgUUIDPtr(c.BusinessID).Valid {
		return "", newFault("ERR-BIZ-001", "invalid business")
	}
	ok, e := q.BusinessActive(ctx, b)
	if e != nil {
		return "", e
	}
	if !ok {
		return "", newFault("ERR-BIZ-001", "inactive business")
	}
	if c.LineID == nil {
		return "", newFault("ERR-BIZ-004", "missing line")
	}
	ok, e = q.BusinessLine(ctx, sqlcgen.BusinessLineParams{BusinessID: b, SenderLineID: *c.LineID})
	if e != nil {
		return "", e
	}
	if !ok {
		return "", newFault("ERR-BIZ-004", "unauthorized line")
	}
	id := pgUUIDPtr(c.ShortDomainID)
	if c.ShortDomainID != nil && !id.Valid {
		return "", invalid
	}
	row, e := q.BusinessRoute(ctx, sqlcgen.BusinessRouteParams{BusinessID: b, DomainID: id})
	if errors.Is(e, pgx.ErrNoRows) {
		return "", invalid
	}
	if e != nil {
		return "", e
	}
	if c.AttachOpaqueClickToken {
		if c.LandingURL == nil {
			return "", invalid
		}
		u, e := url.Parse(*c.LandingURL)
		if e != nil {
			return "", invalid
		}
		ok, e = q.BusinessDestination(ctx, sqlcgen.BusinessDestinationParams{BusinessID: b, Hostname: strings.ToLower(u.Hostname())})
		if e != nil {
			return "", e
		}
		if !ok {
			return "", invalid
		}
	}
	c.ShortDomainID = &row.DomainID
	return row.Hostname, nil
}
