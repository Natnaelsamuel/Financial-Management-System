-- name: GetAccount :one
SELECT * FROM accounting.accounts WHERE company_id = $1 AND id = $2;

-- name: ListAccounts :many
SELECT * FROM accounting.accounts
WHERE company_id = $1 ORDER BY code
LIMIT sqlc.arg(page_size)::integer OFFSET sqlc.arg(page_offset)::bigint;

-- name: ChartAccounts :many
SELECT id, code, type, parent_id, is_postable, is_active
FROM accounting.accounts WHERE company_id = $1;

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
INSERT INTO accounting.accounts (company_id, code, name, type, subtype, parent_id, is_postable)
VALUES ($1, $2, $3, $4, $5, $6, $7) RETURNING *;

-- name: UpdateAccount :one
UPDATE accounting.accounts
SET code = $3, name = $4, type = $5, subtype = $6, parent_id = $7, is_postable = $8, updated_at = now()
WHERE company_id = $1 AND id = $2 RETURNING *;

-- name: SetAccountActive :one
UPDATE accounting.accounts SET is_active = $3, updated_at = now()
WHERE company_id = $1 AND id = $2 RETURNING *;

-- name: DeleteAccount :exec
DELETE FROM accounting.accounts WHERE company_id = $1 AND id = $2;
