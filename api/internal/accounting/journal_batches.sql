-- name: ListJournalBatches :many
SELECT * FROM accounting.journal_batches
WHERE company_id = sqlc.arg(company_id) AND (sqlc.arg(status)::text = '' OR status = sqlc.arg(status))
  AND (sqlc.arg(search_text)::text = ''
      OR strpos(lower(name), lower(sqlc.arg(search_text))) > 0
      OR strpos(lower(description), lower(sqlc.arg(search_text))) > 0
      OR strpos(lower(batch_number), lower(sqlc.arg(search_text))) > 0)
ORDER BY created_at DESC, id DESC
LIMIT sqlc.arg(page_size)::integer OFFSET sqlc.arg(page_offset)::bigint;

-- name: GetJournalBatch :one
SELECT * FROM accounting.journal_batches WHERE company_id = $1 AND id = $2;

-- name: LockJournalBatch :one
SELECT * FROM accounting.journal_batches WHERE company_id = $1 AND id = $2 FOR UPDATE;

-- name: CreateJournalBatch :one
INSERT INTO accounting.journal_batches (company_id, batch_number, name, description, control_total, created_by)
VALUES ($1, $2, $3, $4, sqlc.narg(control_total), $5) RETURNING *;

-- name: UpdateJournalBatch :one
UPDATE accounting.journal_batches
SET name = $3, description = $4, control_total = sqlc.narg(control_total), version = version + 1, updated_at = now()
WHERE company_id = $1 AND id = $2 AND status = 'open' AND version = sqlc.arg(old_version)
RETURNING *;

-- name: DeleteJournalBatch :exec
DELETE FROM accounting.journal_batches WHERE company_id = $1 AND id = $2 AND status = 'open';

-- name: GetJournalBatchEntryIDs :many
SELECT id FROM accounting.journal_entries WHERE company_id = $1 AND batch_id = $2 ORDER BY created_at, id;

-- name: LockJournalBatchEntries :many
SELECT id FROM accounting.journal_entries WHERE company_id = $1 AND batch_id = $2 ORDER BY created_at, id FOR UPDATE;

-- name: JournalBatchHasEntries :one
SELECT EXISTS (SELECT FROM accounting.journal_entries WHERE company_id = $1 AND batch_id = $2);

-- name: GetJournalBatchTotals :one
SELECT COALESCE(sum(l.debit), 0.00)::text AS total_debit,
       COALESCE(sum(l.credit), 0.00)::text AS total_credit,
       (COALESCE(sum(l.debit), 0.00) - COALESCE(sqlc.narg(control_total)::numeric, 0.00))::text AS difference
FROM accounting.journal_entries e
JOIN accounting.journal_lines l ON l.company_id = e.company_id AND l.entry_id = e.id
WHERE e.company_id = $1 AND e.batch_id = $2;

-- name: SetJournalEntryBatch :execrows
UPDATE accounting.journal_entries SET batch_id = sqlc.narg(batch_id)
WHERE company_id = $1 AND id = $2 AND status = 'draft';

-- name: MarkJournalBatchPosted :one
UPDATE accounting.journal_batches
SET status = 'posted', posted_by = sqlc.arg(posted_by)::uuid, posted_at = now()
WHERE company_id = $1 AND id = $2 AND status = 'open' RETURNING *;
