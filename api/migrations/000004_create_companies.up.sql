BEGIN;

CREATE TABLE company.companies (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    name text NOT NULL CHECK (btrim(name) <> ''),
    tin text NOT NULL DEFAULT '',
    address text NOT NULL DEFAULT '',
    contact_phone text NOT NULL DEFAULT '',
    registration_notes text NOT NULL DEFAULT '',
    base_currency text NOT NULL DEFAULT 'ETB' CHECK (base_currency ~ '^[A-Z]{3}$'),
    fiscal_year_start_month integer NOT NULL DEFAULT 1 CHECK (fiscal_year_start_month BETWEEN 1 AND 12),
    calendar_type text NOT NULL DEFAULT 'gregorian' CHECK (calendar_type IN ('gregorian', 'ethiopian')),
    accounting_method text NOT NULL DEFAULT 'accrual' CHECK (accounting_method IN ('accrual', 'cash')),
    language text NOT NULL DEFAULT 'en',
    finance_can_view_all_activity boolean NOT NULL DEFAULT false,
    status text NOT NULL DEFAULT 'pending_approval'
        CHECK (status IN ('pending_approval', 'trial', 'active', 'suspended', 'rejected')),
    reviewed_by uuid REFERENCES auth.users(id),
    reviewed_at timestamptz,
    rejection_reason text,
    plan_id uuid,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE company.memberships (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    company_id uuid NOT NULL REFERENCES company.companies(id),
    user_id uuid NOT NULL REFERENCES auth.users(id),
    role text NOT NULL CHECK (role IN ('admin', 'finance')),
    status text NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'disabled')),
    created_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (company_id, user_id)
);

CREATE INDEX memberships_active_user_idx ON company.memberships (user_id, company_id) WHERE status = 'active';

ALTER TABLE company.companies ENABLE ROW LEVEL SECURITY;
ALTER TABLE company.companies FORCE ROW LEVEL SECURITY;
ALTER TABLE company.memberships ENABLE ROW LEVEL SECURITY;
ALTER TABLE company.memberships FORCE ROW LEVEL SECURITY;

-- The company primary key is the tenant key for the root company record.
CREATE POLICY company_scope ON company.companies TO fin_app
    USING (id = NULLIF(current_setting('app.company_id', true), '')::uuid);
CREATE POLICY membership_scope ON company.memberships TO fin_app
    USING (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid);

-- These policies are for owner-run migrations and the narrow functions below.
CREATE POLICY company_owner ON company.companies TO fin_owner USING (true);
CREATE POLICY membership_owner ON company.memberships TO fin_owner USING (true);

GRANT SELECT ON company.companies, company.memberships TO fin_app;
GRANT UPDATE (
    name, tin, address, contact_phone, registration_notes, base_currency,
    fiscal_year_start_month, calendar_type, accounting_method, language,
    finance_can_view_all_activity, updated_at
) ON company.companies TO fin_app;

CREATE FUNCTION company.register_company(
    company_name text, company_tin text, company_address text, phone text, notes text,
    currency text, fiscal_month integer, calendar text, method text, company_language text,
    finance_activity boolean, approval_required boolean
)
RETURNS SETOF company.companies
LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog AS $$
DECLARE
    actor uuid := NULLIF(current_setting('app.user_id', true), '')::uuid;
    registered company.companies;
BEGIN
    IF actor IS NULL THEN
        RAISE EXCEPTION 'registration requires a user' USING ERRCODE = '42501';
    END IF;

    INSERT INTO company.companies (
        name, tin, address, contact_phone, registration_notes, base_currency,
        fiscal_year_start_month, calendar_type, accounting_method, language,
        finance_can_view_all_activity, status
    ) VALUES (
        company_name, company_tin, company_address, phone, notes, currency,
        fiscal_month, calendar, method, company_language, finance_activity,
        CASE WHEN approval_required THEN 'pending_approval' ELSE 'trial' END
    ) RETURNING * INTO registered;

    INSERT INTO company.memberships (company_id, user_id, role)
    VALUES (registered.id, actor, 'admin');

    RETURN NEXT registered;
END;
$$;

CREATE FUNCTION company.my_companies(page_limit integer, page_offset bigint)
RETURNS TABLE (id uuid, name text, status text, role text)
LANGUAGE sql STABLE SECURITY DEFINER SET search_path = pg_catalog AS $$
    SELECT c.id, c.name, c.status, m.role
    FROM company.memberships m
    JOIN company.companies c ON c.id = m.company_id
    WHERE m.user_id = NULLIF(current_setting('app.user_id', true), '')::uuid
      AND m.status = 'active'
    ORDER BY c.created_at, c.id
    LIMIT LEAST(page_limit, 100) OFFSET page_offset;
$$;

CREATE FUNCTION company.my_company_role(requested_company uuid)
RETURNS text
LANGUAGE sql STABLE SECURITY DEFINER SET search_path = pg_catalog AS $$
    SELECT m.role
    FROM company.memberships m
    WHERE m.user_id = NULLIF(current_setting('app.user_id', true), '')::uuid
      AND m.company_id = requested_company AND m.status = 'active';
$$;

REVOKE ALL ON FUNCTION company.register_company(text, text, text, text, text, text, integer, text, text, text, boolean, boolean) FROM PUBLIC;
REVOKE ALL ON FUNCTION company.my_companies(integer, bigint), company.my_company_role(uuid) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION company.register_company(text, text, text, text, text, text, integer, text, text, text, boolean, boolean) TO fin_app;
GRANT EXECUTE ON FUNCTION company.my_companies(integer, bigint), company.my_company_role(uuid) TO fin_app;

ALTER TABLE auth.refresh_tokens ADD COLUMN active_company_id uuid;

COMMIT;
