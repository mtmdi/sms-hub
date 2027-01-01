package ocr

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5"
	db "github.com/mtmdi/sms-hub/internal/platform/db/sqlcgen"
	"github.com/mtmdi/sms-hub/internal/platform/storage"
	"github.com/mtmdi/sms-hub/internal/ports"
	amqp "github.com/rabbitmq/amqp091-go"
	"log/slog"
	"net/url"
	"strings"
	"time"
)

type result struct {
	Batch   string   `json:"batch_id"`
	Image   string   `json:"image_id"`
	Failure string   `json:"failure"`
	Rows    []object `json:"rows"`
}

func parseResult(data []byte, batch, image string) (result, error) {
	var r result
	if json.Unmarshal(data, &r) != nil || r.Batch != batch || r.Image != image || len(r.Rows) > 80 || len(r.Rows) == 0 && r.Failure == "" {
		return r, invalid
	}
	for i, v := range r.Rows {
		if v["source_row_index"] != float64(i) || len(obj(v["field_confidence"])) == 0 || len(obj(v["source_regions"])) == 0 {
			return r, invalid
		}
		for _, value := range obj(v["field_confidence"]) {
			n, ok := value.(float64)
			if !ok || n < 0 || n > 1 {
				return r, invalid
			}
		}
		for _, b := range obj(v["source_regions"]) {
			for _, k := range []string{"x", "y", "width", "height"} {
				n, ok := obj(b)[k].(float64)
				if !ok || n < 0 || float64(int(n)) != n {
					return r, invalid
				}
			}
		}
	}
	return r, nil
}

// No OCR namespace exists in event_dedup_keys. Lock the batch and use the
// unique image/row key and published outbox state for durable replay safety.
func ingest(ctx context.Context, tx pgx.Tx, r result) error {
	q := db.New(tx)
	lock, e := q.OCRLock(ctx, r.Batch)
	if e != nil {
		return e
	}
	if lock.Status != "EXTRACTING" {
		return nil
	}
	if r.Failure != "" {
		return terminal(ctx, tx, r.Batch, "FAILED", "EXTRACTION_FAILED")
	}
	for i, v := range r.Rows {
		_, e = q.OCRStage(ctx, db.OCRStageParams{StagedContactID: ports.NewEventID(), ImportBatchID: r.Batch, SourceImageID: r.Image, SourceRowIndex: int32(i), RawExtractedPayload: encode(v), FieldConfidence: encode(v["field_confidence"]), SourceRegions: encode(v["source_regions"])})
		if e != nil {
			return e
		}
	}
	var done bool
	if e = tx.QueryRow(ctx, `SELECT NOT EXISTS(SELECT 1 FROM import_source_images i WHERE i.import_batch_id=$1 AND NOT EXISTS(SELECT 1 FROM staged_contacts s WHERE s.source_image_id=i.source_image_id))`, r.Batch).Scan(&done); e != nil {
		return e
	}
	if done {
		return refresh(ctx, tx, r.Batch, lock.ReviewRevision, "", "", "", false)
	}
	return nil
}
func publish(ctx context.Context, endpoint string, job object) error {
	u, e := url.Parse(endpoint)
	if e != nil || u.Path != "/ocr.extract" || u.Hostname() != "rabbitmq" {
		return errors.New("missing isolated OCR publisher URL")
	}
	conn, e := amqp.Dial(endpoint)
	if e != nil {
		return e
	}
	defer conn.Close()
	ch, e := conn.Channel()
	if e != nil {
		return e
	}
	defer ch.Close()
	if e = ch.Confirm(false); e != nil {
		return e
	}
	returned := ch.NotifyReturn(make(chan amqp.Return, 1))
	receipt, e := ch.PublishWithDeferredConfirmWithContext(ctx, "ocr.extract", "ocr.extract", true, false, amqp.Publishing{ContentType: "application/json", DeliveryMode: amqp.Persistent, MessageId: str(job["image_id"]), Body: encode(job)})
	if e != nil {
		return e
	}
	ok, e := receipt.WaitContext(ctx)
	if e != nil || !ok {
		return errors.New("no OCR confirmation")
	}
	select {
	case <-returned:
		return errors.New("unrouted OCR job")
	default:
		return nil
	}
}
func (s Service) dispatch(ctx context.Context, tx pgx.Tx) error {
	var id, image, key string
	var stamp time.Time
	var template object
	e := tx.QueryRow(ctx, `SELECT b.import_batch_id,i.source_image_id,i.object_key,o.created_at,to_jsonb(t)-'created_by'
 FROM message_outbox o JOIN import_source_images i ON i.source_image_id=o.reference_id
 JOIN import_batches b USING(import_batch_id) JOIN ocr_table_templates t USING(template_id)
 WHERE lane='OCR_EXTRACT' AND o.published_at IS NULL AND o.dead_at IS NULL AND o.available_at<=now() AND b.status IN ('UPLOADED','PREPROCESSING','EXTRACTING')
 ORDER BY o.available_at LIMIT 1 FOR UPDATE OF o,b SKIP LOCKED`).Scan(&id, &image, &key, &stamp, &template)
	if e != nil {
		return e
	}
	if _, e = tx.Exec(ctx, `UPDATE import_batches SET status='PREPROCESSING',updated_at=clock_timestamp() WHERE import_batch_id=$1 AND status='UPLOADED'`, id); e != nil {
		return e
	}
	job := object{"batch_id": id, "image_id": image, "object_key": key, "submitted_at": stamp.UTC(), "extractor_profile": "DBEAVER_GRID_12COL", "layout": template["layout"], "field_mapping": template["field_mapping"], "template_key": template["template_key"]}
	// The frozen Compose grants OCR publish permissions only to ocr_runtime.
	// Hand off a durable manifest to its relay when Core lacks a publisher URL.
	if s.Broker == "" {
		e = s.Store.Put(ctx, key+".job", encode(job))
	} else {
		e = publish(ctx, s.Broker, job)
	}
	if e != nil {
		var attempts int
		if e = tx.QueryRow(ctx, `UPDATE message_outbox SET attempt_count=attempt_count+1,available_at=now()+make_interval(secs=>least(60,power(2,attempt_count))),dead_at=CASE WHEN attempt_count>=5 THEN now() END WHERE lane='OCR_EXTRACT' AND reference_id=$1 RETURNING attempt_count`, image).Scan(&attempts); e != nil {
			return e
		}
		if attempts >= 6 {
			return terminal(ctx, tx, id, "FAILED", "DISPATCH_FAILED")
		}
		return nil
	}
	if _, e = tx.Exec(ctx, `UPDATE message_outbox SET published_at=now() WHERE lane='OCR_EXTRACT' AND reference_id=$1`, image); e != nil {
		return e
	}
	_, e = tx.Exec(ctx, `UPDATE import_batches SET status='EXTRACTING',updated_at=clock_timestamp() WHERE import_batch_id=$1`, id)
	return e
}

// The frozen topology has no result queue. Python publishes a private result
// alongside the image before ACK. Repeated reads cannot undo review edits.
func (s Service) collect(ctx context.Context, tx pgx.Tx, timeout time.Duration) error {
	var id, image, key string
	var published, now time.Time
	e := tx.QueryRow(ctx, `SELECT i.import_batch_id,i.source_image_id,i.object_key,o.published_at,now()
 FROM message_outbox o JOIN import_source_images i ON i.source_image_id=o.reference_id JOIN import_batches b USING(import_batch_id)
 WHERE lane='OCR_EXTRACT' AND o.published_at IS NOT NULL AND b.status='EXTRACTING' AND o.available_at<=now()
 AND NOT EXISTS(SELECT FROM staged_contacts s WHERE s.source_image_id=i.source_image_id)
 ORDER BY o.available_at LIMIT 1 FOR UPDATE OF o,b SKIP LOCKED`).Scan(&id, &image, &key, &published, &now)
	if e != nil {
		return e
	}
	data, e := s.Store.Get(ctx, key+".result")
	if errors.Is(e, storage.Missing) {
		return missingResult(ctx, tx, id, image, now.Sub(published), timeout)
	}
	if e != nil {
		return e
	}
	r, e := parseResult(data, id, image)
	if e != nil {
		return terminal(ctx, tx, id, "FAILED", "INVALID_RESULT")
	}
	return ingest(ctx, tx, r)
}

// Use the database clock for both timestamps, even when API clocks differ.
func missingResult(ctx context.Context, tx pgx.Tx, id, image string, elapsed, timeout time.Duration) error {
	if timeout <= 0 {
		timeout = time.Hour
	}
	if elapsed >= timeout {
		return terminal(ctx, tx, id, "FAILED", "EXTRACT_TIMEOUT")
	}
	_, err := tx.Exec(ctx, `UPDATE message_outbox SET available_at=now()+interval '3 seconds' WHERE lane='OCR_EXTRACT' AND reference_id=$1`, image)
	return err
}

func (s Service) purge(ctx context.Context, tx pgx.Tx) error {
	return s.purgeBatch(ctx, tx, "")
}
func (s Service) purgeBatch(ctx context.Context, tx pgx.Tx, batch string) error {
	var key, id, image string
	e := tx.QueryRow(ctx, `SELECT object_key,import_batch_id,source_image_id FROM import_source_images WHERE purge_after_at<=now() AND ($1::text='' OR import_batch_id=nullif($1::text,'')::uuid) AND purged_at IS NULL ORDER BY purge_after_at LIMIT 1 FOR UPDATE SKIP LOCKED`, batch).Scan(&key, &id, &image)
	if e != nil {
		return e
	}
	if e = s.Store.Purge(ctx, key); e != nil {
		slog.Error("OCR purge pending verification")
		_, e = tx.Exec(ctx, `UPDATE import_source_images SET purge_error_code='PURGE_RETRY',purge_after_at=now()+interval '10 seconds' WHERE source_image_id=$1`, image)
		return e
	}
	if _, e = tx.Exec(ctx, `UPDATE import_source_images SET purged_at=clock_timestamp(),object_key=NULL,object_version_id=NULL,derived_objects='[]',purge_error_code=NULL WHERE source_image_id=$1`, image); e != nil {
		return e
	}
	if _, e = db.New(tx).OCRLock(ctx, id); e != nil {
		return e
	}
	_, e = tx.Exec(ctx, `UPDATE import_batches SET purged_at=clock_timestamp(),purge_status='PURGED' WHERE import_batch_id=$1 AND NOT EXISTS(SELECT FROM import_source_images WHERE import_batch_id=$1 AND purged_at IS NULL)`, id)
	return e
}
func (s Service) commitNext(ctx context.Context, tx pgx.Tx) error {
	var id string
	if e := tx.QueryRow(ctx, `SELECT import_batch_id FROM import_batches WHERE status='COMMITTING' ORDER BY updated_at LIMIT 1 FOR UPDATE SKIP LOCKED`).Scan(&id); e != nil {
		return e
	}
	return finalize(ctx, tx, id)
}
func (s Service) expire(ctx context.Context, tx pgx.Tx) error {
	var id string
	if e := tx.QueryRow(ctx, `SELECT import_batch_id FROM import_batches WHERE status IN ('UPLOADED','PREPROCESSING','EXTRACTING','READY_FOR_REVIEW') AND created_at<now()-interval '6 days 23 hours' LIMIT 1 FOR UPDATE SKIP LOCKED`).Scan(&id); e != nil {
		return e
	}
	return terminal(ctx, tx, id, "CANCELLED", "ABANDONED")
}
func (s Service) Run(ctx context.Context, timeout time.Duration) {
	collect := func(ctx context.Context, tx pgx.Tx) error {
		return s.collect(ctx, tx, timeout)
	}
	if strings.TrimSpace(s.Broker) == "" {
		slog.Info("OCR using isolated manifest relay")
	}
	for name, run := range map[string]func(context.Context, pgx.Tx) error{"dispatch": s.dispatch, "collect": collect, "purge": s.purge, "commit": s.commitNext, "expire": s.expire} {

		go func() {
			for ctx.Err() == nil {
				op, cancel := context.WithTimeout(ctx, 25*time.Second)
				opts := pgx.TxOptions{}
				if name == "commit" {
					opts.IsoLevel = pgx.Serializable
				}
				e := pgx.BeginTxFunc(op, s.Pool, opts, func(tx pgx.Tx) error { return run(op, tx) })
				cancel()
				if e == nil {
					continue
				}
				if !errors.Is(e, pgx.ErrNoRows) && ctx.Err() == nil {
					slog.Error("OCR transaction deferred", "stage", name)
				}
				delay := time.Second
				if name == "expire" {
					delay = time.Minute
				}
				select {
				case <-ctx.Done():
					return
				case <-time.After(delay):
				}
			}
		}()
	}
}
