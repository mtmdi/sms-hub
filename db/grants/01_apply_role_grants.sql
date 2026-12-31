-- Parameterized least-privilege role grants and non-superuser extension verification
-- executed immediately after pure PostgreSQL DDL migrations (db/migrations/*.up.sql).
-- Separating psql meta-commands (\if, \set, :var) here keeps db/migrations/ 100% pure
-- PostgreSQL SQL so `sqlc generate` parses the schema cleanly without directives.

\if :{?edge_ro_role}
\else
\set edge_ro_role smshub_dev_edge_ro
\endif
\if :{?app_role}
\else
\set app_role smshub_dev_app
\endif

DO $extensions$
DECLARE
    ext text;
BEGIN
    FOREACH ext IN ARRAY ARRAY['pgcrypto', 'pg_trgm', 'btree_gin', 'btree_gist'] LOOP
        IF NOT EXISTS (SELECT 1 FROM pg_extension WHERE extname = ext) THEN
            RAISE EXCEPTION 'Missing PostgreSQL extension "%". Have a DBA run infra/postgres/bootstrap/01_smshub_dev_db_and_roles.sql first.', ext;
        END IF;
    END LOOP;
END
$extensions$;

REVOKE ALL ON ALL TABLES IN SCHEMA public FROM PUBLIC, :"edge_ro_role";
REVOKE ALL ON ALL SEQUENCES IN SCHEMA public FROM PUBLIC, :"edge_ro_role";
REVOKE ALL ON public.edge_short_links FROM PUBLIC, :"edge_ro_role";
GRANT SELECT ON public.v_edge_short_links TO :"edge_ro_role";
GRANT SELECT ON public.v_edge_active_domains TO :"edge_ro_role";

GRANT SELECT, INSERT, UPDATE, DELETE ON ALL TABLES IN SCHEMA public TO :"app_role";
-- Restrict the blanket application grant for ADR-008 state and projections.
REVOKE DELETE ON public.businesses, public.contact_business_consents FROM :"app_role";
REVOKE INSERT, UPDATE, DELETE ON public.v_edge_short_links, public.v_edge_active_domains FROM :"app_role";
GRANT USAGE, SELECT ON ALL SEQUENCES IN SCHEMA public TO :"app_role";
REVOKE UPDATE, DELETE, TRUNCATE ON public.consent_audit_logs, public.audit_logs, public.sms_cost_ledger FROM :"app_role";
GRANT SELECT, INSERT ON public.consent_audit_logs, public.audit_logs, public.sms_cost_ledger TO :"app_role";

REVOKE ALL ON FUNCTION public.ensure_monthly_partitions(integer) FROM PUBLIC, :"edge_ro_role", :"app_role";
