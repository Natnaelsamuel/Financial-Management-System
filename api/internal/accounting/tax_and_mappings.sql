-- name: ListTaxRates :many
SELECT id, company_id, name, rate::text AS rate, kind, applies_to, account_id, input_account_id, is_active, created_at, updated_at
FROM accounting.tax_rates
WHERE company_id = $1
ORDER BY kind, name, id
LIMIT $2 OFFSET $3;

-- name: GetTaxRate :one
SELECT id, company_id, name, rate::text AS rate, kind, applies_to, account_id, input_account_id, is_active, created_at, updated_at
FROM accounting.tax_rates
WHERE company_id = $1 AND id = $2;

-- name: CreateTaxRate :one
INSERT INTO accounting.tax_rates (company_id, name, rate, kind, applies_to, account_id, input_account_id, is_active)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
RETURNING id, company_id, name, rate::text AS rate, kind, applies_to, account_id, input_account_id, is_active, created_at, updated_at;

-- name: UpdateTaxRate :one
UPDATE accounting.tax_rates
SET name = $3, rate = $4, kind = $5, applies_to = $6, account_id = $7, input_account_id = $8, updated_at = now()
WHERE company_id = $1 AND id = $2
RETURNING id, company_id, name, rate::text AS rate, kind, applies_to, account_id, input_account_id, is_active, created_at, updated_at;

-- name: SetTaxRateActive :one
UPDATE accounting.tax_rates
SET is_active = $3, updated_at = now()
WHERE company_id = $1 AND id = $2
RETURNING id, company_id, name, rate::text AS rate, kind, applies_to, account_id, input_account_id, is_active, created_at, updated_at;

-- name: ListAccountMappings :many
SELECT m.key, m.account_id, a.code AS account_code, a.name AS account_name,
       a.type AS account_type, COALESCE(a.subtype, '') AS account_subtype
FROM accounting.account_mappings m
JOIN accounting.accounts a ON a.company_id = m.company_id AND a.id = m.account_id
WHERE m.company_id = $1
ORDER BY m.key;

-- name: GetAccountMapping :one
SELECT m.key, m.account_id, a.code AS account_code, a.name AS account_name,
       a.type AS account_type, COALESCE(a.subtype, '') AS account_subtype
FROM accounting.account_mappings m
JOIN accounting.accounts a ON a.company_id = m.company_id AND a.id = m.account_id
WHERE m.company_id = $1 AND m.key = $2;

-- name: UpsertAccountMapping :exec
INSERT INTO accounting.account_mappings (company_id, key, account_id)
VALUES ($1, $2, $3)
ON CONFLICT (company_id, key) DO UPDATE SET account_id = EXCLUDED.account_id;

-- name: SuggestAccountBySubtype :one
SELECT id
FROM accounting.accounts
WHERE company_id = $1 AND subtype = $2 AND type = $3 AND is_active = true AND is_postable = true
ORDER BY code, id
LIMIT 1;

-- name: AccountHasMappings :one
SELECT EXISTS (
    SELECT FROM accounting.account_mappings
    WHERE company_id = $1 AND account_id = $2
);

-- name: FindControlAccounts :many
SELECT account_id
FROM accounting.account_mappings
WHERE company_id = $1 AND key IN ('accounts_receivable', 'accounts_payable') AND account_id = ANY(sqlc.arg(account_ids)::uuid[]);
