-- Edge DMZ short-link resolution query.
-- Reads STRICTLY from public.v_edge_short_links via smshub_*_edge_ro (zero PII).

-- name: GetEdgeShortLinkByCode :one
SELECT
    short_code,
    destination_url,
    utm_params,
    opaque_click_token,
    expires_at
FROM public.v_edge_short_links
WHERE (short_domain_host=sqlc.arg(host)::text OR short_domain_host='') AND short_code=sqlc.arg(short_code)
  AND (expires_at IS NULL OR expires_at > NOW())
LIMIT 1;
