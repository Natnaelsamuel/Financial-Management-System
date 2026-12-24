-- name: ListDebitNotes :many
SELECT d.id, d.company_id, d.vendor_id, d.original_bill_id, d.debit_note_number, d.number_seq,
       d.debit_note_date, d.reason, d.status, d.vendor_reference, d.notes,
       d.subtotal::text AS subtotal, d.vat_total::text AS vat_total, d.total::text AS total,
       d.journal_entry_id, d.version, d.created_by, d.created_at, d.updated_at,
       d.posted_by, d.posted_at, d.voided_by, d.voided_at, d.void_reason, d.void_entry_id,
       COALESCE((
           SELECT sum(a.amount) FROM partners.payable_allocations a
           WHERE a.company_id = d.company_id AND a.debit_note_id = d.id
             AND a.status = CASE WHEN d.status = 'draft' THEN 'pending' ELSE 'active' END
       ), 0.00)::text AS amount_allocated,
       COALESCE((
           SELECT sum(rf.amount) FROM partners.refunds rf
           WHERE rf.company_id = d.company_id AND rf.source_debit_note_id = d.id AND rf.status = 'posted'
       ), 0.00)::text AS amount_refunded
FROM partners.debit_notes d
JOIN partners.vendors v ON v.company_id = d.company_id AND v.id = d.vendor_id
WHERE d.company_id = sqlc.arg(company_id)
  AND (sqlc.arg(status)::text = '' OR d.status = sqlc.arg(status))
  AND (sqlc.narg(vendor_id)::uuid IS NULL OR d.vendor_id = sqlc.narg(vendor_id))
  AND (sqlc.narg(from_date)::date IS NULL OR d.debit_note_date >= sqlc.narg(from_date))
  AND (sqlc.narg(to_date)::date IS NULL OR d.debit_note_date <= sqlc.narg(to_date))
  AND (sqlc.arg(search_text)::text = ''
       OR strpos(lower(COALESCE(d.debit_note_number, '')), lower(sqlc.arg(search_text))) > 0
       OR strpos(lower(d.reason), lower(sqlc.arg(search_text))) > 0
       OR strpos(lower(d.vendor_reference), lower(sqlc.arg(search_text))) > 0
       OR strpos(lower(v.name), lower(sqlc.arg(search_text))) > 0
       OR strpos(lower(v.code), lower(sqlc.arg(search_text))) > 0)
ORDER BY d.debit_note_date DESC, d.id DESC
LIMIT sqlc.arg(page_size)::integer OFFSET sqlc.arg(page_offset)::bigint;

-- name: GetDebitNote :one
SELECT d.id, d.company_id, d.vendor_id, d.original_bill_id, d.debit_note_number, d.number_seq,
       d.debit_note_date, d.reason, d.status, d.vendor_reference, d.notes,
       d.subtotal::text AS subtotal, d.vat_total::text AS vat_total, d.total::text AS total,
       d.journal_entry_id, d.version, d.created_by, d.created_at, d.updated_at,
       d.posted_by, d.posted_at, d.voided_by, d.voided_at, d.void_reason, d.void_entry_id,
       COALESCE((
           SELECT sum(a.amount) FROM partners.payable_allocations a
           WHERE a.company_id = d.company_id AND a.debit_note_id = d.id
             AND a.status = CASE WHEN d.status = 'draft' THEN 'pending' ELSE 'active' END
       ), 0.00)::text AS amount_allocated,
       COALESCE((
           SELECT sum(rf.amount) FROM partners.refunds rf
           WHERE rf.company_id = d.company_id AND rf.source_debit_note_id = d.id AND rf.status = 'posted'
       ), 0.00)::text AS amount_refunded
FROM partners.debit_notes d
WHERE d.company_id = $1 AND d.id = $2;

-- name: LockDebitNote :one
SELECT d.id, d.company_id, d.vendor_id, d.original_bill_id, d.debit_note_number, d.number_seq,
       d.debit_note_date, d.reason, d.status, d.vendor_reference, d.notes,
       d.subtotal::text AS subtotal, d.vat_total::text AS vat_total, d.total::text AS total,
       d.journal_entry_id, d.version, d.created_by, d.created_at, d.updated_at,
       d.posted_by, d.posted_at, d.voided_by, d.voided_at, d.void_reason, d.void_entry_id,
       COALESCE((
           SELECT sum(a.amount) FROM partners.payable_allocations a
           WHERE a.company_id = d.company_id AND a.debit_note_id = d.id
             AND a.status = CASE WHEN d.status = 'draft' THEN 'pending' ELSE 'active' END
       ), 0.00)::text AS amount_allocated,
       COALESCE((
           SELECT sum(rf.amount) FROM partners.refunds rf
           WHERE rf.company_id = d.company_id AND rf.source_debit_note_id = d.id AND rf.status = 'posted'
       ), 0.00)::text AS amount_refunded
FROM partners.debit_notes d
WHERE d.company_id = $1 AND d.id = $2
FOR UPDATE;

-- name: ListDebitNoteLines :many
SELECT id, company_id, debit_note_id, line_number, description,
       quantity::text AS quantity, unit_price::text AS unit_price, line_net::text AS line_net,
       account_id, tax_rate_id, vat_amount::text AS vat_amount, line_total::text AS line_total
FROM partners.debit_note_lines
WHERE company_id = $1 AND debit_note_id = $2
ORDER BY line_number, id;

-- name: ListDebitNoteAllocations :many
SELECT id, company_id, vendor_id, bill_id, payment_id, debit_note_id,
       amount::text AS amount, status, applied_on, reversed_on, created_by, created_at
FROM partners.payable_allocations
WHERE company_id = $1 AND debit_note_id = $2
ORDER BY created_at, id;

-- name: GetPostedDebitNotesTotalForBill :one
SELECT COALESCE(sum(total), 0.00)::text AS total_credited
FROM partners.debit_notes
WHERE company_id = $1 AND original_bill_id = $2 AND status = 'posted';

-- name: CreateDebitNote :one
INSERT INTO partners.debit_notes (
    company_id, vendor_id, original_bill_id, debit_note_date, reason, vendor_reference, notes,
    subtotal, vat_total, total, created_by
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
RETURNING id, company_id, vendor_id, original_bill_id, debit_note_number, number_seq,
          debit_note_date, reason, status, vendor_reference, notes,
          subtotal::text AS subtotal, vat_total::text AS vat_total, total::text AS total,
          journal_entry_id, version, created_by, created_at, updated_at,
          posted_by, posted_at, voided_by, voided_at, void_reason, void_entry_id,
          '0.00'::text AS amount_allocated, '0.00'::text AS amount_refunded;

-- name: UpdateDebitNoteDraft :one
UPDATE partners.debit_notes
SET vendor_id = $4, original_bill_id = $5, debit_note_date = $6, reason = $7, vendor_reference = $8, notes = $9,
    subtotal = $10, vat_total = $11, total = $12, version = version + 1, updated_at = now()
WHERE company_id = $1 AND id = $2 AND status = 'draft' AND version = $3
RETURNING id, company_id, vendor_id, original_bill_id, debit_note_number, number_seq,
          debit_note_date, reason, status, vendor_reference, notes,
          subtotal::text AS subtotal, vat_total::text AS vat_total, total::text AS total,
          journal_entry_id, version, created_by, created_at, updated_at,
          posted_by, posted_at, voided_by, voided_at, void_reason, void_entry_id,
          '0.00'::text AS amount_allocated, '0.00'::text AS amount_refunded;

-- name: DeleteDebitNoteDraft :execrows
DELETE FROM partners.debit_notes
WHERE company_id = $1 AND id = $2 AND status = 'draft';

-- name: DeleteDebitNoteLines :exec
DELETE FROM partners.debit_note_lines
WHERE company_id = $1 AND debit_note_id = $2;

-- name: InsertDebitNoteLine :one
INSERT INTO partners.debit_note_lines (
    company_id, debit_note_id, line_number, description, quantity, unit_price, line_net,
    account_id, tax_rate_id, vat_amount, line_total
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
RETURNING id, company_id, debit_note_id, line_number, description,
          quantity::text AS quantity, unit_price::text AS unit_price, line_net::text AS line_net,
          account_id, tax_rate_id, vat_amount::text AS vat_amount, line_total::text AS line_total;

-- name: DeletePendingDebitNoteAllocations :exec
DELETE FROM partners.payable_allocations
WHERE company_id = $1 AND debit_note_id = $2 AND status = 'pending';

-- name: MarkDebitNotePosted :execrows
UPDATE partners.debit_notes
SET debit_note_number = $3, number_seq = $4, subtotal = $5, vat_total = $6, total = $7,
    status = 'posted', journal_entry_id = $8, posted_by = $9, posted_at = now(), updated_at = now()
WHERE company_id = $1 AND id = $2 AND status = 'draft';

-- name: ActivateDebitNoteAllocations :exec
UPDATE partners.payable_allocations
SET status = 'active', applied_on = $3
WHERE company_id = $1 AND debit_note_id = $2 AND status = 'pending';

-- name: HasActiveDebitNoteAllocations :one
SELECT EXISTS (
    SELECT FROM partners.payable_allocations
    WHERE company_id = $1 AND debit_note_id = $2 AND status = 'active'
);

-- name: MarkDebitNoteVoid :execrows
UPDATE partners.debit_notes
SET status = 'void', voided_by = $3, voided_at = now(), void_reason = $4, void_entry_id = $5, updated_at = now()
WHERE company_id = $1 AND id = $2 AND status = 'posted';
