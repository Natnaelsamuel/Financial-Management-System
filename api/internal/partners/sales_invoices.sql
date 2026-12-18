-- name: LockCustomer :one
SELECT id, company_id, code, name, tin, vat_registration_number, contact_name, phone, email, address,
       payment_terms_days, credit_limit::text AS credit_limit, is_withholding_agent, is_active, notes,
       created_by, created_at, updated_at
FROM partners.customers
WHERE company_id = $1 AND id = $2
FOR UPDATE;

-- name: ListSalesInvoices :many
SELECT i.id, i.company_id, i.customer_id, i.invoice_number, i.number_seq, i.invoice_date, i.due_date,
       i.status, i.reference, i.notes, i.subtotal::text AS subtotal, i.vat_total::text AS vat_total,
       i.total::text AS total, i.journal_entry_id, i.is_opening, i.external_number, i.version,
       i.created_by, i.created_at, i.updated_at, i.posted_by, i.posted_at,
       i.voided_by, i.voided_at, i.void_reason, i.void_entry_id,
       COALESCE((
           SELECT sum(a.amount) FROM partners.allocations a
           WHERE a.company_id = i.company_id AND a.invoice_id = i.id AND a.status = 'active'
       ), 0.00)::text AS amount_allocated
FROM partners.sales_invoices i
JOIN partners.customers c ON c.company_id = i.company_id AND c.id = i.customer_id
WHERE i.company_id = sqlc.arg(company_id)
  AND (sqlc.arg(status)::text = '' OR i.status = sqlc.arg(status))
  AND (sqlc.narg(customer_id)::uuid IS NULL OR i.customer_id = sqlc.narg(customer_id))
  AND (sqlc.narg(from_date)::date IS NULL OR i.invoice_date >= sqlc.narg(from_date))
  AND (sqlc.narg(to_date)::date IS NULL OR i.invoice_date <= sqlc.narg(to_date))
  AND (sqlc.narg(overdue)::boolean IS NULL OR (
      sqlc.narg(overdue)::boolean = true AND i.status = 'posted' AND i.due_date < sqlc.arg(today)::date
  ))
  AND (sqlc.arg(search_text)::text = ''
       OR strpos(lower(COALESCE(i.invoice_number, '')), lower(sqlc.arg(search_text))) > 0
       OR strpos(lower(i.reference), lower(sqlc.arg(search_text))) > 0
       OR strpos(lower(c.name), lower(sqlc.arg(search_text))) > 0)
ORDER BY i.invoice_date DESC, i.id DESC
LIMIT sqlc.arg(page_size)::integer OFFSET sqlc.arg(page_offset)::bigint;

-- name: GetSalesInvoice :one
SELECT id, company_id, customer_id, invoice_number, number_seq, invoice_date, due_date,
       status, reference, notes, subtotal::text AS subtotal, vat_total::text AS vat_total,
       total::text AS total, journal_entry_id, is_opening, external_number, version,
       created_by, created_at, updated_at, posted_by, posted_at,
       voided_by, voided_at, void_reason, void_entry_id,
       COALESCE((
           SELECT sum(a.amount) FROM partners.allocations a
           WHERE a.company_id = sales_invoices.company_id AND a.invoice_id = sales_invoices.id AND a.status = 'active'
       ), 0.00)::text AS amount_allocated
FROM partners.sales_invoices
WHERE company_id = $1 AND id = $2;

-- name: LockSalesInvoice :one
SELECT id, company_id, customer_id, invoice_number, number_seq, invoice_date, due_date,
       status, reference, notes, subtotal::text AS subtotal, vat_total::text AS vat_total,
       total::text AS total, journal_entry_id, is_opening, external_number, version,
       created_by, created_at, updated_at, posted_by, posted_at,
       voided_by, voided_at, void_reason, void_entry_id,
       COALESCE((
           SELECT sum(a.amount) FROM partners.allocations a
           WHERE a.company_id = sales_invoices.company_id AND a.invoice_id = sales_invoices.id AND a.status = 'active'
       ), 0.00)::text AS amount_allocated
FROM partners.sales_invoices
WHERE company_id = $1 AND id = $2
FOR UPDATE;

-- name: ListSalesInvoiceLines :many
SELECT id, company_id, invoice_id, line_number, description,
       quantity::text AS quantity, unit_price::text AS unit_price, line_net::text AS line_net,
       account_id, tax_rate_id, vat_amount::text AS vat_amount, line_total::text AS line_total
FROM partners.sales_invoice_lines
WHERE company_id = $1 AND invoice_id = $2
ORDER BY line_number;

-- name: CreateSalesInvoiceDraft :one
INSERT INTO partners.sales_invoices (
    company_id, customer_id, invoice_date, due_date, reference, notes, subtotal, vat_total, total, created_by
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
RETURNING id, company_id, customer_id, invoice_number, number_seq, invoice_date, due_date,
          status, reference, notes, subtotal::text AS subtotal, vat_total::text AS vat_total,
          total::text AS total, journal_entry_id, is_opening, external_number, version,
          created_by, created_at, updated_at, posted_by, posted_at,
          voided_by, voided_at, void_reason, void_entry_id;

-- name: UpdateSalesInvoiceDraft :execrows
UPDATE partners.sales_invoices
SET customer_id = $3, invoice_date = $4, due_date = $5, reference = $6, notes = $7,
    subtotal = $8, vat_total = $9, total = $10, version = version + 1, updated_at = now()
WHERE company_id = $1 AND id = $2 AND status = 'draft' AND version = $11;

-- name: DeleteSalesInvoiceDraft :execrows
DELETE FROM partners.sales_invoices
WHERE company_id = $1 AND id = $2 AND status = 'draft';

-- name: DeleteSalesInvoiceLines :exec
DELETE FROM partners.sales_invoice_lines
WHERE company_id = $1 AND invoice_id = $2;

-- name: CreateSalesInvoiceLine :exec
INSERT INTO partners.sales_invoice_lines (
    company_id, invoice_id, line_number, description, quantity, unit_price, line_net, account_id, tax_rate_id, vat_amount, line_total
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11);

-- name: MarkSalesInvoicePosted :execrows
UPDATE partners.sales_invoices
SET status = 'posted', invoice_number = $3, number_seq = $4, subtotal = $5, vat_total = $6, total = $7,
    journal_entry_id = $8, posted_by = $9, posted_at = now(), updated_at = now()
WHERE company_id = $1 AND id = $2 AND status = 'draft';

-- name: MarkSalesInvoiceVoid :execrows
UPDATE partners.sales_invoices
SET status = 'void', voided_by = $3, voided_at = now(), void_reason = $4, void_entry_id = $5, updated_at = now()
WHERE company_id = $1 AND id = $2 AND status = 'posted';

-- name: GetCustomerPostedInvoicesTotal :one
SELECT COALESCE(sum(total), 0.00)::text AS total
FROM partners.sales_invoices
WHERE company_id = $1 AND customer_id = $2 AND status = 'posted';

-- name: HasActiveInvoiceAllocations :one
SELECT EXISTS (
    SELECT FROM partners.allocations
    WHERE company_id = $1 AND invoice_id = $2 AND status = 'active'
);

-- name: LockSalesInvoicesByIDs :many
SELECT id, customer_id, status, total::text AS total
FROM partners.sales_invoices
WHERE company_id = $1 AND id = ANY(sqlc.arg(invoice_ids)::uuid[])
ORDER BY id
FOR UPDATE;

-- name: GetCustomerByCode :one
SELECT id, company_id, code, name, tin, vat_registration_number, contact_name, phone, email, address,
       payment_terms_days, credit_limit::text AS credit_limit, is_withholding_agent, is_active, notes,
       created_by, created_at, updated_at
FROM partners.customers
WHERE company_id = $1 AND code = $2;

-- name: HasOpeningInvoiceExternalNumber :one
SELECT EXISTS (
    SELECT FROM partners.sales_invoices
    WHERE company_id = $1 AND customer_id = $2 AND is_opening = true AND external_number = $3
);

-- name: CreateOpeningSalesInvoice :one
INSERT INTO partners.sales_invoices (
    company_id, customer_id, invoice_number, number_seq, invoice_date, due_date,
    status, is_opening, external_number, subtotal, vat_total, total, created_by, posted_by, posted_at
) VALUES ($1, $2, $3, $4, $5, $6, 'posted', true, $7, $8, 0.00, $8, $9, $9, now())
RETURNING id, company_id, customer_id, invoice_number, number_seq, invoice_date, due_date,
          status, reference, notes, subtotal::text AS subtotal, vat_total::text AS vat_total,
          total::text AS total, journal_entry_id, is_opening, external_number, version,
          created_by, created_at, updated_at, posted_by, posted_at,
          voided_by, voided_at, void_reason, void_entry_id, '0.00'::text AS amount_allocated;

-- name: GetOpeningInvoicesTotal :one
SELECT COALESCE(sum(total), 0.00)::text AS total
FROM partners.sales_invoices
WHERE company_id = $1 AND is_opening = true AND status = 'posted';

-- name: IsTaxRateUsedOnPostedInvoice :one
SELECT (
    EXISTS (
        SELECT FROM partners.sales_invoice_lines l
        JOIN partners.sales_invoices i ON i.company_id = l.company_id AND i.id = l.invoice_id
        WHERE l.company_id = $1 AND l.tax_rate_id = $2 AND i.status IN ('posted', 'void')
    )
    OR EXISTS (
        SELECT FROM partners.credit_note_lines l
        JOIN partners.credit_notes cn ON cn.company_id = l.company_id AND cn.id = l.credit_note_id
        WHERE l.company_id = $1 AND l.tax_rate_id = $2 AND cn.status IN ('posted', 'void')
    )
    OR EXISTS (
        SELECT FROM partners.purchase_bill_lines l
        JOIN partners.purchase_bills b ON b.company_id = l.company_id AND b.id = l.bill_id
        WHERE l.company_id = $1 AND l.tax_rate_id = $2 AND b.status IN ('posted', 'void')
    )
    OR EXISTS (
        SELECT FROM partners.debit_note_lines l
        JOIN partners.debit_notes d ON d.company_id = l.company_id AND d.id = l.debit_note_id
        WHERE l.company_id = $1 AND l.tax_rate_id = $2 AND d.status IN ('posted', 'void')
    )
);
