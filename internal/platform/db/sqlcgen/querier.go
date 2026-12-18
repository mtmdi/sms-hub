// Code aligned with sqlc v2 (sql_package: "pgx/v5"). Re-run `make sqlc-generate` to regenerate.

package sqlcgen

import "context"

type Querier interface {
	CheckDatabaseHealth(ctx context.Context) (int32, error)
	GetEdgeShortLinkByCode(ctx context.Context, shortCode string) (GetEdgeShortLinkByCodeRow, error)
	ListActiveIranCitiesByProvince(ctx context.Context, provinceID int16) ([]IranCity, error)
	ListActiveIranProvinces(ctx context.Context) ([]IranProvince, error)
}

var _ Querier = (*Queries)(nil)
