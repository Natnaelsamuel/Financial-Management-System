BEGIN;

CREATE EXTENSION IF NOT EXISTS btree_gist WITH SCHEMA public;

CREATE TABLE accounting.fiscal_years (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    company_id uuid NOT NULL REFERENCES company.companies(id),
    name text NOT NULL CHECK (length(btrim(name)) BETWEEN 1 AND 200),
    start_date date NOT NULL,
    end_date date NOT NULL,
    status text NOT NULL DEFAULT 'open',
    closed_by uuid REFERENCES auth.users(id),
    closed_at timestamptz,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (company_id, id),
    CHECK (start_date <= end_date AND end_date < start_date + interval '13 months'),
    CHECK (
        (status = 'open' AND closed_by IS NULL AND closed_at IS NULL)
        OR (status = 'closed' AND closed_by IS NOT NULL AND closed_at IS NOT NULL)
    ),
    CONSTRAINT fiscal_years_no_overlap EXCLUDE USING gist (
        company_id WITH =,
        daterange(start_date, end_date, '[]') WITH &&
    )
);

CREATE INDEX fiscal_years_company_start_date_idx ON accounting.fiscal_years (company_id, start_date);
SELECT public.enable_company_rls('accounting.fiscal_years');

CREATE TABLE accounting.fiscal_periods (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    company_id uuid NOT NULL,
    fiscal_year_id uuid NOT NULL,
    number integer NOT NULL CHECK (number > 0),
    name text NOT NULL CHECK (length(btrim(name)) BETWEEN 1 AND 200),
    start_date date NOT NULL,
    end_date date NOT NULL,
    status text NOT NULL DEFAULT 'open',
    closed_by uuid REFERENCES auth.users(id),
    closed_at timestamptz,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (company_id, id),
    UNIQUE (fiscal_year_id, number),
    FOREIGN KEY (company_id, fiscal_year_id) REFERENCES accounting.fiscal_years (company_id, id),
    CHECK (start_date <= end_date),
    CHECK (
        (status = 'open' AND closed_by IS NULL AND closed_at IS NULL)
        OR (status = 'closed' AND closed_by IS NOT NULL AND closed_at IS NOT NULL)
    ),
    CONSTRAINT fiscal_periods_no_overlap EXCLUDE USING gist (
        company_id WITH =,
        daterange(start_date, end_date, '[]') WITH &&
    )
);

SELECT public.enable_company_rls('accounting.fiscal_periods');

GRANT SELECT ON accounting.fiscal_years, accounting.fiscal_periods TO fin_app;
GRANT INSERT (company_id, name, start_date, end_date) ON accounting.fiscal_years TO fin_app;
GRANT INSERT (company_id, fiscal_year_id, number, name, start_date, end_date) ON accounting.fiscal_periods TO fin_app;

COMMIT;
