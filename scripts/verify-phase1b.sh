#!/usr/bin/env bash
set -euo pipefail

export PATH="/opt/homebrew/bin:/usr/local/bin:$PATH"

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT_DIR"

DOCKER="${DOCKER:-docker}"
PYTHON="${PYTHON:-python3}"
RUBY="${RUBY:-ruby}"
NPM="${NPM:-npm}"
GO="${GO:-go}"
SQLC="${SQLC:-sqlc}"

echo "==> [Phase 1B] Step 1 & 2: Validating contracts/openapi.yaml and contracts/asyncapi-queues.yaml..."
"$RUBY" -EUTF-8 -ryaml -rjson -e '
openapi = YAML.safe_load(File.read("contracts/openapi.yaml", encoding: "UTF-8"))
asyncapi = YAML.safe_load(File.read("contracts/asyncapi-queues.yaml", encoding: "UTF-8"))
abort("ERROR: contracts/openapi.yaml must declare openapi 3.1.0") unless openapi["openapi"] == "3.1.0"
abort("ERROR: contracts/asyncapi-queues.yaml must declare asyncapi 2.6.0") unless asyncapi["asyncapi"] == "2.6.0"

def check_refs(doc, node)
  missing = []
  case node
  when Hash
    if node.key?("$ref") && node["$ref"].is_a?(String) && node["$ref"].start_with?("#/")
      parts = node["$ref"][2..].split("/").map { |s| s.gsub("~1", "/").gsub("~0", "~") }
      cur = doc
      parts.each { |k| cur = (cur.is_a?(Hash) ? cur[k] : nil) }
      missing << node["$ref"] if cur.nil?
    end
    node.each_value { |v| missing.concat(check_refs(doc, v)) }
  when Array
    node.each { |v| missing.concat(check_refs(doc, v)) }
  end
  missing.uniq
end

oa_missing_refs = check_refs(openapi, openapi)
abort("ERROR: broken $ref in contracts/openapi.yaml: #{oa_missing_refs.inspect}") unless oa_missing_refs.empty?
aa_missing_refs = check_refs(asyncapi, asyncapi)
abort("ERROR: broken $ref in contracts/asyncapi-queues.yaml: #{aa_missing_refs.inspect}") unless aa_missing_refs.empty?

ops = []
openapi["paths"].each do |p, methods|
  methods.each do |m, spec|
    next if m == "parameters"
    ops << spec["operationId"]
  end
end
abort("ERROR: expected 72 HTTP operations in OpenAPI, got #{ops.size}") unless ops.size == 72

spec03 = File.read("docs/specs/03-api-contracts-and-errors.md", encoding: "UTF-8")
spec_errs = spec03.scan(/\bERR-[A-Z]+-\d{3}\b/).uniq.sort
oa_errs = (openapi.dig("components", "schemas", "ErrorCode", "enum") || []).sort
abort("ERROR: OpenAPI ErrorCode count #{oa_errs.size} != SPEC-03 #{spec_errs.size}") unless oa_errs == spec_errs

abort("auth contract mismatch") unless ops.grep(/^API-AUTH-/).sort == (1..5).map { |i| format("API-AUTH-%02d", i) }
abort("duplicate operation IDs") unless ops.uniq.size == 72
abort("missing geography reads") unless ops.grep(/^API-GEO-/).sort == %w[API-GEO-01 API-GEO-02]
biz_ids = (1..10).map { |n| format("API-BIZ-%02d", n) }
abort("business operations missing") unless ops.grep(/^API-BIZ-/).sort == biz_ids
catalog = openapi.fetch("x-error-catalog")
abort("orphan problem codes") unless oa_errs.uniq.size == 60 && oa_errs == catalog.keys.sort
biz_ops = openapi["paths"].values.flat_map(&:values).select { |op| biz_ids.include?(op["operationId"]) }
oa_errs.grep(/^ERR-BIZ-/).each do |code|
  abort("unused business problem #{code}") unless biz_ops.any? { |op| op["description"].include?(code) }
end

biz_paths = openapi.fetch("paths").select { |path, _| path.start_with?("/api/v1/businesses") }
biz_paths.each do |path, methods|
  methods.each do |method, operation|
    next if method == "parameters"
    abort("business operation mismatch") unless biz_ids.include?(operation["operationId"])
    params = operation.fetch("parameters").map { |param| param.fetch("$ref", "").split("/").last }
    abort("missing idempotency key") if method == "post" && !params.include?("IdempotencyKey")
    abort("missing problem response") unless operation.dig("responses", "default", "$ref") == "#/components/responses/ProblemResponse"
    abort("missing API role") unless operation.fetch("description").include?("PLATFORM_ADMIN")
  end
end
%w[CreateCampaignRequest UpdateCampaignRequest Campaign].each do |name|
  schema = openapi.fetch("components").fetch("schemas").fetch(name)
  %w[business_id short_domain_id].each do |field|
    abort("campaign scope drift") unless schema.dig("properties",field,"format") == "uuid" && !schema.fetch("required",[]).include?(field)
  end
end
abort("legacy consent request incompatible") unless openapi.dig("components","schemas","MarketingOptOutRequest","properties","business_id","format") == "uuid"
ocr_ct = openapi.dig("paths", "/api/v1/ocr/batches", "post", "requestBody", "content", "multipart/form-data", "encoding", "images", "contentType") || ""
%w[image/jpeg image/png image/webp image/heic image/heif].each do |mt|
  abort("ERROR: API-OCR-04 missing media type #{mt}") unless ocr_ct.include?(mt)
end

otp_get_headers = openapi.dig("paths", "/api/v1/otp/client-apps/{client_app_id}", "get", "responses", "200", "headers") || {}
abort("ERROR: API-OTP-08 missing ETag response header") unless otp_get_headers.key?("ETag")

cmp_req = openapi.dig("components", "schemas", "CreateCampaignRequest", "properties") || {}
%w[exclude_known_blacklisted override_frequency_cap override_reason attach_opaque_click_token].each do |field|
  abort("ERROR: CreateCampaignRequest missing API-OQ-01 field #{field}") unless cmp_req.key?(field)
end

defs = JSON.parse(File.read("infra/rabbitmq/definitions.json", encoding: "UTF-8"))
defs["queues"].each do |q|
  ch = asyncapi["channels"][q["name"]]
  abort("ERROR: AsyncAPI missing channel #{q["name"]}") unless ch
  qbind = ch.dig("bindings", "amqp", "queue")
  abort("ERROR: AsyncAPI vhost mismatch for #{q["name"]}") unless qbind["vhost"] == q["vhost"]
  unless q["arguments"].empty?
    args = ch.dig("bindings", "amqp", "x-arguments")
    q["arguments"].each do |k, v|
      abort("ERROR: AsyncAPI arg mismatch #{q["name"]}.#{k}") unless args[k] == v
    end
  end
end
puts "PASS: OpenAPI 3.1 (72 ops, 60 ERR-* codes, 0 broken refs) & AsyncAPI (12 channels matching definitions.json)"
'

echo "==> [Phase 1B] Step 3: Validating sqlc.yaml, zero-PII v_edge_short_links queries, and cmd/redirector import isolation..."
"$RUBY" -EUTF-8 -ryaml -e '
sqlc = YAML.safe_load(File.read("sqlc.yaml", encoding: "UTF-8"))
abort("ERROR: sqlc.yaml version must be 2") unless sqlc["version"] == "2"

edge_sql = File.read("db/queries/edge_shortlinks.sql", encoding: "UTF-8")
abort("ERROR: edge_shortlinks.sql must query public.v_edge_short_links") unless edge_sql.include?("public.v_edge_short_links")
%w[contacts phone_e164 full_name contact_id].each do |pii|
  abort("ERROR: forbidden PII reference #{pii} in db/queries/edge_shortlinks.sql") if edge_sql.include?(pii)
end

models_go = File.read("internal/platform/db/sqlcgen/models.go", encoding: "UTF-8")
edge_struct = models_go[/type VEdgeShortLink struct \{.*?\}/m]
abort("ERROR: missing VEdgeShortLink struct in models.go") unless edge_struct
edge_go = File.read("internal/platform/db/sqlcgen/edge_shortlinks.sql.go", encoding: "UTF-8")
%w[ContactID Phone FullName].each do |pii|
  abort("ERROR: VEdgeShortLink/edge_shortlinks.sql.go must not contain #{pii}") if edge_struct.include?(pii) || edge_go.include?(pii)
end

redir_go = File.read("cmd/redirector/main.go", encoding: "UTF-8")
%w[internal/modules/ NewAppPool NewOTPPool DBAppURL].each do |forbidden|
  abort("ERROR: cmd/redirector/main.go violates bulkhead isolation by referencing #{forbidden}") if redir_go.include?(forbidden)
end
abort("ERROR: cmd/redirector/main.go must use NewEdgeReadOnlyPool") unless redir_go.include?("NewEdgeReadOnlyPool")
puts "PASS: sqlc.yaml, zero-PII v_edge_short_links queries/models, and cmd/redirector import bulkhead"
'

echo "==> [Phase 1B] Step 4: Validating docker-compose.apps.yml network & zero-Postgres isolation..."
"$RUBY" -EUTF-8 -ryaml -e '
app_compose = YAML.safe_load(File.read("docker-compose.apps.yml", encoding: "UTF-8"))
svcs = app_compose["services"] || {}
abort("ERROR: docker-compose.apps.yml must NOT define postgres") if svcs.key?("postgres") || (app_compose["volumes"] || {}).key?("pg_data")

%w[api worker-otp worker-bulk worker-analytics redirector ocr-worker web].each do |svc|
  abort("ERROR: missing service #{svc} in docker-compose.apps.yml") unless svcs.key?(svc)
end

abort("ERROR: guest AMQP credentials") if File.read("docker-compose.apps.yml").include?("amqp://guest:")
%w[api worker-otp].each do |service|
  %w[ADMIN_JWT_SECRET OTP_AUTH_PEPPER OTP_AEAD_KEY_HEX].each do |key|
    expected = "${#{key}:?set #{key}}"
    abort("ERROR: #{service} missing #{key}") unless svcs.dig(service, "environment", key) == expected
  end
end
definitions = YAML.safe_load(File.read("infra/rabbitmq/definitions.json"))
[
  ["OTP", "otp_runtime", "rabbitmq-otp", "otp.dispatch", %w[api worker-otp]],
  ["CORE", "core_runtime", "rabbitmq", "campaign.bulk", %w[api worker-bulk]],
  ["CORE", "core_runtime", "rabbitmq", "analytics.click", %w[worker-analytics redirector]],
  ["OCR", "ocr_runtime", "rabbitmq", "ocr.extract", %w[ocr-worker]]
].each do |scope, user, host, lane, services|
  broker = scope == "OTP" ? "otp" : "core"
  abort("ERROR: missing #{lane}") unless definitions["vhosts"].include?({"broker"=>broker, "name"=>lane})
  expected = "amqp://#{user}:${RABBITMQ_#{scope}_PASSWORD}@#{host}:5672/#{lane}"
  services.each do |service|
    abort("ERROR: #{service} AMQP mismatch") unless svcs.dig(service, "environment", "RABBITMQ_#{scope}_URL") == expected
  end
end
puts "PASS: AMQP runtime users, vhosts and OTP secret forwarding"
base = YAML.safe_load(File.read("docker-compose.yml", encoding: "UTF-8"), aliases: true)
%w[matomo matomo-db].each do |name|
  abort("ERROR: #{name} must be opt-in") unless base.dig("services", name, "profiles") == ["local-matomo"]
end
analytics = svcs.fetch("worker-analytics")
abort("ERROR: analytics requires LAN egress") unless analytics["networks"].sort == %w[core_internal egress_sms_net]
abort("ERROR: local Matomo dependency") if %w[matomo matomo-db].any? { |name| analytics.fetch("depends_on", {}).include?(name) }
{
  "worker-analytics" => %w[MATOMO_URL MATOMO_SITE_ID MATOMO_TOKEN_AUTH],
  "redirector" => %w[EDGE_TRACKING_HOSTS EDGE_DATACENTER_CIDRS],
  "api" => %w[ANALYTICS_REPORTABLE_KEYS]
}.each do |service, keys|
  keys.each do |key|
    abort("ERROR: #{service} missing passthrough for #{key}") unless svcs.dig(service, "environment", key) == "${#{key}:-}"
  end
end

web = svcs.fetch("web")
abort("web build context") unless web["build"] == {"context"=>"./web", "dockerfile"=>"Dockerfile"} && File.file?("web/Dockerfile")
abort("web isolation") unless web["networks"] == ["dmz_net", "core_internal"] && web["ports"] == ["127.0.0.1:${WEB_PORT:-3000}:8080"]
nginx = File.read("web/nginx.conf")
abort("web API proxy") unless nginx.match?(%r{location /api/\s*\{\s*proxy_pass http://api:8080;})
ocr = svcs["ocr-worker"]
abort("ERROR: ocr-worker must ONLY attach to ocr_isolated network") unless ocr["networks"] == ["ocr_isolated"]
ocr_env = (ocr["environment"] || {}).keys
%w[SMSHUB_DB_APP_URL SMSHUB_DB_MIGRATOR_URL SMSHUB_DB_EDGE_RO_URL PGHOST PGDATABASE].each do |db_var|
  abort("ERROR: ocr-worker must NOT declare DB env var #{db_var}") if ocr_env.include?(db_var)
end

redir = svcs["redirector"]
abort("ERROR: redirector must attach strictly to dmz_net and core_internal") unless redir["networks"] == ["dmz_net", "core_internal"]
redir_env = (redir["environment"] || {}).keys
abort("ERROR: unexpected OCR database setting") if ocr_env.any? { |key| key.start_with?("SMSHUB_DB_") }
allowed = %w[SMSHUB_ENV TZ HTTP_ADDR SMSHUB_DB_EDGE_RO_URL REDIS_EDGE_URL RABBITMQ_CORE_URL EDGE_TRACKING_HOSTS EDGE_DATACENTER_CIDRS]
abort("ERROR: unexpected redirector environment") unless redir_env.sort == allowed.sort
abort("ERROR: redirector must NOT declare SMSHUB_DB_APP_URL") if redir_env.include?("SMSHUB_DB_APP_URL")
abort("ERROR: redirector must declare SMSHUB_DB_EDGE_RO_URL") unless redir_env.include?("SMSHUB_DB_EDGE_RO_URL")

puts "PASS: docker-compose.apps.yml enforces 0 Postgres, ocr_isolated-only ocr-worker, and edge_ro-only redirector"
'

if command -v "$DOCKER" >/dev/null 2>&1; then
  compose_env=".env.example"
  [ -f .env ] && compose_env=".env"
  "$DOCKER" compose --env-file "$compose_env" -f docker-compose.yml -f docker-compose.apps.yml config --quiet
  "$DOCKER" compose --profile local-matomo --env-file "$compose_env" -f docker-compose.yml -f docker-compose.apps.yml config --quiet
  echo "PASS: default and local-matomo Compose configurations"
else
  echo "SKIP: docker CLI not installed on this host; compose CLI merge skipped"
fi

if command -v "$SQLC" >/dev/null 2>&1; then
  "$SQLC" generate -f sqlc.yaml
  git diff --exit-code internal/platform/db/sqlcgen
  echo "PASS: sqlc generate produced zero drift in internal/platform/db/sqlcgen"
else
  echo "SKIP: sqlc not installed on this host; sqlc drift check skipped"
fi

echo "==> [Phase 1B] Step 5: Running zero-egress Python OCR worker tests..."
"$PYTHON" -m unittest discover -s services/ocr-worker/tests -p "test_*.py" -v

echo "==> [Phase 1B] Step 6: Validating Persian RTL & dashboard-design tokens in web/..."
"$PYTHON" -c '
from pathlib import Path
html = Path("web/index.html").read_text(encoding="utf-8")
assert "lang=\"fa\"" in html and "dir=\"rtl\"" in html, "web/index.html missing lang=fa dir=rtl"
css = Path("web/src/styles/tokens.css").read_text(encoding="utf-8")
assert ".tabular-nums" in css and "--color-accent" in css and "--bg-canvas" in css, "tokens.css missing dashboard-design tokens"
print("PASS: web/index.html RTL and dashboard-design CSS tokens")
'

if command -v "$NPM" >/dev/null 2>&1 && [ -d "web/node_modules" ]; then
  "$NPM" --prefix web run typecheck
  "$NPM" --prefix web run test
  "$NPM" --prefix web run build
  echo "PASS: web typecheck and production Vite build"
else
  echo "SKIP: npm or web/node_modules unavailable; skipping npm typecheck/build"
fi

if command -v "$GO" >/dev/null 2>&1; then
  "$GO" vet ./...
  "$GO" build ./...
  "$GO" test -race ./...
  echo "PASS: go vet, go build, and go test -race"
else
  echo "SKIP: go toolchain not installed on this host; go vet/build/test skipped"
fi

echo "==> Phase 1B static & available toolchain verification COMPLETE."
