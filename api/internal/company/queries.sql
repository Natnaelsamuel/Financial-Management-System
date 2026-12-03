-- name: RegisterCompany :one
INSERT INTO company.companies (
    id, name, tin, address, contact_phone, registration_notes, base_currency,
    fiscal_year_start_month, calendar_type, accounting_method, language,
    finance_can_view_all_activity, status
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13)
RETURNING *;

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
FOR UPDATE OF c;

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
    updated_at = now()
WHERE c.id = sqlc.arg(company_id) AND c.status IN ('trial', 'active')
  AND EXISTS (
      SELECT FROM company.memberships m
      WHERE m.company_id = c.id AND m.user_id = sqlc.arg(user_id) AND m.status = 'active' AND m.role = 'admin'
  )
RETURNING c.*;
