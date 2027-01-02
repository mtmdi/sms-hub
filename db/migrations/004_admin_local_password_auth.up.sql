-- OIDC subjects are opaque. Only explicitly enrolled identities have email.
ALTER TABLE public.admin_users
    ADD COLUMN email text,
    ADD COLUMN password_hash text,
    ADD COLUMN password_updated_at timestamptz,
    ADD COLUMN failed_login_count integer NOT NULL DEFAULT 0 CHECK (failed_login_count >= 0),
    ADD COLUMN locked_until timestamptz;

CREATE UNIQUE INDEX ux_admin_users_lower_email ON public.admin_users (lower(email));
