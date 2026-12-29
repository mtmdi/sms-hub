-- name: OCRBatch :one
SELECT (to_jsonb(b) - ARRAY['import_batch_id','uploaded_by','approved_by','committed_by','purged_at','purge_status','commit_key']
 || jsonb_build_object('batch_id',b.import_batch_id,'duplicate_image_warnings',COALESCE((
 SELECT jsonb_agg(jsonb_build_object('source_image_id',i.source_image_id,'duplicate_of_image_id',
 CASE WHEN prior.uploaded_by=b.uploaded_by THEN i.duplicate_of_image_id END,'code','DUPLICATE_IMAGE') ORDER BY i.source_image_id)
 FROM import_source_images i JOIN import_source_images d ON d.source_image_id=i.duplicate_of_image_id
 JOIN import_batches prior ON prior.import_batch_id=d.import_batch_id WHERE i.import_batch_id=b.import_batch_id),'[]'::jsonb)))::jsonb AS body
FROM import_batches b WHERE b.import_batch_id=$1;

-- name: OCRTemplate :one
SELECT (to_jsonb(t)-'created_by')::jsonb AS body FROM ocr_table_templates t WHERE template_id=$1;

-- name: OCRCreateBatch :exec
INSERT INTO import_batches(import_batch_id,template_id,source_image_count,uploaded_by)
VALUES ($1,$2,$3,$4);

-- name: OCRImage :exec
INSERT INTO import_source_images(source_image_id,import_batch_id,sha256,object_key,content_type,size_bytes,duplicate_of_image_id,created_at)
VALUES ($1,$2,$3,$4,$5,$6,(SELECT source_image_id FROM import_source_images WHERE sha256=$3 ORDER BY created_at,source_image_id LIMIT 1),clock_timestamp());

-- name: OCRQueue :exec
INSERT INTO message_outbox(lane,outbox_id,reference_id,event_key) VALUES ('OCR_EXTRACT',$1,$2,$3);

-- name: OCRLock :one
SELECT status,review_revision,updated_at,uploaded_by FROM import_batches WHERE import_batch_id=$1 FOR UPDATE;

-- name: OCRStage :execrows
INSERT INTO staged_contacts(staged_contact_id,import_batch_id,source_image_id,source_row_index,raw_extracted_payload,field_confidence,source_regions,row_classification)
VALUES ($1,$2,$3,$4,$5,$6,$7,'INVALID') ON CONFLICT(source_image_id,source_row_index) DO NOTHING;

-- name: OCRReserveCommit :execrows
UPDATE import_batches SET status='COMMITTING',approved_by=$1,approved_revision=review_revision,
 merge_policy=$2,commit_key=$3,updated_at=clock_timestamp()
WHERE import_batches.import_batch_id=$4 AND status='READY_FOR_REVIEW' AND import_batches.review_revision=$5
AND approved_row_count>0 AND NOT EXISTS (SELECT 1 FROM staged_contacts s WHERE s.import_batch_id=$4 AND
 (s.approval_decision='PENDING' OR (s.approval_decision='APPROVED' AND
 (s.reviewed_revision IS DISTINCT FROM $5 OR s.row_classification IN ('INVALID','IN_BATCH_DUPLICATE') OR s.validation_errors @> '[{"severity":"ERROR"}]'))));

-- name: OCRMarkPurge :exec
UPDATE import_source_images SET purge_after_at=now() WHERE import_batch_id=$1 AND purged_at IS NULL;

-- name: OCRComplete :execrows
UPDATE import_batches SET status='COMPLETED',committed_at=now(),committed_by=approved_by,updated_at=clock_timestamp(),purge_status='PENDING'
WHERE import_batch_id=$1 AND status='COMMITTING';
