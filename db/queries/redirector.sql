-- name: ResolveEdgeCode :one
SELECT short_code,destination_url,utm_params,opaque_click_token,expires_at
FROM public.v_edge_short_links WHERE (short_domain_host=sqlc.arg(host)::text OR short_domain_host='') AND short_code=sqlc.arg(short_code);

-- name: ActiveEdgeDomains :many
SELECT hostname,domain_role FROM public.v_edge_active_domains;
