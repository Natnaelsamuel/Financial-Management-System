-- name: RegisterCompany :one
SELECT * FROM company.register_company(
    sqlc.arg(name)::text, sqlc.arg(tin)::text, sqlc.arg(address)::text,
    sqlc.arg(contact_phone)::text, sqlc.arg(registration_notes)::text,
    sqlc.arg(base_currency)::text, sqlc.arg(fiscal_year_start_month)::integer,
    sqlc.arg(calendar_type)::text, sqlc.arg(accounting_method)::text,
    sqlc.arg(language)::text, sqlc.arg(finance_can_view_all_activity)::boolean,
    sqlc.arg(approval_required)::boolean
);

-- name: ListMyCompanies :many
SELECT listed.id::uuid AS id, listed.name::text AS name, listed.status::text AS status, listed.role::text AS role
FROM company.my_companies(sqlc.arg(page_size)::integer, sqlc.arg(page_offset)::bigint) AS listed;

-- name: ResolveCompanyRole :one
SELECT COALESCE(company.my_company_role(sqlc.arg(company_id)::uuid), '')::text;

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
