DROP VIEW public.v_edge_active_domains;
-- PostgreSQL requires recreation to remove the final projection column.
ALTER VIEW public.v_edge_short_links RENAME TO v_edge_short_links_003;
CREATE VIEW public.v_edge_short_links WITH (security_barrier = true) AS
SELECT short_code, destination_url, utm_params, opaque_click_token, expires_at
FROM public.edge_short_links
WHERE is_active;
-- Restore the existing edge reader even under environment-specific role names.
DO $restore$
DECLARE reader record;
BEGIN
    FOR reader IN SELECT grantee FROM information_schema.role_table_grants
        WHERE table_schema='public' AND table_name='v_edge_short_links_003'
          AND privilege_type='SELECT' AND grantee NOT IN ('PUBLIC', current_user)
    LOOP
        EXECUTE format('GRANT SELECT ON public.v_edge_short_links TO %I', reader.grantee);
    END LOOP;
END
$restore$;
DROP VIEW public.v_edge_short_links_003;
ALTER TABLE public.otp_client_apps DROP COLUMN business_id;
ALTER TABLE public.consent_audit_logs DROP COLUMN business_id;
ALTER TABLE public.click_events DROP COLUMN business_id;
ALTER TABLE public.edge_short_links DROP COLUMN short_domain_host;
ALTER TABLE public.short_links DROP COLUMN short_domain_host;
ALTER TABLE public.campaigns DROP COLUMN short_domain_id;
ALTER TABLE public.campaigns DROP COLUMN business_id;
DROP TABLE public.contact_business_consents;
DROP TABLE public.business_sender_lines;
DROP TABLE public.business_domains;
DROP TABLE public.businesses;
