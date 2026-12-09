-- name: GetAccount :one
SELECT * FROM accounting.accounts WHERE company_id = $1 AND id = $2;

-- name: ListAccounts :many
SELECT * FROM accounting.accounts
WHERE company_id = $1 ORDER BY code
LIMIT sqlc.arg(page_size)::integer OFFSET sqlc.arg(page_offset)::bigint;

-- name: ChartAccounts :many
SELECT id, code, type, subtype, parent_id, is_postable, is_active
FROM accounting.accounts WHERE company_id = $1;

-- name: HasAccounts :one
SELECT EXISTS (SELECT FROM accounting.accounts WHERE company_id = $1);

-- name: ExportAccounts :many
SELECT a.code, a.name, a.type, a.subtype, p.code AS parent_code, a.is_postable
FROM accounting.accounts a
LEFT JOIN accounting.accounts p ON p.company_id = a.company_id AND p.id = a.parent_id
WHERE a.company_id = $1 ORDER BY a.code;

-- name: ListAccountTemplates :many
SELECT t.id, t.key, t.name, t.description, t.is_draft, count(l.code)::integer AS account_count
FROM accounting.account_templates t
LEFT JOIN accounting.account_template_lines l ON l.template_id = t.id
GROUP BY t.id ORDER BY t.key;

-- name: GetAccountTemplateID :one
SELECT id FROM accounting.account_templates WHERE key = $1;

-- name: ListAccountTemplateLines :many
SELECT code, name, type, subtype, parent_code, is_postable, is_system
FROM accounting.account_template_lines WHERE template_id = $1 ORDER BY code;

-- name: ListAccountTree :many
WITH RECURSIVE roots AS (
    SELECT a.id, a.company_id FROM accounting.accounts a WHERE a.company_id = $1 AND a.parent_id IS NULL
    ORDER BY a.code LIMIT sqlc.arg(page_size)::integer OFFSET sqlc.arg(page_offset)::bigint
), tree AS (
    SELECT * FROM roots
    UNION ALL
    SELECT a.id, a.company_id FROM accounting.accounts a
    JOIN tree p ON a.company_id = p.company_id AND a.parent_id = p.id
)
SELECT a.* FROM accounting.accounts a JOIN tree t ON a.id = t.id AND a.company_id = t.company_id ORDER BY a.code;

-- name: AccountAncestors :one
WITH RECURSIVE ancestors AS (
    SELECT p.id, p.parent_id, 1 AS depth FROM accounting.accounts p WHERE p.company_id = $1 AND p.id = $2
    UNION ALL
    SELECT p.id, p.parent_id, a.depth + 1 FROM accounting.accounts p
    JOIN ancestors a ON a.parent_id = p.id
    WHERE p.company_id = $1 AND a.depth < 5
)
SELECT count(*)::integer AS depth, COALESCE(bool_or(id = sqlc.arg(moving_id)::uuid), false)::boolean AS cycle
FROM ancestors;

-- name: SubtreeHeight :one
WITH RECURSIVE descendants AS (
    SELECT a.id, 1 AS height FROM accounting.accounts a WHERE a.company_id = $1 AND a.id = $2
    UNION ALL
    SELECT a.id, d.height + 1 FROM accounting.accounts a
    JOIN descendants d ON a.parent_id = d.id
    WHERE a.company_id = $1 AND d.height < 5
)
SELECT COALESCE(max(height), 0)::integer FROM descendants;

-- name: HasChildren :one
SELECT EXISTS (SELECT FROM accounting.accounts WHERE company_id = $1 AND parent_id = sqlc.arg(parent_id)::uuid);

-- name: CreateAccount :one
INSERT INTO accounting.accounts (company_id, code, name, type, subtype, parent_id, is_postable, is_system)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8) RETURNING *;

-- name: UpdateAccount :one
UPDATE accounting.accounts
SET code = $3, name = $4, type = $5, subtype = $6, parent_id = $7, is_postable = $8, updated_at = now()
WHERE company_id = $1 AND id = $2 RETURNING *;

-- name: SetAccountActive :one
UPDATE accounting.accounts SET is_active = $3, updated_at = now()
WHERE company_id = $1 AND id = $2 RETURNING *;

-- name: DeleteAccount :exec
DELETE FROM accounting.accounts WHERE company_id = $1 AND id = $2;

-- name: ListFiscalYears :many
SELECT * FROM accounting.fiscal_years
WHERE company_id = $1 ORDER BY start_date
LIMIT sqlc.arg(page_size)::integer OFFSET sqlc.arg(page_offset)::bigint;

-- name: GetFiscalYear :one
SELECT * FROM accounting.fiscal_years WHERE company_id = $1 AND id = $2;

-- name: LatestFiscalYearEnd :one
SELECT end_date FROM accounting.fiscal_years
WHERE company_id = $1 ORDER BY start_date DESC LIMIT 1;

-- name: ListFiscalPeriods :many
SELECT * FROM accounting.fiscal_periods
WHERE company_id = $1 AND fiscal_year_id = $2 ORDER BY number
LIMIT sqlc.narg(page_size)::integer OFFSET sqlc.arg(page_offset)::bigint;

-- name: CreateFiscalYear :one
INSERT INTO accounting.fiscal_years (company_id, name, start_date, end_date)
VALUES ($1, $2, $3, $4) RETURNING *;

-- name: CreateFiscalPeriod :one
INSERT INTO accounting.fiscal_periods (company_id, fiscal_year_id, number, name, start_date, end_date)
VALUES ($1, $2, $3, $4, $5, $6) RETURNING *;
