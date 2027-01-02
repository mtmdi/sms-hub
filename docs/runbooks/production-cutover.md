# Production cutover and rollback

Only authorized operators execute this procedure. The PR performs offline validation.
Record the release SHA, image digests, backup restore point, DNS TTLs, previous
proxy configuration and the last confirmed dispatch and ledger offsets. Rehearse
restore on an isolated copy. Hold traffic and pause producers before changing
routes. Use a separate production project and host because container names are fixed.

## Configuration and admission

1. From the approved checkout, use Compose 2.24.4+ and run
   `make prod-env-example > .env.prod.example` in a clean workspace. The template
   is embedded in the override because the hooks exclude production dotfiles.
   Keep provisioned values outside Git in a restricted environment file with mode
   0600. Replace every placeholder, use distinct URI-safe random values and a
   32-byte hex OTP key. Clear inherited Compose overrides, profiles and database
   URLs. Keep the local analytics profile disabled. Use TLS with server identity
   verification where the CA is provisioned. The minimum database mode is require.
2. The DBA reviews existing role ownership and memberships, TLS, available
   connections, backups and effective access rules. Authorize only the approved
   runtime source and dedicated roles. Example single pg_hba.conf record:

   ```text
   hostssl smshub_prod smshub_prod_migrator,smshub_prod_app,smshub_prod_edge_ro CHANGE_ME_RUNTIME_CIDR scram-sha-256
   ```

   The DBA owns rule activation, ordering and the maintenance access path.
   Require separate authorized migration access if the runtime host is excluded.
   Refuse existing roles used by other databases. A bootstrap rerun rotates
   passwords. Use a dedicated session with redacted SQL auditing, no shell
   tracing, and a private credential store. Supply MIGRATOR_PW, APP_PW and
   EDGE_RO_PW through protected process injection into the bootstrap session only.

## Database initialization

Set PGSSLMODE=require or verify-full in the deployment file. For smshub_prod set PGDATABASE explicitly.
Use separate libpq service definitions with pinned endpoints, protected passfiles
and TLS. The DBA service starts in a maintenance database. The migration service
must authenticate directly as the production migrator. Stop on any error.

```sh
set -eu
psql -X --dbname=service=bootstrap_dba --file=infra/postgres/bootstrap/02_smshub_prod_db_and_roles.sql
export PGSERVICE=production_migrator
psql -X -v ON_ERROR_STOP=1 --single-transaction \
  -v app_role=smshub_prod_app -v edge_ro_role=smshub_prod_edge_ro \
  --command="DO \$\$ BEGIN IF current_database() <> 'smshub_prod' OR current_user <> 'smshub_prod_migrator' THEN RAISE EXCEPTION 'Wrong target'; END IF; END \$\$;" \
  --file=db/migrations/001_phase1a_schema.up.sql \
  --file=db/migrations/002_add_asanak_provider_code.up.sql \
  --file=db/migrations/003_businesses_domains_and_consents.up.sql \
  --file=db/grants/01_apply_role_grants.sql \
  --file=db/seeds/01_iran_provinces_cities.sql \
  --file=db/seeds/02_ocr_lookup_dictionaries.sql
```

Run the migration transaction once on a fresh target. Check four extensions,
monthly partitions and both edge views. Verify the edge role can select
v_edge_short_links and v_edge_active_domains and gets permission denied on
contacts. Confirm the app cannot modify historical ledger entries. Stop on drift.

## Identity, messaging and tracking

- Register the private console as a confidential OIDC client with an exact HTTPS
  OIDC_REDIRECT_URI matching the SPA callback (set the sample callback to the origin with a trailing slash).
  Set issuer, token endpoint, client ID and secret. Pin the issuer RS256 public
  key as PEM in OIDC_PUBLIC_KEY. Test login, rotation across API restart and logout.
- Register Asanak SERVICE_PATTERN lines and approved templates for OTP only.
  Reserve PROMOTIONAL lines for campaigns (INV-001). Verify balances, opt-out
  handling and marketing windows with dispatch paused.
- Provision one Matomo idSite per business and a shared least-privilege service
  user restricted to those sites. Inject token_auth through MATOMO_TOKEN_AUTH
  on the server. Reconcile site overrides with short domains. Keep public
  tracking GET-only and omit personal data from URLs. Never place credentials in JS.
- Render both infra/edge-proxy templates in the host Nginx http context.
  Replace example hosts, site IDs, certificate paths, analytics CA and the
  documentation VPN subnet. Use a SAN certificate for both brands. Restrict
  console access at the VPN perimeter too. Keep WEB_PORT aligned with the
  loopback upstream. Both upload limits are 64 MiB. Confirm Nginx syntax with
  `nginx -t` before `nginx -s reload`. Keep access logs off on sensitive routes.

## Activation and acceptance

Run from the repository root in a clean deployment environment with approved,
immutable images. Set PROD_ENV to the protected file path. Never print the
rendered model. Confirm the deployed project owns its volumes and runtime names.

```sh
prod() {
  docker compose --project-name smshub-prod --env-file "${PROD_ENV:?}" \
    --file docker-compose.yml --file docker-compose.apps.yml --file docker-compose.prod.yml "$@"
}
prod config --quiet
prod up --detach --wait rabbitmq rabbitmq-otp redis-otp redis-edge minio
prod run --rm --no-deps minio-init
prod up --detach --wait api redirector web
prod ps
```

Check that only the two loopback sockets are published. Verify health, the VPN
denial from outside the allowlist and correct Host/SNI behavior. Check DNS
ownership and certificate chains per brand. As PLATFORM_ADMIN invoke API-BIZ-09,
`POST /api/v1/businesses/{business_id}/domains/{domain_id}/verify`, with a
request ID and verify active ownership and TLS before moving traffic. Require a successful response and verified status for each domain.
The redirector derives its per-IP limit from the socket peer. Size for aggregate proxy traffic and verify burst limits before admission. Check a synthetic short link for 302 and no-store. Verify both tracker paths
and 404 on /index.php, /matomo/, /config/ and /core/. Check the corresponding
Matomo site and absence of raw identifiers. Confirm isolated OCR connectivity,
purge retries and a read-only UI smoke using the authorized origin and ephemeral
admin session.

```sh
export PLAYWRIGHT_LIVE_TOKEN="${PLAYWRIGHT_LIVE_TOKEN:?inject short-lived read-only token}"
PLAYWRIGHT_LIVE=1 PLAYWRIGHT_BASE_URL=https://admin.example make test-e2e-live
unset PLAYWRIGHT_LIVE_TOKEN
prod up --detach --wait worker-otp worker-bulk worker-analytics ocr-worker
```

Admit traffic gradually after approval. Monitor service errors, dispatch lag,
provider acknowledgments, duplicate risk, cost reconciliation and purge backlog.

## Rollback

1. On failed identity, isolation, purge, attribution or dispatch checks, close
   ingress and pause scheduled campaigns. Capture sanitized offsets and stop
   new submissions. Drain confirmed messages and quarantine ambiguous sends.
2. Run `prod stop worker-bulk worker-otp worker-analytics ocr-worker` then
   `prod stop web redirector api`. Preserve queues, volumes and the purge ledger.
3. Restore the recorded proxy files and DNS targets, validate and reload Nginx.
   Restore the prior release directory, image digests and protected configuration.
   On first deployment keep ingress closed. For a compatible schema use
   `prod up --detach --wait --no-build` with the previous project and images.
4. If incompatible, the DBA restores the pre-cutover logical backup into a
   separate recovery database, verifies grants, consent, ledger and outbox
   offsets, then switches only the approved service endpoints. Reconcile new
   opt-outs, billed sends and image deletions before reopening. Avoid replay of
   uncertain deliveries. Repeat role, health and smoke checks and record sign-off.
