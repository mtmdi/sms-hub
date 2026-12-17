-- Phase 1B provisions login principals separately and grants only their role.
DO $roles$
DECLARE
    service_role text;
BEGIN
    FOREACH service_role IN ARRAY ARRAY[
        'smshub_crm','smshub_otp','smshub_bulk','smshub_dlr','smshub_ocr',
        'smshub_analytics','smshub_edge_ro','smshub_edge_publisher','smshub_edge_owner',
        'smshub_maintenance','smshub_relay_otp_dispatch','smshub_relay_otp_dlr',
        'smshub_relay_bulk_dispatch','smshub_relay_bulk_dlr','smshub_relay_click_forward',
        'smshub_relay_ocr_extract'
    ] LOOP
        IF NOT EXISTS (SELECT FROM pg_roles WHERE rolname = service_role) THEN
            EXECUTE format('CREATE ROLE %I NOLOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOREPLICATION', service_role);
        END IF;
    END LOOP;
    EXECUTE format('REVOKE CONNECT, TEMPORARY ON DATABASE %I FROM PUBLIC', current_database());
    EXECUTE format('GRANT CONNECT ON DATABASE %I TO smshub_crm, smshub_otp, smshub_bulk,
        smshub_dlr, smshub_ocr, smshub_analytics, smshub_edge_ro, smshub_edge_publisher,
        smshub_maintenance, smshub_relay_otp_dispatch, smshub_relay_otp_dlr,
        smshub_relay_bulk_dispatch, smshub_relay_bulk_dlr, smshub_relay_click_forward,
        smshub_relay_ocr_extract', current_database());
END
$roles$;
REVOKE ALL ON SCHEMA public FROM PUBLIC;
GRANT USAGE ON SCHEMA public TO smshub_crm, smshub_otp, smshub_bulk, smshub_dlr,
    smshub_ocr, smshub_analytics, smshub_edge_ro, smshub_edge_publisher,
    smshub_edge_owner, smshub_maintenance, smshub_relay_otp_dispatch, smshub_relay_otp_dlr,
    smshub_relay_bulk_dispatch, smshub_relay_bulk_dlr, smshub_relay_click_forward,
    smshub_relay_ocr_extract;
