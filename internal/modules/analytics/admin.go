package analytics

import (
	"context"
	"crypto/sha256"
	"errors"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/mtmdi/sms-hub/internal/modules/auth"
	db "github.com/mtmdi/sms-hub/internal/platform/db/sqlcgen"
	"github.com/mtmdi/sms-hub/internal/platform/httpx"
	"github.com/mtmdi/sms-hub/internal/ports"
	"net"
	"regexp"
	"strings"
	"time"
)

// Management stays internal until OpenAPI assigns control-plane routes.
// Invalidate must evict the affected edge cache entries after commit.
type Management struct {
	Pool       *pgxpool.Pool
	Invalidate func(context.Context, []string) error
}

var ErrRevision = errors.New("tracking revision mismatch")
var hostName = regexp.MustCompile(`^([a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z]{2,63}$`)

func privileged(ctx context.Context) bool {
	actor, ok := auth.AdminFromContext(ctx)
	return ok && actor.HasRole("PLATFORM_ADMIN")
}
func (m Management) Domains(ctx context.Context, after string, n int32) ([]db.FirstPartyTrackingDomain, error) {
	if !privileged(ctx) || n < 1 || n > 100 {
		return nil, denied
	}
	return db.New(m.Pool).TrackingHosts(ctx, db.TrackingHostsParams{AfterHost: after, PageSize: n})
}
func (m Management) Inspect(ctx context.Context, code string) (db.InspectLinkRow, error) {
	if !privileged(ctx) || !ports.CodePattern.MatchString(code) {
		return db.InspectLinkRow{}, denied
	}
	return db.New(m.Pool).InspectLink(ctx, code)
}
func audit(ctx context.Context, tx pgx.Tx, action, key string) error {
	actor, _ := auth.AdminFromContext(ctx)
	var id pgtype.UUID
	if e := id.Scan(actor.UserID); e != nil {
		return e
	}
	event := ports.NewEventID()
	hash := sha256.Sum256([]byte(event + ":" + key))
	return db.New(tx).TrackingAudit(ctx, db.TrackingAuditParams{AuditLogID: event, ActorUserID: id, Action: action, OperationKey: hash[:]})
}

// Empty match is create-only. Disable preserves history and removes all
// projected tokens for this host. Re-enabling never reissues old tokens.
func (m Management) SetDomain(ctx context.Context, host, match string, active bool) error {
	if !privileged(ctx) || len(host) > 253 || !hostName.MatchString(host) || net.ParseIP(host) != nil || strings.HasSuffix(host, ".localhost") || m.Invalidate == nil {
		return denied
	}
	var codes []string
	err := pgx.BeginTxFunc(ctx, m.Pool, pgx.TxOptions{IsoLevel: pgx.Serializable}, func(tx pgx.Tx) error {
		var stamp time.Time
		e := tx.QueryRow(ctx, "SELECT updated_at FROM first_party_tracking_domains WHERE host=$1 FOR UPDATE", host).Scan(&stamp)
		switch {
		case errors.Is(e, pgx.ErrNoRows):
			if match != "" {
				return ErrRevision
			}
			tag, e := tx.Exec(ctx, "INSERT INTO first_party_tracking_domains(host,is_active) VALUES($1,$2) ON CONFLICT DO NOTHING", host, active)
			if e != nil {
				return e
			}
			if tag.RowsAffected() != 1 {
				return ErrRevision
			}
		case e != nil:
			return e
		default:
			if match != httpx.StrongETag(host, stamp) {
				return ErrRevision
			}
			if _, e = tx.Exec(ctx, "UPDATE first_party_tracking_domains SET is_active=$2,updated_at=greatest(clock_timestamp(),updated_at+interval '1 microsecond') WHERE host=$1", host, active); e != nil {
				return e
			}
		}
		if !active {
			rows, e := tx.Query(ctx, `UPDATE edge_short_links SET opaque_click_token=NULL,projection_revision=projection_revision+1
 WHERE lower(substring(destination_url from '^https://([^:/?#]+)'))=$1 RETURNING short_code`, host)
			if e != nil {
				return e
			}
			codes, e = pgx.CollectRows(rows, pgx.RowTo[string])
			if e != nil {
				return e
			}
		}
		return audit(ctx, tx, "tracking.domain.set", host)
	})
	if err != nil || len(codes) == 0 {
		return err
	}
	return m.Invalidate(ctx, codes)
}
func (m Management) Expire(ctx context.Context, code string, revision int64) error {
	if !privileged(ctx) || !ports.CodePattern.MatchString(code) || m.Invalidate == nil {
		return denied
	}
	err := pgx.BeginFunc(ctx, m.Pool, func(tx pgx.Tx) error {
		tag, e := tx.Exec(ctx, `UPDATE short_links SET expires_at=now(),projection_revision=projection_revision+1 WHERE short_code=$1 AND projection_revision=$2 AND (expires_at IS NULL OR expires_at>now())`, code, revision)
		if e != nil {
			return e
		}
		if tag.RowsAffected() != 1 {
			return ErrRevision
		}
		if _, e = tx.Exec(ctx, `UPDATE edge_short_links SET expires_at=now(),projection_revision=projection_revision+1 WHERE short_code=$1`, code); e != nil {
			return e
		}
		return audit(ctx, tx, "tracking.link.expire", code)
	})
	if err != nil {
		return err
	}
	return m.Invalidate(ctx, []string{code})
}
