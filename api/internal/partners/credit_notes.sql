-- name: ListCreditNotes :many
SELECT cn.id, cn.company_id, cn.customer_id, cn.original_invoice_id, cn.credit_note_number, cn.number_seq,
       cn.credit_note_date, cn.reason, cn.status, cn.reference, cn.notes,
       cn.subtotal::text AS subtotal, cn.vat_total::text AS vat_total, cn.total::text AS total,
       cn.journal_entry_id, cn.is_opening, cn.external_number, cn.version,
       cn.created_by, cn.created_at, cn.updated_at, cn.posted_by, cn.posted_at,
       cn.voided_by, cn.voided_at, cn.void_reason, cn.void_entry_id,
       COALESCE((
           SELECT sum(a.amount) FROM partners.allocations a
           WHERE a.company_id = cn.company_id AND a.credit_note_id = cn.id AND a.status = 'active'
       ), 0.00)::text AS amount_allocated,
       COALESCE((
           SELECT sum(rf.amount) FROM partners.refunds rf
           WHERE rf.company_id = cn.company_id AND rf.source_credit_note_id = cn.id AND rf.status = 'posted'
       ), 0.00)::text AS amount_refunded
FROM partners.credit_notes cn
JOIN partners.customers c ON c.company_id = cn.company_id AND c.id = cn.customer_id
WHERE cn.company_id = sqlc.arg(company_id)
  AND (sqlc.arg(status)::text = '' OR cn.status = sqlc.arg(status))
  AND (sqlc.narg(customer_id)::uuid IS NULL OR cn.customer_id = sqlc.narg(customer_id))
  AND (sqlc.narg(from_date)::date IS NULL OR cn.credit_note_date >= sqlc.narg(from_date))
  AND (sqlc.narg(to_date)::date IS NULL OR cn.credit_note_date <= sqlc.narg(to_date))
  AND (sqlc.arg(search_text)::text = ''
       OR strpos(lower(COALESCE(cn.credit_note_number, '')), lower(sqlc.arg(search_text))) > 0
       OR strpos(lower(cn.reason), lower(sqlc.arg(search_text))) > 0
       OR strpos(lower(cn.reference), lower(sqlc.arg(search_text))) > 0
       OR strpos(lower(c.name), lower(sqlc.arg(search_text))) > 0)
ORDER BY cn.credit_note_date DESC, cn.id DESC
LIMIT sqlc.arg(page_size)::integer OFFSET sqlc.arg(page_offset)::bigint;

-- name: GetCreditNote :one
SELECT id, company_id, customer_id, original_invoice_id, credit_note_number, number_seq,
       credit_note_date, reason, status, reference, notes,
       subtotal::text AS subtotal, vat_total::text AS vat_total, total::text AS total,
       journal_entry_id, is_opening, external_number, version,
       created_by, created_at, updated_at, posted_by, posted_at,
       voided_by, voided_at, void_reason, void_entry_id,
       COALESCE((
           SELECT sum(a.amount) FROM partners.allocations a
           WHERE a.company_id = credit_notes.company_id AND a.credit_note_id = credit_notes.id AND a.status = 'active'
       ), 0.00)::text AS amount_allocated,
       COALESCE((
           SELECT sum(rf.amount) FROM partners.refunds rf
           WHERE rf.company_id = credit_notes.company_id AND rf.source_credit_note_id = credit_notes.id AND rf.status = 'posted'
       ), 0.00)::text AS amount_refunded
FROM partners.credit_notes
WHERE company_id = $1 AND id = $2;

-- name: LockCreditNote :one
SELECT id, company_id, customer_id, original_invoice_id, credit_note_number, number_seq,
       credit_note_date, reason, status, reference, notes,
       subtotal::text AS subtotal, vat_total::text AS vat_total, total::text AS total,
       journal_entry_id, is_opening, external_number, version,
       created_by, created_at, updated_at, posted_by, posted_at,
       voided_by, voided_at, void_reason, void_entry_id,
       COALESCE((
           SELECT sum(a.amount) FROM partners.allocations a
           WHERE a.company_id = credit_notes.company_id AND a.credit_note_id = credit_notes.id AND a.status = 'active'
       ), 0.00)::text AS amount_allocated,
       COALESCE((
           SELECT sum(rf.amount) FROM partners.refunds rf
           WHERE rf.company_id = credit_notes.company_id AND rf.source_credit_note_id = credit_notes.id AND rf.status = 'posted'
       ), 0.00)::text AS amount_refunded
FROM partners.credit_notes
WHERE company_id = $1 AND id = $2
FOR UPDATE;

-- name: ListCreditNoteLines :many
SELECT id, company_id, credit_note_id, line_number, description,
       quantity::text AS quantity, unit_price::text AS unit_price, line_net::text AS line_net,
       account_id, tax_rate_id, vat_amount::text AS vat_amount, line_total::text AS line_total
FROM partners.credit_note_lines
WHERE company_id = $1 AND credit_note_id = $2
ORDER BY line_number;

-- name: CreateCreditNoteDraft :one
INSERT INTO partners.credit_notes (
    company_id, customer_id, original_invoice_id, credit_note_date, reason, reference, notes,
    subtotal, vat_total, total, created_by
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
RETURNING id, company_id, customer_id, original_invoice_id, credit_note_number, number_seq,
          credit_note_date, reason, status, reference, notes,
          subtotal::text AS subtotal, vat_total::text AS vat_total, total::text AS total,
          journal_entry_id, is_opening, external_number, version,
          created_by, created_at, updated_at, posted_by, posted_at,
          voided_by, voided_at, void_reason, void_entry_id,
          '0.00'::text AS amount_allocated, '0.00'::text AS amount_refunded;

-- name: UpdateCreditNoteDraft :execrows
UPDATE partners.credit_notes
SET customer_id = $3, original_invoice_id = $4, credit_note_date = $5, reason = $6, reference = $7,
    notes = $8, subtotal = $9, vat_total = $10, total = $11, version = version + 1, updated_at = now()
WHERE company_id = $1 AND id = $2 AND status = 'draft' AND version = $12;

-- name: DeleteCreditNoteDraft :execrows
DELETE FROM partners.credit_notes
WHERE company_id = $1 AND id = $2 AND status = 'draft';

-- name: DeleteCreditNoteLines :exec
DELETE FROM partners.credit_note_lines
WHERE company_id = $1 AND credit_note_id = $2;

-- name: CreateCreditNoteLine :exec
INSERT INTO partners.credit_note_lines (
    company_id, credit_note_id, line_number, description, quantity, unit_price, line_net,
    account_id, tax_rate_id, vat_amount, line_total
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11);

-- name: MarkCreditNotePosted :execrows
UPDATE partners.credit_notes
SET status = 'posted', credit_note_number = $3, number_seq = $4, subtotal = $5, vat_total = $6, total = $7,
    journal_entry_id = $8, posted_by = $9, posted_at = now(), updated_at = now()
WHERE company_id = $1 AND id = $2 AND status = 'draft';

-- name: MarkCreditNoteVoid :execrows
UPDATE partners.credit_notes
SET status = 'void', voided_by = $3, voided_at = now(), void_reason = $4, void_entry_id = $5, updated_at = now()
WHERE company_id = $1 AND id = $2 AND status = 'posted';

-- name: GetInvoicePostedCreditNotesTotal :one
SELECT COALESCE(sum(total), 0.00)::text AS total
FROM partners.credit_notes
WHERE company_id = $1 AND original_invoice_id = $2 AND status = 'posted';

-- name: ListCreditNoteAllocations :many
SELECT id, company_id, customer_id, invoice_id, receipt_id, credit_note_id,
       amount::text AS amount, status, applied_on, reversed_on, created_by, created_at
FROM partners.allocations
WHERE company_id = $1 AND credit_note_id = $2
ORDER BY created_at, id;

-- name: DeletePendingCreditNoteAllocations :exec
DELETE FROM partners.allocations
WHERE company_id = $1 AND credit_note_id = $2 AND status = 'pending';

-- name: ActivateCreditNoteAllocations :exec
UPDATE partners.allocations
SET status = 'active', applied_on = $3
WHERE company_id = $1 AND credit_note_id = $2 AND status = 'pending';

-- name: HasActiveCreditNoteAllocations :one
SELECT EXISTS (
    SELECT FROM partners.allocations
    WHERE company_id = $1 AND credit_note_id = $2 AND status = 'active'
);
