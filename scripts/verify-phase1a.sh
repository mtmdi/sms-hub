#!/bin/sh
set -eu

cd "$(dirname "$0")/.."
DOCKER=${DOCKER:-docker}
PYTHON=${PYTHON:-python3}
verification_dir=$(mktemp -d)
project="smshub-phase1a-verify-$(date +%s)-$$"
live_started=no

compose() {
    "$DOCKER" compose --env-file "$verification_dir/.env" --project-name "$project" "$@"
}

cleanup() {
    status=$?
    if [ "$live_started" = yes ]; then
        compose down --volumes >/dev/null || status=1
    fi
    # Only remove files created inside this invocation's private temporary directory.
    rm -f "$verification_dir/.env" "$verification_dir/compose.json" "$verification_dir/denied.log"
    rmdir "$verification_dir"
    exit "$status"
}
trap cleanup EXIT

sh -n infra/minio/init-bucket.sh
"$DOCKER" compose --env-file .env.example config --quiet
"$DOCKER" compose --env-file .env.example config --format json > "$verification_dir/compose.json"

"$PYTHON" - "$verification_dir/compose.json" <<'PY'
import json
from pathlib import Path
import re
import sys

definitions = json.loads(Path("infra/rabbitmq/definitions.json").read_text())
nfr = Path("docs/specs/05-nfr-scale-security-compliance.md").read_text()
caps = {name: int(cap.replace(",", "")) for name, cap in re.findall(
    r"^\| `([\w.]+)` \| \d+ \| ([\d,]+) \| [\d.]+ MiB \|", nfr, flags=re.M)}
assert len(caps) == 6
queues = {item["name"]: item for item in definitions["queues"]}
assert len(queues) == len(definitions["queues"]) == 12
assert set(queues) == set(caps) | {name + ".dlq" for name in caps}
assert {item["name"] for item in definitions["vhosts"]} == set(caps)
assert len(definitions["bindings"]) == len(definitions["exchanges"]) == 12
for name, cap in caps.items():
    primary, dlq, dlx = queues[name], queues[name + ".dlq"], name + ".dlx"
    broker = "otp" if name.startswith("otp.") else "core"
    assert primary["broker"] == dlq["broker"] == broker
    assert primary["vhost"] == dlq["vhost"] == name
    assert primary["durable"] and dlq["durable"]
    assert primary["arguments"] == {
        "x-dead-letter-exchange": dlx, "x-dead-letter-routing-key": name + ".dlq",
        "x-overflow": "reject-publish", "x-max-length": cap, "x-max-length-bytes": cap * 4096,
    }
    for exchange, target in ((name, name), (dlx, name + ".dlq")):
        assert any(item["name"] == exchange and item["vhost"] == name and item["broker"] == broker
                   for item in definitions["exchanges"])
        assert any(item["source"] == exchange and item["destination"] == target and
                   item["routing_key"] == target and item["vhost"] == name and item["broker"] == broker
                   for item in definitions["bindings"])
    assert f"`{name} / {name}.dlq`" in nfr

spec = Path("docs/specs/02-data-model-and-lifecycles.md").read_text()
sql = "\n".join(p.read_text() for p in sorted(Path("db/migrations").glob("*.up.sql")))
sections = re.split(r"^#### `(\w+)`$", spec, flags=re.M)
spec_tables = dict(zip(sections[1::2], sections[2::2]))
spec_tables.pop("v_edge_short_links")
tables = dict(re.findall(r"^CREATE TABLE (\w+) \(\n(.*?)^\)(?: PARTITION BY [^;]+)?;",
                         sql, flags=re.M | re.S))
assert set(tables) == set(spec_tables) and len(tables) == 32
for table, body in tables.items():
    columns = re.findall(r"^    (\w+) (?!\()(?!CONSTRAINT\b)", body, flags=re.M)
    columns = [column for column in columns if column != "CHECK"]
    declared = re.findall(r"^\| `(\w+)` \| `[^`]+` \| `[NY]` \|", spec_tables[table], flags=re.M)
    assert columns == declared, (table, columns, declared)
assert not re.search(r"^\s*age\s", tables["contacts"], flags=re.M)

index_pattern = r"^CREATE (?:UNIQUE )?INDEX .*?;"
spec_indexes = set(re.findall(index_pattern, spec, flags=re.M | re.S))
spec_indexes = {item for item in spec_indexes if "ix_contacts_loyalty_points_active" not in item}
indexes = re.findall(index_pattern, sql, flags=re.M | re.S)
assert len(indexes) == len(set(indexes)) == len(spec_indexes) == 97
assert set(indexes) == spec_indexes

views = re.findall(r"^CREATE VIEW public\.(\w+).*?\nSELECT (.*?)\nFROM", sql, flags=re.M | re.S)
assert views == [("v_edge_short_links", "short_code, destination_url, utm_params, opaque_click_token, expires_at")]
assert "GRANT SELECT ON public.v_edge_short_links TO smshub_edge_ro;" in sql
assert re.findall(r"^GRANT (.+) TO smshub_edge_ro;$", sql, flags=re.M) == [
    "SELECT ON public.v_edge_short_links"]
assert set(re.findall(r"CREATE TABLE (\w+) \([^;]*?PARTITION BY RANGE", sql, flags=re.S)) == {
    "click_events", "otp_dispatches", "sms_dlr_events", "sms_cost_ledger"}
assert sql.count(" PARTITION OF message_outbox FOR VALUES IN ") == 6
for item in ("pgcrypto", "pg_trgm", "btree_gin", "btree_gist"):
    assert f"CREATE EXTENSION IF NOT EXISTS {item};" in sql
assert "ensure_monthly_partitions(months_ahead integer DEFAULT 3)" in sql
assert "pg_advisory_xact_lock" in sql
assert "'COMPLETED', 'CANCELLED', 'FAILED'" in sql

stack = json.loads(Path(sys.argv[1]).read_text())
networks, services = stack["networks"], stack["services"]
assert set(networks) == {"dmz_net", "egress_sms_net", "core_internal", "ocr_isolated"}
assert {name for name, net in networks.items() if net.get("internal")} == {"core_internal", "ocr_isolated"}
assert {name for name, svc in services.items() if "ocr_isolated" in svc.get("networks", {})} == {
    "rabbitmq", "minio", "minio-init"}
assert set(services["rabbitmq-otp"]["networks"]) == {"core_internal"}
assert set(services["redis-otp"]["networks"]) == set(services["redis-edge"]["networks"]) == {"core_internal"}
for service in services.values():
    assert all(port["host_ip"] == "127.0.0.1" for port in service.get("ports", []))
print("PASS static: Compose config, 4 networks, 6 queues, 6 DLQs, 32 tables, 1 view, 97 exact indexes, 4 range parents, 6 outbox lanes")
PY

if ! "$DOCKER" info >/dev/null 2>&1; then
    printf '%s\n' 'SKIP live: Docker daemon unavailable. CP-01 and runtime isolation remain unverified.'
    exit 0
fi

# Use a disposable project, randomized local credentials and ephemeral host ports.
# Reversibility tests and volume cleanup affect only this newly created project.
"$PYTHON" - "$verification_dir/.env" <<'PY'
import os
from pathlib import Path
import secrets
import sys
os.umask(0o077)
text = Path(".env.example").read_text()
for line in text.splitlines():
    if line.endswith("=CHANGE_ME_LOCAL_DEV_ONLY"):
        text = text.replace(line, line.split("=", 1)[0] + "=" + secrets.token_hex(24), 1)
text = text.replace("POSTGRES_PORT=5432", "POSTGRES_PORT=0").replace("MATOMO_PORT=8080", "MATOMO_PORT=0")
Path(sys.argv[1]).write_text(text)
PY

live_started=yes
compose build minio
compose up -d --wait --wait-timeout 240 postgres rabbitmq rabbitmq-otp redis-otp redis-edge minio matomo
compose up -d dmz-network-init sms-egress-network-init
compose run --rm --no-deps minio-init

psql_live() {
    compose exec -T postgres psql -X -v ON_ERROR_STOP=1 -U smshub_admin -d smshub "$@"
}
migrate_seed() {
    compose exec -T postgres sh -ec 'for migration_or_seed do
        psql -X -v ON_ERROR_STOP=1 -1 -U smshub_admin -d smshub -f "$migration_or_seed"
    done' sh "$@"
}

migrate_seed /workspace/db/migrations/001_phase1a_schema.up.sql
migrate_seed /workspace/db/migrations/001_phase1a_schema.down.sql
test "$(psql_live -Atc "SELECT to_regclass('public.contacts') IS NULL")" = t
migrate_seed /workspace/db/migrations/001_phase1a_schema.up.sql
for pass in first second; do
    migrate_seed /workspace/db/seeds/01_iran_provinces_cities.sql /workspace/db/seeds/02_ocr_lookup_dictionaries.sql
    counts=$(psql_live -Atc 'SELECT (SELECT count(*) FROM iran_provinces), (SELECT count(*) FROM iran_cities)')
    test "$counts" = "31|70"
    printf 'PASS seed %s: 31 provinces and 70 cities\n' "$pass"
done

plans=$(psql_live -At <<'SQL'
SELECT ensure_monthly_partitions();
SET ROLE smshub_edge_ro;
SELECT count(*) FROM public.v_edge_short_links;
RESET ROLE;
DO $verify$
BEGIN
    IF (SELECT count(*) FROM pg_inherits
        WHERE inhparent IN ('click_events'::regclass, 'otp_dispatches'::regclass,
                            'sms_dlr_events'::regclass, 'sms_cost_ledger'::regclass)) <> 16
       OR (SELECT count(*) FROM pg_inherits WHERE inhparent = 'message_outbox'::regclass) <> 6 THEN
        RAISE EXCEPTION 'Unexpected partition counts';
    END IF;
    IF has_table_privilege('smshub_ocr', 'contacts', 'INSERT')
       OR has_table_privilege('smshub_edge_ro', 'edge_short_links', 'SELECT')
       OR has_table_privilege('smshub_edge_ro', 'v_edge_short_links', 'INSERT')
       OR has_table_privilege('smshub_relay_otp_dispatch','message_outbox_bulk_dispatch','SELECT')
       OR has_column_privilege('smshub_analytics','campaign_recipients','phone_e164','SELECT')
       OR has_column_privilege('smshub_analytics','short_links','opaque_click_token','SELECT')
       OR has_table_privilege('smshub_otp','sms_cost_ledger','UPDATE,DELETE,TRUNCATE')
       OR has_table_privilege('smshub_crm','consent_audit_logs','UPDATE,DELETE,TRUNCATE') THEN
        RAISE EXCEPTION 'Unexpected cross-plane grants';
    END IF;
    IF (SELECT count(*) FROM pg_policies WHERE schemaname = 'public'
        AND tablename IN ('sms_dispatch_attempts', 'sms_cost_ledger')) <> 6 THEN
        RAISE EXCEPTION 'Unexpected SMS traffic policies';
    END IF;
    IF ocr_lookup_dictionaries() -> 'SEX' <> '{"0":"MALE","1":"FEMALE"}'::jsonb THEN
        RAISE EXCEPTION 'Unexpected OCR lookup seed';
    END IF;
END
$verify$;

BEGIN;
INSERT INTO contacts (contact_id, phone_e164, source_type, custom_attributes)
SELECT gen_random_uuid(), ('+989' || lpad(n::text, 9, '0')), 'MANUAL',
       jsonb_build_object('phase1a_fixture', CASE WHEN n = 1 THEN 'rare' ELSE 'common' END)
FROM generate_series(1, 10000) n;
INSERT INTO edge_short_links (short_code, destination_url, is_active, projection_revision)
VALUES ('QAVerify', 'https://example.invalid/test', true, 1);
SELECT gin_clean_pending_list('ix_contacts_attrs_active');
ANALYZE contacts;
ANALYZE edge_short_links;

EXPLAIN (ANALYZE, COSTS OFF, TIMING OFF)
SELECT contact_id FROM contacts
WHERE deleted_at IS NULL AND custom_attributes @> '{"phase1a_fixture":"rare"}';

-- A one-row routing fixture needs a forced access-path probe.
SET LOCAL enable_seqscan = off;
EXPLAIN (ANALYZE, COSTS OFF, TIMING OFF)
SELECT * FROM v_edge_short_links WHERE short_code = 'QAVerify';
EXPLAIN (ANALYZE, COSTS OFF, TIMING OFF)
SELECT clicked_at FROM click_events
WHERE clicked_at >= date_trunc('month', now() AT TIME ZONE 'UTC') AT TIME ZONE 'UTC'
  AND clicked_at < (date_trunc('month', now() AT TIME ZONE 'UTC') + interval '1 month') AT TIME ZONE 'UTC';
ROLLBACK;
SQL
)
printf '%s\n' "$plans"
printf '%s\n' "$plans" | grep -q 'ix_contacts_attrs_active'
printf '%s\n' "$plans" | grep -q 'edge_short_links_pkey'
month_partitions=$(printf '%s\n' "$plans" | grep -Eo 'click_events_[0-9]{6}' | sort -u | wc -l | tr -d ' ')
test "$month_partitions" = 1
if psql_live -qAtc 'SET ROLE smshub_edge_ro; SELECT contact_id FROM contacts' >"$verification_dir/denied.log" 2>&1; then
    printf '%s\n' 'FAIL: edge role can query contacts' >&2
    exit 1
fi
grep -q 'permission denied for table contacts' "$verification_dir/denied.log"
printf '%s\n' 'PASS live SQL: up/down/up, 16 monthly partitions, 6 outbox lanes, GIN and view plans, pruning, ACL denial'

test "$(compose exec -T redis-otp redis-cli --raw CONFIG GET maxmemory-policy | tail -1)" = noeviction
test "$(compose exec -T redis-edge redis-cli --raw CONFIG GET maxmemory-policy | tail -1)" = allkeys-lru
test "$(compose exec -T redis-edge redis-cli --raw CONFIG GET appendonly | tail -1)" = no

for lane in otp.dispatch otp.dlr.reconcile campaign.bulk dlr.reconcile analytics.click ocr.extract; do
    case "$lane" in
        otp.*) broker=rabbitmq-otp ;;
        *) broker=rabbitmq ;;
    esac
    compose exec -T "$broker" rabbitmqctl -q list_queues -p "$lane" name durable --formatter json |
        "$PYTHON" -c 'import json,sys; assert {row["name"]: row["durable"] for row in json.load(sys.stdin)} == {sys.argv[1]:True,sys.argv[1]+".dlq":True}' "$lane"
done
compose exec -T rabbitmq-otp rabbitmqctl -q list_vhosts name --formatter json |
    "$PYTHON" -c 'import json,sys; assert {row["name"] for row in json.load(sys.stdin)} == {"otp.dispatch", "otp.dlr.reconcile"}'
compose exec -T rabbitmq rabbitmqctl -q list_vhosts name --formatter json |
    "$PYTHON" -c 'import json,sys; assert {row["name"] for row in json.load(sys.stdin)} == {"campaign.bulk","dlr.reconcile","analytics.click","ocr.extract"}'

compose run --rm --no-deps --entrypoint /bin/sh minio-init -ec '
    mc alias set local http://minio:9000 "$MINIO_ROOT_USER" "$MINIO_ROOT_PASSWORD" >/dev/null
    mc anonymous get local/ocr-transient | grep -qi private
    mc ilm rule export local/ocr-transient
' | "$PYTHON" -c 'import json,sys; rules=json.load(sys.stdin)["Rules"]; assert any(r["Status"]=="Enabled" and r.get("Filter",{}).get("Prefix")=="abandoned/" and r["Expiration"]["Days"]==7 for r in rules)'

test "$("$DOCKER" network inspect --format '{{.Internal}}' "${project}_ocr_isolated")" = true
core_ip=$("$DOCKER" inspect --format "{{(index .NetworkSettings.Networks \"${project}_core_internal\").IPAddress}}" "$(compose ps -q postgres)")
"$DOCKER" run --rm -i --network "${project}_ocr_isolated" python:3.12-alpine python - "$core_ip" <<'PY'
import socket
import sys

for host, port in (("rabbitmq", 5672), ("minio", 9000)):
    with socket.create_connection((host, port), timeout=5):
        pass
for host, port in (("1.1.1.1", 443), ("2606:4700:4700::1111", 443), (sys.argv[1], 5432), ("rabbitmq-otp", 5672)):
    try:
        with socket.create_connection((host, port), timeout=3):
            raise AssertionError(f"Unexpected OCR connection to {host}:{port}")
    except OSError:
        pass
PY
printf '%s\n' 'PASS live isolation: separate brokers, 6 queues and 6 DLQs, Redis policies, private MinIO and 7-day rule, OCR dependencies reachable with external and core TCP blocked'
printf '%s\n' 'CP-01 fixture checks complete. Target-volume preview SLO and a PITR restore drill require the field environment.'
