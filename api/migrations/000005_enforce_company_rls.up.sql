BEGIN;

-- Call this from the migration that creates a company-owned table.
CREATE FUNCTION public.enable_company_rls(tenant_table regclass, tenant_column name DEFAULT 'company_id')
RETURNS void
LANGUAGE plpgsql SET search_path = pg_catalog AS $$
BEGIN
    EXECUTE format('ALTER TABLE %s ENABLE ROW LEVEL SECURITY', tenant_table);
    EXECUTE format('ALTER TABLE %s FORCE ROW LEVEL SECURITY', tenant_table);
    EXECUTE format(
        'CREATE POLICY company_scope ON %s TO fin_app, fin_owner
         USING (%I = NULLIF(current_setting(''app.company_id'', true), '''')::uuid)
         WITH CHECK (%I = NULLIF(current_setting(''app.company_id'', true), '''')::uuid)',
        tenant_table, tenant_column, tenant_column
    );
END;
$$;

REVOKE ALL ON FUNCTION public.enable_company_rls(regclass, name) FROM PUBLIC;

DROP FUNCTION company.register_company(text, text, text, text, text, text, integer, text, text, text, boolean, boolean);
DROP FUNCTION company.my_companies(integer, bigint);
DROP FUNCTION company.my_company_role(uuid);

DROP POLICY company_owner ON company.companies;
DROP POLICY membership_owner ON company.memberships;
DROP POLICY company_scope ON company.companies;
DROP POLICY membership_scope ON company.memberships;

SELECT public.enable_company_rls('company.companies', 'id');
SELECT public.enable_company_rls('company.memberships');

CREATE POLICY membership_user_read ON company.memberships FOR SELECT TO fin_app
    USING (user_id = NULLIF(current_setting('app.user_id', true), '')::uuid);

CREATE POLICY company_member_read ON company.companies FOR SELECT TO fin_app
    USING (EXISTS (
        SELECT FROM company.memberships m
        WHERE m.company_id = companies.id
          AND m.user_id = NULLIF(current_setting('app.user_id', true), '')::uuid
    ));

CREATE POLICY company_registration ON company.companies AS RESTRICTIVE FOR INSERT TO fin_app
    WITH CHECK (status IN ('pending_approval', 'trial'));

-- Company and membership records are deactivated by updating their status.
CREATE POLICY company_no_delete ON company.companies AS RESTRICTIVE FOR DELETE TO fin_app
    USING (false);
CREATE POLICY membership_no_delete ON company.memberships AS RESTRICTIVE FOR DELETE TO fin_app
    USING (false);

GRANT INSERT (
    id, name, tin, address, contact_phone, registration_notes, base_currency,
    fiscal_year_start_month, calendar_type, accounting_method, language,
    finance_can_view_all_activity, status
) ON company.companies TO fin_app;

GRANT INSERT (company_id, user_id, role), UPDATE (role, status) ON company.memberships TO fin_app;
GRANT DELETE ON company.companies, company.memberships TO fin_app;

COMMIT;
