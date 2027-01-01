-- name: CRMGeoValid :one
SELECT EXISTS (SELECT 1 FROM iran_provinces p WHERE p.province_id= @province::smallint AND p.is_active
 AND (@city::integer=0 OR EXISTS (SELECT 1 FROM iran_cities c WHERE c.province_id=p.province_id AND c.city_id= @city AND c.is_active))) AS valid;

-- name: CRMRegistry :many
SELECT * FROM custom_attribute_definitions ORDER BY attribute_key FOR SHARE;

-- name: CRMAttributeUsed :one
SELECT EXISTS(SELECT 1 FROM contacts WHERE custom_attributes ? @key_name::text)
 OR EXISTS(SELECT 1 FROM segments WHERE jsonb_path_exists(filter_ast,'$.**.field ? (@ == $field)',jsonb_build_object('field','custom.' || @key_name::text))) AS used;

-- name: CRMAttribute :one
SELECT to_jsonb(d)::jsonb AS body FROM custom_attribute_definitions d WHERE attribute_key=$1 FOR UPDATE;

-- name: CRMAttributes :many
SELECT to_jsonb(d)::jsonb AS body FROM custom_attribute_definitions d
WHERE attribute_key> @after_key::text AND (sqlc.narg(active)::boolean IS NULL OR is_active=sqlc.narg(active))
ORDER BY attribute_key LIMIT @page_size::int;

-- name: CRMCreateAttribute :one
INSERT INTO custom_attribute_definitions AS d(attribute_key,display_label_fa,data_type,enum_options,is_filterable,is_active)
VALUES ($1,$2,$3,$4,$5,$6) RETURNING to_jsonb(d)::jsonb AS body;

-- name: CRMUpdateAttribute :one
UPDATE custom_attribute_definitions AS d SET display_label_fa=$2,enum_options=$3,is_filterable=$4,is_active=$5,
definition_version=definition_version+1,updated_at=clock_timestamp() WHERE attribute_key=$1 RETURNING to_jsonb(d)::jsonb AS body;

-- name: CRMContact :one
SELECT ((to_jsonb(c)-'deleted_at')||jsonb_build_object('tag_ids',ARRAY(SELECT ct.tag_id FROM contact_tags ct JOIN tags t USING(tag_id) WHERE ct.contact_id=c.contact_id AND t.deleted_at IS NULL ORDER BY ct.tag_id)))::jsonb AS body FROM contacts c WHERE c.contact_id=$1 AND deleted_at IS NULL;

-- name: CRMLockContact :one
SELECT ((to_jsonb(c)-'deleted_at')||jsonb_build_object('tag_ids',ARRAY(SELECT ct.tag_id FROM contact_tags ct JOIN tags t USING(tag_id) WHERE ct.contact_id=c.contact_id AND t.deleted_at IS NULL ORDER BY ct.tag_id)))::jsonb AS body FROM contacts c WHERE c.contact_id=$1 AND deleted_at IS NULL FOR UPDATE OF c;

-- name: CRMContactByPhone :one
SELECT contact_id FROM contacts WHERE phone_e164= @phone::text AND deleted_at IS NULL FOR UPDATE;

-- name: CRMContacts :many
SELECT ((to_jsonb(c)-'deleted_at')||jsonb_build_object('tag_ids',ARRAY(SELECT ct.tag_id FROM contact_tags ct JOIN tags t USING(tag_id) WHERE ct.contact_id=c.contact_id AND t.deleted_at IS NULL ORDER BY ct.tag_id)))::jsonb AS body FROM contacts c
WHERE deleted_at IS NULL AND (c.created_at,c.contact_id)<(@before_at::timestamptz,@before_id::uuid)
AND (@province::smallint=0 OR province_id= @province)
AND (@city::integer=0 OR city_id= @city)
AND (@sex::text='' OR gender::text= @sex)
AND (sqlc.narg(suppressed)::boolean IS NULL OR opt_out_marketing=sqlc.narg(suppressed))
AND (@tag::text='' OR EXISTS (SELECT 1 FROM contact_tags ct JOIN tags t USING(tag_id) WHERE ct.contact_id=c.contact_id AND (t.slug= @tag OR t.tag_id::text= @tag) AND t.deleted_at IS NULL))
AND (@search::text='' OR strpos(lower(concat_ws(' ',first_name,last_name,phone_e164)),lower(@search))>0 OR (left(@search,2)='09' AND strpos(phone_e164,'+98'||substr(@search,2))=1))
ORDER BY c.created_at DESC,c.contact_id DESC LIMIT @page_size::int;

-- name: CRMCreateContact :one
INSERT INTO contacts AS c(contact_id,phone_e164,first_name,last_name,gender,birth_date,birth_year,age_recorded_at,province_id,city_id,custom_attributes,source_type)
VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,'MANUAL')
RETURNING (to_jsonb(c)-'deleted_at')::jsonb AS body;

-- name: CRMUpdateContact :one
UPDATE contacts AS c SET phone_e164=$2,first_name=$3,last_name=$4,gender=$5,birth_date=$6,birth_year=$7,age_recorded_at=$8,province_id=$9,city_id=$10,custom_attributes=$11,
row_version=row_version+1,updated_at=clock_timestamp() WHERE contact_id=$1 AND row_version=$12 AND deleted_at IS NULL
RETURNING (to_jsonb(c)-'deleted_at')::jsonb AS body;

-- name: CRMTag :one
INSERT INTO tags(tag_id,slug,label_fa) VALUES ($1,$2,$3)
ON CONFLICT(slug) DO UPDATE SET label_fa=excluded.label_fa WHERE tags.deleted_at IS NULL RETURNING tag_id;

-- name: CRMActiveTag :one
SELECT tag_id FROM tags WHERE slug=$1 AND deleted_at IS NULL FOR SHARE;

-- name: CRMArchiveTag :execrows
UPDATE tags SET deleted_at=clock_timestamp() WHERE tag_id=$1 AND deleted_at IS NULL;

-- name: CRMAttach :exec
INSERT INTO contact_tags(contact_id,tag_id,added_by) VALUES($1,$2,$3) ON CONFLICT DO NOTHING;

-- name: CRMDetach :exec
DELETE FROM contact_tags WHERE contact_id=$1 AND tag_id=$2;

-- name: CRMConsent :execrows
INSERT INTO consent_audit_logs(consent_event_id,contact_id,event_type,source,inbound_channel,keyword_normalized,provider_id,raw_inbound_id,source_event_key,actor_user_id,occurred_at,business_id)
VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12) ON CONFLICT(source_event_key) DO NOTHING;

-- name: CRMApplyConsent :exec
UPDATE contacts c SET opt_out_marketing=(e.event_type='OPT_OUT'),
opt_out_at=CASE WHEN e.event_type='OPT_OUT' THEN e.occurred_at END,
row_version=row_version+1,updated_at=clock_timestamp()
FROM (SELECT consent_event_id,event_type,occurred_at FROM consent_audit_logs WHERE contact_id= @cid::uuid
ORDER BY occurred_at DESC,(event_type='OPT_OUT') DESC,consent_event_id DESC LIMIT 1) e
WHERE c.contact_id= @cid AND e.consent_event_id= @eid::uuid;

-- name: CRMReceipt :one
SELECT jsonb_build_object('contact_id',c.contact_id,'consent_event_id',e.consent_event_id,'opt_out_marketing',c.opt_out_marketing,'opt_out_at',c.opt_out_at)::jsonb AS body
FROM consent_audit_logs e JOIN contacts c USING(contact_id) WHERE e.source_event_key=$1 AND c.contact_id=$2 AND c.deleted_at IS NULL;

-- name: CRMSegment :one
SELECT (to_jsonb(s)-'deleted_at'-'created_by')::jsonb AS body FROM segments s WHERE segment_id=$1 AND deleted_at IS NULL;

-- name: CRMLockSegment :one
SELECT (to_jsonb(s)-'deleted_at'-'created_by')::jsonb AS body FROM segments s WHERE segment_id=$1 AND deleted_at IS NULL FOR UPDATE;

-- name: CRMSegments :many
SELECT (to_jsonb(s)-'deleted_at'-'created_by')::jsonb AS body FROM segments s
WHERE deleted_at IS NULL AND (updated_at,segment_id)<(@before_at::timestamptz,@before_id::uuid)
ORDER BY updated_at DESC,segment_id DESC LIMIT @page_size::int;

-- name: CRMCreateSegment :one
INSERT INTO segments AS s(segment_id,name,filter_ast,created_by) VALUES($1,$2,$3,$4)
RETURNING (to_jsonb(s)-'deleted_at'-'created_by')::jsonb AS body;

-- name: CRMUpdateSegment :one
UPDATE segments AS s SET name=$2,filter_ast=$3,
segment_version=segment_version+CASE WHEN filter_ast<>$3 THEN 1 ELSE 0 END,
last_preview_stats=CASE WHEN filter_ast=$3 THEN last_preview_stats END,
last_preview_at=CASE WHEN filter_ast=$3 THEN last_preview_at END,updated_at=clock_timestamp()
WHERE segment_id=$1 AND deleted_at IS NULL RETURNING (to_jsonb(s)-'deleted_at'-'created_by')::jsonb AS body;

-- name: CRMArchiveSegment :execrows
UPDATE segments SET deleted_at=clock_timestamp() WHERE segment_id=$1 AND segment_version=$2 AND deleted_at IS NULL;

-- name: CRMAudit :exec
INSERT INTO audit_logs(audit_log_id,actor_user_id,action,resource_type,operation_key,outcome,safe_details)
VALUES($1,$2,$3,'CRM',$4,'SUCCEEDED',$5);

-- name: CRMMarker :one
SELECT safe_details FROM audit_logs WHERE operation_key=$1;

-- name: CRMReserve :one
SELECT pg_try_advisory_xact_lock(@lock_key::bigint)::boolean AS acquired;

-- name: BusinessConsent :exec
INSERT INTO contact_business_consents(contact_id,business_id,opted_out,opted_out_at,updated_at)
SELECT contact_id,business_id,event_type='OPT_OUT',CASE WHEN event_type='OPT_OUT' THEN occurred_at END,occurred_at
FROM consent_audit_logs WHERE consent_event_id=$1
ON CONFLICT(contact_id,business_id) DO UPDATE SET opted_out=excluded.opted_out,opted_out_at=excluded.opted_out_at,updated_at=excluded.updated_at
WHERE contact_business_consents.updated_at<=excluded.updated_at;

-- name: CRMListTags :many
SELECT (to_jsonb(t)-'deleted_at')::jsonb AS body FROM tags t WHERE deleted_at IS NULL AND tag_id>$1 ORDER BY tag_id LIMIT $2;

-- name: CRMClearTags :exec
DELETE FROM contact_tags WHERE contact_id=$1;

-- name: CRMLockTagID :one
SELECT tag_id FROM tags WHERE tag_id=$1 AND deleted_at IS NULL FOR SHARE;


-- name: CRMRefreshContactVersion :execrows
UPDATE contacts SET updated_at=clock_timestamp(),row_version=row_version+1 WHERE contact_id=$1 AND deleted_at IS NULL;
