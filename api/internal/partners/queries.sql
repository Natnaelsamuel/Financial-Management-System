-- name: ListCustomers :many
SELECT id, company_id, code, name, tin, vat_registration_number, contact_name, phone, email, address,
       payment_terms_days, credit_limit::text AS credit_limit, is_withholding_agent, is_active, notes,
       created_by, created_at, updated_at
FROM partners.customers
WHERE company_id = sqlc.arg(company_id)
  AND (sqlc.narg(is_active)::boolean IS NULL OR is_active = sqlc.narg(is_active))
  AND (sqlc.arg(search_text)::text = ''
       OR strpos(lower(name), lower(sqlc.arg(search_text))) > 0
       OR strpos(lower(code), lower(sqlc.arg(search_text))) > 0
       OR strpos(lower(tin), lower(sqlc.arg(search_text))) > 0)
ORDER BY code, id
LIMIT sqlc.arg(page_size)::integer OFFSET sqlc.arg(page_offset)::bigint;

-- name: GetCustomer :one
SELECT id, company_id, code, name, tin, vat_registration_number, contact_name, phone, email, address,
       payment_terms_days, credit_limit::text AS credit_limit, is_withholding_agent, is_active, notes,
       created_by, created_at, updated_at
FROM partners.customers
WHERE company_id = $1 AND id = $2;

-- name: CreateCustomer :one
INSERT INTO partners.customers (
    company_id, code, name, tin, vat_registration_number, contact_name, phone, email, address,
    payment_terms_days, credit_limit, is_withholding_agent, is_active, notes, created_by
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15)
RETURNING id, company_id, code, name, tin, vat_registration_number, contact_name, phone, email, address,
          payment_terms_days, credit_limit::text AS credit_limit, is_withholding_agent, is_active, notes,
          created_by, created_at, updated_at;

-- name: UpdateCustomer :one
UPDATE partners.customers
SET name = $3, tin = $4, vat_registration_number = $5, contact_name = $6, phone = $7, email = $8,
    address = $9, payment_terms_days = $10, credit_limit = $11, is_withholding_agent = $12,
    notes = $13, updated_at = now()
WHERE company_id = $1 AND id = $2
RETURNING id, company_id, code, name, tin, vat_registration_number, contact_name, phone, email, address,
          payment_terms_days, credit_limit::text AS credit_limit, is_withholding_agent, is_active, notes,
          created_by, created_at, updated_at;

-- name: SetCustomerActive :one
UPDATE partners.customers
SET is_active = $3, updated_at = now()
WHERE company_id = $1 AND id = $2
RETURNING id, company_id, code, name, tin, vat_registration_number, contact_name, phone, email, address,
          payment_terms_days, credit_limit::text AS credit_limit, is_withholding_agent, is_active, notes,
          created_by, created_at, updated_at;

-- name: HasDuplicateCustomerTIN :one
SELECT EXISTS (
    SELECT FROM partners.customers
    WHERE company_id = $1 AND btrim(tin) = $2 AND ($3::uuid IS NULL OR id <> $3)
);
