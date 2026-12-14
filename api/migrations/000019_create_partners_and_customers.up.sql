BEGIN;

CREATE SCHEMA partners AUTHORIZATION fin_owner;
GRANT USAGE ON SCHEMA partners TO fin_app;

CREATE TABLE partners.customers (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    company_id uuid NOT NULL REFERENCES company.companies(id),
    code text NOT NULL CHECK (length(btrim(code)) BETWEEN 1 AND 32),
    name text NOT NULL CHECK (length(btrim(name)) BETWEEN 1 AND 200),
    tin text NOT NULL DEFAULT '' CHECK (length(tin) <= 64),
    vat_registration_number text NOT NULL DEFAULT '' CHECK (length(vat_registration_number) <= 64),
    contact_name text NOT NULL DEFAULT '' CHECK (length(contact_name) <= 200),
    phone text NOT NULL DEFAULT '' CHECK (length(phone) <= 64),
    email text NOT NULL DEFAULT '' CHECK (length(email) <= 254),
    address text NOT NULL DEFAULT '' CHECK (length(address) <= 500),
    payment_terms_days integer NOT NULL DEFAULT 0 CHECK (payment_terms_days >= 0),
    credit_limit numeric(18,2) CHECK (credit_limit IS NULL OR (credit_limit >= 0 AND credit_limit <> 'NaN'::numeric)),
    is_withholding_agent boolean NOT NULL DEFAULT false,
    is_active boolean NOT NULL DEFAULT true,
    notes text NOT NULL DEFAULT '' CHECK (length(notes) <= 2000),
    created_by uuid NOT NULL REFERENCES auth.users(id),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (company_id, id),
    CONSTRAINT customers_company_code_key UNIQUE (company_id, code)
);

CREATE INDEX customers_company_active_code_idx ON partners.customers (company_id, is_active, code);
SELECT public.enable_company_rls('partners.customers');

GRANT SELECT ON partners.customers TO fin_app;
GRANT INSERT (
    company_id, code, name, tin, vat_registration_number, contact_name, phone, email, address,
    payment_terms_days, credit_limit, is_withholding_agent, is_active, notes, created_by
) ON partners.customers TO fin_app;
GRANT UPDATE (
    name, tin, vat_registration_number, contact_name, phone, email, address,
    payment_terms_days, credit_limit, is_withholding_agent, is_active, notes, updated_at
) ON partners.customers TO fin_app;

COMMIT;
