-- name: ListVendorPayments :many
SELECT p.id, p.company_id, p.vendor_id, p.payment_number, p.number_seq, p.payment_date,
       p.account_id, p.payment_method, p.reference,
       p.amount_paid::text AS amount_paid, p.withholding_amount::text AS withholding_amount, p.total_settled::text AS total_settled,
       p.status, p.journal_entry_id, p.notes, p.version,
       p.created_by, p.created_at, p.updated_at, p.posted_by, p.posted_at,
       p.voided_by, p.voided_at, p.void_reason, p.void_entry_id,
       COALESCE((
           SELECT sum(a.amount) FROM partners.payable_allocations a
           WHERE a.company_id = p.company_id AND a.payment_id = p.id
             AND a.status = CASE WHEN p.status = 'draft' THEN 'pending' ELSE 'active' END
       ), 0.00)::text AS amount_allocated,
       COALESCE((
           SELECT sum(rf.amount) FROM partners.refunds rf
           WHERE rf.company_id = p.company_id AND rf.source_payment_id = p.id AND rf.status = 'posted'
       ), 0.00)::text AS amount_refunded
FROM partners.vendor_payments p
JOIN partners.vendors v ON v.company_id = p.company_id AND v.id = p.vendor_id
WHERE p.company_id = sqlc.arg(company_id)
  AND (sqlc.arg(status)::text = '' OR p.status = sqlc.arg(status))
  AND (sqlc.narg(vendor_id)::uuid IS NULL OR p.vendor_id = sqlc.narg(vendor_id))
  AND (sqlc.narg(from_date)::date IS NULL OR p.payment_date >= sqlc.narg(from_date))
  AND (sqlc.narg(to_date)::date IS NULL OR p.payment_date <= sqlc.narg(to_date))
  AND (sqlc.arg(search_text)::text = ''
       OR strpos(lower(COALESCE(p.payment_number, '')), lower(sqlc.arg(search_text))) > 0
       OR strpos(lower(p.reference), lower(sqlc.arg(search_text))) > 0
       OR strpos(lower(p.notes), lower(sqlc.arg(search_text))) > 0
       OR strpos(lower(v.name), lower(sqlc.arg(search_text))) > 0
       OR strpos(lower(v.code), lower(sqlc.arg(search_text))) > 0)
ORDER BY p.payment_date DESC, p.id DESC
LIMIT sqlc.arg(page_size)::integer OFFSET sqlc.arg(page_offset)::bigint;

-- name: GetVendorPayment :one
SELECT p.id, p.company_id, p.vendor_id, p.payment_number, p.number_seq, p.payment_date,
       p.account_id, p.payment_method, p.reference,
       p.amount_paid::text AS amount_paid, p.withholding_amount::text AS withholding_amount, p.total_settled::text AS total_settled,
       p.status, p.journal_entry_id, p.notes, p.version,
       p.created_by, p.created_at, p.updated_at, p.posted_by, p.posted_at,
       p.voided_by, p.voided_at, p.void_reason, p.void_entry_id,
       COALESCE((
           SELECT sum(a.amount) FROM partners.payable_allocations a
           WHERE a.company_id = p.company_id AND a.payment_id = p.id
             AND a.status = CASE WHEN p.status = 'draft' THEN 'pending' ELSE 'active' END
       ), 0.00)::text AS amount_allocated,
       COALESCE((
           SELECT sum(rf.amount) FROM partners.refunds rf
           WHERE rf.company_id = p.company_id AND rf.source_payment_id = p.id AND rf.status = 'posted'
       ), 0.00)::text AS amount_refunded
FROM partners.vendor_payments p
WHERE p.company_id = $1 AND p.id = $2;

-- name: LockVendorPayment :one
SELECT p.id, p.company_id, p.vendor_id, p.payment_number, p.number_seq, p.payment_date,
       p.account_id, p.payment_method, p.reference,
       p.amount_paid::text AS amount_paid, p.withholding_amount::text AS withholding_amount, p.total_settled::text AS total_settled,
       p.status, p.journal_entry_id, p.notes, p.version,
       p.created_by, p.created_at, p.updated_at, p.posted_by, p.posted_at,
       p.voided_by, p.voided_at, p.void_reason, p.void_entry_id,
       COALESCE((
           SELECT sum(a.amount) FROM partners.payable_allocations a
           WHERE a.company_id = p.company_id AND a.payment_id = p.id
             AND a.status = CASE WHEN p.status = 'draft' THEN 'pending' ELSE 'active' END
       ), 0.00)::text AS amount_allocated,
       COALESCE((
           SELECT sum(rf.amount) FROM partners.refunds rf
           WHERE rf.company_id = p.company_id AND rf.source_payment_id = p.id AND rf.status = 'posted'
       ), 0.00)::text AS amount_refunded
FROM partners.vendor_payments p
WHERE p.company_id = $1 AND p.id = $2
FOR UPDATE;

-- name: CreateVendorPayment :one
INSERT INTO partners.vendor_payments (
    company_id, vendor_id, payment_date, account_id, payment_method, reference,
    amount_paid, withholding_amount, total_settled, notes, created_by
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
RETURNING id, company_id, vendor_id, payment_number, number_seq, payment_date,
          account_id, payment_method, reference,
          amount_paid::text AS amount_paid, withholding_amount::text AS withholding_amount, total_settled::text AS total_settled,
          status, journal_entry_id, notes, version,
          created_by, created_at, updated_at, posted_by, posted_at,
          voided_by, voided_at, void_reason, void_entry_id,
          '0.00'::text AS amount_allocated, '0.00'::text AS amount_refunded;

-- name: UpdateVendorPaymentDraft :one
UPDATE partners.vendor_payments
SET vendor_id = $4, payment_date = $5, account_id = $6, payment_method = $7, reference = $8,
    amount_paid = $9, withholding_amount = $10, total_settled = $11, notes = $12,
    version = version + 1, updated_at = now()
WHERE company_id = $1 AND id = $2 AND status = 'draft' AND version = $3
RETURNING id, company_id, vendor_id, payment_number, number_seq, payment_date,
          account_id, payment_method, reference,
          amount_paid::text AS amount_paid, withholding_amount::text AS withholding_amount, total_settled::text AS total_settled,
          status, journal_entry_id, notes, version,
          created_by, created_at, updated_at, posted_by, posted_at,
          voided_by, voided_at, void_reason, void_entry_id,
          '0.00'::text AS amount_allocated, '0.00'::text AS amount_refunded;

-- name: DeleteVendorPaymentDraft :execrows
DELETE FROM partners.vendor_payments
WHERE company_id = $1 AND id = $2 AND status = 'draft';

-- name: MarkVendorPaymentPosted :execrows
UPDATE partners.vendor_payments
SET payment_number = $3, number_seq = $4, status = 'posted', journal_entry_id = $5, posted_by = $6, posted_at = now(), updated_at = now()
WHERE company_id = $1 AND id = $2 AND status = 'draft';

-- name: MarkVendorPaymentVoid :execrows
UPDATE partners.vendor_payments
SET status = 'void', voided_by = $3, voided_at = now(), void_reason = $4, void_entry_id = $5, updated_at = now()
WHERE company_id = $1 AND id = $2 AND status = 'posted';

-- name: ListPaymentAllocations :many
SELECT id, company_id, vendor_id, bill_id, payment_id, debit_note_id,
       amount::text AS amount, status, applied_on, reversed_on, created_by, created_at
FROM partners.payable_allocations
WHERE company_id = $1 AND payment_id = $2
ORDER BY created_at, id;

-- name: CreatePayableAllocation :one
INSERT INTO partners.payable_allocations (
    company_id, vendor_id, bill_id, payment_id, debit_note_id, amount, status, applied_on, created_by
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
RETURNING id, company_id, vendor_id, bill_id, payment_id, debit_note_id,
          amount::text AS amount, status, applied_on, reversed_on, created_by, created_at;

-- name: DeletePendingPaymentAllocations :exec
DELETE FROM partners.payable_allocations
WHERE company_id = $1 AND payment_id = $2 AND status = 'pending';

-- name: ActivatePaymentAllocations :exec
UPDATE partners.payable_allocations
SET status = 'active', applied_on = $3
WHERE company_id = $1 AND payment_id = $2 AND status = 'pending';

-- name: ReversePaymentAllocations :exec
UPDATE partners.payable_allocations
SET status = 'reversed', reversed_on = $3
WHERE company_id = $1 AND payment_id = $2 AND status = 'active';

-- name: LockPayableAllocation :one
SELECT id, company_id, vendor_id, bill_id, payment_id, debit_note_id,
       amount::text AS amount, status, applied_on, reversed_on, created_by, created_at
FROM partners.payable_allocations
WHERE company_id = $1 AND id = $2
FOR UPDATE;

-- name: ReversePayableAllocation :one
UPDATE partners.payable_allocations
SET status = 'reversed', reversed_on = $3
WHERE company_id = $1 AND id = $2 AND status = 'active'
RETURNING id, company_id, vendor_id, bill_id, payment_id, debit_note_id,
          amount::text AS amount, status, applied_on, reversed_on, created_by, created_at;

-- name: LockPurchaseBillsByIDs :many
SELECT id, company_id, vendor_id, bill_number, number_seq, vendor_invoice_number,
       bill_date, due_date, status, notes,
       subtotal::text AS subtotal, vat_total::text AS vat_total, total::text AS total,
       journal_entry_id, is_opening, version,
       created_by, created_at, updated_at, posted_by, posted_at,
       voided_by, voided_at, void_reason, void_entry_id,
       '0.00'::text AS amount_allocated
FROM partners.purchase_bills
WHERE company_id = $1 AND id = ANY($2::uuid[])
ORDER BY id
FOR UPDATE;

-- name: GetBillActiveAllocationsTotal :one
SELECT COALESCE(sum(amount), 0.00)::text AS total_allocated
FROM partners.payable_allocations
WHERE company_id = $1 AND bill_id = $2 AND status = 'active';

-- name: HasActiveBillAllocations :one
SELECT EXISTS (
    SELECT FROM partners.payable_allocations
    WHERE company_id = $1 AND bill_id = $2 AND status = 'active'
);

-- name: GetVendorBalanceAmounts :one
SELECT
    COALESCE((
        SELECT sum(b.total - COALESCE((
            SELECT sum(a.amount) FROM partners.payable_allocations a
            WHERE a.company_id = b.company_id AND a.bill_id = b.id AND a.status = 'active'
        ), 0))
        FROM partners.purchase_bills b
        WHERE b.company_id = $1 AND b.vendor_id = $2 AND b.status = 'posted'
    ), 0.00)::text AS bills_outstanding,
    (COALESCE((
        SELECT sum(p.total_settled - COALESCE((
            SELECT sum(a.amount) FROM partners.payable_allocations a
            WHERE a.company_id = p.company_id AND a.payment_id = p.id AND a.status = 'active'
        ), 0))
        FROM partners.vendor_payments p
        WHERE p.company_id = $1 AND p.vendor_id = $2 AND p.status = 'posted'
    ), 0.00) + COALESCE((
        SELECT sum(d.total - COALESCE((
            SELECT sum(a.amount) FROM partners.payable_allocations a
            WHERE a.company_id = d.company_id AND a.debit_note_id = d.id AND a.status = 'active'
        ), 0))
        FROM partners.debit_notes d
        WHERE d.company_id = $1 AND d.vendor_id = $2 AND d.status = 'posted'
    ), 0.00) - COALESCE((
        SELECT sum(rf.amount) FROM partners.refunds rf
        WHERE rf.company_id = $1 AND rf.vendor_id = $2 AND rf.direction = 'vendor' AND rf.status = 'posted'
    ), 0.00))::text AS unapplied_credits;
