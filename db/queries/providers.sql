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
