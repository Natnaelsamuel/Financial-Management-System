BEGIN;

ALTER TABLE accounting.tax_rates ADD COLUMN input_account_id uuid;
ALTER TABLE accounting.tax_rates ADD FOREIGN KEY (company_id, input_account_id) REFERENCES accounting.accounts (company_id, id);
GRANT INSERT (input_account_id) ON accounting.tax_rates TO fin_app;
GRANT UPDATE (input_account_id) ON accounting.tax_rates TO fin_app;

ALTER TABLE accounting.account_mappings DROP CONSTRAINT account_mappings_key_check;
ALTER TABLE accounting.account_mappings ADD CONSTRAINT account_mappings_key_check
    CHECK (key IN ('accounts_receivable', 'withholding_receivable', 'accounts_payable', 'withholding_payable'));

ALTER TABLE accounting.journal_entries DROP CONSTRAINT journal_entries_source_type_check;
ALTER TABLE accounting.journal_entries ADD CONSTRAINT journal_entries_source_type_check
    CHECK (source_type IN (
        'manual', 'opening_balance', 'reversal',
        'sales_invoice', 'receipt', 'credit_note',
        'purchase_bill', 'vendor_payment', 'debit_note', 'refund'
    ));

COMMIT;
