-- Auth and append-only audit log queries matching SPEC-02 and SPEC-04C.

-- name: GetAdminUserBySubject :one
SELECT
    admin_user_id,
    identity_issuer,
    identity_subject,
    display_name,
    roles,
    is_active,
    created_at,
    updated_at,
    disabled_at
FROM public.admin_users
WHERE identity_issuer = sqlc.arg(identity_issuer)
  AND identity_subject = sqlc.arg(identity_subject)
LIMIT 1;

-- name: GetAdminUserByID :one
SELECT
    admin_user_id,
    identity_issuer,
    identity_subject,
    display_name,
    roles,
    is_active,
    created_at,
    updated_at,
    disabled_at
FROM public.admin_users
WHERE admin_user_id = sqlc.arg(admin_user_id)
LIMIT 1;

-- name: InsertAuditLog :one
INSERT INTO public.audit_logs (
    audit_log_id,
    actor_user_id,
    actor_service,
    action,
    resource_type,
    resource_id,
    operation_key,
    trace_id,
    outcome,
    safe_details,
    created_at
) VALUES (
    sqlc.arg(audit_log_id),
    sqlc.arg(actor_user_id),
    sqlc.arg(actor_service),
    sqlc.arg(action),
    sqlc.arg(resource_type),
    sqlc.arg(resource_id),
    sqlc.arg(operation_key),
    sqlc.arg(trace_id),
    sqlc.arg(outcome),
    sqlc.arg(safe_details),
    sqlc.arg(created_at)
)
RETURNING audit_log_id, created_at;
