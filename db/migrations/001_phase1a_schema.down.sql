SET LOCAL search_path = public, pg_catalog;
DROP FUNCTION IF EXISTS public.ocr_lookup_dictionaries(jsonb);
DROP FUNCTION IF EXISTS public.ensure_monthly_partitions(integer);
DROP VIEW IF EXISTS public.v_edge_short_links;
DROP TABLE IF EXISTS audit_logs,
    admin_users,
    staged_contacts,
    import_source_images,
    import_batches,
    ocr_table_templates,
    message_outbox,
    sms_cost_ledger,
    sms_dlr_events,
    event_dedup_keys,
    sms_dispatch_attempts,
    otp_dispatches,
    otp_dispatch_keys,
    otp_templates,
    otp_client_apps,
    provider_tariffs,
    sms_sender_lines,
    sms_providers,
    edge_short_links,
    click_events,
    short_links,
    first_party_tracking_domains,
    campaign_recipients,
    campaigns,
    consent_audit_logs,
    segments,
    contact_tags,
    tags,
    custom_attribute_definitions,
    contacts,
    iran_cities,
    iran_provinces;
DROP FUNCTION IF EXISTS public.jsonb_confidence_object(jsonb);
DROP FUNCTION IF EXISTS public.jsonb_distinct_strings(jsonb);
DROP FUNCTION IF EXISTS public.distinct_nonnull_text(text[]);
DROP TYPE IF EXISTS ocr_row_classification, ocr_merge_policy, ocr_batch_status, cost_entry_type, sms_attempt_outcome, otp_timeout_policy, sms_encoding, traffic_type, sms_line_type, otp_dispatch_status, sms_delivery_status, campaign_status, attribute_type, contact_source, contact_gender;
DROP DOMAIN IF EXISTS public.phone_e164_t;
