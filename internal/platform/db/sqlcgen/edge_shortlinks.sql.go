// Code aligned with sqlc v2 (sql_package: "pgx/v5"). Re-run `make sqlc-generate` to regenerate.

package sqlcgen

import (
	"context"
	"encoding/json"
	"time"
)

const getEdgeShortLinkByCode = `-- name: GetEdgeShortLinkByCode :one
SELECT
    short_code,
    destination_url,
    utm_params,
    opaque_click_token,
    expires_at
FROM public.v_edge_short_links
WHERE short_code = $1
  AND (expires_at IS NULL OR expires_at > NOW())
LIMIT 1
`

// GetEdgeShortLinkByCodeRow contains strictly non-PII redirect resolution attributes.
type GetEdgeShortLinkByCodeRow struct {
	ShortCode        string          `json:"short_code"`
	DestinationUrl   string          `json:"destination_url"`
	UtmParams        json.RawMessage `json:"utm_params"`
	OpaqueClickToken string          `json:"opaque_click_token"`
	ExpiresAt        *time.Time      `json:"expires_at"`
}

func (q *Queries) GetEdgeShortLinkByCode(ctx context.Context, shortCode string) (GetEdgeShortLinkByCodeRow, error) {
	row := q.db.QueryRow(ctx, getEdgeShortLinkByCode, shortCode)
	var i GetEdgeShortLinkByCodeRow
	err := row.Scan(
		&i.ShortCode,
		&i.DestinationUrl,
		&i.UtmParams,
		&i.OpaqueClickToken,
		&i.ExpiresAt,
	)
	return i, err
}
