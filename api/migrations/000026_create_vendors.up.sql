BEGIN;

CREATE TABLE partners.vendors (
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
    bank_name text NOT NULL DEFAULT '' CHECK (length(bank_name) <= 200),
    bank_account_number text NOT NULL DEFAULT '' CHECK (length(bank_account_number) <= 100),
    payment_terms_days integer NOT NULL DEFAULT 0 CHECK (payment_terms_days >= 0),
    default_withholding_rate_id uuid,
    is_active boolean NOT NULL DEFAULT true,
    notes text NOT NULL DEFAULT '' CHECK (length(notes) <= 2000),
    created_by uuid NOT NULL REFERENCES auth.users(id),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (company_id, id),
    CONSTRAINT vendors_company_code_key UNIQUE (company_id, code),
    FOREIGN KEY (company_id, default_withholding_rate_id) REFERENCES accounting.tax_rates (company_id, id)
);

CREATE INDEX vendors_company_active_code_idx ON partners.vendors (company_id, is_active, code);
SELECT public.enable_company_rls('partners.vendors');

GRANT SELECT ON partners.vendors TO fin_app;
GRANT INSERT (
    company_id, code, name, tin, vat_registration_number, contact_name, phone, email, address,
    bank_name, bank_account_number, payment_terms_days, default_withholding_rate_id, is_active, notes, created_by
) ON partners.vendors TO fin_app;
GRANT UPDATE (
    name, tin, vat_registration_number, contact_name, phone, email, address,
    bank_name, bank_account_number, payment_terms_days, default_withholding_rate_id, is_active, notes, updated_at
) ON partners.vendors TO fin_app;

COMMIT;
