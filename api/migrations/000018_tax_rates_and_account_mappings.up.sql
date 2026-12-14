BEGIN;

CREATE TABLE accounting.tax_rates (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    company_id uuid NOT NULL REFERENCES company.companies(id),
    name text NOT NULL CHECK (length(btrim(name)) BETWEEN 1 AND 200),
    rate numeric(7,4) NOT NULL CHECK (rate >= 0 AND rate <= 100 AND rate <> 'NaN'::numeric),
    kind text NOT NULL CHECK (kind IN ('vat', 'withholding')),
    applies_to text NOT NULL CHECK (applies_to IN ('sales', 'purchases', 'both')),
    account_id uuid,
    is_active boolean NOT NULL DEFAULT true,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (company_id, id),
    CONSTRAINT tax_rates_company_name_key UNIQUE (company_id, name),
    FOREIGN KEY (company_id, account_id) REFERENCES accounting.accounts (company_id, id)
);

CREATE INDEX tax_rates_company_kind_idx ON accounting.tax_rates (company_id, kind, is_active);
SELECT public.enable_company_rls('accounting.tax_rates');

GRANT SELECT ON accounting.tax_rates TO fin_app;
GRANT INSERT (company_id, name, rate, kind, applies_to, account_id, is_active) ON accounting.tax_rates TO fin_app;
GRANT UPDATE (name, rate, kind, applies_to, account_id, is_active, updated_at) ON accounting.tax_rates TO fin_app;

CREATE TABLE accounting.account_mappings (
    company_id uuid NOT NULL REFERENCES company.companies(id),
    key text NOT NULL CHECK (key IN ('accounts_receivable', 'withholding_receivable')),
    account_id uuid NOT NULL,
    PRIMARY KEY (company_id, key),
    FOREIGN KEY (company_id, account_id) REFERENCES accounting.accounts (company_id, id)
);

SELECT public.enable_company_rls('accounting.account_mappings');
GRANT SELECT, INSERT, UPDATE ON accounting.account_mappings TO fin_app;

ALTER TABLE accounting.journal_lines ADD COLUMN partner_id uuid;
GRANT INSERT (partner_id) ON accounting.journal_lines TO fin_app;

ALTER TABLE accounting.journal_entries DROP CONSTRAINT journal_entries_source_type_check;
ALTER TABLE accounting.journal_entries ADD CONSTRAINT journal_entries_source_type_check
    CHECK (source_type IN ('manual', 'opening_balance', 'reversal', 'sales_invoice', 'receipt', 'credit_note'));

COMMIT;
