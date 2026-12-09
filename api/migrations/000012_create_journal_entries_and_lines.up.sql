BEGIN;

ALTER TABLE accounting.accounts ADD UNIQUE (company_id, id);

CREATE TABLE accounting.journal_entries (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    company_id uuid NOT NULL REFERENCES company.companies(id),
    entry_number text,
    number_seq bigint CHECK (number_seq > 0),
    entry_date date NOT NULL CHECK (isfinite(entry_date)),
    fiscal_period_id uuid,
    description text NOT NULL DEFAULT '',
    source_type text NOT NULL DEFAULT 'manual' CHECK (source_type IN ('manual', 'opening_balance', 'reversal')),
    source_id uuid,
    status text NOT NULL DEFAULT 'draft',
    version integer NOT NULL DEFAULT 1 CHECK (version > 0),
    reverses_entry_id uuid,
    reversed_by_entry_id uuid,
    created_by uuid NOT NULL REFERENCES auth.users(id),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_by uuid NOT NULL REFERENCES auth.users(id),
    updated_at timestamptz NOT NULL DEFAULT now(),
    posted_by uuid REFERENCES auth.users(id),
    posted_at timestamptz,
    UNIQUE (company_id, id),
    FOREIGN KEY (company_id, fiscal_period_id) REFERENCES accounting.fiscal_periods (company_id, id),
    FOREIGN KEY (company_id, reverses_entry_id) REFERENCES accounting.journal_entries (company_id, id),
    FOREIGN KEY (company_id, reversed_by_entry_id) REFERENCES accounting.journal_entries (company_id, id),
    CHECK (
        (status = 'draft' AND entry_number IS NULL AND number_seq IS NULL AND fiscal_period_id IS NULL
            AND posted_by IS NULL AND posted_at IS NULL)
        OR (status = 'posted' AND entry_number IS NOT NULL AND number_seq IS NOT NULL AND fiscal_period_id IS NOT NULL
            AND posted_by IS NOT NULL AND posted_at IS NOT NULL)
    )
);

CREATE INDEX journal_entries_company_date_idx ON accounting.journal_entries (company_id, entry_date DESC, id DESC);
CREATE INDEX journal_entries_company_status_idx ON accounting.journal_entries (company_id, status);
SELECT public.enable_company_rls('accounting.journal_entries');

CREATE TABLE accounting.journal_lines (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    company_id uuid NOT NULL,
    entry_id uuid NOT NULL,
    line_number integer NOT NULL CHECK (line_number BETWEEN 1 AND 200),
    account_id uuid NOT NULL,
    debit numeric(18,2) NOT NULL DEFAULT 0,
    credit numeric(18,2) NOT NULL DEFAULT 0,
    memo text NOT NULL DEFAULT '' CHECK (length(memo) <= 500),
    UNIQUE (company_id, id),
    UNIQUE (entry_id, line_number),
    FOREIGN KEY (company_id, entry_id) REFERENCES accounting.journal_entries (company_id, id) ON DELETE CASCADE,
    FOREIGN KEY (company_id, account_id) REFERENCES accounting.accounts (company_id, id),
    CHECK (debit <> 'NaN'::numeric AND credit <> 'NaN'::numeric),
    CHECK ((debit > 0 AND credit = 0) OR (debit = 0 AND credit > 0))
);

CREATE INDEX journal_lines_company_account_idx ON accounting.journal_lines (company_id, account_id);
SELECT public.enable_company_rls('accounting.journal_lines');

GRANT SELECT, DELETE ON accounting.journal_entries, accounting.journal_lines TO fin_app;
GRANT INSERT (company_id, entry_date, description, created_by, updated_by) ON accounting.journal_entries TO fin_app;
GRANT UPDATE (entry_date, description, version, updated_by, updated_at) ON accounting.journal_entries TO fin_app;
GRANT INSERT (company_id, entry_id, line_number, account_id, debit, credit, memo) ON accounting.journal_lines TO fin_app;

COMMIT;
