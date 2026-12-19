-- name: ListRefunds :many
SELECT r.id, r.company_id, r.direction, r.customer_id, r.vendor_id, r.refund_number, r.number_seq,
       r.refund_date, r.account_id, r.payment_method, r.reference, r.amount::text AS amount,
       r.source_receipt_id, r.source_credit_note_id, r.source_payment_id, r.source_debit_note_id,
       r.status, r.journal_entry_id, r.notes, r.version,
       r.created_by, r.created_at, r.updated_at, r.posted_by, r.posted_at,
       r.voided_by, r.voided_at, r.void_reason, r.void_entry_id
FROM partners.refunds r
LEFT JOIN partners.customers c ON c.company_id = r.company_id AND c.id = r.customer_id
LEFT JOIN partners.vendors v ON v.company_id = r.company_id AND v.id = r.vendor_id
WHERE r.company_id = sqlc.arg(company_id)
  AND (sqlc.arg(direction)::text = '' OR r.direction = sqlc.arg(direction))
  AND (sqlc.arg(status)::text = '' OR r.status = sqlc.arg(status))
  AND (sqlc.narg(customer_id)::uuid IS NULL OR r.customer_id = sqlc.narg(customer_id))
  AND (sqlc.narg(vendor_id)::uuid IS NULL OR r.vendor_id = sqlc.narg(vendor_id))
  AND (sqlc.narg(from_date)::date IS NULL OR r.refund_date >= sqlc.narg(from_date))
  AND (sqlc.narg(to_date)::date IS NULL OR r.refund_date <= sqlc.narg(to_date))
  AND (sqlc.arg(search_text)::text = ''
       OR strpos(lower(COALESCE(r.refund_number, '')), lower(sqlc.arg(search_text))) > 0
       OR strpos(lower(r.reference), lower(sqlc.arg(search_text))) > 0
       OR strpos(lower(r.notes), lower(sqlc.arg(search_text))) > 0
       OR strpos(lower(COALESCE(c.name, '')), lower(sqlc.arg(search_text))) > 0
       OR strpos(lower(COALESCE(v.name, '')), lower(sqlc.arg(search_text))) > 0)
ORDER BY r.refund_date DESC, r.id DESC
LIMIT sqlc.arg(page_size)::integer OFFSET sqlc.arg(page_offset)::bigint;

-- name: GetRefund :one
SELECT id, company_id, direction, customer_id, vendor_id, refund_number, number_seq,
       refund_date, account_id, payment_method, reference, amount::text AS amount,
       source_receipt_id, source_credit_note_id, source_payment_id, source_debit_note_id,
       status, journal_entry_id, notes, version,
       created_by, created_at, updated_at, posted_by, posted_at,
       voided_by, voided_at, void_reason, void_entry_id
FROM partners.refunds
WHERE company_id = $1 AND id = $2;

-- name: LockRefund :one
SELECT id, company_id, direction, customer_id, vendor_id, refund_number, number_seq,
       refund_date, account_id, payment_method, reference, amount::text AS amount,
       source_receipt_id, source_credit_note_id, source_payment_id, source_debit_note_id,
       status, journal_entry_id, notes, version,
       created_by, created_at, updated_at, posted_by, posted_at,
       voided_by, voided_at, void_reason, void_entry_id
FROM partners.refunds
WHERE company_id = $1 AND id = $2
FOR UPDATE;

-- name: CreateRefund :one
INSERT INTO partners.refunds (
    company_id, direction, customer_id, vendor_id, refund_date, account_id, payment_method, reference,
    amount, source_receipt_id, source_credit_note_id, source_payment_id, source_debit_note_id, notes, created_by
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15)
RETURNING id, company_id, direction, customer_id, vendor_id, refund_number, number_seq,
          refund_date, account_id, payment_method, reference, amount::text AS amount,
          source_receipt_id, source_credit_note_id, source_payment_id, source_debit_note_id,
          status, journal_entry_id, notes, version,
          created_by, created_at, updated_at, posted_by, posted_at,
          voided_by, voided_at, void_reason, void_entry_id;

-- name: UpdateRefundDraft :one
UPDATE partners.refunds
SET direction = $4, customer_id = $5, vendor_id = $6, refund_date = $7, account_id = $8,
    payment_method = $9, reference = $10, amount = $11,
    source_receipt_id = $12, source_credit_note_id = $13, source_payment_id = $14, source_debit_note_id = $15,
    notes = $16, version = version + 1, updated_at = now()
WHERE company_id = $1 AND id = $2 AND status = 'draft' AND version = $3
RETURNING id, company_id, direction, customer_id, vendor_id, refund_number, number_seq,
          refund_date, account_id, payment_method, reference, amount::text AS amount,
          source_receipt_id, source_credit_note_id, source_payment_id, source_debit_note_id,
          status, journal_entry_id, notes, version,
          created_by, created_at, updated_at, posted_by, posted_at,
          voided_by, voided_at, void_reason, void_entry_id;

-- name: DeleteRefundDraft :execrows
DELETE FROM partners.refunds
WHERE company_id = $1 AND id = $2 AND status = 'draft';

-- name: MarkRefundPosted :execrows
UPDATE partners.refunds
SET refund_number = $3, number_seq = $4, status = 'posted', journal_entry_id = $5, posted_by = $6, posted_at = now(), updated_at = now()
WHERE company_id = $1 AND id = $2 AND status = 'draft';

-- name: MarkRefundVoid :execrows
UPDATE partners.refunds
SET status = 'void', voided_by = $3, voided_at = now(), void_reason = $4, void_entry_id = $5, updated_at = now()
WHERE company_id = $1 AND id = $2 AND status = 'posted';

-- name: GetSourceRefundedTotals :one
SELECT
    COALESCE((SELECT sum(amount) FROM partners.refunds WHERE company_id = $1 AND source_receipt_id = $2 AND status = 'posted'), 0.00)::text AS receipt_refunded,
    COALESCE((SELECT sum(amount) FROM partners.refunds WHERE company_id = $1 AND source_credit_note_id = $3 AND status = 'posted'), 0.00)::text AS credit_note_refunded,
    COALESCE((SELECT sum(amount) FROM partners.refunds WHERE company_id = $1 AND source_payment_id = $4 AND status = 'posted'), 0.00)::text AS payment_refunded,
    COALESCE((SELECT sum(amount) FROM partners.refunds WHERE company_id = $1 AND source_debit_note_id = $5 AND status = 'posted'), 0.00)::text AS debit_note_refunded;
