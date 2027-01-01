-- SMS provider, sender line, and effective-dated tariff queries.

-- name: GetSMSProviderByID :one
SELECT
    provider_id,
    provider_code,
    account_key,
    account_line_type,
    credentials_ref,
    supports_deterministic_local_id_lookup,
    supports_signed_webhook,
    is_active,
    wallet_balance_irr,
    wallet_observed_at,
    low_balance_threshold_irr,
    created_at,
    updated_at
FROM public.sms_providers
WHERE provider_id = sqlc.arg(provider_id)
LIMIT 1;

-- name: ListActiveSMSProvidersByLineType :many
SELECT
    provider_id,
    provider_code,
    account_key,
    account_line_type,
    credentials_ref,
    supports_deterministic_local_id_lookup,
    supports_signed_webhook,
    is_active,
    wallet_balance_irr,
    wallet_observed_at,
    low_balance_threshold_irr,
    created_at,
    updated_at
FROM public.sms_providers
WHERE is_active = TRUE
  AND account_line_type = sqlc.arg(account_line_type)
ORDER BY created_at ASC;

-- name: UpdateProviderWalletBalance :one
UPDATE public.sms_providers
SET
    wallet_balance_irr = sqlc.arg(wallet_balance_irr),
    wallet_observed_at = sqlc.arg(wallet_observed_at),
    updated_at = sqlc.arg(updated_at)
WHERE provider_id = sqlc.arg(provider_id)
  AND (wallet_observed_at IS NULL OR wallet_observed_at <= sqlc.arg(wallet_observed_at))
RETURNING provider_id, wallet_balance_irr, wallet_observed_at, low_balance_threshold_irr;

-- name: GetSenderLineByID :one
SELECT
    line_id,
    provider_id,
    line_number,
    line_type,
    credentials_ref,
    sender_label,
    is_active,
    created_at,
    retired_at
FROM public.sms_sender_lines
WHERE line_id = sqlc.arg(line_id)
LIMIT 1;

-- name: ListActiveSenderLinesByProvider :many
SELECT
    line_id,
    provider_id,
    line_number,
    line_type,
    credentials_ref,
    sender_label,
    is_active,
    created_at,
    retired_at
FROM public.sms_sender_lines
WHERE provider_id = sqlc.arg(provider_id)
  AND is_active = TRUE
  AND retired_at IS NULL
ORDER BY created_at ASC;

-- name: GetEffectiveProviderTariff :one
SELECT
    tariff_id,
    provider_id,
    encoding,
    operator_code,
    phone_prefix,
    effective_from,
    effective_to,
    unit_tariff_irr,
    created_at
FROM public.provider_tariffs
WHERE provider_id = sqlc.arg(provider_id)
  AND encoding = sqlc.arg(encoding)
  AND effective_from <= sqlc.arg(at_time)
  AND (effective_to IS NULL OR effective_to > sqlc.arg(at_time))
  AND (phone_prefix = '' OR sqlc.arg(normalized_digits)::text LIKE phone_prefix || '%')
ORDER BY char_length(phone_prefix) DESC, effective_from DESC
LIMIT 1;

-- name: ListSMSProvidersFiltered :many
SELECT
    provider_id,
    provider_code,
    account_key,
    account_line_type,
    supports_deterministic_local_id_lookup,
    supports_signed_webhook,
    is_active,
    wallet_balance_irr,
    wallet_observed_at,
    low_balance_threshold_irr,
    created_at,
    updated_at
FROM public.sms_providers
WHERE (sqlc.narg(account_line_type)::sms_line_type IS NULL OR account_line_type = sqlc.narg(account_line_type)::sms_line_type)
  AND (sqlc.narg(is_active)::boolean IS NULL OR is_active = sqlc.narg(is_active)::boolean)
  AND (@after_code::text = '' OR (provider_code, account_key, provider_id) > (@after_code::text, @after_key::text, @after_id::uuid))
ORDER BY provider_code ASC, account_key ASC, provider_id ASC
LIMIT @page_size::int;

-- name: ListAllSenderLinesByProvider :many
SELECT
    line_id,
    provider_id,
    line_number,
    line_type,
    sender_label,
    is_active,
    created_at,
    retired_at
FROM public.sms_sender_lines
WHERE provider_id = sqlc.arg(provider_id)
  AND retired_at IS NULL
ORDER BY created_at ASC, line_id ASC;

-- name: GetSMSProviderByCodeAndKey :one
SELECT
    provider_id,
    provider_code,
    account_key,
    account_line_type,
    credentials_ref,
    supports_deterministic_local_id_lookup,
    supports_signed_webhook,
    is_active,
    wallet_balance_irr,
    wallet_observed_at,
    low_balance_threshold_irr,
    created_at,
    updated_at
FROM public.sms_providers
WHERE provider_code = sqlc.arg(provider_code)
  AND account_key = sqlc.arg(account_key)
LIMIT 1;

-- name: GetDefaultPromotionalProviderAndLine :one
SELECT
    p.provider_id,
    p.provider_code,
    p.account_key,
    p.credentials_ref,
    l.line_id,
    l.line_number,
    l.line_type
FROM public.sms_providers p
JOIN public.sms_sender_lines l ON l.provider_id = p.provider_id
WHERE p.is_active = TRUE
  AND p.account_line_type = 'PROMOTIONAL'
  AND l.is_active = TRUE
  AND l.retired_at IS NULL
  AND l.line_type = 'PROMOTIONAL'
ORDER BY p.created_at ASC, l.created_at ASC
LIMIT 1;

-- name: CloseOpenTariffWindow :exec
UPDATE public.provider_tariffs
SET effective_to = sqlc.arg(new_effective_from)
WHERE provider_id = sqlc.arg(provider_id)
  AND encoding = sqlc.arg(encoding)
  AND operator_code = sqlc.arg(operator_code)
  AND phone_prefix = sqlc.arg(phone_prefix)
  AND effective_to IS NULL
  AND effective_from < sqlc.arg(new_effective_from);

-- name: InsertProviderTariff :one
INSERT INTO public.provider_tariffs (
    tariff_id,
    provider_id,
    encoding,
    operator_code,
    phone_prefix,
    effective_from,
    effective_to,
    unit_tariff_irr,
    created_at
) VALUES (
    sqlc.arg(tariff_id),
    sqlc.arg(provider_id),
    sqlc.arg(encoding),
    sqlc.arg(operator_code),
    sqlc.arg(phone_prefix),
    sqlc.arg(effective_from),
    sqlc.arg(effective_to),
    sqlc.arg(unit_tariff_irr),
    sqlc.arg(created_at)
)
RETURNING
    tariff_id,
    provider_id,
    encoding,
    operator_code,
    phone_prefix,
    effective_from,
    effective_to,
    unit_tariff_irr,
    created_at;

-- name: AggregateCostReport :one
WITH scoped AS (SELECT l.* FROM public.sms_cost_ledger l
WHERE l.created_at >= sqlc.arg(from_ts)
  AND l.created_at < sqlc.arg(to_ts)
  AND (sqlc.narg(traffic_type)::traffic_type IS NULL OR traffic_type = sqlc.narg(traffic_type)::traffic_type)
  AND (sqlc.narg(campaign_id)::uuid IS NULL OR l.campaign_id = sqlc.narg(campaign_id)::uuid)
  AND (sqlc.narg(client_app_id)::uuid IS NULL OR l.client_app_id = sqlc.narg(client_app_id)::uuid)
  AND (sqlc.narg(provider_id)::uuid IS NULL OR l.provider_id = sqlc.narg(provider_id)::uuid)
  AND (sqlc.narg(business_id)::uuid IS NULL
   OR l.campaign_id IN (SELECT c.campaign_id FROM public.campaigns c WHERE c.business_id=sqlc.narg(business_id))
   OR l.client_app_id IN (SELECT a.client_app_id FROM public.otp_client_apps a WHERE a.business_id=sqlc.narg(business_id))))
SELECT
    (SELECT coalesce(jsonb_agg(to_jsonb(days) ORDER BY days.day),'[]')::jsonb FROM (
       SELECT (created_at AT TIME ZONE 'Asia/Tehran')::date AS day,
         coalesce(sum(part_count) FILTER (WHERE entry_type='ESTIMATE'),0)::bigint AS parts,
         sum(CASE WHEN entry_type='ESTIMATE' THEN estimated_cost_irr WHEN entry_type='REFUND' THEN -abs(billed_delta_irr) ELSE billed_delta_irr END)::bigint AS cost_irr
       FROM scoped GROUP BY 1) days)::jsonb AS daily,
    coalesce(sum(CASE WHEN entry_type='ESTIMATE' THEN part_count ELSE 0 END) FILTER(WHERE encoding='GSM7'),0)::bigint AS gsm7_parts,
    coalesce(sum(CASE WHEN entry_type='ESTIMATE' THEN estimated_cost_irr WHEN entry_type='REFUND' THEN -abs(billed_delta_irr) ELSE billed_delta_irr END) FILTER(WHERE encoding='GSM7'),0)::bigint AS gsm7_cost_irr,
    coalesce(sum(CASE WHEN entry_type='ESTIMATE' THEN part_count ELSE 0 END) FILTER(WHERE encoding='UCS2'),0)::bigint AS ucs2_parts,
    coalesce(sum(CASE WHEN entry_type='ESTIMATE' THEN estimated_cost_irr WHEN entry_type='REFUND' THEN -abs(billed_delta_irr) ELSE billed_delta_irr END) FILTER(WHERE encoding='UCS2'),0)::bigint AS ucs2_cost_irr,
    COALESCE(SUM(estimated_cost_irr) FILTER (WHERE entry_type = 'ESTIMATE'), 0)::bigint AS estimated_cost_irr,
    COALESCE(SUM(billed_delta_irr) FILTER (WHERE entry_type = 'RECONCILIATION_ADJUSTMENT'), 0)::bigint AS reconciled_billed_cost_irr,
    COALESCE(SUM(ABS(billed_delta_irr)) FILTER (WHERE entry_type = 'REFUND'), 0)::bigint AS refunded_cost_irr,
    COALESCE(SUM(part_count) FILTER (WHERE entry_type = 'ESTIMATE'), 0)::bigint AS total_parts,
    COUNT(*)::bigint AS ledger_entry_count
FROM scoped;
