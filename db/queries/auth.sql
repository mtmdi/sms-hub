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

-- name: LockPasswordAccount :one
SELECT admin_user_id, identity_issuer, identity_subject,
       coalesce(password_hash, '')::text AS phc, roles,
       (is_active AND disabled_at IS NULL AND cardinality(roles)>0) AS active,
       coalesce(locked_until > clock_timestamp(), false)::boolean AS locked,
       coalesce(extract(epoch FROM password_updated_at)*1000000,0)::bigint AS generation
FROM public.admin_users WHERE lower(email)=lower(sqlc.arg(email_address)::text)
FOR UPDATE;

-- name: RecordPasswordFailure :exec
UPDATE public.admin_users SET
    failed_login_count = CASE WHEN locked_until IS NOT NULL THEN 1 ELSE failed_login_count+1 END,
    locked_until = CASE WHEN locked_until IS NULL AND failed_login_count >= 4
                       THEN clock_timestamp()+interval '15 minutes' END
WHERE admin_user_id=$1;

-- name: ResetPasswordFailures :exec
UPDATE public.admin_users SET failed_login_count=0, locked_until=NULL
WHERE admin_user_id=$1;

-- name: UpdateAdminPassword :exec
UPDATE public.admin_users SET password_hash=sqlc.arg(phc)::text,
 password_updated_at=clock_timestamp(), updated_at=clock_timestamp(),
 failed_login_count=0, locked_until=NULL WHERE admin_user_id=sqlc.arg(user_id);

-- name: CreateLocalAdmin :exec
INSERT INTO public.admin_users (admin_user_id,identity_issuer,identity_subject,email,display_name,roles,is_active,password_hash,password_updated_at)
VALUES (sqlc.arg(user_id)::uuid,'urn:smshub:local',sqlc.arg(user_id)::uuid::text,
        sqlc.arg(address)::text,sqlc.arg(label)::text,ARRAY[sqlc.arg(role_name)::text],true,sqlc.arg(phc)::text,clock_timestamp());

-- name: LogPasswordAction :exec
INSERT INTO public.audit_logs(audit_log_id,actor_user_id,action,resource_type,resource_id,operation_key,outcome)
VALUES (sqlc.arg(event_id)::uuid,sqlc.arg(actor)::uuid,sqlc.arg(verb)::text,'admin_users',sqlc.arg(actor)::uuid,sqlc.arg(op)::bytea,'SUCCEEDED');
