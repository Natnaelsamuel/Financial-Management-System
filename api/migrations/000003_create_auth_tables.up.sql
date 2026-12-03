BEGIN;

CREATE TABLE auth.users (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    email public.citext NOT NULL UNIQUE,
    password_hash text NOT NULL,
    name text NOT NULL,
    is_active boolean NOT NULL DEFAULT true,
    is_platform_admin boolean NOT NULL DEFAULT false,
    email_verified_at timestamptz,
    failed_login_count integer NOT NULL DEFAULT 0 CHECK (failed_login_count >= 0),
    locked_until timestamptz,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE auth.refresh_tokens (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id uuid NOT NULL REFERENCES auth.users(id),
    family_id uuid NOT NULL,
    token_hash bytea NOT NULL UNIQUE CHECK (octet_length(token_hash) = 32),
    expires_at timestamptz NOT NULL,
    revoked_at timestamptz,
    replaced_by uuid REFERENCES auth.refresh_tokens(id),
    user_agent text NOT NULL,
    ip inet,
    created_at timestamptz NOT NULL
);

CREATE INDEX refresh_tokens_active_family_idx ON auth.refresh_tokens (family_id) WHERE revoked_at IS NULL;
CREATE INDEX refresh_tokens_active_user_idx ON auth.refresh_tokens (user_id) WHERE revoked_at IS NULL;

CREATE TABLE auth.email_tokens (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id uuid NOT NULL REFERENCES auth.users(id),
    purpose text NOT NULL CHECK (purpose IN ('verify_email', 'reset_password')),
    token_hash bytea NOT NULL UNIQUE CHECK (octet_length(token_hash) = 32),
    expires_at timestamptz NOT NULL,
    used_at timestamptz
);

CREATE INDEX email_tokens_unused_user_idx ON auth.email_tokens (user_id, purpose) WHERE used_at IS NULL;

GRANT SELECT ON auth.users TO fin_app;
GRANT INSERT (email, password_hash, name) ON auth.users TO fin_app;
GRANT UPDATE (password_hash, email_verified_at, failed_login_count, locked_until, updated_at) ON auth.users TO fin_app;
GRANT SELECT, INSERT ON auth.refresh_tokens, auth.email_tokens TO fin_app;
GRANT UPDATE (revoked_at, replaced_by) ON auth.refresh_tokens TO fin_app;
GRANT UPDATE (used_at) ON auth.email_tokens TO fin_app;

COMMIT;
