// Code aligned with sqlc v2 (sql_package: "pgx/v5"). Re-run `make sqlc-generate` to regenerate.

package sqlcgen

import "context"

const listActiveIranProvinces = `-- name: ListActiveIranProvinces :many
SELECT
    province_id,
    province_code,
    name_fa,
    is_active,
    reference_version
FROM public.iran_provinces
WHERE is_active = TRUE
ORDER BY province_id ASC
`

func (q *Queries) ListActiveIranProvinces(ctx context.Context) ([]IranProvince, error) {
	rows, err := q.db.Query(ctx, listActiveIranProvinces)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []IranProvince{}
	for rows.Next() {
		var i IranProvince
		if err := rows.Scan(
			&i.ProvinceID,
			&i.ProvinceCode,
			&i.NameFa,
			&i.IsActive,
			&i.ReferenceVersion,
		); err != nil {
			return nil, err
		}
		items = append(items, i)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return items, nil
}

const listActiveIranCitiesByProvince = `-- name: ListActiveIranCitiesByProvince :many
SELECT
    city_id,
    province_id,
    city_code,
    name_fa,
    aliases_fa,
    is_active,
    reference_version
FROM public.iran_cities
WHERE province_id = $1
  AND is_active = TRUE
ORDER BY city_id ASC
`

func (q *Queries) ListActiveIranCitiesByProvince(ctx context.Context, provinceID int16) ([]IranCity, error) {
	rows, err := q.db.Query(ctx, listActiveIranCitiesByProvince, provinceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []IranCity{}
	for rows.Next() {
		var i IranCity
		if err := rows.Scan(
			&i.CityID,
			&i.ProvinceID,
			&i.CityCode,
			&i.NameFa,
			&i.AliasesFa,
			&i.IsActive,
			&i.ReferenceVersion,
		); err != nil {
			return nil, err
		}
		items = append(items, i)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return items, nil
}
