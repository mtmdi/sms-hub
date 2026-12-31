package analytics

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/mtmdi/sms-hub/internal/adapters/analytics/matomo"
	"github.com/mtmdi/sms-hub/internal/domain/botfilter"
	db "github.com/mtmdi/sms-hub/internal/platform/db/sqlcgen"
	"github.com/mtmdi/sms-hub/internal/platform/httpx"
	"github.com/mtmdi/sms-hub/internal/ports"
	amqp "github.com/rabbitmq/amqp091-go"
	"log/slog"
	"math/rand/v2"
	"regexp"
	"strconv"
	"strings"
	"time"
)

type Worker struct {
	Pool        *pgxpool.Pool
	DefaultSite string
	Tracker     ports.AnalyticsTrackerPort
}

var opaque = regexp.MustCompile("^[A-Za-z0-9_-]{16,32}$")
var malformed = errors.New("invalid click")

func classify(c ports.Click, dispatch pgtype.Timestamptz) (db.RecordClickParams, error) {
	var at *time.Time
	if dispatch.Valid {
		at = &dispatch.Time
	}
	if c.Method == "" {
		c.Method = "GET"
	}
	ip, e := hex.DecodeString(c.IP)
	if e != nil || len(ip) != 0 && len(ip) != 32 || !httpx.IsUUID(c.ID) || !ports.CodePattern.MatchString(c.Code) || c.At.IsZero() || !opaque.MatchString(c.Token) || c.Method != "GET" && c.Method != "HEAD" && c.Method != "OPTIONS" || c.Class != "BOT_FILTERED" && c.Class != "HUMAN_CANDIDATE" {
		return db.RecordClickParams{}, malformed
	}
	if len(ip) == 0 {
		ip = nil
	}
	signal := botfilter.Classify(botfilter.ClickSignal{Method: c.Method, UserAgent: c.UA, ClickedAt: c.At, DispatchedAt: at, IsDatacenterOrPreviewASN: c.Cloud})
	if c.Class == "BOT_FILTERED" && !signal.IsSuspectedBot {
		signal.IsSuspectedBot = true
		signal.Reason = "EDGE_FILTER"
	}
	device, os := "unknown", "unknown"
	for _, pair := range [][3]string{{"iphone", "mobile", "iOS"}, {"ipad", "tablet", "iOS"}, {"android", "mobile", "Android"}, {"windows", "desktop", "Windows"}, {"macintosh", "desktop", "macOS"}, {"linux", "desktop", "Linux"}, {"mobile", "mobile", "unknown"}} {
		if strings.Contains(strings.ToLower(c.UA), pair[0]) {
			device, os = pair[1], pair[2]
			break
		}
	}
	digest := sha256.Sum256([]byte(strings.ToLower(c.ID)))
	lang := ""
	switch c.Lang {
	case "en", "fa", "ar":
		lang = c.Lang
	}
	return db.RecordClickParams{Observed: c.At.UTC(), Eid: c.ID, Digest: digest[:], Ip: ip, Ua: device + "/" + os + ";" + lang, Method: c.Method, Device: device, Os: os, Bot: signal.IsSuspectedBot, Reason: signal.Reason, Code: c.Code}, nil
}
func persist(ctx context.Context, q db.Querier, c ports.Click, fallback ...string) error {
	if !ports.CodePattern.MatchString(c.Code) {
		return malformed
	}
	at, e := q.ClickDispatch(ctx, c.Code)
	if e != nil {
		return e
	}
	row, e := classify(c, at.DispatchedAt)
	if e != nil {
		return e
	}
	n, e := q.ClaimClick(ctx, db.ClaimClickParams{DedupKey: row.Digest, EventAt: row.Observed})
	if e != nil || n == 0 {
		return e
	}
	n, e = q.RecordClick(ctx, row)
	if e != nil {
		return e
	}
	if n != 1 {
		return malformed
	}
	if row.Bot {
		return nil
	}
	if at.Scoped && at.Site <= 0 {
		return nil
	}
	return q.EnqueueHumanClick(ctx, db.EnqueueHumanClickParams{OutboxID: c.ID, ReferenceAt: pgtype.Timestamptz{Time: row.Observed, Valid: true}, EventKey: forwardKey(row.Digest, at.Site, fallback...)})
}
func (w Worker) ingest(ctx context.Context, data []byte) error {
	var c ports.Click
	if len(data) > 8192 || json.Unmarshal(data, &c) != nil {
		return malformed
	}
	for i := 0; ; i++ {
		attempt, cancel := context.WithTimeout(ctx, 3*time.Second)
		e := pgx.BeginFunc(attempt, w.Pool, func(tx pgx.Tx) error { return persist(attempt, db.New(tx), c, w.DefaultSite) })
		cancel()
		if e == nil || i == 5 || errors.Is(e, malformed) || errors.Is(e, pgx.ErrNoRows) {
			return e
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After((time.Second << i) + time.Duration(rand.Int64N(int64(250*time.Millisecond<<i)))):
		}
	}
}
func (w Worker) Run(ctx context.Context, url string) {
	go w.forward(ctx)
	for ctx.Err() == nil {
		conn, e := amqp.Dial(url)
		if e == nil {
			w.consume(ctx, conn)
			conn.Close()
		}
		if ctx.Err() == nil {
			slog.Warn("click consumer reconnecting")
			time.Sleep(time.Second)
		}
	}
}
func (w Worker) consume(ctx context.Context, conn *amqp.Connection) {
	ch, e := conn.Channel()
	if e != nil {
		return
	}
	defer ch.Close()
	if ch.Qos(32, 0, false) != nil {
		return
	}
	deliveries, e := ch.ConsumeWithContext(ctx, ports.ClickLane, "", false, false, false, false, nil)
	if e != nil {
		return
	}
	for delivery := range deliveries {
		if e = w.ingest(ctx, delivery.Body); e != nil {
			if ctx.Err() != nil {
				return
			}
			slog.Error("click ingestion failed; dead lettering")
			e = delivery.Nack(false, false)
		} else {
			e = delivery.Ack(false)
		}
		if e != nil {
			return
		}
	}
}

// A lease is committed before HTTP. Expired leases have ambiguous delivery and
// require inspection rather than a blind replay of the Matomo request.
func (w Worker) forward(ctx context.Context) {
	for ctx.Err() == nil {
		ok, e := w.forwardOne(ctx)
		if e != nil {
			slog.Error("click forward state unavailable")
		}
		if !ok || e != nil {
			select {
			case <-ctx.Done():
				return
			case <-time.After(time.Second):
			}
		}
	}
}
func (w Worker) forwardOne(ctx context.Context) (bool, error) {
	var key []byte
	var c ports.WebClick
	var id, ua string
	var count int
	claim := ports.NewEventID()
	e := w.Pool.QueryRow(ctx, `WITH next AS (
 SELECT outbox_id FROM message_outbox WHERE lane='CLICK_FORWARD' AND published_at IS NULL AND dead_at IS NULL AND available_at<=now() AND locked_until IS NULL
 ORDER BY available_at LIMIT 1 FOR UPDATE SKIP LOCKED
 ), job AS (
 UPDATE message_outbox m SET locked_until=now()+interval '30 seconds',claim_token=$1,attempt_count=attempt_count+1
 FROM next WHERE m.outbox_id=next.outbox_id AND m.lane='CLICK_FORWARD' RETURNING m.*
 )
 SELECT j.outbox_id,j.attempt_count,e.clicked_at,coalesce(e.device_family,''),coalesce(e.user_agent,''),coalesce(s.destination_url,''),s.utm_params,j.event_key
 FROM job j JOIN click_events e ON e.event_id=j.reference_id AND e.clicked_at=j.reference_at
 JOIN short_links s USING(short_code) WHERE NOT e.is_suspected_bot`, claim).Scan(&id, &count, &c.At, &c.Device, &ua, &c.Origin, &c.UTM, &key)
	if errors.Is(e, pgx.ErrNoRows) {
		_, e = w.Pool.Exec(ctx, `UPDATE message_outbox SET dead_at=now(),locked_until=NULL,claim_token=NULL WHERE lane='CLICK_FORWARD' AND locked_until<now() AND published_at IS NULL AND dead_at IS NULL`)
		return false, e
	}
	if e != nil {
		return false, e
	}
	_, c.Language, _ = strings.Cut(ua, ";")
	c.Site = frozenSite(key)
	result := w.Tracker.Track(ctx, c)
	success := result == nil
	retry := errors.Is(result, matomo.ErrRetry) && count < 6
	if !success && !retry {
		slog.Warn("click forwarding requires review")
	}
	e = pgx.BeginFunc(ctx, w.Pool, func(tx pgx.Tx) error {
		tag, e := tx.Exec(ctx, `UPDATE message_outbox SET published_at=CASE WHEN $3 THEN now() END,dead_at=CASE WHEN NOT $3 AND NOT $4 THEN now() END,
 available_at=now()+make_interval(secs=>$5),locked_until=NULL,claim_token=NULL
 WHERE lane='CLICK_FORWARD' AND outbox_id=$1 AND claim_token=$2`, id, claim, success, retry, float64(int64(1)<<min(count-1, 5)))
		if e != nil {
			return e
		}
		if tag.RowsAffected() != 1 {
			return errors.New("lease lost")
		}
		if success {
			_, e = tx.Exec(ctx, `UPDATE click_events SET matomo_forwarded_at=greatest(now(),clicked_at) WHERE clicked_at=$1 AND event_id=$2 AND NOT is_suspected_bot`, c.At, id)
		}
		return e
	})
	return true, e
}

// CLICK_FORWARD has a fixed 32-byte event_key and no payload column.
// Version marker + uint32 site + 192 digest bits. Legacy unmarked jobs
// retain the old environment route. The click dedup digest stays intact.
func forwardKey(digest []byte, site int32, fallback ...string) []byte {
	if site == 0 && len(fallback) > 0 {
		if n, e := strconv.ParseInt(fallback[0], 10, 32); e == nil && n > 0 {
			site = int32(n)
		}
	}
	key := make([]byte, 32)
	copy(key, "BIZ1")
	binary.BigEndian.PutUint32(key[4:], uint32(site))
	copy(key[8:], digest)
	return key
}
func frozenSite(key []byte) string {
	if len(key) != 32 || string(key[:4]) != "BIZ1" {
		return ""
	}
	return strconv.Itoa(int(int32(binary.BigEndian.Uint32(key[4:]))))
}
