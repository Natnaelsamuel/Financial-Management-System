BEGIN;

CREATE SCHEMA banking;
GRANT USAGE ON SCHEMA banking TO fin_app;

CREATE TABLE banking.bank_accounts (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    company_id uuid NOT NULL REFERENCES company.companies(id),
    name text NOT NULL CHECK (length(btrim(name)) BETWEEN 1 AND 120),
    kind text NOT NULL CHECK (kind IN ('bank', 'cash')),
    account_id uuid NOT NULL,
    bank_name text NOT NULL DEFAULT '' CHECK (length(bank_name) <= 120),
    account_number text NOT NULL DEFAULT '' CHECK (length(account_number) <= 80),
    default_fee_account_id uuid,
    default_interest_account_id uuid,
    import_profile jsonb,
    reconcile_start_date date CHECK (reconcile_start_date IS NULL OR isfinite(reconcile_start_date)),
    reconcile_start_balance numeric(18,2) CHECK (reconcile_start_balance IS NULL OR reconcile_start_balance <> 'NaN'::numeric),
    reconcile_activated_by uuid REFERENCES auth.users(id),
    reconcile_activated_at timestamptz,
    is_active boolean NOT NULL DEFAULT true,
    notes text NOT NULL DEFAULT '' CHECK (length(notes) <= 2000),
    version integer NOT NULL DEFAULT 1 CHECK (version > 0),
    created_by uuid NOT NULL REFERENCES auth.users(id),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (company_id, id),
    UNIQUE (company_id, account_id),
    UNIQUE (company_id, name),
    FOREIGN KEY (company_id, account_id) REFERENCES accounting.accounts (company_id, id),
    FOREIGN KEY (company_id, default_fee_account_id) REFERENCES accounting.accounts (company_id, id),
    FOREIGN KEY (company_id, default_interest_account_id) REFERENCES accounting.accounts (company_id, id),
    CHECK (
        kind = 'bank'
        OR (
            import_profile IS NULL
            AND reconcile_start_date IS NULL
            AND reconcile_start_balance IS NULL
            AND reconcile_activated_by IS NULL
            AND reconcile_activated_at IS NULL
        )
    )
);

CREATE INDEX bank_accounts_company_kind_active_idx
    ON banking.bank_accounts (company_id, kind, is_active, name);

SELECT public.enable_company_rls('banking.bank_accounts');

GRANT SELECT ON banking.bank_accounts TO fin_app;
GRANT INSERT (
    company_id, name, kind, account_id, bank_name, account_number,
    default_fee_account_id, default_interest_account_id, is_active, notes, created_by
) ON banking.bank_accounts TO fin_app;
GRANT UPDATE (
    name, bank_name, account_number, default_fee_account_id, default_interest_account_id,
    is_active, notes, version, updated_at
) ON banking.bank_accounts TO fin_app;

COMMIT;
