-- name: ResolveEdgeCode :one
SELECT short_code,destination_url,utm_params,opaque_click_token,expires_at
FROM public.v_edge_short_links WHERE short_code=$1;
