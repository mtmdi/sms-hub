-- name: ClaimClick :execrows
INSERT INTO event_dedup_keys(namespace,dedup_key,event_at,expires_at)
VALUES ('CLICK',$1,$2,'infinity') ON CONFLICT DO NOTHING;

-- name: ClickDispatch :one
SELECT r.dispatched_at,coalesce(d.matomo_site_id_override,b.matomo_site_id,0)::int AS site,
 (c.business_id IS NOT NULL)::boolean AS scoped FROM short_links s JOIN campaign_recipients r USING(campaign_recipient_id)
JOIN campaigns c ON c.campaign_id=r.campaign_id LEFT JOIN businesses b ON b.business_id=c.business_id LEFT JOIN business_domains d ON d.domain_id=c.short_domain_id
WHERE s.short_code=$1 AND s.redacted_at IS NULL;

-- name: RecordClick :execrows
INSERT INTO click_events(clicked_at,event_id,dedup_key,short_code,campaign_id,campaign_recipient_id,contact_id,
 business_id,client_ip_hash,user_agent,http_method,device_family,os_family,is_suspected_bot,bot_reason,delta_from_dispatch_sec)
SELECT sqlc.arg(observed)::timestamptz,sqlc.arg(eid)::uuid,sqlc.arg(digest)::bytea,s.short_code,r.campaign_id,r.campaign_recipient_id,r.contact_id,
 (SELECT business_id FROM campaigns WHERE campaign_id=r.campaign_id),sqlc.arg(ip)::bytea,sqlc.arg(ua)::text,sqlc.arg(method)::text,sqlc.arg(device)::text,sqlc.arg(os)::text,sqlc.arg(bot)::bool,nullif(sqlc.arg(reason)::text,''),extract(epoch FROM (sqlc.arg(observed)::timestamptz-r.dispatched_at))
FROM short_links s JOIN campaign_recipients r USING(campaign_recipient_id)
WHERE s.short_code = sqlc.arg(code)::text AND s.redacted_at IS NULL;

-- name: EnqueueHumanClick :exec
INSERT INTO message_outbox(lane,outbox_id,reference_id,reference_at,event_key)
VALUES ('CLICK_FORWARD',$1,$1,$2,$3);

-- name: CampaignFunnel :one
WITH audience AS (
 SELECT r.* FROM campaign_recipients r JOIN campaigns c USING(campaign_id)
 WHERE c.campaign_id = sqlc.arg(cid)::uuid AND r.snapshot_revision=c.snapshot_revision
), delivery AS (
 SELECT count(*) FILTER(WHERE dlr_status='DELIVERED') AS delivered,
 count(*) FILTER(WHERE dispatch_status='ACCEPTED' AND dlr_status IN ('QUEUED','DISPATCHING','ACCEPTED_BY_PROVIDER')) AS pending FROM audience
), clicks AS (
 SELECT count(*) AS total,count(*) FILTER(WHERE NOT e.is_suspected_bot) AS human,
 count(DISTINCT e.contact_id) FILTER(WHERE NOT e.is_suspected_bot) AS people
 FROM click_events e JOIN audience a USING(campaign_recipient_id) WHERE e.campaign_id = sqlc.arg(cid) AND e.clicked_at<= sqlc.arg(cutoff)::timestamptz
), costs AS (
 SELECT sum(billed_delta_irr) FILTER(WHERE entry_type<>'ESTIMATE') AS net FROM sms_cost_ledger WHERE campaign_id = sqlc.arg(cid)
)
SELECT jsonb_build_object('delivered_count',delivered,'raw_clicks',total,'verified_human_clicks',human,
 'unique_human_clickers',people,'human_ctr_pct',round(100.0*people/nullif(delivered,0),2),
 'cost_per_human_click_irr',round(net/nullif(human,0))::bigint,'dlr_reconciliation_pending_count',pending)::jsonb AS body
FROM delivery,clicks,costs;

-- name: ClickGroups :many
WITH events AS (
 SELECT e.is_suspected_bot,
 count(*) FILTER(WHERE NOT e.is_suspected_bot) OVER(PARTITION BY e.contact_id ORDER BY e.clicked_at,e.event_id) AS human_rank,
 coalesce(nullif(CASE sqlc.arg(dimension)::text
 WHEN 'device_family' THEN e.device_family WHEN 'os_family' THEN e.os_family
 WHEN 'province' THEN r.profile_snapshot->>'province_id'
 WHEN 'city' THEN r.profile_snapshot->>'city_id'
 WHEN 'gender' THEN r.profile_snapshot->>'gender'
 WHEN 'age_bucket' THEN r.profile_snapshot->>'age_bucket'
 ELSE r.profile_snapshot->'custom_attributes'->>substr(sqlc.arg(dimension)::text,8) END,''),'unknown') AS bucket
 FROM click_events e JOIN campaign_recipients r USING(campaign_recipient_id)
 JOIN campaigns c ON c.campaign_id=r.campaign_id AND c.snapshot_revision=r.snapshot_revision
 WHERE e.campaign_id = sqlc.arg(cid)::uuid AND e.clicked_at<= sqlc.arg(cutoff)::timestamptz AND e.ingested_at<= sqlc.arg(cutoff)
), grouped AS (
 SELECT bucket,count(*) AS total,count(*) FILTER(WHERE NOT is_suspected_bot) AS human,
 count(*) FILTER(WHERE NOT is_suspected_bot AND human_rank=1) AS people FROM events GROUP BY bucket
)
SELECT g.bucket::text AS group_key,coalesce(p.name_fa,i.name_fa,g.bucket)::text AS group_label,
 g.total::bigint AS raw_clicks,g.human::bigint AS verified_human_clicks,g.people::bigint AS unique_human_clickers
FROM grouped g LEFT JOIN iran_provinces p ON sqlc.arg(dimension)='province' AND p.province_id::text=g.bucket
LEFT JOIN iran_cities i ON sqlc.arg(dimension)='city' AND i.city_id::text=g.bucket
WHERE g.bucket='unknown' OR g.bucket COLLATE "C" > sqlc.arg(after_key)::text
ORDER BY (g.bucket='unknown'),g.bucket COLLATE "C" LIMIT sqlc.arg(page_size)::int;

-- name: FirstClickTimes :many
SELECT coalesce(min(extract(epoch FROM e.clicked_at-r.dispatched_at)) FILTER(WHERE e.clicked_at>=r.dispatched_at),-1)::float8 AS seconds_elapsed
FROM click_events e JOIN campaign_recipients r USING(campaign_recipient_id)
JOIN campaigns c ON c.campaign_id=r.campaign_id AND c.snapshot_revision=r.snapshot_revision
WHERE e.campaign_id = sqlc.arg(cid)::uuid AND NOT e.is_suspected_bot AND e.clicked_at<= sqlc.arg(cutoff)::timestamptz AND e.ingested_at<= sqlc.arg(cutoff)
GROUP BY e.contact_id;

-- name: TrackingHosts :many
SELECT * FROM first_party_tracking_domains WHERE host > sqlc.arg(after_host)::text ORDER BY host LIMIT sqlc.arg(page_size)::int;

-- name: InspectLink :one
SELECT short_code,expires_at,revoked_at,projection_revision FROM short_links WHERE short_code=$1;

-- name: TrackingAudit :exec
INSERT INTO audit_logs(audit_log_id,actor_user_id,action,resource_type,operation_key,outcome)
VALUES ($1,$2,$3,'TRACKING',$4,'SUCCEEDED');
