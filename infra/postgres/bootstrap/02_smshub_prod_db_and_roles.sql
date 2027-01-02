-- Authorized DBA, dedicated psql session. Supply three independent secrets.
\set ON_ERROR_STOP on
\set ECHO none
\set VERBOSITY terse
\set ECHO_HIDDEN off
\if :{?migrator_pw}
\else
\getenv migrator_pw MIGRATOR_PW
\endif
\if :{?app_pw}
\else
\getenv app_pw APP_PW
\endif
\if :{?edge_ro_pw}
\else
\getenv edge_ro_pw EDGE_RO_PW
\endif
SELECT
    set_config('smshub.migrator_pw', :'migrator_pw', false) AS migrator_set,
    set_config('smshub.app_pw', :'app_pw', false) AS app_set,
    set_config('smshub.edge_ro_pw', :'edge_ro_pw', false) AS edge_set\gset

DO $bootstrap_roles$
DECLARE
    v_migrator_pw text := nullif(current_setting('smshub.migrator_pw', true), '');
    v_app_pw text := nullif(current_setting('smshub.app_pw', true), '');
    v_edge_ro_pw text := nullif(current_setting('smshub.edge_ro_pw', true), '');
BEGIN
    IF EXISTS (SELECT FROM pg_database WHERE datname='smshub_prod'
               AND pg_get_userbyid(datdba) <> 'smshub_prod_migrator') THEN
        RAISE EXCEPTION 'Unexpected production database owner';
    END IF;
    IF v_migrator_pw = v_app_pw OR v_migrator_pw = v_edge_ro_pw OR v_app_pw = v_edge_ro_pw
       OR upper(concat_ws('|', v_migrator_pw, v_app_pw, v_edge_ro_pw)) LIKE '%CHANGE_ME_%' THEN
        RAISE EXCEPTION 'Use distinct provisioned role passwords';
    END IF;
    IF v_migrator_pw IS NULL OR v_app_pw IS NULL OR v_edge_ro_pw IS NULL THEN
        RAISE EXCEPTION 'All three psql variables (migrator_pw, app_pw, edge_ro_pw) must be non-empty.';
    END IF;

    IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'smshub_prod_migrator') THEN
        EXECUTE format(
            'CREATE ROLE smshub_prod_migrator WITH LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOINHERIT NOREPLICATION NOBYPASSRLS CONNECTION LIMIT 5 PASSWORD %L',
            v_migrator_pw
        );
    ELSE
        EXECUTE format(
            'ALTER ROLE smshub_prod_migrator WITH LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOINHERIT NOREPLICATION NOBYPASSRLS CONNECTION LIMIT 5 PASSWORD %L',
            v_migrator_pw
        );
    END IF;
    ALTER ROLE smshub_prod_migrator SET statement_timeout = '60s';

    IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'smshub_prod_app') THEN
        EXECUTE format(
            'CREATE ROLE smshub_prod_app WITH LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOINHERIT NOREPLICATION NOBYPASSRLS CONNECTION LIMIT 30 PASSWORD %L',
            v_app_pw
        );
    ELSE
        EXECUTE format(
            'ALTER ROLE smshub_prod_app WITH LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOINHERIT NOREPLICATION NOBYPASSRLS CONNECTION LIMIT 30 PASSWORD %L',
            v_app_pw
        );
    END IF;
    ALTER ROLE smshub_prod_app SET statement_timeout = '15s';

    IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'smshub_prod_edge_ro') THEN
        EXECUTE format(
            'CREATE ROLE smshub_prod_edge_ro WITH LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOINHERIT NOREPLICATION NOBYPASSRLS CONNECTION LIMIT 20 PASSWORD %L',
            v_edge_ro_pw
        );
    ELSE
        EXECUTE format(
            'ALTER ROLE smshub_prod_edge_ro WITH LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOINHERIT NOREPLICATION NOBYPASSRLS CONNECTION LIMIT 20 PASSWORD %L',
            v_edge_ro_pw
        );
    END IF;
    ALTER ROLE smshub_prod_edge_ro SET statement_timeout = '2s';
END
$bootstrap_roles$;

RESET smshub.migrator_pw;
RESET smshub.app_pw;
RESET smshub.edge_ro_pw;

SELECT 'CREATE DATABASE smshub_prod OWNER smshub_prod_migrator ENCODING ''UTF8'' TEMPLATE template0'
WHERE NOT EXISTS (SELECT 1 FROM pg_database WHERE datname = 'smshub_prod')\gexec

REVOKE CONNECT ON DATABASE smshub_prod FROM PUBLIC;
REVOKE TEMPORARY ON DATABASE smshub_prod FROM PUBLIC;
GRANT CONNECT ON DATABASE smshub_prod TO smshub_prod_migrator, smshub_prod_app, smshub_prod_edge_ro;

\connect smshub_prod
DO $guard$
BEGIN
    IF current_database() <> 'smshub_prod' THEN
        RAISE EXCEPTION 'Wrong database';
    END IF;
END
$guard$;

CREATE EXTENSION IF NOT EXISTS pgcrypto;
CREATE EXTENSION IF NOT EXISTS pg_trgm;
CREATE EXTENSION IF NOT EXISTS btree_gin;
CREATE EXTENSION IF NOT EXISTS btree_gist;

REVOKE ALL ON SCHEMA public FROM PUBLIC;
GRANT ALL ON SCHEMA public TO smshub_prod_migrator;
GRANT USAGE ON SCHEMA public TO smshub_prod_app, smshub_prod_edge_ro;

-- The grants script restricts application writes and grants edge access to two views.
ALTER DEFAULT PRIVILEGES FOR ROLE smshub_prod_migrator IN SCHEMA public
    GRANT SELECT, INSERT, UPDATE, DELETE ON TABLES TO smshub_prod_app;
ALTER DEFAULT PRIVILEGES FOR ROLE smshub_prod_migrator IN SCHEMA public
    GRANT USAGE, SELECT ON SEQUENCES TO smshub_prod_app;
