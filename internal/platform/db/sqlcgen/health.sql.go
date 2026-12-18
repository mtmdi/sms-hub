// Code aligned with sqlc v2 (sql_package: "pgx/v5"). Re-run `make sqlc-generate` to regenerate.

package sqlcgen

import "context"

const checkDatabaseHealth = `-- name: CheckDatabaseHealth :one
SELECT 1::integer AS ok
`

func (q *Queries) CheckDatabaseHealth(ctx context.Context) (int32, error) {
	row := q.db.QueryRow(ctx, checkDatabaseHealth)
	var ok int32
	err := row.Scan(&ok)
	return ok, err
}
