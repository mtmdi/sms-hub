-- Organizational OTP gateway, client app, template, dispatch, and billing queries.
-- Plaintext OTP codes and rendered OTP bodies are NEVER persisted (SPEC-04C, BR-OTP-010).

-- name: CreateOTPClientApp :one
INSERT INTO public.otp_client_apps (
    business_id,
    client_app_id,
    app_key,
    api_key_hash,
    api_key_hash_key_id,
    scopes,
    rps_limit,
    phone_cooldown_seconds,
    phone_hourly_cap,
    phone_daily_cap,
    ambiguous_timeout_policy,
    is_active,
    created_at,
    updated_at
) VALUES (
    sqlc.narg(business_id)::uuid,
    sqlc.arg(client_app_id),
    sqlc.arg(app_key),
    sqlc.arg(api_key_hash),
    sqlc.arg(api_key_hash_key_id),
    sqlc.arg(scopes),
    sqlc.arg(rps_limit),
    sqlc.arg(phone_cooldown_seconds),
    sqlc.arg(phone_hourly_cap),
    sqlc.arg(phone_daily_cap),
    sqlc.arg(ambiguous_timeout_policy),
    sqlc.arg(is_active),
    sqlc.arg(created_at),
    sqlc.arg(updated_at)
)
RETURNING
    business_id,
    client_app_id,
    app_key,
    scopes,
    rps_limit,
    phone_cooldown_seconds,
    phone_hourly_cap,
    phone_daily_cap,
    ambiguous_timeout_policy,
    is_active,
    created_at,
    updated_at;

-- name: GetOTPClientAppByID :one
SELECT
    business_id,
    client_app_id,
    app_key,
    scopes,
    rps_limit,
    phone_cooldown_seconds,
    phone_hourly_cap,
    phone_daily_cap,
    ambiguous_timeout_policy,
    is_active,
    created_at,
    updated_at
FROM public.otp_client_apps
WHERE client_app_id = sqlc.arg(client_app_id)
LIMIT 1;

-- name: GetOTPClientAppByAPIKeyHash :one
SELECT
    business_id,
    client_app_id,
    app_key,
    scopes,
    rps_limit,
    phone_cooldown_seconds,
    phone_hourly_cap,
    phone_daily_cap,
    ambiguous_timeout_policy,
    is_active,
    created_at,
    updated_at
FROM public.otp_client_apps
WHERE api_key_hash = sqlc.arg(api_key_hash)
  AND api_key_hash_key_id = sqlc.arg(api_key_hash_key_id)
  AND is_active = TRUE
LIMIT 1;

-- name: ListOTPClientApps :many
SELECT
    business_id,
    client_app_id,
    app_key,
    scopes,
    rps_limit,
    phone_cooldown_seconds,
    phone_hourly_cap,
    phone_daily_cap,
    ambiguous_timeout_policy,
    is_active,
    created_at,
    updated_at
FROM public.otp_client_apps
WHERE (sqlc.narg(is_active)::boolean IS NULL OR is_active = sqlc.narg(is_active))
  AND (sqlc.narg(business_id)::uuid IS NULL OR business_id = sqlc.narg(business_id))
ORDER BY created_at DESC, client_app_id DESC
LIMIT sqlc.arg(limit_count);

-- name: UpdateOTPClientAppWithETag :one
UPDATE public.otp_client_apps
SET
    business_id=coalesce(sqlc.narg(business_id)::uuid,business_id),
    scopes = COALESCE(sqlc.narg(scopes), scopes),
    rps_limit = COALESCE(sqlc.narg(rps_limit), rps_limit),
    phone_cooldown_seconds = COALESCE(sqlc.narg(phone_cooldown_seconds), phone_cooldown_seconds),
    phone_hourly_cap = COALESCE(sqlc.narg(phone_hourly_cap), phone_hourly_cap),
    phone_daily_cap = COALESCE(sqlc.narg(phone_daily_cap), phone_daily_cap),
    ambiguous_timeout_policy = COALESCE(sqlc.narg(ambiguous_timeout_policy), ambiguous_timeout_policy),
    is_active = COALESCE(sqlc.narg(is_active), is_active),
    api_key_hash = COALESCE(sqlc.narg(api_key_hash), api_key_hash),
    api_key_hash_key_id = COALESCE(sqlc.narg(api_key_hash_key_id), api_key_hash_key_id),
    updated_at = sqlc.arg(new_updated_at)
WHERE client_app_id = sqlc.arg(client_app_id)
  AND updated_at = sqlc.arg(expected_updated_at)
RETURNING
    business_id,
    client_app_id,
    app_key,
    scopes,
    rps_limit,
    phone_cooldown_seconds,
    phone_hourly_cap,
    phone_daily_cap,
    ambiguous_timeout_policy,
    is_active,
    created_at,
    updated_at;

-- name: CreateOTPTemplate :one
INSERT INTO public.otp_templates (
    template_id,
    template_key,
    template_version,
    provider_id,
    line_id,
    line_type,
    provider_pattern_id,
    template_body,
    parameter_schema,
    approved_at,
    created_at
) VALUES (
    sqlc.arg(template_id),
    sqlc.arg(template_key),
    sqlc.arg(template_version),
    sqlc.arg(provider_id),
    sqlc.arg(line_id),
    'SERVICE_PATTERN',
    sqlc.arg(provider_pattern_id),
    sqlc.arg(template_body),
    sqlc.arg(parameter_schema),
    sqlc.arg(approved_at),
    sqlc.arg(created_at)
)
RETURNING
    template_id,
    template_key,
    template_version,
    provider_id,
    line_id,
    line_type,
    provider_pattern_id,
    template_body,
    parameter_schema,
    approved_at,
    retired_at,
    created_at;

-- name: GetActiveOTPTemplateByKeyAndProvider :one
SELECT
    template_id,
    template_key,
    template_version,
    provider_id,
    line_id,
    line_type,
    provider_pattern_id,
    template_body,
    parameter_schema,
    approved_at,
    retired_at,
    created_at
FROM public.otp_templates
WHERE template_key = sqlc.arg(template_key)
  AND provider_id = sqlc.arg(provider_id)
  AND line_type = 'SERVICE_PATTERN'
  AND approved_at IS NOT NULL
  AND retired_at IS NULL
ORDER BY template_version DESC
LIMIT 1;

-- name: ListOTPTemplates :many
SELECT
    template_id,
    template_key,
    template_version,
    provider_id,
    line_id,
    line_type,
    provider_pattern_id,
    template_body,
    parameter_schema,
    approved_at,
    retired_at,
    created_at
FROM public.otp_templates
ORDER BY template_key ASC, template_version DESC
LIMIT sqlc.arg(limit_count);

-- name: GetOTPDispatchKeyByIdempotency :one
SELECT
    dispatch_id,
    dispatch_created_at,
    client_app_id,
    idempotency_key,
    request_fingerprint,
    hash_key_id,
    idempotency_expires_at
FROM public.otp_dispatch_keys
WHERE client_app_id = sqlc.arg(client_app_id)
  AND idempotency_key = sqlc.arg(idempotency_key)
  AND hash_key_id = sqlc.arg(hash_key_id)
  AND idempotency_expires_at > sqlc.arg(now_time)
LIMIT 1;

-- name: InsertOTPDispatchKey :one
INSERT INTO public.otp_dispatch_keys (
    dispatch_id,
    dispatch_created_at,
    client_app_id,
    idempotency_key,
    request_fingerprint,
    hash_key_id,
    idempotency_expires_at
) VALUES (
    sqlc.arg(dispatch_id),
    sqlc.arg(dispatch_created_at),
    sqlc.arg(client_app_id),
    sqlc.arg(idempotency_key),
    sqlc.arg(request_fingerprint),
    sqlc.arg(hash_key_id),
    sqlc.arg(idempotency_expires_at)
)
RETURNING dispatch_id, dispatch_created_at;

-- name: InsertOTPDispatch :one
INSERT INTO public.otp_dispatches (
    created_at,
    dispatch_id,
    idempotency_key,
    client_app_id,
    phone_e164,
    template_id,
    purpose,
    primary_provider_id,
    secondary_provider_id,
    ambiguous_timeout_policy,
    status,
    expires_at
) VALUES (
    sqlc.arg(created_at),
    sqlc.arg(dispatch_id),
    sqlc.arg(idempotency_key),
    sqlc.arg(client_app_id),
    sqlc.arg(phone_e164),
    sqlc.arg(template_id),
    sqlc.arg(purpose),
    sqlc.arg(primary_provider_id),
    sqlc.arg(secondary_provider_id),
    sqlc.arg(ambiguous_timeout_policy),
    sqlc.arg(status),
    sqlc.arg(expires_at)
)
RETURNING
    created_at,
    dispatch_id,
    client_app_id,
    phone_e164,
    template_id,
    purpose,
    primary_provider_id,
    secondary_provider_id,
    final_provider_id,
    provider_message_id,
    ambiguous_timeout_policy,
    failover_triggered,
    ambiguous_duplicate_risk,
    status,
    latency_ms,
    expires_at,
    row_version,
    updated_at;

-- name: GetOTPDispatchByIDAndApp :one
SELECT
    created_at,
    dispatch_id,
    client_app_id,
    phone_e164,
    template_id,
    purpose,
    primary_provider_id,
    secondary_provider_id,
    final_provider_id,
    provider_message_id,
    ambiguous_timeout_policy,
    failover_triggered,
    ambiguous_duplicate_risk,
    status,
    latency_ms,
    expires_at,
    row_version,
    updated_at
FROM public.otp_dispatches
WHERE created_at = sqlc.arg(created_at)
  AND dispatch_id = sqlc.arg(dispatch_id)
  AND client_app_id = sqlc.arg(client_app_id)
LIMIT 1;

-- name: UpdateOTPDispatchOutcome :one
UPDATE public.otp_dispatches
SET
    final_provider_id = sqlc.arg(final_provider_id),
    provider_message_id = sqlc.arg(provider_message_id),
    failover_triggered = sqlc.arg(failover_triggered),
    ambiguous_duplicate_risk = sqlc.arg(ambiguous_duplicate_risk),
    status = sqlc.arg(status),
    latency_ms = sqlc.arg(latency_ms),
    row_version = row_version + 1,
    updated_at = sqlc.arg(updated_at)
WHERE created_at = sqlc.arg(created_at)
  AND dispatch_id = sqlc.arg(dispatch_id)
RETURNING
    created_at,
    dispatch_id,
    status,
    final_provider_id,
    provider_message_id,
    failover_triggered,
    ambiguous_duplicate_risk,
    latency_ms,
    updated_at;

-- name: InsertSMSDispatchAttempt :one
INSERT INTO public.sms_dispatch_attempts (
    attempt_id,
    traffic_type,
    otp_dispatch_id,
    otp_dispatch_created_at,
    client_app_id,
    attempt_no,
    provider_id,
    line_id,
    line_type,
    otp_template_id,
    tariff_id,
    local_id,
    outcome,
    delivery_status,
    attempt_started_at,
    created_at,
    updated_at
) VALUES (
    sqlc.arg(attempt_id),
    'OTP',
    sqlc.arg(otp_dispatch_id),
    sqlc.arg(otp_dispatch_created_at),
    sqlc.arg(client_app_id),
    sqlc.arg(attempt_no),
    sqlc.arg(provider_id),
    sqlc.arg(line_id),
    'SERVICE_PATTERN',
    sqlc.arg(otp_template_id),
    sqlc.arg(tariff_id),
    sqlc.arg(local_id),
    'IN_FLIGHT',
    'DISPATCHING',
    sqlc.arg(attempt_started_at),
    sqlc.arg(created_at),
    sqlc.arg(updated_at)
)
RETURNING attempt_id, local_id, outcome, created_at;

-- name: UpdateSMSDispatchAttemptOutcome :one
UPDATE public.sms_dispatch_attempts
SET
    provider_message_id = sqlc.arg(provider_message_id),
    outcome = sqlc.arg(outcome),
    ambiguous_duplicate_risk = sqlc.arg(ambiguous_duplicate_risk),
    failure_code = sqlc.arg(failure_code),
    delivery_status = sqlc.arg(delivery_status),
    accepted_at = sqlc.arg(accepted_at),
    updated_at = sqlc.arg(updated_at)
WHERE attempt_id = sqlc.arg(attempt_id)
RETURNING attempt_id, outcome, delivery_status, ambiguous_duplicate_risk, updated_at;

-- name: InsertSMSCostLedgerEstimate :one
INSERT INTO public.sms_cost_ledger (
    created_at,
    ledger_entry_id,
    dedup_namespace,
    dedup_key,
    traffic_type,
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
    entry_type,
    delivery_status
) VALUES (
    sqlc.arg(created_at),
    sqlc.arg(ledger_entry_id),
    'BILLING',
    sqlc.arg(dedup_key),
    'OTP',
    sqlc.arg(client_app_id),
    sqlc.arg(reference_dispatch_id),
    sqlc.arg(attempt_id),
    sqlc.arg(provider_id),
    sqlc.arg(line_id),
    sqlc.arg(tariff_id),
    sqlc.arg(encoding),
    sqlc.arg(part_count),
    sqlc.arg(unit_tariff_irr),
    sqlc.arg(estimated_cost_irr),
    'ESTIMATE',
    sqlc.arg(delivery_status)
)
RETURNING created_at, ledger_entry_id, estimated_cost_irr;

-- name: InsertOTPDispatchOutbox :one
INSERT INTO public.message_outbox (
    lane,
    outbox_id,
    reference_id,
    reference_at,
    event_key,
    available_at,
    created_at
) VALUES (
    'OTP_DISPATCH',
    sqlc.arg(outbox_id),
    sqlc.arg(reference_id),
    sqlc.arg(reference_at),
    sqlc.arg(event_key),
    sqlc.arg(available_at),
    sqlc.arg(created_at)
)
RETURNING lane, outbox_id, created_at;

-- name: AdminDispatchHistory :many
SELECT jsonb_build_object('dispatch_id',d.dispatch_id,'client_app_id',d.client_app_id,
'business_id',a.business_id,'created_at',d.created_at,'status',d.status,
'masked_phone','+989***'||right(d.phone_e164,4),'provider_id',coalesce(d.final_provider_id,d.primary_provider_id),
'failover_triggered',d.failover_triggered,'part_count',cost.parts,
'estimated_cost_irr',cost.estimate,'actual_cost_irr',cost.actual)::jsonb AS body
FROM public.otp_dispatches d JOIN public.otp_client_apps a USING(client_app_id)
JOIN LATERAL (
 SELECT coalesce(sum(l.part_count) FILTER(WHERE l.entry_type='ESTIMATE'),0) parts,
 coalesce(sum(l.estimated_cost_irr) FILTER(WHERE l.entry_type='ESTIMATE'),0) estimate,
 CASE WHEN count(l.final_billed_cost_irr)>0 THEN sum(CASE WHEN l.entry_type='ESTIMATE' THEN l.estimated_cost_irr WHEN l.entry_type='REFUND' THEN -abs(l.billed_delta_irr) ELSE l.billed_delta_irr END) END actual
 FROM public.sms_cost_ledger l WHERE l.reference_dispatch_id=d.dispatch_id AND l.client_app_id=d.client_app_id
) cost ON true
WHERE (d.created_at,d.dispatch_id)<(@before_at::timestamptz,@before_id::uuid)
AND (sqlc.narg(app)::uuid IS NULL OR d.client_app_id=sqlc.narg(app))
AND (sqlc.narg(business)::uuid IS NULL OR a.business_id=sqlc.narg(business))
AND (@state::text='' OR d.status::text=sqlc.arg(state)::text)
ORDER BY d.created_at DESC,d.dispatch_id DESC LIMIT @page_size::int;
