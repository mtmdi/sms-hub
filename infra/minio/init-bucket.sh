#!/bin/sh
set -eu

: "${MINIO_ROOT_USER:?missing MINIO_ROOT_USER}"
: "${MINIO_ROOT_PASSWORD:?missing MINIO_ROOT_PASSWORD}"
bucket=local/ocr-transient

mc alias set local http://minio:9000 "$MINIO_ROOT_USER" "$MINIO_ROOT_PASSWORD" >/dev/null
mc mb --ignore-existing "$bucket"
mc anonymous set none "$bucket"

# Terminal batch purge remains the application's responsibility. Apply the
# safety rule to the abandoned prefix so active review objects do not expire.
mc ilm rule import "$bucket" <<'JSON'
{"Rules":[{"ID":"abandoned-after-seven-days","Status":"Enabled","Filter":{"Prefix":"abandoned/"},"Expiration":{"Days":7}}]}
JSON
