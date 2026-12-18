-- name: ListVendors :many
SELECT id, company_id, code, name, tin, vat_registration_number, contact_name, phone, email, address,
       bank_name, bank_account_number, payment_terms_days, default_withholding_rate_id, is_active, notes,
       created_by, created_at, updated_at
FROM partners.vendors
WHERE company_id = sqlc.arg(company_id)
  AND (sqlc.narg(is_active)::boolean IS NULL OR is_active = sqlc.narg(is_active))
  AND (sqlc.arg(search_text)::text = ''
       OR strpos(lower(name), lower(sqlc.arg(search_text))) > 0
       OR strpos(lower(code), lower(sqlc.arg(search_text))) > 0
       OR strpos(lower(tin), lower(sqlc.arg(search_text))) > 0)
ORDER BY code, id
LIMIT sqlc.arg(page_size)::integer OFFSET sqlc.arg(page_offset)::bigint;

-- name: GetVendor :one
SELECT id, company_id, code, name, tin, vat_registration_number, contact_name, phone, email, address,
       bank_name, bank_account_number, payment_terms_days, default_withholding_rate_id, is_active, notes,
       created_by, created_at, updated_at
FROM partners.vendors
WHERE company_id = $1 AND id = $2;

-- name: CreateVendor :one
INSERT INTO partners.vendors (
    company_id, code, name, tin, vat_registration_number, contact_name, phone, email, address,
    bank_name, bank_account_number, payment_terms_days, default_withholding_rate_id, is_active, notes, created_by
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16)
RETURNING id, company_id, code, name, tin, vat_registration_number, contact_name, phone, email, address,
          bank_name, bank_account_number, payment_terms_days, default_withholding_rate_id, is_active, notes,
          created_by, created_at, updated_at;

-- name: UpdateVendor :one
UPDATE partners.vendors
SET name = $3, tin = $4, vat_registration_number = $5, contact_name = $6, phone = $7, email = $8,
    address = $9, bank_name = $10, bank_account_number = $11, payment_terms_days = $12,
    default_withholding_rate_id = $13, notes = $14, updated_at = now()
WHERE company_id = $1 AND id = $2
RETURNING id, company_id, code, name, tin, vat_registration_number, contact_name, phone, email, address,
          bank_name, bank_account_number, payment_terms_days, default_withholding_rate_id, is_active, notes,
          created_by, created_at, updated_at;

-- name: SetVendorActive :one
UPDATE partners.vendors
SET is_active = $3, updated_at = now()
WHERE company_id = $1 AND id = $2
RETURNING id, company_id, code, name, tin, vat_registration_number, contact_name, phone, email, address,
          bank_name, bank_account_number, payment_terms_days, default_withholding_rate_id, is_active, notes,
          created_by, created_at, updated_at;

-- name: HasDuplicateVendorTIN :one
SELECT EXISTS (
    SELECT FROM partners.vendors
    WHERE company_id = $1 AND btrim(tin) = $2 AND ($3::uuid IS NULL OR id <> $3)
);
