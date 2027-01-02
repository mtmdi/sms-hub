DROP INDEX public.ux_admin_users_lower_email;
ALTER TABLE public.admin_users
    DROP COLUMN locked_until,
    DROP COLUMN failed_login_count,
    DROP COLUMN password_updated_at,
    DROP COLUMN password_hash,
    DROP COLUMN email;
