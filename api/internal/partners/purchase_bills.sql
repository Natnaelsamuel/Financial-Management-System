-- name: ListPurchaseBills :many
SELECT b.id, b.company_id, b.vendor_id, b.bill_number, b.number_seq, b.vendor_invoice_number,
       b.bill_date, b.due_date, b.status, b.notes,
       b.subtotal::text AS subtotal, b.vat_total::text AS vat_total, b.total::text AS total,
       b.journal_entry_id, b.is_opening, b.version,
       b.created_by, b.created_at, b.updated_at, b.posted_by, b.posted_at,
       b.voided_by, b.voided_at, b.void_reason, b.void_entry_id,
       COALESCE((
           SELECT sum(a.amount) FROM partners.payable_allocations a
           WHERE a.company_id = b.company_id AND a.bill_id = b.id AND a.status = 'active'
       ), 0.00)::text AS amount_allocated
FROM partners.purchase_bills b
JOIN partners.vendors v ON v.company_id = b.company_id AND v.id = b.vendor_id
WHERE b.company_id = sqlc.arg(company_id)
  AND (sqlc.arg(status)::text = '' OR b.status = sqlc.arg(status))
  AND (sqlc.narg(vendor_id)::uuid IS NULL OR b.vendor_id = sqlc.narg(vendor_id))
  AND (sqlc.narg(from_date)::date IS NULL OR b.bill_date >= sqlc.narg(from_date))
  AND (sqlc.narg(to_date)::date IS NULL OR b.bill_date <= sqlc.narg(to_date))
  AND (sqlc.narg(due_from)::date IS NULL OR b.due_date >= sqlc.narg(due_from))
  AND (sqlc.narg(due_to)::date IS NULL OR b.due_date <= sqlc.narg(due_to))
  AND (sqlc.narg(overdue)::boolean IS NULL
       OR (sqlc.narg(overdue) = true AND b.status = 'posted' AND b.due_date < CURRENT_DATE AND (b.total - COALESCE((
           SELECT sum(a.amount) FROM partners.payable_allocations a
           WHERE a.company_id = b.company_id AND a.bill_id = b.id AND a.status = 'active'
       ), 0)) > 0)
       OR (sqlc.narg(overdue) = false AND NOT (b.status = 'posted' AND b.due_date < CURRENT_DATE AND (b.total - COALESCE((
           SELECT sum(a.amount) FROM partners.payable_allocations a
           WHERE a.company_id = b.company_id AND a.bill_id = b.id AND a.status = 'active'
       ), 0)) > 0)))
  AND (sqlc.arg(search_text)::text = ''
       OR strpos(lower(COALESCE(b.bill_number, '')), lower(sqlc.arg(search_text))) > 0
       OR strpos(lower(b.vendor_invoice_number), lower(sqlc.arg(search_text))) > 0
       OR strpos(lower(b.notes), lower(sqlc.arg(search_text))) > 0
       OR strpos(lower(v.name), lower(sqlc.arg(search_text))) > 0
       OR strpos(lower(v.code), lower(sqlc.arg(search_text))) > 0)
ORDER BY b.bill_date DESC, b.id DESC
LIMIT sqlc.arg(page_size)::integer OFFSET sqlc.arg(page_offset)::bigint;

-- name: GetPurchaseBill :one
SELECT id, company_id, vendor_id, bill_number, number_seq, vendor_invoice_number,
       bill_date, due_date, status, notes,
       subtotal::text AS subtotal, vat_total::text AS vat_total, total::text AS total,
       journal_entry_id, is_opening, version,
       created_by, created_at, updated_at, posted_by, posted_at,
       voided_by, voided_at, void_reason, void_entry_id,
       COALESCE((
           SELECT sum(a.amount) FROM partners.payable_allocations a
           WHERE a.company_id = partners.purchase_bills.company_id AND a.bill_id = partners.purchase_bills.id AND a.status = 'active'
       ), 0.00)::text AS amount_allocated
FROM partners.purchase_bills
WHERE company_id = $1 AND id = $2;

-- name: LockPurchaseBill :one
SELECT id, company_id, vendor_id, bill_number, number_seq, vendor_invoice_number,
       bill_date, due_date, status, notes,
       subtotal::text AS subtotal, vat_total::text AS vat_total, total::text AS total,
       journal_entry_id, is_opening, version,
       created_by, created_at, updated_at, posted_by, posted_at,
       voided_by, voided_at, void_reason, void_entry_id,
       COALESCE((
           SELECT sum(a.amount) FROM partners.payable_allocations a
           WHERE a.company_id = partners.purchase_bills.company_id AND a.bill_id = partners.purchase_bills.id AND a.status = 'active'
       ), 0.00)::text AS amount_allocated
FROM partners.purchase_bills
WHERE company_id = $1 AND id = $2
FOR UPDATE;

-- name: LockVendor :one
SELECT id, company_id, code, name, payment_terms_days, is_active
FROM partners.vendors
WHERE company_id = $1 AND id = $2
FOR UPDATE;

-- name: ListPurchaseBillLines :many
SELECT id, company_id, bill_id, line_number, description,
       quantity::text AS quantity, unit_price::text AS unit_price, line_net::text AS line_net,
       account_id, tax_rate_id, vat_amount::text AS vat_amount, line_total::text AS line_total
FROM partners.purchase_bill_lines
WHERE company_id = $1 AND bill_id = $2
ORDER BY line_number, id;

-- name: HasDuplicateVendorInvoiceNumber :one
SELECT EXISTS (
    SELECT FROM partners.purchase_bills
    WHERE company_id = $1
      AND vendor_id = $2
      AND lower(btrim(vendor_invoice_number)) = lower(btrim($3))
      AND status <> 'void'
      AND ($4::uuid IS NULL OR id <> $4)
);

-- name: CreatePurchaseBill :one
INSERT INTO partners.purchase_bills (
    company_id, vendor_id, vendor_invoice_number, bill_date, due_date, notes, subtotal, vat_total, total, created_by
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
RETURNING id, company_id, vendor_id, bill_number, number_seq, vendor_invoice_number,
          bill_date, due_date, status, notes,
          subtotal::text AS subtotal, vat_total::text AS vat_total, total::text AS total,
          journal_entry_id, is_opening, version,
          created_by, created_at, updated_at, posted_by, posted_at,
          voided_by, voided_at, void_reason, void_entry_id,
          '0.00'::text AS amount_allocated;

-- name: UpdatePurchaseBillDraft :one
UPDATE partners.purchase_bills
SET vendor_id = $4, vendor_invoice_number = $5, bill_date = $6, due_date = $7, notes = $8,
    subtotal = $9, vat_total = $10, total = $11, version = version + 1, updated_at = now()
WHERE company_id = $1 AND id = $2 AND status = 'draft' AND version = $3
RETURNING id, company_id, vendor_id, bill_number, number_seq, vendor_invoice_number,
          bill_date, due_date, status, notes,
          subtotal::text AS subtotal, vat_total::text AS vat_total, total::text AS total,
          journal_entry_id, is_opening, version,
          created_by, created_at, updated_at, posted_by, posted_at,
          voided_by, voided_at, void_reason, void_entry_id,
          '0.00'::text AS amount_allocated;

-- name: DeletePurchaseBillDraft :execrows
DELETE FROM partners.purchase_bills
WHERE company_id = $1 AND id = $2 AND status = 'draft';

-- name: DeletePurchaseBillLines :exec
DELETE FROM partners.purchase_bill_lines
WHERE company_id = $1 AND bill_id = $2;

-- name: InsertPurchaseBillLine :one
INSERT INTO partners.purchase_bill_lines (
    company_id, bill_id, line_number, description, quantity, unit_price, line_net,
    account_id, tax_rate_id, vat_amount, line_total
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
RETURNING id, company_id, bill_id, line_number, description,
          quantity::text AS quantity, unit_price::text AS unit_price, line_net::text AS line_net,
          account_id, tax_rate_id, vat_amount::text AS vat_amount, line_total::text AS line_total;

-- name: MarkPurchaseBillPosted :execrows
UPDATE partners.purchase_bills
SET bill_number = $3, number_seq = $4, subtotal = $5, vat_total = $6, total = $7,
    status = 'posted', journal_entry_id = $8, posted_by = $9, posted_at = now(), updated_at = now()
WHERE company_id = $1 AND id = $2 AND status = 'draft';

-- name: MarkPurchaseBillVoid :execrows
UPDATE partners.purchase_bills
SET status = 'void', voided_by = $3, voided_at = now(), void_reason = $4, void_entry_id = $5, updated_at = now()
WHERE company_id = $1 AND id = $2 AND status = 'posted';

-- name: GetVendorByCode :one
SELECT id, company_id, code, name, tin, vat_registration_number, contact_name, phone, email, address,
       bank_name, bank_account_number, payment_terms_days, default_withholding_rate_id, is_active, notes,
       created_by, created_at, updated_at
FROM partners.vendors
WHERE company_id = $1 AND code = $2;

-- name: CreateOpeningPurchaseBill :one
INSERT INTO partners.purchase_bills (
    company_id, vendor_id, bill_number, number_seq, vendor_invoice_number, bill_date, due_date,
    status, is_opening, subtotal, vat_total, total, created_by, posted_by, posted_at
) VALUES ($1, $2, $3, $4, $5, $6, $7, 'posted', true, $8, 0.00, $8, $9, $9, now())
RETURNING id, company_id, vendor_id, bill_number, number_seq, vendor_invoice_number,
          bill_date, due_date, status, notes,
          subtotal::text AS subtotal, vat_total::text AS vat_total, total::text AS total,
          journal_entry_id, is_opening, version,
          created_by, created_at, updated_at, posted_by, posted_at,
          voided_by, voided_at, void_reason, void_entry_id,
          '0.00'::text AS amount_allocated;

-- name: GetOpeningPurchaseBillsTotal :one
SELECT COALESCE(sum(total), 0.00)::text AS total
FROM partners.purchase_bills
WHERE company_id = $1 AND is_opening = true AND status = 'posted';
