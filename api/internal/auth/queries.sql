-- name: CreateUser :one
INSERT INTO auth.users (email, password_hash, name)
VALUES ($1, $2, $3)
ON CONFLICT (email) DO NOTHING
RETURNING *;

-- name: CreatePlatformUser :one
INSERT INTO auth.users (email, password_hash, name, is_platform_admin, email_verified_at)
VALUES ($1, $2, $3, true, clock_timestamp())
ON CONFLICT (email) DO NOTHING
RETURNING *;

-- name: PromotePlatformUser :one
UPDATE auth.users SET is_platform_admin = true, updated_at = clock_timestamp()
WHERE id = $1 RETURNING *;

-- name: LockUserByEmail :one
SELECT * FROM auth.users WHERE email = $1 FOR UPDATE;

-- name: LockUser :one
SELECT * FROM auth.users WHERE id = $1 FOR UPDATE;

-- name: GetUser :one
SELECT * FROM auth.users WHERE id = $1;

-- name: FindUsers :many
SELECT id, email, name FROM auth.users WHERE id = ANY(sqlc.arg(user_ids)::uuid[]);

-- name: ExistsByEmail :one
SELECT EXISTS (SELECT FROM auth.users WHERE email = $1);

-- name: SetLoginState :exec
UPDATE auth.users
SET failed_login_count = $2, locked_until = $3, updated_at = $4
WHERE id = $1;

-- name: VerifyUserEmail :exec
UPDATE auth.users SET email_verified_at = $2, updated_at = $2 WHERE id = $1;

-- name: SetPassword :exec
UPDATE auth.users
SET password_hash = $2, updated_at = $3, failed_login_count = 0, locked_until = NULL
WHERE id = $1;

-- name: CreateRefreshToken :one
INSERT INTO auth.refresh_tokens (user_id, family_id, token_hash, expires_at, user_agent, ip, created_at, active_company_id)
VALUES ($1, $2, $3, $4, $5, NULLIF(sqlc.arg(ip_address)::text, '')::inet, sqlc.arg(created_at), sqlc.narg(active_company_id))
RETURNING id;

-- name: FindRefreshUser :one
SELECT user_id FROM auth.refresh_tokens WHERE token_hash = $1;

-- name: GetRefreshToken :one
SELECT id, family_id, expires_at, revoked_at, replaced_by, active_company_id FROM auth.refresh_tokens WHERE token_hash = $1;

-- name: ReplaceRefreshToken :exec
UPDATE auth.refresh_tokens SET revoked_at = $2, replaced_by = $3 WHERE id = $1;

-- name: RevokeFamily :execrows
UPDATE auth.refresh_tokens SET revoked_at = $2 WHERE family_id = $1 AND revoked_at IS NULL;

-- name: RevokeUserSessions :exec
UPDATE auth.refresh_tokens SET revoked_at = $2 WHERE user_id = $1 AND revoked_at IS NULL;

-- name: CreateEmailToken :one
INSERT INTO auth.email_tokens (user_id, purpose, token_hash, expires_at) VALUES ($1, $2, $3, $4)
RETURNING id;

-- name: FindEmailTokenUser :one
SELECT user_id FROM auth.email_tokens
WHERE token_hash = $1 AND purpose = $2 AND used_at IS NULL AND expires_at > sqlc.arg(checked_at)::timestamptz;

-- name: ConsumeEmailToken :execrows
UPDATE auth.email_tokens SET used_at = sqlc.arg(used_at)
WHERE token_hash = $1 AND purpose = $2 AND used_at IS NULL AND expires_at > sqlc.arg(used_at);

-- name: InvalidateEmailTokens :exec
UPDATE auth.email_tokens SET used_at = $3 WHERE user_id = $1 AND purpose = $2 AND used_at IS NULL;
