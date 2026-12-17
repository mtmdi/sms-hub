SET LOCAL search_path = public, pg_catalog;
SET LOCAL TIME ZONE 'UTC';

CREATE EXTENSION IF NOT EXISTS pgcrypto;
CREATE EXTENSION IF NOT EXISTS pg_trgm;
CREATE EXTENSION IF NOT EXISTS btree_gin;
CREATE EXTENSION IF NOT EXISTS btree_gist;

CREATE DOMAIN phone_e164_t AS TEXT COLLATE "C" CHECK (VALUE ~ '^[+]989[0-9]{9}$');
CREATE TYPE contact_gender AS ENUM ('MALE', 'FEMALE', 'OTHER', 'UNKNOWN');
CREATE TYPE contact_source AS ENUM ('MANUAL', 'CSV_IMPORT', 'IMAGE_OCR', 'API');
CREATE TYPE attribute_type AS ENUM ('STRING', 'NUMBER', 'BOOLEAN', 'DATE', 'ENUM', 'STRING_ARRAY');
CREATE TYPE campaign_status AS ENUM ('DRAFT', 'SCHEDULED', 'PREPARING_SNAPSHOT', 'READY_FOR_APPROVAL', 'RUNNING', 'PAUSED', 'COMPLETED', 'CANCELLED', 'FAILED');
CREATE TYPE sms_delivery_status AS ENUM ('QUEUED', 'DISPATCHING', 'ACCEPTED_BY_PROVIDER', 'DELIVERED', 'FAILED_BLACKLIST', 'FAILED_INVALID_NUMBER', 'FAILED_OPERATOR', 'FAILED_PROVIDER', 'EXPIRED');
CREATE TYPE otp_dispatch_status AS ENUM ('QUEUED', 'DISPATCHING', 'FAILOVER_ATTEMPTING', 'AMBIGUOUS_PENDING_DLR', 'ACCEPTED_BY_PROVIDER', 'FAILED', 'EXPIRED');
CREATE TYPE sms_line_type AS ENUM ('PROMOTIONAL', 'SERVICE_PATTERN');
CREATE TYPE traffic_type AS ENUM ('CAMPAIGN', 'OTP');
CREATE TYPE sms_encoding AS ENUM ('GSM7', 'UCS2');
CREATE TYPE otp_timeout_policy AS ENUM ('FAILOVER_ON_AMBIGUOUS_TIMEOUT', 'HOLD_ON_AMBIGUOUS_TIMEOUT');
CREATE TYPE sms_attempt_outcome AS ENUM ('IN_FLIGHT', 'NOT_ACCEPTED', 'AMBIGUOUS', 'ACCEPTED');
CREATE TYPE cost_entry_type AS ENUM ('ESTIMATE', 'RECONCILIATION_ADJUSTMENT', 'REFUND');
CREATE TYPE ocr_batch_status AS ENUM ('UPLOADED', 'PREPROCESSING', 'EXTRACTING', 'READY_FOR_REVIEW', 'COMMITTING', 'COMPLETED', 'FAILED', 'CANCELLED');
CREATE TYPE ocr_merge_policy AS ENUM ('SKIP_EXISTING', 'FILL_EMPTY_ONLY', 'OVERWRITE_WITH_NEW');
CREATE TYPE ocr_row_classification AS ENUM ('NEW', 'IN_BATCH_DUPLICATE', 'EXACT_DUPLICATE', 'CONFLICT_UPDATE', 'INVALID');

-- The application enforces cross-table policy, consent ordering, and state transitions
-- in transactions. The database enforces row shape and relational integrity.
CREATE FUNCTION distinct_nonnull_text(values_to_check text[]) RETURNS boolean
LANGUAGE sql IMMUTABLE STRICT PARALLEL SAFE
SET search_path = pg_catalog
AS $$
    SELECT cardinality(values_to_check) = count(DISTINCT value)
    FROM unnest(values_to_check) AS inputs(value);
$$;

CREATE FUNCTION jsonb_distinct_strings(values_to_check jsonb) RETURNS boolean
LANGUAGE sql IMMUTABLE STRICT PARALLEL SAFE
SET search_path = pg_catalog
AS $$
    SELECT CASE WHEN jsonb_typeof(values_to_check) = 'array'
        THEN (SELECT count(*) > 0 AND count(*) = count(DISTINCT option)
                     AND bool_and(jsonb_typeof(option) = 'string')
              FROM jsonb_array_elements(values_to_check) AS options(option))
        ELSE false END;
$$;

CREATE FUNCTION jsonb_confidence_object(values_to_check jsonb) RETURNS boolean
LANGUAGE sql IMMUTABLE STRICT PARALLEL SAFE
SET search_path = pg_catalog
AS $$
    SELECT CASE WHEN jsonb_typeof(values_to_check) = 'object'
        THEN NOT EXISTS (
            SELECT FROM jsonb_each(values_to_check)
            WHERE CASE WHEN jsonb_typeof(value) = 'number'
                THEN value::numeric NOT BETWEEN 0 AND 1
                ELSE true END
        ) ELSE false END;
$$;

CREATE TABLE iran_provinces (
    province_id SMALLINT NOT NULL PRIMARY KEY CHECK (province_id > 0),
    province_code VARCHAR(16) NOT NULL CHECK (province_code ~ '^[A-Za-z0-9_-]+$'),
    name_fa VARCHAR(120) NOT NULL CHECK (btrim(name_fa) <> ''),
    is_active BOOLEAN DEFAULT true NOT NULL,
    reference_version TEXT NOT NULL CHECK (btrim(reference_version) <> '')
);

CREATE TABLE iran_cities (
    city_id INTEGER NOT NULL PRIMARY KEY CHECK (city_id > 0),
    province_id SMALLINT NOT NULL,
    city_code VARCHAR(16) NOT NULL CHECK (city_code ~ '^[A-Za-z0-9_-]+$'),
    name_fa VARCHAR(120) NOT NULL CHECK (btrim(name_fa) <> ''),
    aliases_fa TEXT[] DEFAULT '{}' NOT NULL,
    is_active BOOLEAN DEFAULT true NOT NULL,
    reference_version TEXT NOT NULL CHECK (btrim(reference_version) <> ''),
    CHECK (distinct_nonnull_text(aliases_fa))
);

CREATE TABLE contacts (
    contact_id UUID NOT NULL PRIMARY KEY,
    phone_e164 phone_e164_t NOT NULL,
    first_name VARCHAR(100) CHECK (btrim(first_name) <> ''),
    last_name VARCHAR(100) CHECK (btrim(last_name) <> ''),
    gender contact_gender DEFAULT 'UNKNOWN' NOT NULL,
    birth_date DATE,
    birth_year SMALLINT,
    age_recorded_at TIMESTAMPTZ,
    province_id SMALLINT,
    city_id INTEGER,
    opt_out_marketing BOOLEAN DEFAULT false NOT NULL,
    opt_out_at TIMESTAMPTZ,
    telecom_blacklisted BOOLEAN DEFAULT false NOT NULL,
    telecom_blacklisted_at TIMESTAMPTZ,
    source_type contact_source NOT NULL,
    source_batch_id UUID,
    custom_attributes JSONB DEFAULT '{}'::jsonb NOT NULL CHECK (jsonb_typeof(custom_attributes) = 'object'),
    row_version BIGINT DEFAULT 1 NOT NULL CHECK (row_version > 0),
    created_at TIMESTAMPTZ DEFAULT now() NOT NULL,
    updated_at TIMESTAMPTZ DEFAULT now() NOT NULL CHECK (updated_at >= created_at),
    deleted_at TIMESTAMPTZ CHECK (deleted_at >= created_at),
    CHECK (birth_date <= (now() AT TIME ZONE 'Asia/Tehran')::date),
    CHECK (source_type <> 'IMAGE_OCR' OR source_batch_id IS NOT NULL),
    CHECK (birth_year BETWEEN 1 AND 9999),
    CHECK (birth_year = extract(YEAR FROM birth_date)),
    CHECK (age_recorded_at IS NULL OR birth_year IS NOT NULL AND birth_date IS NULL)
);

CREATE TABLE custom_attribute_definitions (
    attribute_key VARCHAR(64) NOT NULL PRIMARY KEY CHECK (attribute_key ~ '^[a-z][a-z0-9_]{0,63}$'),
    display_label_fa VARCHAR(120) NOT NULL CHECK (btrim(display_label_fa) <> ''),
    data_type attribute_type NOT NULL,
    enum_options JSONB,
    is_filterable BOOLEAN DEFAULT false NOT NULL,
    is_active BOOLEAN DEFAULT true NOT NULL,
    definition_version INTEGER DEFAULT 1 NOT NULL CHECK (definition_version > 0),
    created_at TIMESTAMPTZ DEFAULT now() NOT NULL,
    updated_at TIMESTAMPTZ DEFAULT now() NOT NULL CHECK (updated_at >= created_at),
    CHECK ((data_type = 'ENUM') = (enum_options IS NOT NULL)),
    CHECK (jsonb_distinct_strings(enum_options))
);

CREATE TABLE tags (
    tag_id UUID NOT NULL PRIMARY KEY,
    slug VARCHAR(64) NOT NULL CHECK (slug ~ '^[a-z0-9][a-z0-9_-]{0,63}$'),
    label_fa VARCHAR(120) NOT NULL CHECK (btrim(label_fa) <> ''),
    created_at TIMESTAMPTZ DEFAULT now() NOT NULL,
    deleted_at TIMESTAMPTZ CHECK (deleted_at >= created_at)
);

CREATE TABLE contact_tags (
    contact_id UUID NOT NULL,
    tag_id UUID NOT NULL,
    added_by UUID,
    created_at TIMESTAMPTZ DEFAULT now() NOT NULL
);

CREATE TABLE segments (
    segment_id UUID NOT NULL PRIMARY KEY,
    name VARCHAR(120) NOT NULL CHECK (btrim(name) <> ''),
    filter_ast JSONB NOT NULL CHECK (jsonb_typeof(filter_ast) = 'object'),
    ast_schema_version SMALLINT DEFAULT 1 NOT NULL,
    segment_version BIGINT DEFAULT 1 NOT NULL CHECK (segment_version > 0),
    last_preview_stats JSONB CHECK (jsonb_typeof(last_preview_stats) = 'object'),
    last_preview_at TIMESTAMPTZ,
    created_by UUID NOT NULL,
    created_at TIMESTAMPTZ DEFAULT now() NOT NULL,
    updated_at TIMESTAMPTZ DEFAULT now() NOT NULL CHECK (updated_at >= created_at),
    deleted_at TIMESTAMPTZ CHECK (deleted_at >= created_at),
    CHECK (ast_schema_version = 1),
    CHECK ((last_preview_stats IS NULL) = (last_preview_at IS NULL))
);

CREATE TABLE consent_audit_logs (
    consent_event_id UUID NOT NULL PRIMARY KEY,
    contact_id UUID NOT NULL,
    event_type TEXT NOT NULL,
    source TEXT NOT NULL,
    inbound_channel TEXT,
    keyword_normalized TEXT,
    provider_id UUID,
    raw_inbound_id VARCHAR(256),
    source_event_key BYTEA NOT NULL CHECK (octet_length(source_event_key) = 32),
    actor_user_id UUID,
    occurred_at TIMESTAMPTZ NOT NULL,
    recorded_at TIMESTAMPTZ DEFAULT now() NOT NULL,
    CHECK (event_type IN ('OPT_OUT','OPT_IN')),
    CHECK (source IN ('PROVIDER_SIGNAL','ADMIN','INTERNAL_API')),
    CHECK (source <> 'ADMIN' OR actor_user_id IS NOT NULL)
);

CREATE TABLE campaigns (
    campaign_id UUID NOT NULL PRIMARY KEY,
    segment_id UUID NOT NULL,
    segment_version BIGINT CHECK (segment_version > 0),
    filter_ast_snapshot JSONB CHECK (jsonb_typeof(filter_ast_snapshot) = 'object'),
    name VARCHAR(120) NOT NULL CHECK (btrim(name) <> ''),
    message_template TEXT NOT NULL CHECK (btrim(message_template) <> ''),
    opt_out_suffix TEXT NOT NULL CHECK (btrim(opt_out_suffix) <> ''),
    landing_url TEXT,
    utm_config JSONB DEFAULT '{}'::jsonb NOT NULL CHECK (jsonb_typeof(utm_config) = 'object'),
    provider_id UUID,
    line_id UUID,
    line_type sms_line_type DEFAULT 'PROMOTIONAL' NOT NULL,
    quiet_start_local TIME DEFAULT '22:00:00' NOT NULL,
    quiet_end_local TIME DEFAULT '08:00:00' NOT NULL,
    timezone TEXT DEFAULT 'Asia/Tehran' NOT NULL,
    scheduled_at TIMESTAMPTZ,
    budget_cap_irr BIGINT NOT NULL CHECK (budget_cap_irr >= 0),
    exclude_known_blacklisted BOOLEAN DEFAULT TRUE NOT NULL,
    override_frequency_cap BOOLEAN DEFAULT FALSE NOT NULL,
    override_reason TEXT,
    attach_opaque_click_token BOOLEAN DEFAULT FALSE NOT NULL,
    snapshot_revision INTEGER DEFAULT 0 NOT NULL CHECK (snapshot_revision >= 0),
    snapshot_at TIMESTAMPTZ,
    snapshot_recipient_count INTEGER CHECK (snapshot_recipient_count >= 0),
    snapshot_part_count BIGINT CHECK (snapshot_part_count >= 0),
    estimated_cost_irr BIGINT CHECK (estimated_cost_irr >= 0),
    approval_revision INTEGER,
    approval_mode TEXT,
    approved_by UUID,
    approved_at TIMESTAMPTZ,
    balance_at_approval_irr BIGINT,
    balance_observed_at TIMESTAMPTZ,
    budget_override_reason_code VARCHAR(64),
    projection_ready_at TIMESTAMPTZ,
    status campaign_status DEFAULT 'DRAFT' NOT NULL,
    pause_reason TEXT,
    next_run_at TIMESTAMPTZ,
    row_version BIGINT DEFAULT 1 NOT NULL CHECK (row_version > 0),
    created_by UUID NOT NULL,
    created_at TIMESTAMPTZ DEFAULT now() NOT NULL,
    updated_at TIMESTAMPTZ DEFAULT now() NOT NULL CHECK (updated_at >= created_at),
    deleted_at TIMESTAMPTZ,
    CHECK (quiet_start_local <> quiet_end_local),
    CHECK (timezone = 'Asia/Tehran'),
    CHECK ((filter_ast_snapshot IS NULL) = (segment_version IS NULL)),
    CHECK (status IN ('DRAFT','CANCELLED') OR scheduled_at IS NOT NULL),
    CHECK ((snapshot_at IS NULL) = (snapshot_recipient_count IS NULL)),
    CHECK ((snapshot_at IS NULL) = (snapshot_part_count IS NULL)),
    CHECK ((snapshot_at IS NULL) = (estimated_cost_irr IS NULL)),
    CHECK (approval_revision IS NULL OR approval_revision = snapshot_revision),
    CHECK ((approved_at IS NULL) = (approval_revision IS NULL)),
    CHECK ((approved_at IS NULL) = (approval_mode IS NULL)),
    CHECK ((approved_at IS NULL) = (approved_by IS NULL)),
    CHECK (approved_at IS NULL OR snapshot_at IS NOT NULL AND approved_at >= snapshot_at),
    CHECK (approval_mode IN ('STANDARD','WITH_OVERRIDE')),
    CHECK ((balance_at_approval_irr IS NULL) = (balance_observed_at IS NULL)),
    CHECK (budget_override_reason_code IS NULL OR approval_mode IS NOT DISTINCT FROM 'WITH_OVERRIDE'),
    CHECK ((status = 'PAUSED') = (pause_reason IS NOT NULL)),
    CHECK (pause_reason IN ('QUIET_HOURS','MANUAL','OPERATIONAL')),
    CHECK (deleted_at IS NULL OR status IN ('DRAFT','COMPLETED','FAILED','CANCELLED')),
    CHECK (NOT attach_opaque_click_token OR landing_url IS NOT NULL),
    CHECK (landing_url ~ '^https://' AND octet_length(landing_url) <= 2048)
);

CREATE TABLE campaign_recipients (
    campaign_recipient_id UUID NOT NULL PRIMARY KEY,
    campaign_id UUID NOT NULL,
    contact_id UUID NOT NULL,
    snapshot_revision INTEGER NOT NULL CHECK (snapshot_revision > 0),
    profile_snapshot JSONB NOT NULL CHECK (jsonb_typeof(profile_snapshot) = 'object'),
    phone_e164 phone_e164_t,
    rendered_text_ciphertext BYTEA,
    rendered_text_hash BYTEA NOT NULL CHECK (octet_length(rendered_text_hash) = 32),
    rendered_text_length INTEGER NOT NULL CHECK (rendered_text_length > 0),
    encoding sms_encoding NOT NULL,
    part_count INTEGER NOT NULL CHECK (part_count > 0),
    estimated_cost_irr BIGINT NOT NULL CHECK (estimated_cost_irr >= 0),
    estimated_tariff_id UUID NOT NULL,
    dispatch_status TEXT DEFAULT 'PENDING' NOT NULL,
    provider_message_id VARCHAR(160),
    dlr_status sms_delivery_status DEFAULT 'QUEUED' NOT NULL,
    dispatched_at TIMESTAMPTZ,
    next_attempt_at TIMESTAMPTZ,
    row_version BIGINT DEFAULT 1 NOT NULL CHECK (row_version > 0),
    created_at TIMESTAMPTZ DEFAULT now() NOT NULL,
    updated_at TIMESTAMPTZ DEFAULT now() NOT NULL CHECK (updated_at >= created_at),
    CHECK (dispatch_status IN ('PENDING','CLAIMED','RETRYABLE','ACCEPTED','SUPPRESSED','CANCELLED','FAILED')),
    CHECK (dispatch_status NOT IN ('PENDING','CLAIMED','RETRYABLE') OR num_nonnulls(phone_e164, rendered_text_ciphertext) = 2),
    CHECK (next_attempt_at IS NULL OR dispatch_status IN ('PENDING','RETRYABLE'))
);

CREATE TABLE first_party_tracking_domains (
    host VARCHAR(253) COLLATE "C" NOT NULL PRIMARY KEY,
    is_active BOOLEAN DEFAULT FALSE NOT NULL,
    updated_at TIMESTAMPTZ DEFAULT now() NOT NULL,
    CHECK (host ~ '^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?([.][a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?)*$')
);

CREATE TABLE short_links (
    short_code VARCHAR(8) COLLATE "C" NOT NULL PRIMARY KEY,
    campaign_id UUID,
    campaign_recipient_id UUID,
    contact_id UUID,
    destination_url TEXT,
    utm_params JSONB DEFAULT '{}'::jsonb NOT NULL CHECK (jsonb_typeof(utm_params) = 'object'),
    opaque_click_token VARCHAR(32) COLLATE "C",
    projection_revision BIGINT DEFAULT 1 NOT NULL CHECK (projection_revision > 0),
    created_at TIMESTAMPTZ DEFAULT now() NOT NULL,
    activated_at TIMESTAMPTZ,
    expires_at TIMESTAMPTZ,
    revoked_at TIMESTAMPTZ,
    redacted_at TIMESTAMPTZ,
    CHECK (short_code ~ '^[0-9A-Za-z]{6,8}$'),
    CHECK (destination_url ~ '^https://' AND octet_length(destination_url) <= 2048),
    CHECK (utm_params - ARRAY['utm_source','utm_medium','utm_campaign','utm_content'] = '{}'::jsonb)
);

CREATE TABLE click_events (
    clicked_at TIMESTAMPTZ NOT NULL,
    event_id UUID NOT NULL,
    dedup_namespace TEXT DEFAULT 'CLICK' NOT NULL,
    dedup_key BYTEA NOT NULL CHECK (octet_length(dedup_key) = 32),
    short_code VARCHAR(8) COLLATE "C" NOT NULL,
    campaign_id UUID NOT NULL,
    campaign_recipient_id UUID NOT NULL,
    contact_id UUID NOT NULL,
    client_ip_hash BYTEA CHECK (octet_length(client_ip_hash) = 32),
    user_agent VARCHAR(256),
    http_method VARCHAR(16) NOT NULL,
    device_family VARCHAR(32),
    os_family VARCHAR(32),
    is_suspected_bot BOOLEAN NOT NULL,
    bot_reason VARCHAR(64),
    delta_from_dispatch_sec NUMERIC(14,3),
    matomo_forwarded_at TIMESTAMPTZ,
    ingested_at TIMESTAMPTZ DEFAULT now() NOT NULL,
    CHECK (dedup_namespace = 'CLICK'),
    CHECK (http_method ~ '^[A-Z][A-Z0-9_-]*$'),
    CHECK (http_method NOT IN ('HEAD','OPTIONS') OR is_suspected_bot),
    CHECK (bot_reason IS NULL OR is_suspected_bot),
    CHECK (matomo_forwarded_at >= clicked_at)
) PARTITION BY RANGE (clicked_at);

CREATE TABLE edge_short_links (
    short_code VARCHAR(8) COLLATE "C" NOT NULL PRIMARY KEY,
    destination_url TEXT NOT NULL,
    utm_params JSONB DEFAULT '{}'::jsonb NOT NULL CHECK (jsonb_typeof(utm_params) = 'object'),
    opaque_click_token VARCHAR(32) COLLATE "C",
    expires_at TIMESTAMPTZ,
    is_active BOOLEAN DEFAULT false NOT NULL,
    projection_revision BIGINT NOT NULL CHECK (projection_revision > 0),
    CHECK (short_code ~ '^[0-9A-Za-z]{6,8}$'),
    CHECK (destination_url ~ '^https://' AND octet_length(destination_url) <= 2048),
    CHECK (utm_params - ARRAY['utm_source','utm_medium','utm_campaign','utm_content'] = '{}'::jsonb)
);

CREATE TABLE sms_providers (
    provider_id UUID NOT NULL PRIMARY KEY,
    provider_code VARCHAR(32) NOT NULL,
    account_key VARCHAR(64) NOT NULL,
    account_line_type sms_line_type NOT NULL,
    credentials_ref TEXT NOT NULL,
    supports_deterministic_local_id_lookup BOOLEAN DEFAULT false NOT NULL,
    supports_signed_webhook BOOLEAN DEFAULT false NOT NULL,
    is_active BOOLEAN DEFAULT false NOT NULL,
    wallet_balance_irr BIGINT,
    wallet_observed_at TIMESTAMPTZ,
    low_balance_threshold_irr BIGINT NOT NULL CHECK (low_balance_threshold_irr >= 0),
    created_at TIMESTAMPTZ DEFAULT now() NOT NULL,
    updated_at TIMESTAMPTZ DEFAULT now() NOT NULL CHECK (updated_at >= created_at),
    CHECK (provider_code IN ('KAVENEGAR','MELIPAYAMAK','FARAZSMS_IPPANEL','SMS_IR','GHASEDAK')),
    CHECK (account_key ~ '^[A-Za-z0-9_-]+$'),
    CHECK ((wallet_balance_irr IS NULL) = (wallet_observed_at IS NULL))
);

CREATE TABLE sms_sender_lines (
    line_id UUID NOT NULL PRIMARY KEY,
    provider_id UUID NOT NULL,
    line_number VARCHAR(40) NOT NULL,
    line_type sms_line_type NOT NULL,
    credentials_ref TEXT,
    sender_label VARCHAR(80),
    is_active BOOLEAN DEFAULT false NOT NULL,
    created_at TIMESTAMPTZ DEFAULT now() NOT NULL,
    retired_at TIMESTAMPTZ,
    CHECK (retired_at IS NULL OR retired_at >= created_at AND NOT is_active)
);

CREATE TABLE provider_tariffs (
    tariff_id UUID NOT NULL PRIMARY KEY,
    provider_id UUID NOT NULL,
    encoding sms_encoding NOT NULL,
    operator_code VARCHAR(32) DEFAULT '*' NOT NULL,
    phone_prefix VARCHAR(12) DEFAULT '' NOT NULL,
    effective_from TIMESTAMPTZ NOT NULL,
    effective_to TIMESTAMPTZ,
    unit_tariff_irr BIGINT NOT NULL CHECK (unit_tariff_irr >= 0),
    created_at TIMESTAMPTZ DEFAULT now() NOT NULL,
    CHECK (operator_code ~ '^([A-Za-z0-9_-]+|[*])$'),
    CHECK (phone_prefix ~ '^[0-9]*$'),
    CHECK (effective_to > effective_from)
);

CREATE TABLE otp_client_apps (
    client_app_id UUID NOT NULL PRIMARY KEY,
    app_key VARCHAR(64) NOT NULL,
    api_key_hash BYTEA CHECK (octet_length(api_key_hash) = 32),
    api_key_hash_key_id VARCHAR(64),
    scopes TEXT[] DEFAULT '{otp:send}' NOT NULL,
    rps_limit INTEGER NOT NULL CHECK (rps_limit > 0),
    phone_cooldown_seconds INTEGER CHECK (phone_cooldown_seconds > 0),
    phone_hourly_cap INTEGER CHECK (phone_hourly_cap > 0),
    phone_daily_cap INTEGER CHECK (phone_daily_cap > 0),
    ambiguous_timeout_policy otp_timeout_policy DEFAULT 'FAILOVER_ON_AMBIGUOUS_TIMEOUT' NOT NULL,
    is_active BOOLEAN DEFAULT false NOT NULL,
    created_at TIMESTAMPTZ DEFAULT now() NOT NULL,
    updated_at TIMESTAMPTZ DEFAULT now() NOT NULL CHECK (updated_at >= created_at),
    CHECK (app_key ~ '^[a-z0-9][a-z0-9_-]*$'),
    CHECK ((api_key_hash IS NULL) = (api_key_hash_key_id IS NULL)),
    CHECK (NOT is_active OR api_key_hash IS NOT NULL),
    CHECK (scopes <@ ARRAY['otp:send']::text[] AND distinct_nonnull_text(scopes)),
    CHECK (phone_daily_cap >= phone_hourly_cap)
);

CREATE TABLE otp_templates (
    template_id UUID NOT NULL PRIMARY KEY,
    template_key VARCHAR(64) NOT NULL,
    template_version INTEGER NOT NULL CHECK (template_version > 0),
    provider_id UUID NOT NULL,
    line_id UUID NOT NULL,
    line_type sms_line_type DEFAULT 'SERVICE_PATTERN' NOT NULL,
    provider_pattern_id VARCHAR(160) NOT NULL CHECK (btrim(provider_pattern_id) <> ''),
    template_body TEXT NOT NULL,
    parameter_schema JSONB NOT NULL CHECK (jsonb_typeof(parameter_schema) = 'object'),
    approved_at TIMESTAMPTZ,
    retired_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ DEFAULT now() NOT NULL,
    CHECK (template_key ~ '^[A-Za-z0-9_-]+$'),
    CHECK (retired_at IS NULL OR approved_at IS NOT NULL AND retired_at >= approved_at)
);

CREATE TABLE otp_dispatch_keys (
    dispatch_id UUID NOT NULL PRIMARY KEY,
    dispatch_created_at TIMESTAMPTZ NOT NULL,
    client_app_id UUID NOT NULL,
    idempotency_key BYTEA CHECK (octet_length(idempotency_key) = 32),
    request_fingerprint BYTEA CHECK (octet_length(request_fingerprint) = 32),
    hash_key_id VARCHAR(64),
    idempotency_expires_at TIMESTAMPTZ NOT NULL,
    CHECK ((idempotency_key IS NULL) = (request_fingerprint IS NULL)),
    CHECK ((idempotency_key IS NULL) = (hash_key_id IS NULL)),
    CHECK (idempotency_expires_at > dispatch_created_at)
);

CREATE TABLE otp_dispatches (
    created_at TIMESTAMPTZ NOT NULL,
    dispatch_id UUID NOT NULL,
    idempotency_key BYTEA CHECK (octet_length(idempotency_key) = 32),
    client_app_id UUID NOT NULL,
    phone_e164 phone_e164_t NOT NULL,
    template_id UUID NOT NULL,
    purpose VARCHAR(64) NOT NULL,
    primary_provider_id UUID NOT NULL,
    secondary_provider_id UUID,
    final_provider_id UUID,
    provider_message_id VARCHAR(160),
    ambiguous_timeout_policy otp_timeout_policy NOT NULL,
    failover_triggered BOOLEAN DEFAULT false NOT NULL,
    ambiguous_duplicate_risk BOOLEAN DEFAULT false NOT NULL,
    status otp_dispatch_status DEFAULT 'QUEUED' NOT NULL,
    latency_ms INTEGER CHECK (latency_ms >= 0),
    expires_at TIMESTAMPTZ NOT NULL,
    row_version BIGINT DEFAULT 1 NOT NULL CHECK (row_version > 0),
    updated_at TIMESTAMPTZ DEFAULT now() NOT NULL CHECK (updated_at >= created_at),
    CHECK (purpose ~ '^[A-Za-z0-9_-]+$'),
    CHECK (expires_at > created_at)
) PARTITION BY RANGE (created_at);

CREATE TABLE sms_dispatch_attempts (
    attempt_id UUID NOT NULL PRIMARY KEY,
    traffic_type traffic_type NOT NULL,
    campaign_recipient_id UUID,
    campaign_id UUID,
    otp_dispatch_id UUID,
    otp_dispatch_created_at TIMESTAMPTZ,
    client_app_id UUID,
    reference_dispatch_id UUID GENERATED ALWAYS AS (COALESCE(otp_dispatch_id, campaign_recipient_id)) STORED NOT NULL,
    scope_id UUID GENERATED ALWAYS AS (COALESCE(client_app_id, campaign_id)) STORED NOT NULL,
    attempt_no SMALLINT NOT NULL CHECK (attempt_no > 0),
    provider_id UUID NOT NULL,
    line_id UUID NOT NULL,
    line_type sms_line_type NOT NULL,
    otp_template_id UUID,
    tariff_id UUID NOT NULL,
    local_id VARCHAR(100) NOT NULL,
    provider_message_id VARCHAR(160),
    outcome sms_attempt_outcome DEFAULT 'IN_FLIGHT' NOT NULL,
    ambiguous_duplicate_risk BOOLEAN DEFAULT false NOT NULL,
    failure_code VARCHAR(64),
    delivery_status sms_delivery_status DEFAULT 'QUEUED' NOT NULL,
    accepted_at TIMESTAMPTZ,
    next_dlr_poll_at TIMESTAMPTZ,
    dlr_poll_step SMALLINT DEFAULT 0 NOT NULL CHECK (dlr_poll_step >= 0),
    attempt_started_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ DEFAULT now() NOT NULL,
    updated_at TIMESTAMPTZ DEFAULT now() NOT NULL CHECK (updated_at >= created_at)
);

CREATE TABLE event_dedup_keys (
    namespace TEXT NOT NULL,
    dedup_key BYTEA NOT NULL CHECK (octet_length(dedup_key) = 32),
    event_at TIMESTAMPTZ NOT NULL,
    expires_at TIMESTAMPTZ NOT NULL,
    CHECK (namespace IN ('CLICK','DLR_CAMPAIGN','DLR_OTP','BILLING')),
    CHECK (expires_at >= event_at)
);

CREATE TABLE sms_dlr_events (
    received_at TIMESTAMPTZ NOT NULL,
    dlr_event_id UUID NOT NULL,
    traffic_type traffic_type NOT NULL,
    dedup_namespace TEXT NOT NULL,
    dedup_key BYTEA NOT NULL CHECK (octet_length(dedup_key) = 32),
    provider_id UUID NOT NULL,
    attempt_id UUID,
    local_id VARCHAR(100),
    provider_message_id VARCHAR(160),
    ingest_source TEXT NOT NULL,
    provider_event_id VARCHAR(160),
    provider_reported_at TIMESTAMPTZ,
    reported_status sms_delivery_status NOT NULL,
    provider_status_code VARCHAR(64),
    processing_status TEXT DEFAULT 'PENDING' NOT NULL,
    processed_at TIMESTAMPTZ,
    CHECK (num_nonnulls(attempt_id, local_id, provider_message_id) > 0),
    CHECK (ingest_source IN ('WEBHOOK','POLL')),
    CHECK (processing_status IN ('PENDING','APPLIED','QUARANTINED')),
    CHECK ((processing_status = 'PENDING') = (processed_at IS NULL))
) PARTITION BY RANGE (received_at);

CREATE TABLE sms_cost_ledger (
    created_at TIMESTAMPTZ NOT NULL,
    ledger_entry_id UUID NOT NULL,
    dedup_namespace TEXT DEFAULT 'BILLING' NOT NULL,
    dedup_key BYTEA NOT NULL CHECK (octet_length(dedup_key) = 32),
    traffic_type traffic_type NOT NULL,
    campaign_id UUID,
    client_app_id UUID,
    scope_id UUID GENERATED ALWAYS AS (COALESCE(client_app_id, campaign_id)) STORED NOT NULL,
    reference_dispatch_id UUID NOT NULL,
    attempt_id UUID NOT NULL,
    provider_id UUID NOT NULL,
    line_id UUID NOT NULL,
    tariff_id UUID NOT NULL,
    encoding sms_encoding NOT NULL,
    part_count INTEGER NOT NULL CHECK (part_count > 0),
    unit_tariff_irr BIGINT NOT NULL CHECK (unit_tariff_irr >= 0),
    estimated_cost_irr BIGINT NOT NULL CHECK (estimated_cost_irr >= 0),
    final_billed_cost_irr BIGINT,
    billed_delta_irr BIGINT DEFAULT 0 NOT NULL,
    entry_type cost_entry_type NOT NULL,
    provider_fact_ref VARCHAR(160),
    delivery_status sms_delivery_status NOT NULL,
    CHECK (dedup_namespace = 'BILLING')
) PARTITION BY RANGE (created_at);

CREATE TABLE message_outbox (
    lane TEXT NOT NULL,
    outbox_id UUID NOT NULL,
    reference_id UUID NOT NULL,
    reference_at TIMESTAMPTZ,
    event_key BYTEA NOT NULL CHECK (octet_length(event_key) = 32),
    available_at TIMESTAMPTZ DEFAULT now() NOT NULL,
    locked_until TIMESTAMPTZ,
    claim_token UUID,
    published_at TIMESTAMPTZ,
    dead_at TIMESTAMPTZ,
    attempt_count SMALLINT DEFAULT 0 NOT NULL CHECK (attempt_count >= 0),
    created_at TIMESTAMPTZ DEFAULT now() NOT NULL,
    CHECK ((locked_until IS NULL) = (claim_token IS NULL)),
    CHECK (num_nonnulls(published_at, dead_at) <= 1)
) PARTITION BY LIST (lane);

CREATE TABLE ocr_table_templates (
    template_id UUID NOT NULL PRIMARY KEY,
    template_key VARCHAR(64) NOT NULL,
    template_version INTEGER NOT NULL CHECK (template_version > 0),
    name_fa VARCHAR(120) NOT NULL CHECK (btrim(name_fa) <> ''),
    layout JSONB NOT NULL CHECK (jsonb_typeof(layout) = 'object'),
    field_mapping JSONB NOT NULL CHECK (jsonb_typeof(field_mapping) = 'object'),
    created_by UUID NOT NULL,
    created_at TIMESTAMPTZ DEFAULT now() NOT NULL,
    retired_at TIMESTAMPTZ,
    CHECK (template_key ~ '^[A-Za-z0-9_-]+$'),
    CHECK (retired_at >= created_at)
);

CREATE TABLE import_batches (
    import_batch_id UUID NOT NULL PRIMARY KEY,
    template_id UUID NOT NULL,
    status ocr_batch_status DEFAULT 'UPLOADED' NOT NULL,
    merge_policy ocr_merge_policy,
    source_image_count INTEGER DEFAULT 0 NOT NULL CHECK (source_image_count >= 0),
    staged_row_count INTEGER DEFAULT 0 NOT NULL CHECK (staged_row_count >= 0),
    approved_row_count INTEGER DEFAULT 0 NOT NULL,
    review_revision BIGINT DEFAULT 1 NOT NULL CHECK (review_revision > 0),
    approved_revision BIGINT,
    commit_key UUID,
    uploaded_by UUID NOT NULL,
    approved_by UUID,
    committed_by UUID,
    committed_at TIMESTAMPTZ,
    purged_at TIMESTAMPTZ,
    purge_status TEXT,
    failure_reason_code VARCHAR(64),
    created_at TIMESTAMPTZ DEFAULT now() NOT NULL,
    updated_at TIMESTAMPTZ DEFAULT now() NOT NULL CHECK (updated_at >= created_at),
    CHECK ((approved_by IS NULL) = (approved_revision IS NULL)),
    CHECK (approved_revision IS NULL OR approved_revision = review_revision),
    CHECK (approved_row_count <= staged_row_count),
    CHECK (status NOT IN ('COMMITTING','COMPLETED') OR num_nonnulls(approved_revision, merge_policy, commit_key) = 3),
    CHECK ((status = 'COMPLETED') = (committed_at IS NOT NULL)),
    CHECK ((committed_by IS NULL) = (committed_at IS NULL)),
    CHECK (committed_at >= created_at)
);

CREATE TABLE import_source_images (
    source_image_id UUID NOT NULL PRIMARY KEY,
    import_batch_id UUID NOT NULL,
    sha256 BYTEA NOT NULL CHECK (octet_length(sha256) = 32),
    duplicate_of_image_id UUID,
    object_key VARCHAR(512),
    object_version_id VARCHAR(256),
    derived_objects JSONB DEFAULT '[]'::jsonb NOT NULL CHECK (jsonb_typeof(derived_objects) = 'array'),
    content_type VARCHAR(64) NOT NULL,
    size_bytes BIGINT NOT NULL CHECK (size_bytes > 0),
    purge_after_at TIMESTAMPTZ,
    purged_at TIMESTAMPTZ,
    purge_error_code VARCHAR(64),
    created_at TIMESTAMPTZ DEFAULT now() NOT NULL,
    CHECK (duplicate_of_image_id IS DISTINCT FROM source_image_id),
    CHECK (purged_at IS NULL OR purge_after_at IS NOT NULL AND purged_at >= purge_after_at),
    CHECK (purged_at IS NULL OR object_key IS NULL AND object_version_id IS NULL AND derived_objects = '[]')
);

CREATE TABLE staged_contacts (
    staged_contact_id UUID NOT NULL PRIMARY KEY,
    import_batch_id UUID NOT NULL,
    source_image_id UUID NOT NULL,
    source_row_index INTEGER NOT NULL CHECK (source_row_index >= 0),
    source_regions JSONB DEFAULT '{}'::jsonb NOT NULL CHECK (jsonb_typeof(source_regions) = 'object'),
    raw_extracted_payload JSONB NOT NULL CHECK (jsonb_typeof(raw_extracted_payload) = 'object'),
    phone_e164 phone_e164_t,
    first_name VARCHAR(100) CHECK (btrim(first_name) <> ''),
    last_name VARCHAR(100) CHECK (btrim(last_name) <> ''),
    gender contact_gender,
    birth_date DATE,
    birth_year SMALLINT,
    age_recorded_at TIMESTAMPTZ,
    province_id SMALLINT,
    city_id INTEGER,
    custom_attributes JSONB DEFAULT '{}'::jsonb NOT NULL CHECK (jsonb_typeof(custom_attributes) = 'object'),
    field_confidence JSONB NOT NULL CHECK (jsonb_typeof(field_confidence) = 'object'),
    row_classification ocr_row_classification NOT NULL,
    validation_errors JSONB DEFAULT '[]'::jsonb NOT NULL CHECK (jsonb_typeof(validation_errors) = 'array'),
    matched_contact_id UUID,
    matched_contact_version BIGINT CHECK (matched_contact_version > 0),
    reviewer_edits JSONB DEFAULT '{}'::jsonb NOT NULL CHECK (jsonb_typeof(reviewer_edits) = 'object'),
    approval_decision TEXT DEFAULT 'PENDING' NOT NULL,
    reviewed_revision BIGINT,
    reviewed_by UUID,
    reviewed_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ DEFAULT now() NOT NULL,
    updated_at TIMESTAMPTZ DEFAULT now() NOT NULL CHECK (updated_at >= created_at),
    CHECK ((matched_contact_id IS NULL) = (matched_contact_version IS NULL)),
    CHECK (approval_decision IN ('PENDING','APPROVED','REJECTED')),
    CHECK (approval_decision = 'PENDING' OR num_nonnulls(reviewed_revision, reviewed_by, reviewed_at) = 3),
    CHECK (approval_decision <> 'APPROVED' OR phone_e164 IS NOT NULL AND row_classification <> 'INVALID'),
    CHECK (jsonb_confidence_object(field_confidence)),
    CHECK (birth_year BETWEEN 1 AND 9999),
    CHECK (birth_year = extract(YEAR FROM birth_date)),
    CHECK (age_recorded_at IS NULL OR birth_year IS NOT NULL AND birth_date IS NULL)
);

CREATE TABLE admin_users (
    admin_user_id UUID NOT NULL PRIMARY KEY,
    identity_issuer TEXT NOT NULL,
    identity_subject VARCHAR(256) NOT NULL,
    display_name VARCHAR(120),
    roles TEXT[] DEFAULT '{}' NOT NULL,
    is_active BOOLEAN DEFAULT false NOT NULL,
    created_at TIMESTAMPTZ DEFAULT now() NOT NULL,
    updated_at TIMESTAMPTZ DEFAULT now() NOT NULL CHECK (updated_at >= created_at),
    disabled_at TIMESTAMPTZ,
    CHECK (distinct_nonnull_text(roles)),
    CHECK (roles <@ ARRAY['PLATFORM_ADMIN','CAMPAIGN_MANAGER','ANALYST','CRM_OCR_OPERATOR']::text[]),
    CHECK (disabled_at IS NULL OR NOT is_active),
    CHECK (NOT is_active OR cardinality(roles) > 0)
);

CREATE TABLE audit_logs (
    audit_log_id UUID NOT NULL PRIMARY KEY,
    actor_user_id UUID,
    actor_service VARCHAR(64),
    action VARCHAR(80) NOT NULL,
    resource_type VARCHAR(64) NOT NULL,
    resource_id UUID,
    operation_key BYTEA NOT NULL CHECK (octet_length(operation_key) = 32),
    trace_id VARCHAR(64),
    outcome TEXT NOT NULL,
    safe_details JSONB DEFAULT '{}'::jsonb NOT NULL CHECK (jsonb_typeof(safe_details) = 'object'),
    created_at TIMESTAMPTZ DEFAULT now() NOT NULL,
    CHECK (outcome IN ('SUCCEEDED','REJECTED','FAILED'))
);

ALTER TABLE contact_tags ADD PRIMARY KEY (contact_id, tag_id);
ALTER TABLE click_events ADD PRIMARY KEY (clicked_at, event_id);
ALTER TABLE otp_dispatches ADD PRIMARY KEY (created_at, dispatch_id);
ALTER TABLE event_dedup_keys ADD PRIMARY KEY (namespace, dedup_key);
ALTER TABLE sms_dlr_events ADD PRIMARY KEY (received_at, dlr_event_id);
ALTER TABLE sms_cost_ledger ADD PRIMARY KEY (created_at, ledger_entry_id);
ALTER TABLE message_outbox ADD PRIMARY KEY (lane, outbox_id);

CREATE UNIQUE INDEX ux_iran_provinces_code ON iran_provinces (province_code);
CREATE UNIQUE INDEX ux_iran_cities_code ON iran_cities (city_code);
CREATE UNIQUE INDEX ux_iran_cities_province_city ON iran_cities (province_id, city_id);
CREATE INDEX ix_iran_cities_province_name ON iran_cities (province_id, name_fa) WHERE is_active;
CREATE UNIQUE INDEX ux_contacts_phone_e164 ON contacts (phone_e164);
CREATE INDEX ix_contacts_name_active ON contacts (last_name, first_name) WHERE deleted_at IS NULL;
CREATE INDEX ix_contacts_city_gender_active ON contacts (city_id, gender, contact_id) WHERE deleted_at IS NULL;
CREATE INDEX ix_contacts_province_active ON contacts (province_id, contact_id) WHERE deleted_at IS NULL;
CREATE INDEX ix_contacts_gender_active ON contacts (gender, contact_id) WHERE deleted_at IS NULL;
CREATE INDEX ix_contacts_birth_date_active ON contacts (birth_date) WHERE deleted_at IS NULL;
CREATE INDEX ix_contacts_birth_year_active ON contacts (birth_year) WHERE deleted_at IS NULL;
CREATE INDEX ix_contacts_suppression_active ON contacts (contact_id) WHERE deleted_at IS NULL AND (opt_out_marketing OR telecom_blacklisted);
CREATE INDEX ix_contacts_attrs_active ON contacts USING GIN (custom_attributes jsonb_ops) WHERE deleted_at IS NULL;
CREATE INDEX ix_contacts_source_batch ON contacts (source_batch_id) WHERE source_batch_id IS NOT NULL;
CREATE INDEX ix_custom_attribute_filterable ON custom_attribute_definitions (attribute_key) WHERE is_active AND is_filterable;
CREATE UNIQUE INDEX ux_tags_slug ON tags (slug);
CREATE INDEX ix_contact_tags_tag_contact ON contact_tags (tag_id, contact_id);
CREATE INDEX ix_segments_active ON segments (updated_at DESC, segment_id) WHERE deleted_at IS NULL;
CREATE UNIQUE INDEX ux_consent_audit_event_key ON consent_audit_logs (source_event_key);
CREATE INDEX ix_consent_audit_contact_time ON consent_audit_logs (contact_id, occurred_at DESC, consent_event_id DESC);
CREATE INDEX ix_campaigns_due ON campaigns (next_run_at, campaign_id) WHERE deleted_at IS NULL AND status IN ('SCHEDULED', 'PAUSED') AND next_run_at IS NOT NULL;
CREATE INDEX ix_campaigns_segment ON campaigns (segment_id, created_at DESC);
CREATE INDEX ix_campaigns_active_status ON campaigns (status, updated_at DESC) WHERE deleted_at IS NULL;
CREATE UNIQUE INDEX ux_campaign_recipients_contact ON campaign_recipients (campaign_id, contact_id);
CREATE UNIQUE INDEX ux_campaign_recipients_scope ON campaign_recipients (campaign_recipient_id, campaign_id, contact_id);
CREATE UNIQUE INDEX ux_campaign_recipients_campaign_scope ON campaign_recipients (campaign_recipient_id, campaign_id);
CREATE INDEX ix_campaign_recipients_pending ON campaign_recipients (campaign_id, next_attempt_at, campaign_recipient_id) WHERE dispatch_status IN ('PENDING','RETRYABLE');
CREATE INDEX ix_campaign_recipients_recent ON campaign_recipients (contact_id, dispatched_at DESC) WHERE dispatched_at IS NOT NULL;
CREATE UNIQUE INDEX ux_short_links_recipient ON short_links (campaign_recipient_id);
CREATE UNIQUE INDEX ux_short_links_attribution ON short_links (short_code, campaign_id, campaign_recipient_id, contact_id);
CREATE UNIQUE INDEX ux_short_links_token ON short_links (opaque_click_token) WHERE opaque_click_token IS NOT NULL;
CREATE INDEX ix_short_links_expiry ON short_links (expires_at, short_code) WHERE revoked_at IS NULL AND expires_at IS NOT NULL;
CREATE UNIQUE INDEX ux_click_events_ingest ON click_events (clicked_at, dedup_namespace, dedup_key);
CREATE INDEX ix_click_events_campaign_time ON click_events (campaign_id, clicked_at DESC);
CREATE INDEX ix_click_events_human_recipient ON click_events (campaign_id, contact_id, clicked_at) WHERE NOT is_suspected_bot;
CREATE INDEX ix_click_events_contact_time ON click_events (contact_id, clicked_at DESC);
CREATE INDEX ix_edge_short_links_expiry ON edge_short_links (expires_at) WHERE expires_at IS NOT NULL;
CREATE UNIQUE INDEX ux_sms_providers_account ON sms_providers (provider_code, account_key);
CREATE UNIQUE INDEX ux_sms_providers_line_type ON sms_providers (provider_id, account_line_type);
CREATE INDEX ix_sms_providers_low_balance ON sms_providers (account_line_type, wallet_observed_at) WHERE is_active AND wallet_balance_irr <= low_balance_threshold_irr;
CREATE UNIQUE INDEX ux_sms_sender_lines_scope ON sms_sender_lines (provider_id, line_id, line_type);
CREATE UNIQUE INDEX ux_sms_sender_lines_number ON sms_sender_lines (provider_id, line_number);
CREATE INDEX ix_sms_sender_lines_active ON sms_sender_lines (line_type, provider_id) WHERE is_active;
CREATE UNIQUE INDEX ux_provider_tariffs_provider_id ON provider_tariffs (tariff_id, provider_id);
CREATE UNIQUE INDEX ux_provider_tariffs_amount ON provider_tariffs (tariff_id, provider_id, encoding, unit_tariff_irr);
CREATE INDEX ix_provider_tariffs_lookup ON provider_tariffs (provider_id, encoding, operator_code, phone_prefix, effective_from DESC);
CREATE UNIQUE INDEX ux_otp_client_apps_app_key ON otp_client_apps (app_key);
CREATE UNIQUE INDEX ux_otp_client_apps_key_hash ON otp_client_apps (api_key_hash_key_id, api_key_hash) WHERE api_key_hash IS NOT NULL;
CREATE UNIQUE INDEX ux_otp_templates_mapping ON otp_templates (template_key, template_version, provider_id, line_id);
CREATE UNIQUE INDEX ux_otp_templates_route ON otp_templates (template_id, provider_id, line_id);
CREATE UNIQUE INDEX ux_otp_templates_provider ON otp_templates (template_id, provider_id);
CREATE INDEX ix_otp_templates_active ON otp_templates (template_key, template_version, provider_id) WHERE approved_at IS NOT NULL AND retired_at IS NULL;
CREATE UNIQUE INDEX ux_otp_dispatch_keys_scope ON otp_dispatch_keys (dispatch_id, dispatch_created_at, client_app_id);
CREATE UNIQUE INDEX ux_otp_dispatch_keys_active ON otp_dispatch_keys (client_app_id, idempotency_key) WHERE idempotency_key IS NOT NULL;
CREATE INDEX ix_otp_dispatch_keys_expiry ON otp_dispatch_keys (idempotency_expires_at) WHERE idempotency_key IS NOT NULL;
CREATE INDEX ix_otp_dispatches_app_time ON otp_dispatches (client_app_id, created_at DESC, dispatch_id);
CREATE INDEX ix_otp_dispatches_live ON otp_dispatches (expires_at, dispatch_id) WHERE status IN ('QUEUED','DISPATCHING','FAILOVER_ATTEMPTING','AMBIGUOUS_PENDING_DLR');
CREATE UNIQUE INDEX ux_sms_attempt_otp_no ON sms_dispatch_attempts (otp_dispatch_id, attempt_no) WHERE traffic_type = 'OTP';
CREATE UNIQUE INDEX ux_sms_attempt_otp_route ON sms_dispatch_attempts (otp_dispatch_id, provider_id) WHERE traffic_type = 'OTP';
CREATE UNIQUE INDEX ux_sms_attempt_campaign_no ON sms_dispatch_attempts (campaign_recipient_id, attempt_no) WHERE traffic_type = 'CAMPAIGN';
CREATE UNIQUE INDEX ux_sms_attempt_campaign_live ON sms_dispatch_attempts (campaign_recipient_id) WHERE traffic_type = 'CAMPAIGN' AND outcome IN ('IN_FLIGHT','AMBIGUOUS','ACCEPTED');
CREATE UNIQUE INDEX ux_sms_attempt_local_id ON sms_dispatch_attempts (provider_id, local_id);
CREATE UNIQUE INDEX ux_sms_attempt_vendor_id ON sms_dispatch_attempts (provider_id, provider_message_id) WHERE provider_message_id IS NOT NULL;
CREATE UNIQUE INDEX ux_sms_attempt_provider ON sms_dispatch_attempts (attempt_id, provider_id, traffic_type);
CREATE UNIQUE INDEX ux_sms_attempt_ledger_scope ON sms_dispatch_attempts (attempt_id, traffic_type, reference_dispatch_id, scope_id, provider_id, line_id, tariff_id);
CREATE INDEX ix_sms_attempt_dlr_due ON sms_dispatch_attempts (traffic_type, next_dlr_poll_at, attempt_id) WHERE next_dlr_poll_at IS NOT NULL;
CREATE UNIQUE INDEX ux_event_dedup_partition_ref ON event_dedup_keys (namespace, dedup_key, event_at);
CREATE INDEX ix_event_dedup_expiry ON event_dedup_keys (expires_at, namespace);
CREATE UNIQUE INDEX ux_sms_dlr_replay ON sms_dlr_events (received_at, dedup_namespace, dedup_key);
CREATE INDEX ix_sms_dlr_attempt_time ON sms_dlr_events (attempt_id, received_at DESC) WHERE attempt_id IS NOT NULL;
CREATE INDEX ix_sms_dlr_pending ON sms_dlr_events (traffic_type, received_at, dlr_event_id) WHERE processing_status = 'PENDING';
CREATE UNIQUE INDEX ux_sms_cost_replay ON sms_cost_ledger (created_at, dedup_namespace, dedup_key);
CREATE INDEX ix_sms_cost_attempt_time ON sms_cost_ledger (attempt_id, created_at DESC, ledger_entry_id DESC);
CREATE INDEX ix_sms_cost_campaign_time ON sms_cost_ledger (campaign_id, created_at DESC) WHERE campaign_id IS NOT NULL;
CREATE INDEX ix_sms_cost_app_time ON sms_cost_ledger (client_app_id, created_at DESC) WHERE client_app_id IS NOT NULL;
CREATE INDEX ix_sms_cost_provider_time ON sms_cost_ledger (provider_id, created_at DESC);
CREATE UNIQUE INDEX ux_message_outbox_event ON message_outbox (lane, event_key);
CREATE INDEX ix_message_outbox_available ON message_outbox (lane, available_at, outbox_id) WHERE published_at IS NULL AND dead_at IS NULL;
CREATE INDEX ix_message_outbox_retention ON message_outbox (lane, created_at) WHERE published_at IS NOT NULL OR dead_at IS NOT NULL;
CREATE UNIQUE INDEX ux_ocr_templates_version ON ocr_table_templates (template_key, template_version);
CREATE INDEX ix_ocr_templates_active ON ocr_table_templates (template_key, template_version DESC) WHERE retired_at IS NULL;
CREATE UNIQUE INDEX ux_import_batches_commit_key ON import_batches (commit_key) WHERE commit_key IS NOT NULL;
CREATE INDEX ix_import_batches_active ON import_batches (status, updated_at, import_batch_id) WHERE status IN ('UPLOADED','PREPROCESSING','EXTRACTING','READY_FOR_REVIEW','COMMITTING');
CREATE INDEX ix_import_batches_uploader ON import_batches (uploaded_by, created_at DESC);
CREATE UNIQUE INDEX ux_import_images_batch_hash ON import_source_images (import_batch_id, sha256);
CREATE UNIQUE INDEX ux_import_images_scope ON import_source_images (source_image_id, import_batch_id);
CREATE INDEX ix_import_images_hash ON import_source_images (sha256, created_at);
CREATE INDEX ix_import_images_purge ON import_source_images (purge_after_at, source_image_id) WHERE purged_at IS NULL AND purge_after_at IS NOT NULL;
CREATE UNIQUE INDEX ux_staged_contacts_image_row ON staged_contacts (source_image_id, source_row_index);
CREATE INDEX ix_staged_contacts_phone_batch ON staged_contacts (import_batch_id, phone_e164) WHERE phone_e164 IS NOT NULL;
CREATE INDEX ix_staged_contacts_review ON staged_contacts (import_batch_id, approval_decision, row_classification, staged_contact_id);
CREATE UNIQUE INDEX ux_admin_users_identity ON admin_users (identity_issuer, identity_subject);
CREATE INDEX ix_admin_users_active_roles ON admin_users USING GIN (roles) WHERE is_active;
CREATE UNIQUE INDEX ux_audit_logs_operation ON audit_logs (operation_key);
CREATE INDEX ix_audit_logs_resource_time ON audit_logs (resource_type, resource_id, created_at DESC);
CREATE INDEX ix_audit_logs_actor_time ON audit_logs (actor_user_id, created_at DESC) WHERE actor_user_id IS NOT NULL;
CREATE INDEX ix_audit_logs_retention ON audit_logs (created_at);

ALTER TABLE iran_cities ADD FOREIGN KEY (province_id) REFERENCES iran_provinces;
ALTER TABLE contacts ADD FOREIGN KEY (province_id) REFERENCES iran_provinces;
ALTER TABLE contact_tags ADD FOREIGN KEY (contact_id) REFERENCES contacts;
ALTER TABLE contact_tags ADD FOREIGN KEY (tag_id) REFERENCES tags;
ALTER TABLE contact_tags ADD FOREIGN KEY (added_by) REFERENCES admin_users;
ALTER TABLE segments ADD FOREIGN KEY (created_by) REFERENCES admin_users;
ALTER TABLE consent_audit_logs ADD FOREIGN KEY (contact_id) REFERENCES contacts;
ALTER TABLE consent_audit_logs ADD FOREIGN KEY (actor_user_id) REFERENCES admin_users;
ALTER TABLE campaigns ADD FOREIGN KEY (segment_id) REFERENCES segments;
ALTER TABLE campaigns ADD FOREIGN KEY (provider_id) REFERENCES sms_providers;
ALTER TABLE campaigns ADD FOREIGN KEY (approved_by) REFERENCES admin_users;
ALTER TABLE campaigns ADD FOREIGN KEY (created_by) REFERENCES admin_users;
ALTER TABLE campaign_recipients ADD FOREIGN KEY (campaign_id) REFERENCES campaigns;
ALTER TABLE campaign_recipients ADD FOREIGN KEY (contact_id) REFERENCES contacts;
ALTER TABLE campaign_recipients ADD FOREIGN KEY (estimated_tariff_id) REFERENCES provider_tariffs;
ALTER TABLE provider_tariffs ADD FOREIGN KEY (provider_id) REFERENCES sms_providers;
ALTER TABLE otp_dispatch_keys ADD FOREIGN KEY (client_app_id) REFERENCES otp_client_apps;
ALTER TABLE otp_dispatches ADD FOREIGN KEY (primary_provider_id) REFERENCES sms_providers;
ALTER TABLE otp_dispatches ADD FOREIGN KEY (secondary_provider_id) REFERENCES sms_providers;
ALTER TABLE otp_dispatches ADD FOREIGN KEY (final_provider_id) REFERENCES sms_providers;
ALTER TABLE sms_dlr_events ADD FOREIGN KEY (provider_id) REFERENCES sms_providers;
ALTER TABLE ocr_table_templates ADD FOREIGN KEY (created_by) REFERENCES admin_users;
ALTER TABLE import_batches ADD FOREIGN KEY (template_id) REFERENCES ocr_table_templates;
ALTER TABLE import_batches ADD FOREIGN KEY (uploaded_by) REFERENCES admin_users;
ALTER TABLE import_batches ADD FOREIGN KEY (approved_by) REFERENCES admin_users;
ALTER TABLE import_batches ADD FOREIGN KEY (committed_by) REFERENCES admin_users;
ALTER TABLE import_source_images ADD FOREIGN KEY (import_batch_id) REFERENCES import_batches;
ALTER TABLE import_source_images ADD FOREIGN KEY (duplicate_of_image_id) REFERENCES import_source_images;
ALTER TABLE staged_contacts ADD FOREIGN KEY (province_id) REFERENCES iran_provinces;
ALTER TABLE staged_contacts ADD FOREIGN KEY (matched_contact_id) REFERENCES contacts;
ALTER TABLE staged_contacts ADD FOREIGN KEY (reviewed_by) REFERENCES admin_users;
ALTER TABLE audit_logs ADD FOREIGN KEY (actor_user_id) REFERENCES admin_users;

ALTER TABLE contacts ADD CONSTRAINT fk_contacts_city FOREIGN KEY (province_id, city_id) REFERENCES iran_cities (province_id, city_id);
ALTER TABLE contacts ADD CONSTRAINT ck_contacts_city_scope CHECK (city_id IS NULL OR province_id IS NOT NULL);
ALTER TABLE contacts ADD CONSTRAINT ck_contacts_flags CHECK (opt_out_marketing = (opt_out_at IS NOT NULL) AND telecom_blacklisted = (telecom_blacklisted_at IS NOT NULL));
ALTER TABLE consent_audit_logs ADD CONSTRAINT fk_consent_inbound_provider
  FOREIGN KEY (provider_id) REFERENCES sms_providers (provider_id);
ALTER TABLE consent_audit_logs ADD CONSTRAINT ck_consent_inbound_keyword CHECK (
  (inbound_channel IS NULL AND keyword_normalized IS NULL AND provider_id IS NULL AND raw_inbound_id IS NULL)
  OR (inbound_channel IS NOT DISTINCT FROM 'INBOUND_KEYWORD'
      AND source = 'PROVIDER_SIGNAL' AND event_type = 'OPT_OUT'
      AND keyword_normalized IS NOT DISTINCT FROM 'لغو11'
      AND provider_id IS NOT NULL AND raw_inbound_id IS NOT NULL
      AND btrim(raw_inbound_id) <> '')
);
ALTER TABLE campaigns ADD CONSTRAINT ck_campaign_promo CHECK (line_type = 'PROMOTIONAL' AND ((line_id IS NULL) = (provider_id IS NULL)));
ALTER TABLE campaigns ADD CONSTRAINT fk_campaign_line FOREIGN KEY (provider_id, line_id, line_type) REFERENCES sms_sender_lines (provider_id, line_id, line_type);
ALTER TABLE campaigns ADD CONSTRAINT ck_campaign_frequency_override_reason CHECK (
  NOT override_frequency_cap OR (override_reason IS NOT NULL AND char_length(btrim(override_reason)) >= 10)
);
ALTER TABLE short_links ADD CONSTRAINT fk_short_links_recipient FOREIGN KEY (campaign_recipient_id, campaign_id, contact_id) REFERENCES campaign_recipients (campaign_recipient_id, campaign_id, contact_id);
ALTER TABLE short_links ADD CONSTRAINT ck_short_links_redaction CHECK (
  (redacted_at IS NULL AND campaign_id IS NOT NULL AND campaign_recipient_id IS NOT NULL AND contact_id IS NOT NULL AND destination_url IS NOT NULL)
  OR (redacted_at IS NOT NULL AND campaign_id IS NULL AND campaign_recipient_id IS NULL AND contact_id IS NULL
      AND destination_url IS NULL AND opaque_click_token IS NULL AND utm_params = '{}'::jsonb)
);
ALTER TABLE short_links ADD CONSTRAINT ck_short_links_opaque_click_token
  CHECK (opaque_click_token IS NULL OR opaque_click_token ~ '^[A-Za-z0-9_-]{32}$');
ALTER TABLE click_events ADD CONSTRAINT fk_click_events_link FOREIGN KEY (short_code, campaign_id, campaign_recipient_id, contact_id) REFERENCES short_links (short_code, campaign_id, campaign_recipient_id, contact_id);
ALTER TABLE click_events ADD CONSTRAINT fk_click_events_dedup FOREIGN KEY (dedup_namespace, dedup_key, clicked_at) REFERENCES event_dedup_keys (namespace, dedup_key, event_at);
ALTER TABLE edge_short_links ADD CONSTRAINT ck_edge_short_links_opaque_click_token
  CHECK (opaque_click_token IS NULL OR opaque_click_token ~ '^[A-Za-z0-9_-]{32}$');
ALTER TABLE sms_sender_lines ADD CONSTRAINT fk_sms_lines_account FOREIGN KEY (provider_id, line_type) REFERENCES sms_providers (provider_id, account_line_type);
ALTER TABLE provider_tariffs ADD CONSTRAINT ex_provider_tariffs_scope_period
EXCLUDE USING gist (provider_id WITH =, encoding WITH =, operator_code WITH =, phone_prefix WITH =, tstzrange(effective_from, effective_to, '[)') WITH &&);
ALTER TABLE otp_templates ADD CONSTRAINT ck_otp_templates_line CHECK (line_type = 'SERVICE_PATTERN');
ALTER TABLE otp_templates ADD CONSTRAINT fk_otp_templates_line FOREIGN KEY (provider_id, line_id, line_type) REFERENCES sms_sender_lines (provider_id, line_id, line_type);
ALTER TABLE otp_dispatches ADD CONSTRAINT fk_otp_dispatch_identity FOREIGN KEY (dispatch_id, created_at, client_app_id) REFERENCES otp_dispatch_keys (dispatch_id, dispatch_created_at, client_app_id);
ALTER TABLE otp_dispatches ADD CONSTRAINT fk_otp_dispatch_pattern FOREIGN KEY (template_id, primary_provider_id) REFERENCES otp_templates (template_id, provider_id);
ALTER TABLE otp_dispatches ADD CONSTRAINT ck_otp_dispatch_route CHECK (
    (secondary_provider_id IS NULL OR secondary_provider_id <> primary_provider_id)
    AND (final_provider_id IS NULL OR final_provider_id = primary_provider_id OR
         (secondary_provider_id IS NOT NULL AND final_provider_id = secondary_provider_id))
);
ALTER TABLE sms_dispatch_attempts ADD CONSTRAINT ck_sms_attempt_owner CHECK (
  (traffic_type = 'OTP' AND otp_dispatch_id IS NOT NULL AND otp_dispatch_created_at IS NOT NULL AND client_app_id IS NOT NULL
   AND campaign_recipient_id IS NULL AND campaign_id IS NULL AND otp_template_id IS NOT NULL AND line_type = 'SERVICE_PATTERN' AND attempt_no BETWEEN 1 AND 2)
  OR
  (traffic_type = 'CAMPAIGN' AND campaign_recipient_id IS NOT NULL AND campaign_id IS NOT NULL
   AND otp_dispatch_id IS NULL AND otp_dispatch_created_at IS NULL AND client_app_id IS NULL AND otp_template_id IS NULL AND line_type = 'PROMOTIONAL' AND attempt_no > 0)
);
ALTER TABLE sms_dispatch_attempts ADD CONSTRAINT fk_sms_attempt_otp FOREIGN KEY (otp_dispatch_id, otp_dispatch_created_at, client_app_id) REFERENCES otp_dispatch_keys (dispatch_id, dispatch_created_at, client_app_id);
ALTER TABLE sms_dispatch_attempts ADD CONSTRAINT fk_sms_attempt_campaign FOREIGN KEY (campaign_recipient_id, campaign_id) REFERENCES campaign_recipients (campaign_recipient_id, campaign_id);
ALTER TABLE sms_dispatch_attempts ADD CONSTRAINT fk_sms_attempt_line FOREIGN KEY (provider_id, line_id, line_type) REFERENCES sms_sender_lines (provider_id, line_id, line_type);
ALTER TABLE sms_dispatch_attempts ADD CONSTRAINT fk_sms_attempt_template FOREIGN KEY (otp_template_id, provider_id, line_id) REFERENCES otp_templates (template_id, provider_id, line_id);
ALTER TABLE sms_dispatch_attempts ADD CONSTRAINT fk_sms_attempt_tariff FOREIGN KEY (tariff_id, provider_id) REFERENCES provider_tariffs (tariff_id, provider_id);
ALTER TABLE sms_dlr_events ADD CONSTRAINT ck_sms_dlr_lane CHECK (
  (traffic_type = 'OTP' AND dedup_namespace = 'DLR_OTP') OR
  (traffic_type = 'CAMPAIGN' AND dedup_namespace = 'DLR_CAMPAIGN')
);
ALTER TABLE sms_dlr_events ADD CONSTRAINT fk_sms_dlr_attempt FOREIGN KEY (attempt_id, provider_id, traffic_type) REFERENCES sms_dispatch_attempts (attempt_id, provider_id, traffic_type);
ALTER TABLE sms_dlr_events ADD CONSTRAINT fk_sms_dlr_dedup FOREIGN KEY (dedup_namespace, dedup_key, received_at) REFERENCES event_dedup_keys (namespace, dedup_key, event_at);
ALTER TABLE sms_cost_ledger ADD CONSTRAINT ck_sms_cost_ledger_scope CHECK (
  (traffic_type = 'OTP' AND client_app_id IS NOT NULL AND campaign_id IS NULL) OR
  (traffic_type = 'CAMPAIGN' AND campaign_id IS NOT NULL AND client_app_id IS NULL)
);
ALTER TABLE sms_cost_ledger ADD CONSTRAINT ck_sms_cost_entry CHECK (
  (entry_type = 'ESTIMATE' AND final_billed_cost_irr IS NULL AND billed_delta_irr = 0 AND provider_fact_ref IS NULL)
  OR (entry_type <> 'ESTIMATE' AND final_billed_cost_irr IS NOT NULL AND final_billed_cost_irr >= 0 AND provider_fact_ref IS NOT NULL
      AND (entry_type <> 'REFUND' OR billed_delta_irr < 0))
);
ALTER TABLE sms_cost_ledger ADD CONSTRAINT fk_sms_cost_attempt FOREIGN KEY (attempt_id, traffic_type, reference_dispatch_id, scope_id, provider_id, line_id, tariff_id) REFERENCES sms_dispatch_attempts (attempt_id, traffic_type, reference_dispatch_id, scope_id, provider_id, line_id, tariff_id);
ALTER TABLE sms_cost_ledger ADD CONSTRAINT fk_sms_cost_tariff FOREIGN KEY (tariff_id, provider_id, encoding, unit_tariff_irr) REFERENCES provider_tariffs (tariff_id, provider_id, encoding, unit_tariff_irr);
ALTER TABLE sms_cost_ledger ADD CONSTRAINT fk_sms_cost_dedup FOREIGN KEY (dedup_namespace, dedup_key, created_at) REFERENCES event_dedup_keys (namespace, dedup_key, event_at);
ALTER TABLE import_batches ADD CONSTRAINT ck_import_batches_purge CHECK (
  (status IN ('COMPLETED', 'CANCELLED', 'FAILED')) = (purge_status IS NOT NULL)
  AND (purge_status IS NULL OR purge_status IN ('PENDING','RETRYING','DEAD_LETTER','PURGED'))
  AND (purged_at IS NOT NULL) = (purge_status IS NOT DISTINCT FROM 'PURGED')
);
ALTER TABLE staged_contacts ADD CONSTRAINT fk_staged_contacts_image FOREIGN KEY (source_image_id, import_batch_id) REFERENCES import_source_images (source_image_id, import_batch_id);
ALTER TABLE staged_contacts ADD CONSTRAINT fk_staged_contacts_city FOREIGN KEY (province_id, city_id) REFERENCES iran_cities (province_id, city_id);
ALTER TABLE staged_contacts ADD CONSTRAINT ck_staged_city_scope CHECK (city_id IS NULL OR province_id IS NOT NULL);
ALTER TABLE audit_logs ADD CONSTRAINT ck_audit_actor CHECK ((actor_user_id IS NOT NULL) <> (actor_service IS NOT NULL));

CREATE VIEW public.v_edge_short_links WITH (security_barrier = true) AS
SELECT short_code, destination_url, utm_params, opaque_click_token, expires_at
FROM public.edge_short_links
WHERE is_active;

ALTER VIEW public.v_edge_short_links OWNER TO smshub_edge_owner;
REVOKE ALL ON ALL TABLES IN SCHEMA public FROM PUBLIC, smshub_edge_ro;
GRANT SELECT ON public.edge_short_links TO smshub_edge_owner;
GRANT SELECT ON public.v_edge_short_links TO smshub_edge_ro;

-- Each relay can claim its own lane without access to the outbox parent.
CREATE TABLE message_outbox_otp_dispatch PARTITION OF message_outbox FOR VALUES IN ('OTP_DISPATCH');
CREATE TABLE message_outbox_otp_dlr PARTITION OF message_outbox FOR VALUES IN ('OTP_DLR');
CREATE TABLE message_outbox_bulk_dispatch PARTITION OF message_outbox FOR VALUES IN ('BULK_DISPATCH');
CREATE TABLE message_outbox_bulk_dlr PARTITION OF message_outbox FOR VALUES IN ('BULK_DLR');
CREATE TABLE message_outbox_click_forward PARTITION OF message_outbox FOR VALUES IN ('CLICK_FORWARD');
CREATE TABLE message_outbox_ocr_extract PARTITION OF message_outbox FOR VALUES IN ('OCR_EXTRACT');

-- Serialize maintenance across callers. Use explicit UTC boundaries so the
-- server's inherited timezone has no effect on partition routing.
CREATE FUNCTION public.ensure_monthly_partitions(months_ahead integer DEFAULT 3) RETURNS void
LANGUAGE plpgsql SECURITY DEFINER
SET search_path = pg_catalog
AS $$
DECLARE
    parent_name text;
    child_name text;
    current_month timestamp := date_trunc('month', now() AT TIME ZONE 'UTC');
    left_bound timestamptz;
    right_bound timestamptz;
    offset_month integer;
BEGIN
    IF months_ahead IS NULL OR months_ahead NOT BETWEEN 0 AND 24 THEN
        RAISE EXCEPTION 'months_ahead must be between 0 and 24';
    END IF;

    PERFORM pg_advisory_xact_lock(20471203, 1);
    FOREACH parent_name IN ARRAY ARRAY['click_events','otp_dispatches','sms_dlr_events','sms_cost_ledger'] LOOP
        FOR offset_month IN 0..months_ahead LOOP
            left_bound := (current_month + make_interval(months => offset_month)) AT TIME ZONE 'UTC';
            right_bound := (current_month + make_interval(months => offset_month + 1)) AT TIME ZONE 'UTC';
            child_name := parent_name || '_' || to_char(left_bound AT TIME ZONE 'UTC', 'YYYYMM');
            IF to_regclass(format('public.%I', child_name)) IS NULL THEN
                EXECUTE format('CREATE TABLE public.%I PARTITION OF public.%I FOR VALUES FROM (%L) TO (%L)',
                               child_name, parent_name, left_bound, right_bound);
            ELSIF NOT EXISTS (
                SELECT FROM pg_inherits
                WHERE inhrelid = to_regclass(format('public.%I', child_name))
                  AND inhparent = to_regclass(format('public.%I', parent_name))
            ) THEN
                RAISE EXCEPTION 'Unexpected relation for partition %', child_name;
            END IF;
        END LOOP;
    END LOOP;
END
$$;

REVOKE ALL ON FUNCTION public.ensure_monthly_partitions(integer) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION public.ensure_monthly_partitions(integer) TO smshub_maintenance;
SELECT public.ensure_monthly_partitions();

GRANT SELECT ON iran_provinces, iran_cities TO smshub_crm, smshub_ocr;
GRANT SELECT, INSERT, UPDATE ON contacts, custom_attribute_definitions, tags, segments, admin_users TO smshub_crm;
GRANT SELECT, INSERT, DELETE ON contact_tags TO smshub_crm;
GRANT SELECT, INSERT ON consent_audit_logs TO smshub_crm;
GRANT SELECT, INSERT ON audit_logs TO smshub_crm, smshub_otp, smshub_bulk, smshub_dlr, smshub_ocr;
GRANT SELECT (contact_id, phone_e164, opt_out_marketing, telecom_blacklisted, deleted_at) ON contacts TO smshub_bulk;
GRANT SELECT ON sms_providers, sms_sender_lines, provider_tariffs TO smshub_otp, smshub_bulk, smshub_dlr;
GRANT SELECT ON otp_client_apps, otp_templates TO smshub_otp;
GRANT SELECT, INSERT, UPDATE ON otp_dispatch_keys, otp_dispatches TO smshub_otp;
GRANT SELECT, INSERT, UPDATE ON campaigns, campaign_recipients, short_links TO smshub_bulk;
GRANT SELECT ON first_party_tracking_domains TO smshub_bulk, smshub_edge_publisher;
GRANT SELECT, INSERT, UPDATE ON first_party_tracking_domains TO smshub_crm;
GRANT SELECT, INSERT, UPDATE ON sms_dispatch_attempts TO smshub_otp, smshub_bulk, smshub_dlr;
GRANT SELECT, INSERT, UPDATE ON sms_dlr_events TO smshub_dlr;
GRANT SELECT, INSERT ON sms_cost_ledger TO smshub_otp, smshub_bulk, smshub_dlr;
ALTER TABLE sms_dispatch_attempts ENABLE ROW LEVEL SECURITY;
ALTER TABLE sms_cost_ledger ENABLE ROW LEVEL SECURITY;
CREATE POLICY sms_attempts_otp_lane ON sms_dispatch_attempts TO smshub_otp
    USING (traffic_type = 'OTP');
CREATE POLICY sms_attempts_bulk_lane ON sms_dispatch_attempts TO smshub_bulk
    USING (traffic_type = 'CAMPAIGN');
CREATE POLICY sms_attempts_reconciliation ON sms_dispatch_attempts TO smshub_dlr USING (true);
CREATE POLICY sms_cost_otp_lane ON sms_cost_ledger TO smshub_otp USING (traffic_type = 'OTP');
CREATE POLICY sms_cost_bulk_lane ON sms_cost_ledger TO smshub_bulk USING (traffic_type = 'CAMPAIGN');
CREATE POLICY sms_cost_reconciliation ON sms_cost_ledger TO smshub_dlr USING (true);
GRANT SELECT (short_code, campaign_id, campaign_recipient_id, contact_id) ON short_links TO smshub_analytics;
GRANT SELECT (campaign_id, campaign_recipient_id, contact_id, snapshot_revision, profile_snapshot, dlr_status, dispatched_at)
    ON campaign_recipients TO smshub_analytics;
GRANT SELECT, INSERT, UPDATE (matomo_forwarded_at) ON click_events TO smshub_analytics;
GRANT SELECT, INSERT, UPDATE ON event_dedup_keys TO smshub_analytics, smshub_otp, smshub_bulk, smshub_dlr;
GRANT SELECT, INSERT, UPDATE, DELETE ON edge_short_links TO smshub_edge_publisher;
GRANT SELECT, INSERT, UPDATE ON ocr_table_templates, import_batches, import_source_images, staged_contacts TO smshub_ocr;
GRANT SELECT ON import_batches, staged_contacts TO smshub_crm;
GRANT INSERT ON message_outbox_otp_dispatch TO smshub_otp;
GRANT INSERT ON message_outbox_otp_dlr, message_outbox_bulk_dlr TO smshub_dlr;
GRANT INSERT ON message_outbox_bulk_dispatch TO smshub_bulk;
GRANT INSERT ON message_outbox_click_forward TO smshub_analytics;
GRANT INSERT ON message_outbox_ocr_extract TO smshub_ocr;
GRANT SELECT, UPDATE ON message_outbox_otp_dispatch TO smshub_relay_otp_dispatch;
GRANT SELECT, UPDATE ON message_outbox_otp_dlr TO smshub_relay_otp_dlr;
GRANT SELECT, UPDATE ON message_outbox_bulk_dispatch TO smshub_relay_bulk_dispatch;
GRANT SELECT, UPDATE ON message_outbox_bulk_dlr TO smshub_relay_bulk_dlr;
GRANT SELECT, UPDATE ON message_outbox_click_forward TO smshub_relay_click_forward;
GRANT SELECT, UPDATE ON message_outbox_ocr_extract TO smshub_relay_ocr_extract;
