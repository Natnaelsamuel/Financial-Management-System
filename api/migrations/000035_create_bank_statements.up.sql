BEGIN;

GRANT UPDATE (import_profile) ON banking.bank_accounts TO fin_app;

CREATE TABLE banking.bank_statements (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    company_id uuid NOT NULL REFERENCES company.companies(id),
    bank_account_id uuid NOT NULL,
    period_from date NOT NULL CHECK (isfinite(period_from)),
    period_to date NOT NULL CHECK (isfinite(period_to) AND period_to >= period_from),
    opening_balance numeric(18,2) CHECK (opening_balance IS NULL OR opening_balance <> 'NaN'::numeric),
    closing_balance numeric(18,2) CHECK (closing_balance IS NULL OR closing_balance <> 'NaN'::numeric),
    file_name text NOT NULL CHECK (length(btrim(file_name)) BETWEEN 1 AND 255),
    file_hash text NOT NULL CHECK (length(file_hash) = 64),
    line_count integer NOT NULL CHECK (line_count >= 0),
    imported_by uuid NOT NULL REFERENCES auth.users(id),
    imported_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (company_id, id),
    UNIQUE (company_id, bank_account_id, file_hash),
    FOREIGN KEY (company_id, bank_account_id) REFERENCES banking.bank_accounts (company_id, id)
);

CREATE INDEX bank_statements_company_account_period_idx
    ON banking.bank_statements (company_id, bank_account_id, period_to DESC, id DESC);

SELECT public.enable_company_rls('banking.bank_statements');

CREATE TABLE banking.bank_statement_lines (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    company_id uuid NOT NULL REFERENCES company.companies(id),
    statement_id uuid NOT NULL,
    bank_account_id uuid NOT NULL,
    line_number integer NOT NULL CHECK (line_number >= 1),
    txn_date date NOT NULL CHECK (isfinite(txn_date)),
    description text NOT NULL DEFAULT '' CHECK (length(description) <= 500),
    reference text NOT NULL DEFAULT '' CHECK (length(reference) <= 120),
    amount numeric(18,2) NOT NULL CHECK (amount <> 'NaN'::numeric),
    balance_after numeric(18,2) CHECK (balance_after IS NULL OR balance_after <> 'NaN'::numeric),
    line_hash text NOT NULL CHECK (length(line_hash) = 64),
    status text NOT NULL DEFAULT 'unmatched' CHECK (status IN ('unmatched', 'matched', 'ignored')),
    UNIQUE (company_id, id),
    UNIQUE (company_id, statement_id, line_number),
    UNIQUE (company_id, bank_account_id, line_hash),
    FOREIGN KEY (company_id, statement_id) REFERENCES banking.bank_statements (company_id, id) ON DELETE CASCADE,
    FOREIGN KEY (company_id, bank_account_id) REFERENCES banking.bank_accounts (company_id, id)
);

CREATE INDEX bank_statement_lines_company_stmt_idx
    ON banking.bank_statement_lines (company_id, statement_id, line_number);
CREATE INDEX bank_statement_lines_company_account_date_idx
    ON banking.bank_statement_lines (company_id, bank_account_id, txn_date, id);

SELECT public.enable_company_rls('banking.bank_statement_lines');

GRANT SELECT, DELETE ON banking.bank_statements, banking.bank_statement_lines TO fin_app;
GRANT INSERT (
    company_id, bank_account_id, period_from, period_to, opening_balance, closing_balance,
    file_name, file_hash, line_count, imported_by
) ON banking.bank_statements TO fin_app;
GRANT INSERT (
    company_id, statement_id, bank_account_id, line_number, txn_date,
    description, reference, amount, balance_after, line_hash, status
) ON banking.bank_statement_lines TO fin_app;
GRANT UPDATE (status) ON banking.bank_statement_lines TO fin_app;

COMMIT;
