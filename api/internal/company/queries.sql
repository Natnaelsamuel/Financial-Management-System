-- name: RegisterCompany :one
INSERT INTO company.companies (
    id, name, tin, address, contact_phone, registration_notes, status
) VALUES ($1, $2, $3, $4, $5, $6, $7)
RETURNING *;

-- name: ListPlatformCompanies :many
SELECT * FROM company.companies
WHERE (sqlc.narg(status)::text IS NULL OR status = sqlc.narg(status))
ORDER BY created_at, id
LIMIT sqlc.arg(page_size)::integer OFFSET sqlc.arg(page_offset)::bigint;

-- name: GetPlatformCompany :one
SELECT * FROM company.companies WHERE id = $1;

-- name: PlatformMemberCounts :one
SELECT count(*) AS member_count, count(*) FILTER (WHERE status = 'active') AS active_member_count
FROM company.memberships WHERE company_id = $1;

-- name: CompanyApplicant :one
SELECT user_id FROM company.memberships WHERE company_id = $1 ORDER BY created_at, id LIMIT 1;

-- name: LockPlatformCompany :one
SELECT c.* FROM company.lock_platform_company(sqlc.arg(company_id)::uuid) c;

-- name: SetPlatformCompanyStatus :one
SELECT c.* FROM company.set_platform_company_status(
    sqlc.arg(company_id)::uuid, sqlc.arg(status)::text, sqlc.narg(reason)::text
) c;

-- name: CreateInitialMembership :exec
INSERT INTO company.memberships (company_id, user_id, role)
VALUES ($1, $2, 'admin');

-- name: ListMyCompanies :many
SELECT c.id, c.name, c.status, m.role
FROM company.memberships m
JOIN company.companies c ON c.id = m.company_id
WHERE m.user_id = NULLIF(current_setting('app.user_id', true), '')::uuid
  AND m.status = 'active'
ORDER BY c.created_at, c.id
LIMIT LEAST(sqlc.arg(page_size)::integer, 100) OFFSET sqlc.arg(page_offset)::bigint;

-- name: ResolveCompanyRole :one
SELECT COALESCE((
    SELECT m.role FROM company.memberships m
    WHERE m.company_id = sqlc.arg(company_id)
      AND m.user_id = NULLIF(current_setting('app.user_id', true), '')::uuid
      AND m.status = 'active'
), '')::text;

-- name: CompanyForMember :one
SELECT sqlc.embed(c), m.role
FROM company.companies c
JOIN company.memberships m ON m.company_id = c.id
WHERE c.id = $1 AND m.user_id = $2 AND m.status = 'active';

-- name: LockCompanyForMember :one
SELECT sqlc.embed(c), m.role
FROM company.companies c
JOIN company.memberships m ON m.company_id = c.id
WHERE c.id = $1 AND m.user_id = $2 AND m.status = 'active'
FOR NO KEY UPDATE OF c;

-- name: GetPostingSettings :one
SELECT posting_mode, batch_requires_second_poster FROM company.companies WHERE id = $1;

-- name: UpdateCompany :one
UPDATE company.companies c
SET name = COALESCE(sqlc.narg(name), c.name),
    tin = COALESCE(sqlc.narg(tin), c.tin),
    address = COALESCE(sqlc.narg(address), c.address),
    contact_phone = COALESCE(sqlc.narg(contact_phone), c.contact_phone),
    registration_notes = COALESCE(sqlc.narg(registration_notes), c.registration_notes),
    base_currency = COALESCE(sqlc.narg(base_currency), c.base_currency),
    fiscal_year_start_month = COALESCE(sqlc.narg(fiscal_year_start_month), c.fiscal_year_start_month),
    calendar_type = COALESCE(sqlc.narg(calendar_type), c.calendar_type),
    accounting_method = COALESCE(sqlc.narg(accounting_method), c.accounting_method),
    language = COALESCE(sqlc.narg(language), c.language),
    finance_can_view_all_activity = COALESCE(sqlc.narg(finance_can_view_all_activity), c.finance_can_view_all_activity),
    posting_mode = COALESCE(sqlc.narg(posting_mode), c.posting_mode),
    batch_requires_second_poster = COALESCE(sqlc.narg(batch_requires_second_poster), c.batch_requires_second_poster),
    accounting_setup_fields = c.accounting_setup_fields | sqlc.arg(accounting_setup_fields)::integer,
    updated_at = now()
WHERE c.id = sqlc.arg(company_id) AND c.status IN ('trial', 'active')
  AND EXISTS (
      SELECT FROM company.memberships m
      WHERE m.company_id = c.id AND m.user_id = sqlc.arg(user_id) AND m.status = 'active' AND m.role = 'admin'
  )
RETURNING c.*;

-- name: ListCompanyUsers :many
SELECT * FROM company.memberships
WHERE company_id = $1 ORDER BY created_at, id LIMIT $2 OFFSET sqlc.arg(page_offset)::bigint;

-- name: GetCompanyUser :one
SELECT * FROM company.memberships WHERE company_id = $1 AND id = $2;

-- name: CountActiveAdmins :one
SELECT count(*) FROM company.memberships WHERE company_id = $1 AND role = 'admin' AND status = 'active';

-- name: UpdateCompanyUser :one
UPDATE company.memberships SET role = $3, status = $4 WHERE company_id = $1 AND id = $2 RETURNING *;

-- name: CreateInvitation :one
INSERT INTO company.invitations (company_id, email, role, token_hash, invited_by) VALUES ($1, $2, $3, $4, $5)
RETURNING *;

-- name: GetCompanyInvitation :one
SELECT * FROM company.invitations WHERE company_id = $1 AND id = $2;

-- name: ListOpenInvitations :many
SELECT * FROM company.invitations
WHERE company_id = $1 AND accepted_at IS NULL AND revoked_at IS NULL
ORDER BY expires_at DESC, id DESC LIMIT sqlc.arg(page_size)::integer OFFSET sqlc.arg(page_offset)::bigint;

-- name: RevokeInvitation :one
UPDATE company.invitations SET revoked_at = clock_timestamp()
WHERE company_id = $1 AND id = $2 AND accepted_at IS NULL AND revoked_at IS NULL RETURNING *;

-- name: SetInvitationProof :exec
SELECT set_config('app.invitation_hash', encode(sqlc.arg(digest)::bytea, 'hex'), true);

-- name: SetInvitationActor :exec
SELECT set_config('app.user_id', sqlc.arg(user_id)::uuid::text, true);

-- name: InvitationForAcceptance :one
SELECT sqlc.embed(i), COALESCE(c.status, '')::text AS company_status, (i.expires_at <= clock_timestamp()) AS expired
FROM company.invitations i LEFT JOIN company.companies c ON c.id = i.company_id
WHERE i.token_hash = $1;

-- name: LockInvitationForAcceptance :one
SELECT id FROM company.invitations
WHERE token_hash = $1 AND accepted_at IS NULL AND revoked_at IS NULL AND expires_at > clock_timestamp()
FOR NO KEY UPDATE;

-- name: JoinInvitedCompany :one
INSERT INTO company.memberships (company_id, user_id, role) VALUES ($1, $2, $3)
ON CONFLICT (company_id, user_id) DO NOTHING RETURNING *;

-- name: MarkInvitationAccepted :one
UPDATE company.invitations SET accepted_at = clock_timestamp()
WHERE token_hash = $1 AND accepted_at IS NULL AND revoked_at IS NULL AND expires_at > clock_timestamp()
  AND EXISTS (SELECT FROM company.companies c WHERE c.id = invitations.company_id AND c.status IN ('trial', 'active'))
RETURNING *;
