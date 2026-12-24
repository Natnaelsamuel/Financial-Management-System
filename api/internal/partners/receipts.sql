-- name: ListReceipts :many
SELECT r.id, r.company_id, r.customer_id, r.receipt_number, r.number_seq, r.receipt_date,
       r.account_id, r.payment_method, r.reference,
       r.amount_received::text AS amount_received, r.withholding_amount::text AS withholding_amount,
       r.total_settled::text AS total_settled, r.force_withholding, r.status,
       r.journal_entry_id, r.notes, r.version, r.created_by, r.created_at, r.updated_at,
       r.posted_by, r.posted_at, r.voided_by, r.voided_at, r.void_reason, r.void_entry_id,
       COALESCE((
           SELECT sum(a.amount) FROM partners.allocations a
           WHERE a.company_id = r.company_id AND a.receipt_id = r.id AND a.status = 'active'
       ), 0.00)::text AS amount_allocated,
       COALESCE((
           SELECT sum(rf.amount) FROM partners.refunds rf
           WHERE rf.company_id = r.company_id AND rf.source_receipt_id = r.id AND rf.status = 'posted'
       ), 0.00)::text AS amount_refunded
FROM partners.receipts r
JOIN partners.customers c ON c.company_id = r.company_id AND c.id = r.customer_id
WHERE r.company_id = sqlc.arg(company_id)
  AND (sqlc.arg(status)::text = '' OR r.status = sqlc.arg(status))
  AND (sqlc.narg(customer_id)::uuid IS NULL OR r.customer_id = sqlc.narg(customer_id))
  AND (sqlc.narg(from_date)::date IS NULL OR r.receipt_date >= sqlc.narg(from_date))
  AND (sqlc.narg(to_date)::date IS NULL OR r.receipt_date <= sqlc.narg(to_date))
  AND (sqlc.arg(search_text)::text = ''
       OR strpos(lower(COALESCE(r.receipt_number, '')), lower(sqlc.arg(search_text))) > 0
       OR strpos(lower(r.reference), lower(sqlc.arg(search_text))) > 0
       OR strpos(lower(c.name), lower(sqlc.arg(search_text))) > 0)
ORDER BY r.receipt_date DESC, r.id DESC
LIMIT sqlc.arg(page_size)::integer OFFSET sqlc.arg(page_offset)::bigint;

-- name: GetReceipt :one
SELECT id, company_id, customer_id, receipt_number, number_seq, receipt_date,
       account_id, payment_method, reference,
       amount_received::text AS amount_received, withholding_amount::text AS withholding_amount,
       total_settled::text AS total_settled, force_withholding, status,
       journal_entry_id, notes, version, created_by, created_at, updated_at,
       posted_by, posted_at, voided_by, voided_at, void_reason, void_entry_id,
       COALESCE((
           SELECT sum(a.amount) FROM partners.allocations a
           WHERE a.company_id = receipts.company_id AND a.receipt_id = receipts.id AND a.status = 'active'
       ), 0.00)::text AS amount_allocated,
       COALESCE((
           SELECT sum(rf.amount) FROM partners.refunds rf
           WHERE rf.company_id = receipts.company_id AND rf.source_receipt_id = receipts.id AND rf.status = 'posted'
       ), 0.00)::text AS amount_refunded
FROM partners.receipts
WHERE company_id = $1 AND id = $2;

-- name: LockReceipt :one
SELECT id, company_id, customer_id, receipt_number, number_seq, receipt_date,
       account_id, payment_method, reference,
       amount_received::text AS amount_received, withholding_amount::text AS withholding_amount,
       total_settled::text AS total_settled, force_withholding, status,
       journal_entry_id, notes, version, created_by, created_at, updated_at,
       posted_by, posted_at, voided_by, voided_at, void_reason, void_entry_id,
       COALESCE((
           SELECT sum(a.amount) FROM partners.allocations a
           WHERE a.company_id = receipts.company_id AND a.receipt_id = receipts.id AND a.status = 'active'
       ), 0.00)::text AS amount_allocated,
       COALESCE((
           SELECT sum(rf.amount) FROM partners.refunds rf
           WHERE rf.company_id = receipts.company_id AND rf.source_receipt_id = receipts.id AND rf.status = 'posted'
       ), 0.00)::text AS amount_refunded
FROM partners.receipts
WHERE company_id = $1 AND id = $2
FOR UPDATE;

-- name: CreateReceiptDraft :one
INSERT INTO partners.receipts (
    company_id, customer_id, receipt_date, account_id, payment_method, reference,
    amount_received, withholding_amount, total_settled, force_withholding, notes, created_by
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)
RETURNING id, company_id, customer_id, receipt_number, number_seq, receipt_date,
          account_id, payment_method, reference,
          amount_received::text AS amount_received, withholding_amount::text AS withholding_amount,
          total_settled::text AS total_settled, force_withholding, status,
          journal_entry_id, notes, version, created_by, created_at, updated_at,
          posted_by, posted_at, voided_by, voided_at, void_reason, void_entry_id,
          '0.00'::text AS amount_allocated, '0.00'::text AS amount_refunded;

-- name: UpdateReceiptDraft :execrows
UPDATE partners.receipts
SET customer_id = $3, receipt_date = $4, account_id = $5, payment_method = $6, reference = $7,
    amount_received = $8, withholding_amount = $9, total_settled = $10, force_withholding = $11,
    notes = $12, version = version + 1, updated_at = now()
WHERE company_id = $1 AND id = $2 AND status = 'draft' AND version = $13;

-- name: DeleteReceiptDraft :execrows
DELETE FROM partners.receipts
WHERE company_id = $1 AND id = $2 AND status = 'draft';

-- name: MarkReceiptPosted :execrows
UPDATE partners.receipts
SET status = 'posted', receipt_number = $3, number_seq = $4, journal_entry_id = $5,
    posted_by = $6, posted_at = now(), updated_at = now()
WHERE company_id = $1 AND id = $2 AND status = 'draft';

-- name: MarkReceiptVoid :execrows
UPDATE partners.receipts
SET status = 'void', voided_by = $3, voided_at = now(), void_reason = $4, void_entry_id = $5, updated_at = now()
WHERE company_id = $1 AND id = $2 AND status = 'posted';

-- name: ListReceiptAllocations :many
SELECT id, company_id, customer_id, invoice_id, receipt_id, credit_note_id,
       amount::text AS amount, status, applied_on, reversed_on, created_by, created_at
FROM partners.allocations
WHERE company_id = $1 AND receipt_id = $2
ORDER BY created_at, id;

-- name: DeletePendingReceiptAllocations :exec
DELETE FROM partners.allocations
WHERE company_id = $1 AND receipt_id = $2 AND status = 'pending';

-- name: CreateAllocation :one
INSERT INTO partners.allocations (
    company_id, customer_id, invoice_id, receipt_id, credit_note_id, amount, status, applied_on, created_by
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
RETURNING id, company_id, customer_id, invoice_id, receipt_id, credit_note_id,
          amount::text AS amount, status, applied_on, reversed_on, created_by, created_at;

-- name: ActivateReceiptAllocations :exec
UPDATE partners.allocations
SET status = 'active', applied_on = $3
WHERE company_id = $1 AND receipt_id = $2 AND status = 'pending';

-- name: ReverseReceiptAllocations :exec
UPDATE partners.allocations
SET status = 'reversed', reversed_on = $3
WHERE company_id = $1 AND receipt_id = $2 AND status = 'active';

-- name: LockAllocation :one
SELECT id, company_id, customer_id, invoice_id, receipt_id, credit_note_id,
       amount::text AS amount, status, applied_on, reversed_on, created_by, created_at
FROM partners.allocations
WHERE company_id = $1 AND id = $2
FOR UPDATE;

-- name: ReverseAllocation :one
UPDATE partners.allocations
SET status = 'reversed', reversed_on = $3
WHERE company_id = $1 AND id = $2 AND status = 'active'
RETURNING id, company_id, customer_id, invoice_id, receipt_id, credit_note_id,
          amount::text AS amount, status, applied_on, reversed_on, created_by, created_at;

-- name: GetInvoiceActiveAllocationsTotal :one
SELECT COALESCE(sum(amount), 0.00)::text AS total
FROM partners.allocations
WHERE company_id = $1 AND invoice_id = $2 AND status = 'active';

-- name: GetCustomerBalanceAmounts :one
SELECT
    (
        COALESCE((SELECT sum(i.total) FROM partners.sales_invoices i
                  WHERE i.company_id = $1 AND i.customer_id = $2 AND i.status = 'posted'), 0.00)
        - COALESCE((SELECT sum(a.amount) FROM partners.allocations a
                    JOIN partners.sales_invoices i ON i.company_id = a.company_id AND i.id = a.invoice_id
                    WHERE a.company_id = $1 AND a.customer_id = $2 AND a.status = 'active' AND i.status = 'posted'), 0.00)
    )::text AS invoices_outstanding,
    (
        COALESCE((SELECT sum(r.total_settled) FROM partners.receipts r
                  WHERE r.company_id = $1 AND r.customer_id = $2 AND r.status = 'posted'), 0.00)
        + COALESCE((SELECT sum(cn.total) FROM partners.credit_notes cn
                    WHERE cn.company_id = $1 AND cn.customer_id = $2 AND cn.status = 'posted'), 0.00)
        - COALESCE((SELECT sum(a.amount) FROM partners.allocations a
                    WHERE a.company_id = $1 AND a.customer_id = $2 AND a.status = 'active'
                      AND (
                          EXISTS (SELECT FROM partners.receipts r WHERE r.company_id = a.company_id AND r.id = a.receipt_id AND r.status = 'posted')
                          OR EXISTS (SELECT FROM partners.credit_notes cn WHERE cn.company_id = a.company_id AND cn.id = a.credit_note_id AND cn.status = 'posted')
                      )), 0.00)
        - COALESCE((SELECT sum(rf.amount) FROM partners.refunds rf
                    WHERE rf.company_id = $1 AND rf.customer_id = $2 AND rf.direction = 'customer' AND rf.status = 'posted'), 0.00)
    )::text AS unapplied_credits;
