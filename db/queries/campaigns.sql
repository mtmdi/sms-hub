-- Phase 5A Campaign lifecycle, snapshot materialization, short links, bulk dispatch,
-- dual DLR reconciliation, and immutable cost ledger queries (SPEC-02, SPEC-04B, INV-001, INV-003).

-- name: CreateCampaign :one
INSERT INTO public.campaigns (
    campaign_id,
    segment_id,
    name,
    message_template,
    business_id, short_domain_id, opt_out_suffix,
    landing_url,
    utm_config,
    provider_id,
    line_id,
    line_type,
    quiet_start_local,
    quiet_end_local,
    timezone,
    budget_cap_irr,
    exclude_known_blacklisted,
    override_frequency_cap,
    override_reason,
    attach_opaque_click_token,
    status,
    created_by,
    created_at,
    updated_at
) VALUES (
    sqlc.arg(campaign_id),
    sqlc.arg(segment_id),
    sqlc.arg(name),
    sqlc.arg(message_template),
    sqlc.narg(business_id),sqlc.narg(short_domain_id),sqlc.arg(opt_out_suffix),
    sqlc.arg(landing_url),
    sqlc.arg(utm_config),
    sqlc.arg(provider_id),
    sqlc.arg(line_id),
    'PROMOTIONAL',
    sqlc.arg(quiet_start_local),
    sqlc.arg(quiet_end_local),
    'Asia/Tehran',
    sqlc.arg(budget_cap_irr),
    sqlc.arg(exclude_known_blacklisted),
    sqlc.arg(override_frequency_cap),
    sqlc.arg(override_reason),
    sqlc.arg(attach_opaque_click_token),
    'DRAFT',
    sqlc.arg(created_by),
    sqlc.arg(created_at),
    sqlc.arg(updated_at)
)
RETURNING *;

-- name: GetCampaignByID :one
SELECT * FROM public.campaigns
WHERE campaign_id = sqlc.arg(campaign_id) AND deleted_at IS NULL
LIMIT 1;

-- name: GetCampaignByIDForUpdate :one
SELECT * FROM public.campaigns
WHERE campaign_id = sqlc.arg(campaign_id) AND deleted_at IS NULL
FOR UPDATE;

-- name: ListCampaigns :many
SELECT * FROM public.campaigns
WHERE deleted_at IS NULL
  AND (sqlc.narg(status)::campaign_status IS NULL OR status = sqlc.narg(status)::campaign_status)
  AND (sqlc.narg(business_id)::uuid IS NULL OR business_id = sqlc.narg(business_id)::uuid)
  AND (sqlc.narg(segment_id)::uuid IS NULL OR segment_id = sqlc.narg(segment_id)::uuid)
  AND (created_at, campaign_id) < (@before_at::timestamptz, @before_id::uuid)
ORDER BY created_at DESC, campaign_id DESC
LIMIT @page_size::int;

-- name: UpdateCampaignWithVersion :one
UPDATE public.campaigns
SET
    segment_id = COALESCE(sqlc.narg(segment_id)::uuid, segment_id),
    name = COALESCE(sqlc.narg(name)::varchar(120), name),
    message_template = COALESCE(sqlc.narg(message_template)::text, message_template),
    landing_url = CASE WHEN sqlc.arg(set_landing_url)::boolean THEN sqlc.narg(landing_url)::text ELSE landing_url END,
    utm_config = COALESCE(sqlc.narg(utm_config)::jsonb, utm_config),
    provider_id = CASE WHEN sqlc.arg(set_route)::boolean THEN sqlc.narg(provider_id)::uuid ELSE provider_id END,
    business_id=sqlc.narg(business_id), short_domain_id=sqlc.narg(short_domain_id),
    line_id = CASE WHEN sqlc.arg(set_route)::boolean THEN sqlc.narg(line_id)::uuid ELSE line_id END,
    quiet_start_local = COALESCE(sqlc.narg(quiet_start_local)::time, quiet_start_local),
    quiet_end_local = COALESCE(sqlc.narg(quiet_end_local)::time, quiet_end_local),
    budget_cap_irr = COALESCE(sqlc.narg(budget_cap_irr)::bigint, budget_cap_irr),
    exclude_known_blacklisted = COALESCE(sqlc.narg(exclude_known_blacklisted)::boolean, exclude_known_blacklisted),
    override_frequency_cap = COALESCE(sqlc.narg(override_frequency_cap)::boolean, override_frequency_cap),
    override_reason = CASE WHEN sqlc.arg(set_override_reason)::boolean THEN sqlc.narg(override_reason)::text ELSE override_reason END,
    attach_opaque_click_token = COALESCE(sqlc.narg(attach_opaque_click_token)::boolean, attach_opaque_click_token),
    scheduled_at = COALESCE(sqlc.narg(scheduled_at)::timestamptz, scheduled_at),
    next_run_at = CASE WHEN sqlc.arg(set_next_run_at)::boolean THEN sqlc.narg(next_run_at)::timestamptz ELSE next_run_at END,
    status = sqlc.arg(new_status)::campaign_status,
    approval_revision = CASE WHEN sqlc.arg(clear_approval)::boolean THEN NULL ELSE approval_revision END,
    approval_mode = CASE WHEN sqlc.arg(clear_approval)::boolean THEN NULL ELSE approval_mode END,
    approved_by = CASE WHEN sqlc.arg(clear_approval)::boolean THEN NULL ELSE approved_by END,
    approved_at = CASE WHEN sqlc.arg(clear_approval)::boolean THEN NULL ELSE approved_at END,
    balance_at_approval_irr = CASE WHEN sqlc.arg(clear_approval)::boolean THEN NULL ELSE balance_at_approval_irr END,
    balance_observed_at = CASE WHEN sqlc.arg(clear_approval)::boolean THEN NULL ELSE balance_observed_at END,
    budget_override_reason_code = CASE WHEN sqlc.arg(clear_approval)::boolean THEN NULL ELSE budget_override_reason_code END,
    projection_ready_at = CASE WHEN sqlc.arg(clear_approval)::boolean THEN NULL ELSE projection_ready_at END,
    row_version = row_version + 1,
    updated_at = sqlc.arg(updated_at)
WHERE campaign_id = sqlc.arg(campaign_id)
  AND row_version = sqlc.arg(expected_version)
  AND deleted_at IS NULL
RETURNING *;

-- name: ClaimCampaignForPrepareSnapshot :one
UPDATE public.campaigns
SET
    status = 'PREPARING_SNAPSHOT',
    snapshot_revision = snapshot_revision + 1,
    approval_revision = NULL,
    approval_mode = NULL,
    approved_by = NULL,
    approved_at = NULL,
    balance_at_approval_irr = NULL,
    balance_observed_at = NULL,
    budget_override_reason_code = NULL,
    projection_ready_at = NULL,
    pause_reason = NULL,
    row_version = row_version + 1,
    updated_at = sqlc.arg(updated_at)
WHERE campaign_id = sqlc.arg(campaign_id)
  AND row_version = sqlc.arg(expected_version)
  AND status IN ('SCHEDULED', 'READY_FOR_APPROVAL')
  AND deleted_at IS NULL
RETURNING *;

-- name: FinalizeCampaignSnapshot :one
UPDATE public.campaigns
SET
    status = 'READY_FOR_APPROVAL',
    segment_version = sqlc.arg(segment_version),
    filter_ast_snapshot = sqlc.arg(filter_ast_snapshot),
    snapshot_at = sqlc.arg(snapshot_at),
    snapshot_recipient_count = sqlc.arg(snapshot_recipient_count),
    snapshot_part_count = sqlc.arg(snapshot_part_count),
    estimated_cost_irr = sqlc.arg(estimated_cost_irr),
    row_version = row_version + 1,
    updated_at = sqlc.arg(updated_at)
WHERE campaign_id = sqlc.arg(campaign_id)
  AND snapshot_revision = sqlc.arg(snapshot_revision)
  AND status = 'PREPARING_SNAPSHOT'
  AND deleted_at IS NULL
RETURNING *;

-- name: MarkCampaignFailed :one
UPDATE public.campaigns
SET
    status = 'FAILED',
    pause_reason = NULL,
    next_run_at = NULL,
    row_version = row_version + 1,
    updated_at = sqlc.arg(updated_at)
WHERE campaign_id = sqlc.arg(campaign_id)
  AND status IN ('PREPARING_SNAPSHOT', 'RUNNING', 'PAUSED')
  AND deleted_at IS NULL
RETURNING *;

-- name: ApproveAndLaunchCampaign :one
UPDATE public.campaigns
SET
    status = 'RUNNING',
    approval_revision = sqlc.arg(approval_revision),
    approval_mode = sqlc.arg(approval_mode),
    approved_by = sqlc.arg(approved_by),
    approved_at = sqlc.arg(approved_at),
    balance_at_approval_irr = sqlc.arg(balance_at_approval_irr),
    balance_observed_at = sqlc.arg(balance_observed_at),
    budget_override_reason_code = sqlc.arg(budget_override_reason_code),
    projection_ready_at = sqlc.arg(projection_ready_at),
    pause_reason = NULL,
    next_run_at = NULL,
    row_version = row_version + 1,
    updated_at = sqlc.arg(updated_at)
WHERE campaign_id = sqlc.arg(campaign_id)
  AND row_version = sqlc.arg(expected_version)
  AND status = 'READY_FOR_APPROVAL'
  AND snapshot_revision = sqlc.arg(approval_revision)
  AND deleted_at IS NULL
RETURNING *;

-- name: PauseCampaign :one
UPDATE public.campaigns
SET
    status = 'PAUSED',
    pause_reason = sqlc.arg(pause_reason),
    next_run_at = sqlc.arg(next_run_at),
    row_version = row_version + 1,
    updated_at = sqlc.arg(updated_at)
WHERE campaign_id = sqlc.arg(campaign_id)
  AND row_version = sqlc.arg(expected_version)
  AND status = 'RUNNING'
  AND deleted_at IS NULL
RETURNING *;

-- name: ResumeCampaign :one
UPDATE public.campaigns
SET
    status = 'RUNNING',
    pause_reason = NULL,
    next_run_at = NULL,
    row_version = row_version + 1,
    updated_at = sqlc.arg(updated_at)
WHERE campaign_id = sqlc.arg(campaign_id)
  AND row_version = sqlc.arg(expected_version)
  AND status = 'PAUSED'
  AND deleted_at IS NULL
RETURNING *;

-- name: CancelCampaign :one
UPDATE public.campaigns
SET
    status = 'CANCELLED',
    pause_reason = NULL,
    next_run_at = NULL,
    row_version = row_version + 1,
    updated_at = sqlc.arg(updated_at)
WHERE campaign_id = sqlc.arg(campaign_id)
  AND row_version = sqlc.arg(expected_version)
  AND status IN ('DRAFT', 'SCHEDULED', 'PREPARING_SNAPSHOT', 'READY_FOR_APPROVAL', 'RUNNING', 'PAUSED')
  AND deleted_at IS NULL
RETURNING *;

-- name: CompleteCampaign :one
UPDATE public.campaigns
SET
    status = 'COMPLETED',
    pause_reason = NULL,
    next_run_at = NULL,
    row_version = row_version + 1,
    updated_at = sqlc.arg(updated_at)
WHERE campaigns.campaign_id = sqlc.arg(target_campaign_id)::uuid
  AND campaigns.status = 'RUNNING'
  AND campaigns.deleted_at IS NULL
  AND NOT EXISTS (
      SELECT 1 FROM public.campaign_recipients r
      WHERE r.campaign_id = campaigns.campaign_id
        AND r.dispatch_status IN ('PENDING', 'CLAIMED', 'RETRYABLE')
  )
RETURNING *;

-- name: ListDueScheduledCampaigns :many
SELECT * FROM public.campaigns
WHERE deleted_at IS NULL
  AND status IN ('SCHEDULED', 'PAUSED')
  AND next_run_at IS NOT NULL
  AND next_run_at <= sqlc.arg(now_ts)
ORDER BY next_run_at ASC, campaign_id ASC
LIMIT @limit_count::int;

-- name: ListRunningCampaigns :many
SELECT * FROM public.campaigns
WHERE deleted_at IS NULL AND status = 'RUNNING'
ORDER BY updated_at ASC, campaign_id ASC
LIMIT @limit_count::int;

-- name: IsFirstPartyTrackingDomainActive :one
SELECT EXISTS (
    SELECT 1 FROM public.first_party_tracking_domains
    WHERE host = sqlc.arg(host) AND is_active = TRUE
) AS active;

-- name: LockContactForDispatch :one
SELECT
    contact_id,
    opt_out_marketing,
    telecom_blacklisted,
    phone_e164::text AS phone_e164
FROM public.contacts
WHERE contact_id = sqlc.arg(contact_id)::uuid
  AND deleted_at IS NULL
FOR UPDATE;

-- name: CountContactPromotionalFrequencyInWindow :one
SELECT COUNT(DISTINCT COALESCE(a.campaign_recipient_id, a.attempt_id))::bigint AS recent_count
FROM public.sms_dispatch_attempts a
JOIN public.campaign_recipients r ON r.campaign_recipient_id = a.campaign_recipient_id
WHERE a.traffic_type = 'CAMPAIGN'
  AND r.contact_id = sqlc.arg(contact_id)
  AND a.outcome IN ('IN_FLIGHT', 'AMBIGUOUS', 'ACCEPTED')
  AND COALESCE(a.attempt_started_at, a.created_at) >= sqlc.arg(window_start)
  AND COALESCE(a.attempt_started_at, a.created_at) <= sqlc.arg(window_end);

-- name: CountContactPromotionalFrequencySince :one
SELECT COUNT(DISTINCT COALESCE(a.campaign_recipient_id, a.attempt_id))::bigint AS recent_count
FROM public.sms_dispatch_attempts a
JOIN public.campaign_recipients r ON r.campaign_recipient_id = a.campaign_recipient_id
WHERE a.traffic_type = 'CAMPAIGN'
  AND r.contact_id = sqlc.arg(contact_id)
  AND a.outcome IN ('IN_FLIGHT', 'AMBIGUOUS', 'ACCEPTED')
  AND COALESCE(a.attempt_started_at, a.created_at) >= sqlc.arg(window_start);

-- name: UpsertCampaignRecipientSnapshot :one
INSERT INTO public.campaign_recipients (
    campaign_recipient_id,
    campaign_id,
    contact_id,
    snapshot_revision,
    profile_snapshot,
    phone_e164,
    rendered_text_ciphertext,
    rendered_text_hash,
    rendered_text_length,
    encoding,
    part_count,
    estimated_cost_irr,
    estimated_tariff_id,
    dispatch_status,
    dlr_status,
    next_attempt_at,
    created_at,
    updated_at
) VALUES (
    sqlc.arg(campaign_recipient_id),
    sqlc.arg(campaign_id),
    sqlc.arg(contact_id),
    sqlc.arg(snapshot_revision),
    sqlc.arg(profile_snapshot),
    sqlc.arg(phone_e164),
    sqlc.arg(rendered_text_ciphertext),
    sqlc.arg(rendered_text_hash),
    sqlc.arg(rendered_text_length),
    sqlc.arg(encoding),
    sqlc.arg(part_count),
    sqlc.arg(estimated_cost_irr),
    sqlc.arg(estimated_tariff_id),
    'PENDING',
    'QUEUED',
    sqlc.arg(next_attempt_at),
    sqlc.arg(created_at),
    sqlc.arg(updated_at)
)
ON CONFLICT (campaign_id, contact_id) DO UPDATE SET
    snapshot_revision = EXCLUDED.snapshot_revision,
    profile_snapshot = EXCLUDED.profile_snapshot,
    phone_e164 = EXCLUDED.phone_e164,
    rendered_text_ciphertext = EXCLUDED.rendered_text_ciphertext,
    rendered_text_hash = EXCLUDED.rendered_text_hash,
    rendered_text_length = EXCLUDED.rendered_text_length,
    encoding = EXCLUDED.encoding,
    part_count = EXCLUDED.part_count,
    estimated_cost_irr = EXCLUDED.estimated_cost_irr,
    estimated_tariff_id = EXCLUDED.estimated_tariff_id,
    dispatch_status = 'PENDING',
    dlr_status = 'QUEUED',
    next_attempt_at = EXCLUDED.next_attempt_at,
    row_version = campaign_recipients.row_version + 1,
    updated_at = EXCLUDED.updated_at
RETURNING campaign_recipient_id;

-- name: CancelStaleCampaignRecipients :exec
UPDATE public.campaign_recipients
SET
    dispatch_status = 'CANCELLED',
    next_attempt_at = NULL,
    row_version = row_version + 1,
    updated_at = sqlc.arg(updated_at)
WHERE campaign_id = sqlc.arg(campaign_id)
  AND snapshot_revision < sqlc.arg(current_revision)
  AND dispatch_status IN ('PENDING', 'RETRYABLE');

-- name: CancelPendingCampaignRecipients :exec
UPDATE public.campaign_recipients
SET
    dispatch_status = 'CANCELLED',
    next_attempt_at = NULL,
    row_version = row_version + 1,
    updated_at = sqlc.arg(updated_at)
WHERE campaign_id = sqlc.arg(campaign_id)
  AND dispatch_status IN ('PENDING', 'RETRYABLE');

-- name: UpsertShortLink :exec
INSERT INTO public.short_links (
    short_code,
    campaign_id,
    campaign_recipient_id,
    contact_id,
    short_domain_host, destination_url,
    utm_params,
    opaque_click_token,
    projection_revision,
    created_at,
    activated_at,
    expires_at
) VALUES (
    sqlc.arg(short_code),
    sqlc.arg(campaign_id),
    sqlc.arg(campaign_recipient_id),
    sqlc.arg(contact_id),
    sqlc.arg(short_domain_host), sqlc.arg(destination_url),
    sqlc.arg(utm_params),
    sqlc.arg(opaque_click_token),
    sqlc.arg(projection_revision),
    sqlc.arg(created_at),
    NULL,
    sqlc.arg(expires_at)
)
ON CONFLICT (campaign_recipient_id) DO UPDATE SET
    short_domain_host = EXCLUDED.short_domain_host,
    destination_url = EXCLUDED.destination_url,
    utm_params = EXCLUDED.utm_params,
    opaque_click_token = EXCLUDED.opaque_click_token,
    projection_revision = EXCLUDED.projection_revision,
    revoked_at = NULL,
    expires_at = EXCLUDED.expires_at;

-- name: GetShortLinkByRecipient :one
SELECT short_code, destination_url, utm_params, opaque_click_token, projection_revision, expires_at
FROM public.short_links
WHERE campaign_recipient_id = sqlc.arg(campaign_recipient_id)
  AND revoked_at IS NULL
  AND redacted_at IS NULL
LIMIT 1;

-- name: ActivateShortLinksForCampaignRevision :exec
UPDATE public.short_links s
SET activated_at = sqlc.arg(activated_at)
FROM public.campaign_recipients r
WHERE s.campaign_recipient_id = r.campaign_recipient_id
  AND s.campaign_id = sqlc.arg(campaign_id)
  AND r.snapshot_revision = sqlc.arg(snapshot_revision)
  AND s.revoked_at IS NULL
  AND s.redacted_at IS NULL;

-- name: PublishEdgeShortLinksForCampaignRevision :exec
INSERT INTO public.edge_short_links (
    short_code,
    short_domain_host, destination_url,
    utm_params,
    opaque_click_token,
    expires_at,
    is_active,
    projection_revision
)
SELECT
    s.short_code,
    s.short_domain_host, s.destination_url,
    s.utm_params,
    s.opaque_click_token,
    s.expires_at,
    TRUE,
    s.projection_revision
FROM public.short_links s
JOIN public.campaign_recipients r ON r.campaign_recipient_id = s.campaign_recipient_id
WHERE s.campaign_id = sqlc.arg(campaign_id)
  AND r.snapshot_revision = sqlc.arg(snapshot_revision)
  AND s.revoked_at IS NULL
  AND s.redacted_at IS NULL
ON CONFLICT (short_code) DO UPDATE SET
    short_domain_host = EXCLUDED.short_domain_host,
    destination_url = EXCLUDED.destination_url,
    utm_params = EXCLUDED.utm_params,
    opaque_click_token = EXCLUDED.opaque_click_token,
    expires_at = EXCLUDED.expires_at,
    is_active = TRUE,
    projection_revision = EXCLUDED.projection_revision;

-- name: RevokeStaleShortLinksForCampaign :exec
UPDATE public.short_links s
SET revoked_at = sqlc.arg(revoked_at)
FROM public.campaign_recipients r
WHERE s.campaign_recipient_id = r.campaign_recipient_id
  AND s.campaign_id = sqlc.arg(campaign_id)
  AND r.snapshot_revision < sqlc.arg(current_revision)
  AND s.revoked_at IS NULL;

-- name: ClaimCampaignRecipientsBatch :many
UPDATE public.campaign_recipients r
SET
    dispatch_status = 'CLAIMED',
    next_attempt_at = NULL,
    row_version = r.row_version + 1,
    updated_at = sqlc.arg(updated_at)
FROM (
    SELECT cr.campaign_recipient_id
    FROM public.campaign_recipients cr
    WHERE cr.campaign_id = sqlc.arg(target_campaign_id)::uuid
      AND cr.snapshot_revision = sqlc.arg(snapshot_revision)
      AND cr.dispatch_status IN ('PENDING', 'RETRYABLE')
      AND (cr.next_attempt_at IS NULL OR cr.next_attempt_at <= sqlc.arg(now_ts))
    ORDER BY cr.campaign_recipient_id ASC
    LIMIT @batch_limit::int
    FOR UPDATE SKIP LOCKED
) picked
WHERE r.campaign_recipient_id = picked.campaign_recipient_id
RETURNING
    r.campaign_recipient_id,
    r.campaign_id,
    r.contact_id,
    r.snapshot_revision,
    r.phone_e164::text AS phone_e164,
    r.rendered_text_ciphertext,
    r.rendered_text_hash,
    r.rendered_text_length,
    r.encoding,
    r.part_count,
    r.estimated_cost_irr,
    r.estimated_tariff_id;

-- name: UpdateCampaignRecipientAfterDispatch :exec
UPDATE public.campaign_recipients
SET
    dispatch_status = sqlc.arg(dispatch_status),
    provider_message_id = COALESCE(sqlc.narg(provider_message_id)::varchar(160), provider_message_id),
    dlr_status = sqlc.arg(dlr_status)::sms_delivery_status,
    dispatched_at = COALESCE(sqlc.narg(dispatched_at)::timestamptz, dispatched_at),
    next_attempt_at = sqlc.narg(next_attempt_at)::timestamptz,
    row_version = row_version + 1,
    updated_at = sqlc.arg(updated_at)
WHERE campaign_recipient_id = sqlc.arg(campaign_recipient_id);

-- name: GetCampaignCommittedCostIRR :one
SELECT COALESCE(SUM(
    CASE
        WHEN entry_type = 'ESTIMATE' THEN estimated_cost_irr
        ELSE billed_delta_irr
    END
), 0)::bigint AS net_committed_irr
FROM public.sms_cost_ledger
WHERE traffic_type = 'CAMPAIGN'
  AND campaign_id = sqlc.arg(campaign_id);

-- name: InsertCampaignDispatchAttempt :one
INSERT INTO public.sms_dispatch_attempts (
    attempt_id,
    traffic_type,
    campaign_recipient_id,
    campaign_id,
    attempt_no,
    provider_id,
    line_id,
    line_type,
    tariff_id,
    local_id,
    outcome,
    delivery_status,
    attempt_started_at,
    created_at,
    updated_at
) VALUES (
    sqlc.arg(attempt_id),
    'CAMPAIGN',
    sqlc.arg(campaign_recipient_id),
    sqlc.arg(campaign_id),
    sqlc.arg(attempt_no),
    sqlc.arg(provider_id),
    sqlc.arg(line_id),
    'PROMOTIONAL',
    sqlc.arg(tariff_id),
    sqlc.arg(local_id),
    'IN_FLIGHT',
    'DISPATCHING',
    sqlc.arg(attempt_started_at),
    sqlc.arg(created_at),
    sqlc.arg(updated_at)
)
RETURNING attempt_id;

-- name: NextCampaignAttemptNumber :one
SELECT COALESCE(MAX(attempt_no), 0)::smallint + 1 AS next_attempt_no
FROM public.sms_dispatch_attempts
WHERE traffic_type = 'CAMPAIGN'
  AND campaign_recipient_id = sqlc.arg(campaign_recipient_id);

-- name: UpdateCampaignAttemptOutcome :exec
UPDATE public.sms_dispatch_attempts
SET
    provider_message_id = sqlc.narg(provider_message_id)::varchar(160),
    outcome = sqlc.arg(outcome)::sms_attempt_outcome,
    ambiguous_duplicate_risk = sqlc.arg(ambiguous_duplicate_risk),
    failure_code = sqlc.narg(failure_code)::varchar(64),
    delivery_status = sqlc.arg(delivery_status)::sms_delivery_status,
    accepted_at = sqlc.narg(accepted_at)::timestamptz,
    next_dlr_poll_at = sqlc.narg(next_dlr_poll_at)::timestamptz,
    dlr_poll_step = sqlc.arg(dlr_poll_step),
    updated_at = sqlc.arg(updated_at)
WHERE attempt_id = sqlc.arg(attempt_id);

-- name: InsertEventDedupKey :execrows
INSERT INTO public.event_dedup_keys (
    namespace,
    dedup_key,
    event_at,
    expires_at
) VALUES (
    sqlc.arg(namespace),
    sqlc.arg(dedup_key),
    sqlc.arg(event_at),
    sqlc.arg(expires_at)
)
ON CONFLICT (namespace, dedup_key, event_at) DO NOTHING;

-- name: GetCampaignAttemptForDLRByVendorID :one
SELECT
    a.attempt_id,
    a.traffic_type,
    a.campaign_recipient_id,
    a.campaign_id,
    a.provider_id,
    a.line_id,
    a.tariff_id,
    a.local_id,
    a.provider_message_id,
    a.outcome,
    a.delivery_status,
    a.accepted_at,
    a.attempt_started_at,
    r.contact_id,
    r.phone_e164::text AS phone_e164,
    r.encoding,
    r.part_count,
    r.estimated_cost_irr
FROM public.sms_dispatch_attempts a
JOIN public.campaign_recipients r ON r.campaign_recipient_id = a.campaign_recipient_id
WHERE a.provider_id = sqlc.arg(provider_id)
  AND a.provider_message_id = sqlc.arg(provider_message_id)
  AND a.traffic_type = 'CAMPAIGN'
FOR UPDATE OF a, r;

-- name: GetCampaignAttemptForDLRByLocalID :one
SELECT
    a.attempt_id,
    a.traffic_type,
    a.campaign_recipient_id,
    a.campaign_id,
    a.provider_id,
    a.line_id,
    a.tariff_id,
    a.local_id,
    a.provider_message_id,
    a.outcome,
    a.delivery_status,
    a.accepted_at,
    a.attempt_started_at,
    r.contact_id,
    r.phone_e164::text AS phone_e164,
    r.encoding,
    r.part_count,
    r.estimated_cost_irr
FROM public.sms_dispatch_attempts a
JOIN public.campaign_recipients r ON r.campaign_recipient_id = a.campaign_recipient_id
WHERE a.provider_id = sqlc.arg(provider_id)
  AND a.local_id = sqlc.arg(local_id)
  AND a.traffic_type = 'CAMPAIGN'
FOR UPDATE OF a, r;

-- name: InsertSMSDLREvent :one
INSERT INTO public.sms_dlr_events (
    received_at,
    dlr_event_id,
    traffic_type,
    dedup_namespace,
    dedup_key,
    provider_id,
    attempt_id,
    local_id,
    provider_message_id,
    ingest_source,
    provider_event_id,
    provider_reported_at,
    reported_status,
    provider_status_code,
    processing_status,
    processed_at
) VALUES (
    sqlc.arg(received_at),
    sqlc.arg(dlr_event_id),
    'CAMPAIGN',
    'DLR_CAMPAIGN',
    sqlc.arg(dedup_key),
    sqlc.arg(provider_id),
    sqlc.narg(attempt_id)::uuid,
    sqlc.narg(local_id)::varchar(100),
    sqlc.narg(provider_message_id)::varchar(160),
    sqlc.arg(ingest_source),
    sqlc.narg(provider_event_id)::varchar(160),
    sqlc.narg(provider_reported_at)::timestamptz,
    sqlc.arg(reported_status)::sms_delivery_status,
    sqlc.arg(provider_status_code),
    sqlc.arg(processing_status),
    sqlc.narg(processed_at)::timestamptz
)
RETURNING dlr_event_id, reported_status, processing_status;

-- name: GetExistingCampaignDLREventByDedup :one
SELECT dlr_event_id, reported_status, processing_status
FROM public.sms_dlr_events
WHERE dedup_namespace = 'DLR_CAMPAIGN'
  AND dedup_key = sqlc.arg(dedup_key)
ORDER BY received_at DESC
LIMIT 1;

-- name: ListDueCampaignAttemptsForDLRPoll :many
SELECT
    a.attempt_id,
    a.campaign_recipient_id,
    a.campaign_id,
    a.provider_id,
    a.line_id,
    a.local_id,
    a.provider_message_id,
    a.delivery_status,
    a.accepted_at,
    a.attempt_started_at,
    a.dlr_poll_step,
    p.provider_code,
    p.credentials_ref
FROM public.sms_dispatch_attempts a
JOIN public.sms_providers p ON p.provider_id = a.provider_id
WHERE a.traffic_type = 'CAMPAIGN'
  AND a.next_dlr_poll_at IS NOT NULL
  AND a.next_dlr_poll_at <= sqlc.arg(now_ts)
  AND a.delivery_status IN ('DISPATCHING', 'ACCEPTED_BY_PROVIDER')
ORDER BY a.next_dlr_poll_at ASC, a.attempt_id ASC
LIMIT @limit_count::int;

-- name: AdvanceCampaignAttemptPollSchedule :exec
UPDATE public.sms_dispatch_attempts
SET
    next_dlr_poll_at = sqlc.narg(next_dlr_poll_at)::timestamptz,
    dlr_poll_step = sqlc.arg(dlr_poll_step),
    delivery_status = sqlc.arg(delivery_status)::sms_delivery_status,
    updated_at = sqlc.arg(updated_at)
WHERE attempt_id = sqlc.arg(attempt_id);

-- name: GetAttemptLedgerNetIRR :one
SELECT COALESCE(SUM(
    CASE
        WHEN entry_type = 'ESTIMATE' THEN estimated_cost_irr
        ELSE billed_delta_irr
    END
), 0)::bigint AS net_irr
FROM public.sms_cost_ledger
WHERE attempt_id = sqlc.arg(attempt_id);

-- name: InsertCampaignCostLedgerEntry :exec
INSERT INTO public.sms_cost_ledger (
    created_at,
    ledger_entry_id,
    dedup_namespace,
    dedup_key,
    traffic_type,
    campaign_id,
    client_app_id,
    reference_dispatch_id,
    attempt_id,
    provider_id,
    line_id,
    tariff_id,
    encoding,
    part_count,
    unit_tariff_irr,
    estimated_cost_irr,
    final_billed_cost_irr,
    billed_delta_irr,
    entry_type,
    provider_fact_ref,
    delivery_status
) VALUES (
    sqlc.arg(created_at),
    sqlc.arg(ledger_entry_id),
    'BILLING',
    sqlc.arg(dedup_key),
    'CAMPAIGN',
    sqlc.arg(campaign_id),
    NULL,
    sqlc.arg(reference_dispatch_id),
    sqlc.arg(attempt_id),
    sqlc.arg(provider_id),
    sqlc.arg(line_id),
    sqlc.arg(tariff_id),
    sqlc.arg(encoding),
    sqlc.arg(part_count),
    sqlc.arg(unit_tariff_irr),
    sqlc.arg(estimated_cost_irr),
    sqlc.narg(final_billed_cost_irr)::bigint,
    sqlc.arg(billed_delta_irr),
    sqlc.arg(entry_type),
    sqlc.narg(provider_fact_ref)::varchar(160),
    sqlc.arg(delivery_status)
);

-- name: MarkContactTelecomBlacklistedFromDLR :exec
UPDATE public.contacts
SET
    telecom_blacklisted = TRUE,
    telecom_blacklisted_at = sqlc.arg(blacklisted_at),
    row_version = row_version + 1,
    updated_at = sqlc.arg(updated_at)
WHERE contact_id = sqlc.arg(contact_id)
  AND deleted_at IS NULL
  AND phone_e164 = sqlc.arg(expected_phone_e164)::text
  AND (telecom_blacklisted_at IS NULL OR telecom_blacklisted_at < sqlc.arg(blacklisted_at));

-- name: InsertMessageOutboxEvent :exec
INSERT INTO public.message_outbox (
    lane,
    outbox_id,
    reference_id,
    reference_at,
    event_key,
    available_at,
    created_at
) VALUES (
    sqlc.arg(lane),
    sqlc.arg(outbox_id),
    sqlc.arg(reference_id),
    sqlc.narg(reference_at)::timestamptz,
    sqlc.arg(event_key),
    sqlc.arg(available_at),
    sqlc.arg(created_at)
)
ON CONFLICT (lane, event_key) DO NOTHING;

-- name: ClaimMessageOutboxBatch :many
UPDATE public.message_outbox m
SET
    locked_until = sqlc.arg(locked_until),
    claim_token = sqlc.arg(claim_token),
    attempt_count = m.attempt_count + 1
FROM (
    SELECT mo.lane, mo.outbox_id
    FROM public.message_outbox mo
    WHERE mo.lane = sqlc.arg(target_lane)::text
      AND mo.published_at IS NULL
      AND mo.dead_at IS NULL
      AND mo.available_at <= sqlc.arg(now_ts)
      AND (mo.locked_until IS NULL OR mo.locked_until <= sqlc.arg(now_ts))
    ORDER BY mo.available_at ASC, mo.outbox_id ASC
    LIMIT @limit_count::int
    FOR UPDATE SKIP LOCKED
) picked
WHERE m.lane = picked.lane AND m.outbox_id = picked.outbox_id
RETURNING m.lane, m.outbox_id, m.reference_id, m.reference_at, m.attempt_count;

-- name: MarkMessageOutboxPublished :exec
UPDATE public.message_outbox
SET published_at = sqlc.arg(published_at), locked_until = NULL, claim_token = NULL
WHERE lane = sqlc.arg(lane) AND outbox_id = sqlc.arg(outbox_id) AND claim_token = sqlc.arg(claim_token);

-- name: GetCampaignAuditByOperationKey :one
SELECT resource_id, safe_details
FROM public.audit_logs
WHERE operation_key = sqlc.arg(operation_key)
LIMIT 1;
