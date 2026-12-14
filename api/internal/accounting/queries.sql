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

-- name: GetFiscalPeriod :one
SELECT * FROM accounting.fiscal_periods WHERE company_id = $1 AND id = $2;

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

-- name: UpdateFiscalYearStatus :one
UPDATE accounting.fiscal_years
SET status = sqlc.arg(status)::text,
    closed_by = CASE WHEN sqlc.arg(status) = 'closed' THEN sqlc.arg(user_id)::uuid END,
    closed_at = CASE WHEN sqlc.arg(status) = 'closed' THEN now() END,
    updated_at = now()
WHERE company_id = sqlc.arg(company_id) AND id = sqlc.arg(id)
RETURNING *;

-- name: UpdateFiscalPeriodStatus :one
UPDATE accounting.fiscal_periods
SET status = sqlc.arg(status)::text,
    closed_by = CASE WHEN sqlc.arg(status) = 'closed' THEN sqlc.arg(user_id)::uuid END,
    closed_at = CASE WHEN sqlc.arg(status) = 'closed' THEN now() END,
    updated_at = now()
WHERE company_id = sqlc.arg(company_id) AND id = sqlc.arg(id)
RETURNING *;

-- name: ListFiscalPeriodDrafts :many
SELECT id, batch_id FROM accounting.journal_entries
WHERE company_id = sqlc.arg(company_id) AND status = 'draft'
    AND entry_date BETWEEN sqlc.arg(start_date)::date AND sqlc.arg(end_date)::date
ORDER BY entry_date, id;

-- name: ListJournalEntries :many
SELECT sqlc.embed(e), COALESCE(t.total_debit, 0.00)::text AS total_debit,
       COALESCE(t.total_credit, 0.00)::text AS total_credit,
       COALESCE(t.total_debit > 0 AND t.total_debit = t.total_credit, false)::boolean AS is_balanced
FROM accounting.journal_entries e
CROSS JOIN LATERAL (
    SELECT sum(l.debit) AS total_debit, sum(l.credit) AS total_credit
    FROM accounting.journal_lines l WHERE l.company_id = e.company_id AND l.entry_id = e.id
) t
WHERE e.company_id = sqlc.arg(company_id)
  AND (sqlc.arg(status)::text = '' OR e.status = sqlc.arg(status))
  AND (sqlc.narg(from_date)::date IS NULL OR e.entry_date >= sqlc.narg(from_date))
  AND (sqlc.narg(to_date)::date IS NULL OR e.entry_date <= sqlc.narg(to_date))
  AND (sqlc.narg(account_id)::uuid IS NULL OR EXISTS (
      SELECT FROM accounting.journal_lines l
      WHERE l.company_id = e.company_id AND l.entry_id = e.id AND l.account_id = sqlc.narg(account_id)
  ))
  AND (sqlc.arg(search_text)::text = ''
      OR strpos(lower(e.description), lower(sqlc.arg(search_text))) > 0
      OR strpos(lower(e.entry_number), lower(sqlc.arg(search_text))) > 0
      OR EXISTS (
          SELECT FROM accounting.journal_lines l WHERE l.company_id = e.company_id AND l.entry_id = e.id
            AND strpos(lower(l.memo), lower(sqlc.arg(search_text))) > 0
      ))
ORDER BY e.entry_date DESC, e.id DESC
LIMIT sqlc.arg(page_size)::integer OFFSET sqlc.arg(page_offset)::bigint;

-- name: GetJournalEntry :one
SELECT sqlc.embed(e), COALESCE(t.total_debit, 0.00)::text AS total_debit,
       COALESCE(t.total_credit, 0.00)::text AS total_credit,
       COALESCE(t.total_debit > 0 AND t.total_debit = t.total_credit, false)::boolean AS is_balanced,
       COALESCE(t.lines, '[]'::jsonb)::jsonb AS lines
FROM accounting.journal_entries e
CROSS JOIN LATERAL (
    SELECT sum(l.debit) AS total_debit, sum(l.credit) AS total_credit,
           jsonb_agg(jsonb_build_object(
               'id', l.id, 'company_id', l.company_id, 'entry_id', l.entry_id, 'line_number', l.line_number,
               'account_id', l.account_id, 'debit', l.debit::text, 'credit', l.credit::text, 'memo', l.memo,
               'partner_id', l.partner_id
           ) ORDER BY l.line_number) AS lines
    FROM accounting.journal_lines l WHERE l.company_id = e.company_id AND l.entry_id = e.id
) t
WHERE e.company_id = $1 AND e.id = $2;

-- name: GetCurrentOpeningBalanceID :one
SELECT id FROM accounting.journal_entries
WHERE company_id = $1 AND source_type = 'opening_balance' AND reversed_by_entry_id IS NULL;

-- name: LockJournalAccounts :many
SELECT id FROM accounting.accounts
WHERE company_id = $1 AND id = ANY(sqlc.arg(account_ids)::uuid[]) AND is_active AND is_postable
ORDER BY id FOR SHARE;

-- name: FindJournalAccounts :many
SELECT id FROM accounting.accounts
WHERE company_id = $1 AND id = ANY(sqlc.arg(account_ids)::uuid[]) AND is_active AND is_postable;

-- name: CreateJournalDraft :one
INSERT INTO accounting.journal_entries (company_id, entry_date, description, created_by, updated_by, batch_id, source_type, source_id, reverses_entry_id)
VALUES (sqlc.arg(company_id), sqlc.arg(entry_date), sqlc.arg(description), sqlc.arg(user_id), sqlc.arg(user_id),
        sqlc.narg(batch_id), sqlc.arg(source_type), sqlc.narg(source_id), sqlc.narg(reverses_entry_id)) RETURNING id;

-- name: UpdateJournalDraft :execrows
UPDATE accounting.journal_entries
SET entry_date = $3, description = $4, updated_by = $5, updated_at = now(), version = version + 1
WHERE company_id = $1 AND id = $2 AND status = 'draft' AND version = sqlc.arg(old_version);

-- name: DeleteJournalDraft :execrows
DELETE FROM accounting.journal_entries WHERE company_id = $1 AND id = $2 AND status = 'draft';

-- name: CreateJournalLine :exec
INSERT INTO accounting.journal_lines (company_id, entry_id, line_number, account_id, debit, credit, memo, partner_id)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8);

-- name: DeleteJournalLines :exec
DELETE FROM accounting.journal_lines WHERE company_id = $1 AND entry_id = $2;

-- name: AccountHasJournalLines :one
SELECT EXISTS (SELECT FROM accounting.journal_lines WHERE company_id = $1 AND account_id = $2);

-- name: AccountHasPostings :one
SELECT EXISTS (
    SELECT FROM accounting.journal_lines l
    JOIN accounting.journal_entries e ON e.company_id = l.company_id AND e.id = l.entry_id
    WHERE l.company_id = $1 AND l.account_id = $2 AND e.status = 'posted'
);

-- name: LockJournalEntry :one
SELECT id FROM accounting.journal_entries WHERE company_id = $1 AND id = $2 FOR UPDATE;

-- name: FindPostingPeriod :one
SELECT id, status FROM accounting.fiscal_periods
WHERE company_id = $1 AND sqlc.arg(entry_date)::date BETWEEN start_date AND end_date;

-- name: TakeNumber :one
INSERT INTO accounting.number_sequences (company_id, key, next_value) VALUES ($1, $2, 2)
ON CONFLICT (company_id, key) DO UPDATE SET next_value = number_sequences.next_value + 1
RETURNING (next_value - 1)::bigint AS number_seq;

-- name: MarkJournalPosted :execrows
UPDATE accounting.journal_entries
SET status = 'posted', fiscal_period_id = sqlc.arg(fiscal_period_id)::uuid,
    entry_number = sqlc.arg(entry_number)::text, number_seq = sqlc.arg(number_seq)::bigint,
    posted_by = sqlc.arg(posted_by)::uuid, posted_at = now()
WHERE company_id = $1 AND id = $2 AND status = 'draft';

-- name: LinkJournalReversal :execrows
UPDATE accounting.journal_entries
SET reversed_by_entry_id = sqlc.arg(reversal_id)::uuid
WHERE company_id = $1 AND id = $2 AND status = 'posted' AND reversed_by_entry_id IS NULL;
