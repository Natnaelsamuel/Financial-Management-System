BEGIN;

CREATE TABLE accounting.accounts (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    company_id uuid NOT NULL REFERENCES company.companies(id),
    code text COLLATE "C" NOT NULL CHECK (code ~ '^[A-Za-z0-9]{1,20}$'),
    name text NOT NULL CHECK (length(btrim(name)) BETWEEN 1 AND 200),
    type text NOT NULL CHECK (type IN ('asset', 'liability', 'equity', 'revenue', 'expense')),
    subtype text CHECK (subtype ~ '^[a-z][a-z0-9_]{0,63}$'),
    parent_id uuid CHECK (parent_id <> id),
    normal_balance text GENERATED ALWAYS AS (
        CASE WHEN type IN ('asset', 'expense') THEN 'debit' ELSE 'credit' END
    ) STORED NOT NULL,
    is_postable boolean NOT NULL DEFAULT true,
    is_active boolean NOT NULL DEFAULT true,
    is_system boolean NOT NULL DEFAULT false,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT accounts_company_code_key UNIQUE (company_id, code),
    UNIQUE (company_id, id, type),
    FOREIGN KEY (company_id, parent_id, type) REFERENCES accounting.accounts (company_id, id, type)
);

CREATE INDEX accounts_company_parent_idx ON accounting.accounts (company_id, parent_id, code);
SELECT public.enable_company_rls('accounting.accounts');

GRANT SELECT, DELETE ON accounting.accounts TO fin_app;
GRANT INSERT (company_id, code, name, type, subtype, parent_id, is_postable) ON accounting.accounts TO fin_app;
GRANT UPDATE (code, name, type, subtype, parent_id, is_postable, is_active, updated_at) ON accounting.accounts TO fin_app;

COMMIT;
