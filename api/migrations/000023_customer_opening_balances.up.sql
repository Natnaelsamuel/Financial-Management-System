BEGIN;

ALTER TABLE partners.sales_invoices DROP CONSTRAINT sales_invoices_check1;
ALTER TABLE partners.sales_invoices ADD CONSTRAINT sales_invoices_check1 CHECK (
    (status = 'draft' AND invoice_number IS NULL AND number_seq IS NULL AND journal_entry_id IS NULL
        AND posted_by IS NULL AND posted_at IS NULL AND voided_by IS NULL AND voided_at IS NULL AND void_entry_id IS NULL)
    OR (status = 'posted' AND is_opening = false AND invoice_number IS NOT NULL AND number_seq IS NOT NULL AND journal_entry_id IS NOT NULL
        AND posted_by IS NOT NULL AND posted_at IS NOT NULL AND voided_by IS NULL AND voided_at IS NULL AND void_entry_id IS NULL)
    OR (status = 'posted' AND is_opening = true AND invoice_number IS NOT NULL AND number_seq IS NOT NULL AND journal_entry_id IS NULL
        AND posted_by IS NOT NULL AND posted_at IS NOT NULL AND voided_by IS NULL AND voided_at IS NULL AND void_entry_id IS NULL)
    OR (status = 'void' AND is_opening = false AND invoice_number IS NOT NULL AND number_seq IS NOT NULL AND journal_entry_id IS NOT NULL
        AND posted_by IS NOT NULL AND posted_at IS NOT NULL AND voided_by IS NOT NULL AND voided_at IS NOT NULL
        AND void_reason IS NOT NULL AND void_entry_id IS NOT NULL)
);

CREATE UNIQUE INDEX sales_invoices_opening_external_key
    ON partners.sales_invoices (company_id, customer_id, external_number)
    WHERE is_opening = true AND external_number IS NOT NULL;

GRANT INSERT (is_opening, external_number, status, invoice_number, number_seq, posted_by, posted_at)
    ON partners.sales_invoices TO fin_app;

COMMIT;
