-- Database connectivity health check query.

-- name: CheckDatabaseHealth :one
SELECT 1::integer AS ok;
