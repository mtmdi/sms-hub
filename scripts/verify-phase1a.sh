#!/bin/sh
set -eu

cd "$(dirname "$0")/.."
if [ "${1:-}" = "--export-env" ]; then
    exec "${PYTHON:-python3}" - "${2:?environment file required}" <<'PYENV'
import os
from pathlib import Path
import re
import shlex
import sys
values = dict(os.environ)
lines = []
for number, raw in enumerate(Path(sys.argv[1]).read_text().splitlines(), 1):
    line = raw.strip()
    if not line or line.startswith("#"):
        continue
    match = re.fullmatch(r"(?:export\s+)?([A-Za-z_][A-Za-z0-9_]*)=(.*)", line)
    if not match:
        raise SystemExit(f"Invalid environment assignment at line {number}")
    key, value = match.groups()
    if value.startswith(("'", '"')):
        if len(value) < 2 or value[-1] != value[0]:
            raise SystemExit(f"Unclosed environment quote at line {number}")
        quote = value[0]
        value = value[1:-1]
    else:
        quote = ""
    if quote != "'":
        def interpolate(item):
            name = item.group(1) or item.group(2)
            if name not in values:
                raise SystemExit(f"Unknown environment variable {name} at line {number}")
            return values[name]
        value = re.sub(r"\$\{([A-Za-z_][A-Za-z0-9_]*)\}|\$([A-Za-z_][A-Za-z0-9_]*)", interpolate, value)
    values[key] = value
    lines.append("export " + key + "=" + shlex.quote(value))
print("\n".join(lines))
PYENV
fi

DOCKER=${DOCKER:-docker}
PSQL=${PSQL:-psql}
PYTHON=${PYTHON:-python3}
RUN_LIVE_DB_CHECK=${RUN_LIVE_DB_CHECK:-0}
RUN_LIVE_INFRA_CHECK=${RUN_LIVE_INFRA_CHECK:-0}

verification_dir=$(mktemp -d)
project="smshub-phase1a-verify-$(date +%s)-$$"
live_infra_started=no

compose() {
    "$DOCKER" compose --env-file .env --project-name "$project" "$@"
}

cleanup() {
    status=$?
    if [ "$live_infra_started" = yes ]; then
        compose down --volumes >/dev/null || status=1
    fi
    rm -f "$verification_dir/compose.json" "$verification_dir/denied.log" "$verification_dir/guard.log"
    rmdir "$verification_dir"
    exit "$status"
}
trap cleanup EXIT

sh -n infra/minio/init-bucket.sh
# Validate an isolated copy of the placeholder template. Never render runtime credentials.
verify_prod() (
    set -eu
    template="$verification_dir/.env.prod.example"
    trap 'unlink "$template"' EXIT
    sed -n 's/^# env //p' docker-compose.prod.yml > "$template"
    "$PYTHON" - <<'PROD'
from pathlib import Path
import re

sql = Path("infra/postgres/bootstrap/02_smshub_prod_db_and_roles.sql").read_text()
assert not re.search(r"(?i)alter\s+system|smshub_dev|pg_hba|postgresql\.conf|drop\s+", sql)
assert "CREATE DATABASE smshub_prod OWNER smshub_prod_migrator" in sql
assert "REVOKE CONNECT ON DATABASE smshub_prod FROM PUBLIC" in sql
assert "REVOKE ALL ON SCHEMA public FROM PUBLIC" in sql
assert sql.index(r"\connect smshub_prod") < sql.index("CREATE EXTENSION")
for role, limit, timeout in [("migrator",5,60), ("app",30,15), ("edge_ro",20,2)]:
    assert ":'" + role + "_pw'" in sql
    name = "smshub_prod_" + role
    for verb in ("CREATE", "ALTER"):
        assert re.search(verb + " ROLE " + name + r" WITH LOGIN NOSUPERUSER .*CONNECTION LIMIT " + str(limit) + r" PASSWORD %L", sql)
    assert f"ALTER ROLE {name} SET statement_timeout = '{timeout}s'" in sql
for ext in ("pgcrypto", "pg_trgm", "btree_gin", "btree_gist"):
    assert f"CREATE EXTENSION IF NOT EXISTS {ext};" in sql
defaults = sql.split("ALTER DEFAULT PRIVILEGES")[1:]
assert len(defaults) == 2 and all("TO smshub_prod_app;" in x and "edge_ro" not in x for x in defaults)

edge = Path("infra/edge-proxy")
public = (edge / "nginx-branded-domains.conf.template").read_text()
admin = (edge / "nginx-admin-internal.conf.template").read_text()
for conf in (public, admin):
    assert "listen 443 ssl;" in conf and "ssl_protocols TLSv1.2 TLSv1.3;" in conf
    assert "access_log off;" in conf and "Strict-Transport-Security" in conf
    assert "proxy_set_header Host $host;" in conf
assert "allow 192.0.2.0/24;" in admin and "deny all;" in admin
assert "client_max_body_size 64m;" in admin and "proxy_pass http://smshub-web;" in admin
assert "limit_req zone=" in public and "proxy_pass http://smshub-redirector;" in public
assert public.count("proxy_pass ") == 3
for path in ("matomo.php", "matomo.js"):
    block = public.split("location = /t/" + path + " {", 1)[1].split("\n    }", 1)[0]
    assert "proxy_set_header Host analytics.example;" in block
    assert "proxy_ssl_verify on;" in block and "proxy_pass https://analytics.example/" + path + ";" in block
for path in ("/index.php", "/matomo/", "/config/", "/core/"):
    assert re.search(r"location (?:=|\^~) " + re.escape(path) + r" \{ return 404; \}", public)
overlay = Path("docker-compose.prod.yml").read_text()
assert "smshub_dev" not in overlay and "PGSSLMODE=require" in overlay
for svc in ("rabbitmq", "rabbitmq-otp", "redis-otp", "redis-edge", "minio", "api", "matomo"):
    assert re.search(r"^  "+svc+r":\n(?:    <<: \*prod\n)?    ports: !reset \[\]", overlay,re.M)
for name in ("api","worker-bulk","worker-otp","worker-analytics","web","redirector","ocr-worker"):
    assert f"  {name}:\n    <<: *prod" in overlay
assert "SMSHUB_ENV: production" in overlay and "PGSSLMODE: require" in overlay
assert "max-size:" in overlay and "max-file:" in overlay
print("PASS production bootstrap, proxy boundaries and override structure")
PROD
    if command -v "$DOCKER" >/dev/null 2>&1 && "$DOCKER" compose version >/dev/null 2>&1; then
        set -- "$DOCKER" compose
    elif command -v docker-compose >/dev/null 2>&1; then
        set -- docker-compose
    else
        echo "SKIP: Compose v2 unavailable for production merge validation"
        exit 0
    fi
    set -- "$@" --env-file "$template" --file docker-compose.yml --file docker-compose.apps.yml --file docker-compose.prod.yml config
    "$@" --quiet
    "$@" --format json | "$PYTHON" -c '
import json, sys
from urllib.parse import urlsplit, parse_qs
cfg = json.load(sys.stdin)
services = cfg["services"]
assert not {"matomo","matomo-db"}.intersection(services)
assert cfg["networks"]["ocr_isolated"]["internal"]
assert set(services["ocr-worker"]["networks"]) == {"ocr_isolated"}
for name in ("redirector","web"):
    assert set(services[name]["networks"]) == {"dmz_net","core_internal"}
published = {k:v["ports"] for k,v in services.items() if v.get("ports")}
assert set(published) == {"web","redirector"}
for name, target in [("web",8080), ("redirector",8081)]:
    port, = published[name]
    assert port["host_ip"] == "127.0.0.1" and port["target"] == target
for name in ("api","worker-otp","worker-bulk","worker-analytics","web","redirector","ocr-worker"):
    svc = services[name]
    env = svc["environment"]
    assert env["SMSHUB_ENV"] == "production" and env["PGSSLMODE"] == "require"
    assert svc["logging"]["driver"] == "json-file" and svc["mem_limit"] and float(svc["cpus"]) > 0
    keys = {key for key in env if key.startswith("SMSHUB_DB_")}
    if name in ("ocr-worker","web"):
        assert not keys
        continue
    role = "edge_ro" if name == "redirector" else "app"
    key = "SMSHUB_DB_" + role.upper() + "_URL"
    assert keys == {key}
    url = urlsplit(env[key])
    assert url.username == "smshub_prod_" + role and url.path == "/smshub_prod"
    assert parse_qs(url.query)["sslmode"] == ["require"]
print("PASS production Compose model, loopback, role and network isolation")'
)
verify_prod
if [ "${1:-}" = "--prod-only" ]; then
    exit 0
fi

sh -n scripts/verify-phase1a.sh

# Execute the actual Compose Python command using isolated synthetic credentials.
"$PYTHON" - <<'PYRABBIT'
import copy
import json
import os
from pathlib import Path
import subprocess
import sys
import tempfile
import textwrap

source = Path("docker-compose.yml").read_text()
block = source.split("  rabbitmq-definitions:\n", 1)[1].split("\n  rabbitmq:\n", 1)[0]
code = textwrap.dedent(block.split("      - |\n", 1)[1]).replace("$$", "$")
original = json.loads(Path("infra/rabbitmq/definitions.json").read_text())
snapshot = copy.deepcopy(original)
with tempfile.TemporaryDirectory(prefix="smshub-definitions-") as root:
    root = Path(root)
    (root / "otp").mkdir()
    (root / "core").mkdir()
    script = code.replace('Path("/input/definitions.json")', f'Path({str(Path("infra/rabbitmq/definitions.json").resolve())!r})')
    script = script.replace('Path(f"/output/{broker}/definitions.tmp")', f'Path({str(root)!r}) / broker / "definitions.tmp"')
    script = script.replace('temporary.replace(f"/output/{broker}/definitions.json")', f'temporary.replace(Path({str(root)!r}) / broker / "definitions.json")')
    environment = os.environ.copy()
    for key in ("RABBITMQ_OTP_PASSWORD", "RABBITMQ_CORE_PASSWORD", "RABBITMQ_OCR_PASSWORD"):
        environment[key] = "synthetic-test-value"
    subprocess.run([sys.executable, "-c", script], env=environment, check=True)
    combined = {}
    for broker in ("otp", "core"):
        result = json.loads((root / broker / "definitions.json").read_text())
        for key in ("vhosts", "exchanges", "queues", "bindings"):
            expected = [{k: v for k, v in item.items() if k != "broker"}
                        for item in snapshot[key] if item.get("broker") == broker]
            assert result[key] == expected, (broker, key)
            assert all("broker" not in item for item in result[key])
        combined[broker] = result
    assert original == snapshot
    queues = [item["name"] for result in combined.values() for item in result["queues"]]
    assert len(queues) == len(set(queues)) == 12
    assert sum(name.endswith(".dlq") for name in queues) == 6
print("PASS RabbitMQ definition split: otp and core, 6 queues and 6 DLQs, source unchanged")
PYRABBIT

for quote in unquoted quoted; do
    value='postgres://u:p@h:5432/smshub_dev?sslmode=prefer&application_name=smshub_migrator'
    if [ "$quote" = quoted ]; then
        printf 'SMSHUB_DB_MIGRATOR_URL="%s"\n' "$value" > "$verification_dir/env-test"
    else
        printf 'SMSHUB_DB_MIGRATOR_URL=%s\n' "$value" > "$verification_dir/env-test"
    fi
    parsed=$("$0" --export-env "$verification_dir/env-test")
    ( eval "$parsed"; test "$SMSHUB_DB_MIGRATOR_URL" = "$value" )
done
rm -f "$verification_dir/env-test"
printf '%s\n' 'PASS: quoted and unquoted DSNs retain ampersands'
if grep -q 'dockerfile_inline' docker-compose.yml docker-compose.apps.yml; then
    printf '%s\n' 'FAIL: inline Dockerfiles remain' >&2
    exit 1
fi
python3 -c 'from pathlib import Path; import re; lines=Path(".env.example").read_text().splitlines(); urls=[x for x in lines if re.match(r"SMSHUB_DB_.*_URL=",x) and "&" in x]; assert urls and all(re.match(r"^[^=]+=\".*\"$",x) for x in urls)'

compose_json=""
if command -v "$DOCKER" >/dev/null 2>&1 && "$DOCKER" compose version >/dev/null 2>&1; then
    "$DOCKER" compose --env-file .env.example config --quiet
    "$DOCKER" compose --env-file .env.example config --format json > "$verification_dir/compose.json"
    compose_json="$verification_dir/compose.json"
else
    printf '%s\n' 'INFO: Docker CLI not found; using pure-stdlib Python Compose structural validator.'
fi

"$PYTHON" - "$compose_json" <<'PY'
import json
from pathlib import Path
import re
import sys

def parse_compose_yaml_fallback(text: str) -> dict:
    """Minimal stdlib parser for docker-compose.yml when Docker CLI/PyYAML are unavailable."""
    lines = text.splitlines()
    data = {"services": {}, "networks": {}, "volumes": {}}
    section = None
    item = None
    subkey = None
    in_inline_script = False
    inline_indent = 0

    for raw in lines:
        if not raw.strip() or raw.lstrip().startswith("#"):
            continue
        indent = len(raw) - len(raw.lstrip(" "))
        stripped = raw.strip()

        if in_inline_script:
            if indent > inline_indent:
                continue
            in_inline_script = False

        if indent == 0:
            item = None
            subkey = None
            if stripped in ("services:", "networks:", "volumes:"):
                section = stripped[:-1]
            else:
                section = None
            continue

        if section is None:
            continue

        if indent == 2 and stripped.endswith(":"):
            item = stripped[:-1]
            data[section][item] = {}
            subkey = None
            continue

        if item is None:
            continue

        if section == "networks" and indent == 4 and ":" in stripped:
            k, v = [p.strip() for p in stripped.split(":", 1)]
            data["networks"][item][k] = (v == "true") if v in ("true", "false") else v
            continue

        if section == "services":
            if indent == 4 and ":" in stripped:
                k, v = [p.strip() for p in stripped.split(":", 1)]
                subkey = k
                if v.endswith("|"):
                    in_inline_script = True
                    inline_indent = indent
                elif k == "networks" and v.startswith("[") and v.endswith("]"):
                    data["services"][item]["networks"] = {
                        n.strip(): {} for n in v[1:-1].split(",") if n.strip()
                    }
                elif k == "command" and v.startswith("[") and v.endswith("]"):
                    data["services"][item]["command"] = [
                        c.strip().strip('"').strip("'") for c in v[1:-1].split(",") if c.strip()
                    ]
                elif k in ("ports", "command") and not v:
                    data["services"][item][k] = []
                elif k == "depends_on" and not v:
                    data["services"][item]["depends_on"] = {}
                else:
                    data["services"][item][k] = v
            elif indent == 6 and subkey == "ports" and stripped.startswith("- "):
                val = stripped[2:].strip().strip('"').strip("'")
                host_ip = val.split(":", 1)[0]
                data["services"][item].setdefault("ports", []).append({"host_ip": host_ip, "raw": val})
            elif indent == 6 and subkey == "depends_on" and stripped.endswith(":"):
                data["services"][item].setdefault("depends_on", {})[stripped[:-1]] = {}
            elif indent == 6 and subkey == "command" and stripped.startswith("- "):
                val = stripped[2:].strip()
                if val.endswith("|"):
                    in_inline_script = True
                    inline_indent = indent
                data["services"][item].setdefault("command", []).append(val)
    return data

# 1. Validate docker-compose.yml (no local postgres service/volume, 4 networks, ocr_isolated)
compose_text = Path("docker-compose.yml").read_text(encoding="utf-8")
assert "postgres_data" not in compose_text and "pg_data" not in compose_text, "Local Postgres volume must not exist"
assert "postgres:" not in compose_text, "Local postgres service must not exist in docker-compose.yml"

if sys.argv[1]:
    stack = json.loads(Path(sys.argv[1]).read_text(encoding="utf-8"))
else:
    stack = parse_compose_yaml_fallback(compose_text)

networks, services, volumes = stack["networks"], stack["services"], stack.get("volumes", {})
assert "postgres" not in services, "postgres service found in Compose stack"
assert "postgres_data" not in volumes and "pg_data" not in volumes, "postgres volume found in Compose stack"
for svc_name, svc in services.items():
    assert "postgres" not in svc.get("depends_on", {}), f"{svc_name} depends_on postgres"

assert set(networks) == {"dmz_net", "egress_sms_net", "core_internal", "ocr_isolated"}
assert {name for name, net in networks.items() if net.get("internal")} == {"core_internal", "ocr_isolated"}
assert {name for name, svc in services.items() if "ocr_isolated" in svc.get("networks", {})} == {
    "rabbitmq", "minio", "minio-init"
}
assert set(services["rabbitmq-otp"]["networks"]) == {"core_internal"}
assert set(services["redis-otp"]["networks"]) == set(services["redis-edge"]["networks"]) == {"core_internal"}
assert "noeviction" in " ".join(str(x) for x in services["redis-otp"].get("command", []))
edge_cmd = " ".join(str(x) for x in services["redis-edge"].get("command", []))
assert "allkeys-lru" in edge_cmd and "--appendonly no" in edge_cmd
for svc_name, service in services.items():
    for port in service.get("ports", []):
        if isinstance(port, dict):
            assert port.get("host_ip") == "127.0.0.1", f"Non-loopback host binding in {svc_name}: {port}"

# 2. Validate .env.example targets external shared postgress (smshub_dev) with no real secrets
env_example = Path(".env.example").read_text(encoding="utf-8")
assert "POSTGRES_PASSWORD=" not in env_example and "POSTGRES_PORT=" not in env_example
for required in (
    "PGHOST=postgres.example.com",
    "PGPORT=5432",
    "PGDATABASE=smshub_dev",
    "SMSHUB_DB_MIGRATOR_USER=smshub_dev_migrator",
    "SMSHUB_DB_APP_USER=smshub_dev_app",
    "SMSHUB_DB_EDGE_RO_USER=smshub_dev_edge_ro",
    "SMSHUB_DB_MIGRATOR_URL=",
    "SMSHUB_DB_APP_URL=",
    "SMSHUB_DB_EDGE_RO_URL=",
):
    assert required in env_example, f"Missing {required} in .env.example"
assert "smshub_prod" not in env_example, ".env.example must never target smshub_prod"

# 3. Validate RabbitMQ definitions against SPEC-05 (6 queues + 6 DLQs)
definitions = json.loads(Path("infra/rabbitmq/definitions.json").read_text(encoding="utf-8"))
nfr = Path("docs/specs/05-nfr-scale-security-compliance.md").read_text(encoding="utf-8")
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

# 4. Validate SQL parity against SPEC-02 (36 tables, 2 views, 109 indexes) and separate parameterized grants
spec = Path("docs/specs/02-data-model-and-lifecycles.md").read_text(encoding="utf-8")
sql = "\n".join(p.read_text(encoding="utf-8") for p in sorted(Path("db/migrations").glob("*.up.sql")))
grants_sql = "\n".join(p.read_text(encoding="utf-8") for p in sorted(Path("db/grants").glob("*.sql")))
assert not re.search(r"^\\(if|else|endif|set)\b", sql, flags=re.M), "db/migrations/*.up.sql must contain pure PostgreSQL SQL (no psql directives)"
assert ':"edge_ro_role"' not in sql and ':"app_role"' not in sql, "db/migrations/*.up.sql must not contain psql variable interpolation"
sections = re.split(r"^#### `(\w+)`$", spec, flags=re.M)
spec_tables = dict(zip(sections[1::2], sections[2::2]))
spec_tables.pop("v_edge_short_links")
spec_tables.pop("v_edge_active_domains")
password_up, password_down = [Path("db/migrations/004_admin_local_password_auth."+direction+".sql").read_text() for direction in ("up","down")]
for ddl in (password_up, password_down):
    assert not re.search(r"(?m)^\s*\\|:[\x22\x27]", ddl)
columns = ["email", "password_hash", "password_updated_at", "failed_login_count", "locked_until"]
assert re.findall(r"ADD COLUMN (\w+)", password_up) == columns
assert re.findall(r"DROP COLUMN (\w+)", password_down) == columns[::-1]
assert "CREATE UNIQUE INDEX ux_admin_users_lower_email ON public.admin_users (lower(email))" in password_up
assert "DROP INDEX public.ux_admin_users_lower_email;" in password_down
print("PASS migration 004 pure SQL and matching rollback")
migration = Path("db/migrations/003_businesses_domains_and_consents.up.sql").read_text()
rollback = Path("db/migrations/003_businesses_domains_and_consents.down.sql").read_text()
for source in (migration, rollback):
    assert not re.search(r"^\s*\\|:[\x22\x27]\w+", source, re.M)
new_tables = ["businesses", "business_domains", "business_sender_lines", "contact_business_consents"]
assert re.findall(r"^CREATE TABLE (\w+)", migration, re.M) == new_tables
assert re.findall(r"DROP TABLE public\.(\w+);", rollback) == new_tables[::-1]
assert "DROP VIEW public.v_edge_active_domains;" in rollback
assert "DROP VIEW public.v_edge_short_links_003;" in rollback
assert "CASCADE" not in rollback.upper()
for table, alter in re.findall(r"ALTER TABLE public\.(\w+) (.*?);", migration, re.S):
    for col in re.findall(r"ADD COLUMN (\w+)", alter):
        assert f"ALTER TABLE public.{table} DROP COLUMN {col};" in rollback
tables = dict(re.findall(r"^CREATE TABLE (\w+) \(\n(.*?)^\)(?: PARTITION BY [^;]+)?;",
                         sql, flags=re.M | re.S))
assert set(tables) == set(spec_tables) and len(tables) == 36, (len(tables), set(tables) ^ set(spec_tables))
for table, body in tables.items():
    columns = re.findall(r"^    (\w+) (?!\()(?!CONSTRAINT\b)", body, flags=re.M)
    columns = [column for column in columns if column not in ("CHECK", "PRIMARY", "UNIQUE")]
    declared = re.findall(r"^\| `(\w+)` \| `[^`]+` \| `[NY]` \|", spec_tables[table], flags=re.M)
    for altered, body in re.findall(r"ALTER TABLE public\.(\w+) (.*?);", migration, re.S):
        if altered == table:
            columns.extend(re.findall(r"ADD COLUMN (\w+)", body))
    assert columns == declared, (table, columns, declared)
assert not re.search(r"^\s*age\s", tables["contacts"], flags=re.M)

index_pattern = r"^CREATE (?:UNIQUE )?INDEX .*?;"
spec_indexes = set(re.findall(index_pattern, spec, flags=re.M | re.S))
spec_indexes = {item for item in spec_indexes if "ix_contacts_loyalty_points_active" not in item}
# SPEC-02 freezes the original 109 indexes. Validate migration 004 independently.
assert len(re.findall(index_pattern,password_up,flags=re.M|re.S)) == 1
base_sql = sql.removesuffix(password_up)
assert base_sql != sql
indexes = re.findall(index_pattern, base_sql, flags=re.M | re.S)
assert len(indexes) == len(set(indexes)) == len(spec_indexes) == 109
assert set(indexes) == spec_indexes

view_pattern = r"^CREATE (?:OR REPLACE )?VIEW public\.(\w+).*?\nSELECT (.*?)\nFROM"
legacy = "short_code, destination_url, utm_params, opaque_click_token, expires_at"
views = re.findall(view_pattern, sql, flags=re.M | re.S)
assert len(set(name for name, _ in views)) == 2
assert "WHERE d.status = 'ACTIVE' AND b.status = 'ACTIVE';" in migration
assert "WHERE is_active;" in migration
assert "WHERE domain_role = 'SHORT_LINK' AND is_primary = TRUE AND status = 'ACTIVE';" in migration
assert "FOREIGN KEY (business_id, short_domain_id)" in migration
assert "REFERENCES public.business_domains(business_id, domain_id)" in migration
assert not re.search(r"^\s*\\", rollback, re.M)
assert views == [("v_edge_short_links", legacy), ("v_edge_short_links", legacy + ", short_domain_host"),
                 ("v_edge_active_domains", "hostname, domain_role")]
assert re.findall(view_pattern, rollback, re.M | re.S) == [("v_edge_short_links", legacy)]
assert 'GRANT SELECT ON public.v_edge_active_domains TO :"edge_ro_role";' in grants_sql
assert 'REVOKE ALL ON ALL TABLES IN SCHEMA public FROM PUBLIC, :"edge_ro_role";' in grants_sql
edge_grants = re.findall(r'^GRANT (.*) TO :"edge_ro_role";', grants_sql, re.M)
assert sorted(edge_grants) == ["SELECT ON public.v_edge_active_domains", "SELECT ON public.v_edge_short_links"]
assert 'GRANT SELECT, INSERT, UPDATE, DELETE ON ALL TABLES IN SCHEMA public TO :"app_role";' in grants_sql
assert 'GRANT SELECT ON public.v_edge_short_links TO :"edge_ro_role";' in grants_sql
assert 'REVOKE UPDATE, DELETE, TRUNCATE ON public.consent_audit_logs, public.audit_logs, public.sms_cost_ledger FROM :"app_role";' in grants_sql
for legacy_role in ("smshub_crm", "smshub_ocr", "smshub_edge_owner", "smshub_edge_ro;", "smshub_otp"):
    assert legacy_role not in sql and legacy_role not in grants_sql, f"Legacy Docker-only role reference found: {legacy_role}"

seed_sql = "\n".join(p.read_text(encoding="utf-8") for p in sorted(Path("db/seeds").glob("*.sql")))
assert 'GRANT EXECUTE ON FUNCTION public.ocr_lookup_dictionaries(jsonb) TO :"app_role";' in seed_sql
assert "smshub_ocr" not in seed_sql and "smshub_crm" not in seed_sql

assert set(re.findall(r"CREATE TABLE (\w+) \([^;]*?PARTITION BY RANGE", sql, flags=re.S)) == {
    "click_events", "otp_dispatches", "sms_dlr_events", "sms_cost_ledger"}
assert sql.count(" PARTITION OF message_outbox FOR VALUES IN ") == 6
for item in ("pgcrypto", "pg_trgm", "btree_gin", "btree_gist"):
    assert f"'{item}'" in sql or f"CREATE EXTENSION IF NOT EXISTS {item};" in sql
    assert f"'{item}'" in grants_sql
assert "ensure_monthly_partitions(months_ahead integer DEFAULT 3)" in sql
assert "pg_advisory_xact_lock" in sql
assert "'COMPLETED', 'CANCELLED', 'FAILED'" in sql

# Validate incremental migration 002 (ASANAK provider_code enum extension + clean down rollback + Makefile order)
mig002_up_path = Path("db/migrations/002_add_asanak_provider_code.up.sql")
mig002_down_path = Path("db/migrations/002_add_asanak_provider_code.down.sql")
assert mig002_up_path.exists() and mig002_down_path.exists(), "Missing migration 002 up/down files"
mig002_up = mig002_up_path.read_text(encoding="utf-8")
mig002_down = mig002_down_path.read_text(encoding="utf-8")
assert not re.search(r"^\\", mig002_up + "\n" + mig002_down, flags=re.M), "Migration 002 must contain zero psql directives"
assert "sms_providers_provider_code_check" in mig002_up and "'ASANAK'" in mig002_up, "Migration 002 up must add ASANAK to sms_providers_provider_code_check"
assert "sms_providers_provider_code_check" in mig002_down and "'ASANAK'" not in mig002_down, "Migration 002 down must revert ASANAK cleanly"
makefile_text = Path("Makefile").read_text(encoding="utf-8")
assert "db/migrations/*.up.sql | LC_ALL=C sort" in makefile_text, "Makefile migrate-up must apply migrations in deterministic ascending order"
assert "db/migrations/*.down.sql | LC_ALL=C sort -r" in makefile_text, "Makefile migrate-down must apply migrations in deterministic reverse-descending order"

# 5. Validate non-invasive DBA bootstrap script
bootstrap_path = Path("infra/postgres/bootstrap/01_smshub_dev_db_and_roles.sql")
assert bootstrap_path.exists(), "Missing infra/postgres/bootstrap/01_smshub_dev_db_and_roles.sql"
bootstrap_sql = bootstrap_path.read_text(encoding="utf-8")
assert not Path("infra/postgres/init/01-roles.sql").exists(), "Obsolete Docker init script 01-roles.sql must be removed"
for required_var in (":'migrator_pw'", ":'app_pw'", ":'edge_ro_pw'"):
    assert required_var in bootstrap_sql, f"Missing parameterized password variable {required_var}"
for forbidden in ("PASSWORD '", "ALTER SYSTEM", "systemctl", "iptables", "ufw", "smshub_prod"):
    assert forbidden.lower() not in bootstrap_sql.lower(), f"Forbidden token {forbidden!r} in bootstrap SQL"
for expected in (
    "CREATE DATABASE smshub_dev OWNER smshub_dev_migrator",
    "REVOKE CONNECT, TEMPORARY ON DATABASE smshub_dev FROM PUBLIC;",
    "REVOKE ALL ON SCHEMA public FROM PUBLIC;",
    "smshub_dev_migrator",
    "smshub_dev_app",
    "smshub_dev_edge_ro",
    "NOSUPERUSER",
    "CONNECTION LIMIT 5",
    "CONNECTION LIMIT 30",
    "CONNECTION LIMIT 20",
    "statement_timeout = '60s'",
    "statement_timeout = '15s'",
    "statement_timeout = '2s'",
    "GRANT SELECT, INSERT, UPDATE, DELETE ON TABLES TO smshub_dev_app;",
):
    assert expected in bootstrap_sql, f"Missing {expected!r} in bootstrap SQL"
assert "ON TABLES TO smshub_dev_edge_ro" not in bootstrap_sql

print("PASS static: 0 local Postgres services, 4 networks, 6 queues, 6 DLQs, 36 tables, 2 views, 109 exact indexes, 4 range parents, 6 outbox lanes, non-invasive bootstrap")
PY

# 6. Negative self-test of Makefile check-dev-db-guard (zero network I/O)
if SMSHUB_DB_MIGRATOR_URL="postgresql://smshub_prod_migrator:dummy@192.168.1.27:5432/smshub_prod" \
   PGDATABASE="smshub_prod" \
   make check-dev-db-guard >"$verification_dir/guard.log" 2>&1; then
    printf '%s\n' 'FAIL: check-dev-db-guard allowed smshub_prod' >&2
    exit 1
fi
grep -q 'GUARD FAIL' "$verification_dir/guard.log"

if SMSHUB_DB_MIGRATOR_URL="postgresql://smshub_dev_migrator:dummy@192.168.1.27:5432/postgres" \
   PGDATABASE="smshub_dev" \
   make check-dev-db-guard >"$verification_dir/guard.log" 2>&1; then
    printf '%s\n' 'FAIL: check-dev-db-guard allowed non-smshub_dev database' >&2
    exit 1
fi
grep -q 'GUARD FAIL' "$verification_dir/guard.log"

SMSHUB_ENV=development \
PGDATABASE=smshub_dev \
SMSHUB_DB_MIGRATOR_URL="postgresql://smshub_dev_migrator:dummy@192.168.1.27:5432/smshub_dev?sslmode=prefer" \
SMSHUB_DB_APP_URL="postgresql://smshub_dev_app:dummy@192.168.1.27:5432/smshub_dev?sslmode=prefer" \
SMSHUB_DB_EDGE_RO_URL="postgresql://smshub_dev_edge_ro:dummy@192.168.1.27:5432/smshub_dev?sslmode=prefer" \
make check-dev-db-guard >"$verification_dir/guard.log" 2>&1
grep -q 'PASS dev-db-guard' "$verification_dir/guard.log"
printf '%s\n' 'PASS guard negative self-test: rejects smshub_prod and non-smshub_dev DSNs, accepts smshub_dev'

if [ "$RUN_LIVE_DB_CHECK" = 1 ]; then
    if [ -z "${SMSHUB_DB_MIGRATOR_URL:-}" ] && [ -f .env ]; then
        env_exports=$("$0" --export-env .env) || exit 1
        eval "$env_exports"
    fi
    command -v "$PSQL" >/dev/null 2>&1 || { printf '%s\n' 'FAIL: psql is required when RUN_LIVE_DB_CHECK=1' >&2; exit 1; }
    make check-dev-db-guard
    case "${SMSHUB_DB_MIGRATOR_URL:-}:${SMSHUB_DB_EDGE_RO_URL:-}" in
        *CHANGE_ME_DEV_ONLY*) printf '%s\n' 'FAIL: replace CHANGE_ME_DEV_ONLY placeholders before live DB check' >&2; exit 1 ;;
    esac
    test -n "${SMSHUB_DB_EDGE_RO_URL:-}" || { printf '%s\n' 'FAIL: SMSHUB_DB_EDGE_RO_URL is required for RUN_LIVE_DB_CHECK=1' >&2; exit 1; }

    edge_ro="${SMSHUB_DB_EDGE_RO_USER:-smshub_dev_edge_ro}"
    app_role="${SMSHUB_DB_APP_USER:-smshub_dev_app}"
    psql_migrator() {
        "$PSQL" -X -v ON_ERROR_STOP=1 "$SMSHUB_DB_MIGRATOR_URL" "$@"
    }

    make migrate-up
    make migrate-down
    test "$(psql_migrator -Atc "SELECT to_regclass('public.contacts') IS NULL")" = t
    make migrate-up
    for pass in first second; do
        make seed
        counts=$(psql_migrator -Atc 'SELECT (SELECT count(*) FROM iran_provinces), (SELECT count(*) FROM iran_cities)')
        test "$counts" = "31|70"
        printf 'PASS seed %s: 31 provinces and 70 cities\n' "$pass"
    done

    plans=$(psql_migrator -At <<SQL
SELECT current_database();
SELECT ensure_monthly_partitions();
DO \$verify\$
BEGIN
    IF current_database() <> 'smshub_dev' THEN
        RAISE EXCEPTION 'Live check refused non-smshub_dev database: %', current_database();
    END IF;
    IF (SELECT count(*) FROM pg_inherits
        WHERE inhparent IN ('click_events'::regclass, 'otp_dispatches'::regclass,
                            'sms_dlr_events'::regclass, 'sms_cost_ledger'::regclass)) <> 16
       OR (SELECT count(*) FROM pg_inherits WHERE inhparent = 'message_outbox'::regclass) <> 6 THEN
        RAISE EXCEPTION 'Unexpected partition counts';
    END IF;
    IF has_table_privilege('$edge_ro', 'edge_short_links', 'SELECT')
       OR NOT has_table_privilege('$edge_ro', 'v_edge_active_domains', 'SELECT')
       OR has_table_privilege('$edge_ro', 'v_edge_active_domains', 'INSERT,UPDATE,DELETE')
       OR has_table_privilege('$edge_ro', 'businesses', 'SELECT')
       OR has_table_privilege('$edge_ro', 'business_domains', 'SELECT')
       OR has_table_privilege('$edge_ro', 'business_sender_lines', 'SELECT')
       OR has_table_privilege('$edge_ro', 'contact_business_consents', 'SELECT')
       OR has_table_privilege('$edge_ro', 'campaigns', 'SELECT')
       OR has_table_privilege('$edge_ro', 'click_events', 'SELECT')
       OR has_table_privilege('$edge_ro', 'contacts', 'SELECT')
       OR has_table_privilege('$edge_ro', 'v_edge_short_links', 'INSERT')
       OR has_table_privilege('$app_role', 'sms_cost_ledger', 'UPDATE,DELETE,TRUNCATE')
       OR has_table_privilege('$app_role', 'consent_audit_logs', 'UPDATE,DELETE,TRUNCATE')
       OR has_table_privilege('$app_role', 'audit_logs', 'UPDATE,DELETE,TRUNCATE') THEN
        RAISE EXCEPTION 'Unexpected cross-role privileges';
    END IF;
    IF ocr_lookup_dictionaries() -> 'SEX' <> '{"0":"MALE","1":"FEMALE"}'::jsonb THEN
        RAISE EXCEPTION 'Unexpected OCR lookup seed';
    END IF;
END
\$verify\$;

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

    "$PSQL" -X -v ON_ERROR_STOP=1 -Atc "SELECT count(*) FROM public.v_edge_short_links;" "$SMSHUB_DB_EDGE_RO_URL" >/dev/null
    if "$PSQL" -X -v ON_ERROR_STOP=1 -qAtc "SELECT contact_id FROM public.contacts LIMIT 1;" "$SMSHUB_DB_EDGE_RO_URL" >"$verification_dir/denied.log" 2>&1; then
        printf '%s\n' 'FAIL: edge_ro role can query contacts' >&2
        exit 1
    fi
    grep -q 'permission denied for table contacts' "$verification_dir/denied.log"
    printf '%s\n' 'PASS live CP-01 (smshub_dev on postgress): up/down/up, 16 monthly partitions, 6 outbox lanes, GIN and view plans, pruning, edge_ro denial'
else
    printf '%s\n' 'SKIP live DB: set RUN_LIVE_DB_CHECK=1 (targeting smshub_dev on postgress after DBA bootstrap) to run live CP-01 checks.'
fi

if [ "$RUN_LIVE_INFRA_CHECK" = 1 ]; then
    command -v "$DOCKER" >/dev/null 2>&1 && "$DOCKER" info >/dev/null 2>&1 || {
        printf '%s\n' 'FAIL: Docker daemon required when RUN_LIVE_INFRA_CHECK=1' >&2; exit 1; }
    test -f .env && ! grep -q 'CHANGE_ME_DEV_ONLY' .env || {
        printf '%s\n' 'FAIL: configured .env required when RUN_LIVE_INFRA_CHECK=1' >&2; exit 1; }

    live_infra_started=yes
    compose build minio
    compose up -d --wait --wait-timeout 240 rabbitmq rabbitmq-otp redis-otp redis-edge minio
    compose up -d dmz-network-init sms-egress-network-init
    compose run --rm --no-deps minio-init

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
    pg_host=${PGHOST:-192.168.1.27}
    pg_port=${PGPORT:-5432}
    "$DOCKER" run --rm -i --network "${project}_ocr_isolated" python:3.12-alpine python - "$pg_host" "$pg_port" <<'PY'
import socket
import sys

for host, port in (("rabbitmq", 5672), ("minio", 9000)):
    with socket.create_connection((host, port), timeout=5):
        pass
for host, port in (("1.1.1.1", 443), ("2606:4700:4700::1111", 443), (sys.argv[1], int(sys.argv[2])), ("rabbitmq-otp", 5672)):
    try:
        with socket.create_connection((host, port), timeout=3):
            raise AssertionError(f"Unexpected OCR connection to {host}:{port}")
    except OSError:
        pass
PY
    printf '%s\n' 'PASS live SMS-hub runtime: separate brokers, 6 queues + 6 DLQs, Redis policies, private MinIO + 7-day rule, ocr_isolated zero egress'
else
    printf '%s\n' 'SKIP live SMS-hub runtime: set RUN_LIVE_INFRA_CHECK=1 on SMS-hub to verify live containers and ocr_isolated egress.'
fi
