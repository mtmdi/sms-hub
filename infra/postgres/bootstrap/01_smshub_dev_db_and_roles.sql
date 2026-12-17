-- SHARED POSTGRESQL INSTANCE — DO NOT modify postgresql.conf, pg_hba.conf, firewall,
-- or co-hosted databases; DO NOT restart PostgreSQL.
--
-- Non-invasive DBA bootstrap for logical database `smshub_dev` and least-privilege roles
-- on shared PostgreSQL 16 host `postgress` (192.168.1.27).
--
-- Usage (run ONCE by an authorized DBA/admin):
--   psql -X -v ON_ERROR_STOP=1 \
--     -v migrator_pw='...' \
--     -v app_pw='...' \
--     -v edge_ro_pw='...' \
--     -f infra/postgres/bootstrap/01_smshub_dev_db_and_roles.sql

SELECT
    set_config('smshub.migrator_pw', :'migrator_pw', false),
    set_config('smshub.app_pw', :'app_pw', false),
    set_config('smshub.edge_ro_pw', :'edge_ro_pw', false);

DO $bootstrap_roles$
DECLARE
    v_migrator_pw text := nullif(current_setting('smshub.migrator_pw', true), '');
    v_app_pw text := nullif(current_setting('smshub.app_pw', true), '');
    v_edge_ro_pw text := nullif(current_setting('smshub.edge_ro_pw', true), '');
BEGIN
    IF v_migrator_pw IS NULL OR v_app_pw IS NULL OR v_edge_ro_pw IS NULL THEN
        RAISE EXCEPTION 'All three psql variables (migrator_pw, app_pw, edge_ro_pw) must be non-empty.';
    END IF;

    IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'smshub_dev_migrator') THEN
        EXECUTE format(
            'CREATE ROLE smshub_dev_migrator WITH LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOINHERIT NOREPLICATION CONNECTION LIMIT 5 PASSWORD %L',
            v_migrator_pw
        );
    ELSE
        EXECUTE format(
            'ALTER ROLE smshub_dev_migrator WITH LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOINHERIT NOREPLICATION CONNECTION LIMIT 5 PASSWORD %L',
            v_migrator_pw
        );
    END IF;
    ALTER ROLE smshub_dev_migrator SET statement_timeout = '60s';

    IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'smshub_dev_app') THEN
        EXECUTE format(
            'CREATE ROLE smshub_dev_app WITH LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOINHERIT NOREPLICATION CONNECTION LIMIT 30 PASSWORD %L',
            v_app_pw
        );
    ELSE
        EXECUTE format(
            'ALTER ROLE smshub_dev_app WITH LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOINHERIT NOREPLICATION CONNECTION LIMIT 30 PASSWORD %L',
            v_app_pw
        );
    END IF;
    ALTER ROLE smshub_dev_app SET statement_timeout = '15s';

    IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'smshub_dev_edge_ro') THEN
        EXECUTE format(
            'CREATE ROLE smshub_dev_edge_ro WITH LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOINHERIT NOREPLICATION CONNECTION LIMIT 20 PASSWORD %L',
            v_edge_ro_pw
        );
    ELSE
        EXECUTE format(
            'ALTER ROLE smshub_dev_edge_ro WITH LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOINHERIT NOREPLICATION CONNECTION LIMIT 20 PASSWORD %L',
            v_edge_ro_pw
        );
    END IF;
    ALTER ROLE smshub_dev_edge_ro SET statement_timeout = '2s';
END
$bootstrap_roles$;

RESET smshub.migrator_pw;
RESET smshub.app_pw;
RESET smshub.edge_ro_pw;

SELECT 'CREATE DATABASE smshub_dev OWNER smshub_dev_migrator ENCODING ''UTF8'' TEMPLATE template0'
WHERE NOT EXISTS (SELECT 1 FROM pg_database WHERE datname = 'smshub_dev')\gexec

REVOKE CONNECT, TEMPORARY ON DATABASE smshub_dev FROM PUBLIC;
GRANT CONNECT ON DATABASE smshub_dev TO smshub_dev_migrator, smshub_dev_app, smshub_dev_edge_ro;

\connect smshub_dev

CREATE EXTENSION IF NOT EXISTS pgcrypto;
CREATE EXTENSION IF NOT EXISTS pg_trgm;
CREATE EXTENSION IF NOT EXISTS btree_gin;
CREATE EXTENSION IF NOT EXISTS btree_gist;

REVOKE ALL ON SCHEMA public FROM PUBLIC;
GRANT ALL ON SCHEMA public TO smshub_dev_migrator;
GRANT USAGE ON SCHEMA public TO smshub_dev_app, smshub_dev_edge_ro;

-- Grant DML only to smshub_dev_app by default; smshub_dev_edge_ro receives NOTHING by default
-- and only gets explicit SELECT on public.v_edge_short_links in schema migrations.
ALTER DEFAULT PRIVILEGES FOR ROLE smshub_dev_migrator IN SCHEMA public
    GRANT SELECT, INSERT, UPDATE, DELETE ON TABLES TO smshub_dev_app;
ALTER DEFAULT PRIVILEGES FOR ROLE smshub_dev_migrator IN SCHEMA public
    GRANT USAGE, SELECT ON SEQUENCES TO smshub_dev_app;
