BEGIN;

ALTER TABLE company.companies ADD COLUMN status_before_suspension text
    CHECK (status_before_suspension IN ('trial', 'active'));
CREATE INDEX companies_status_created_at_idx ON company.companies (status, created_at, id);
CREATE INDEX audit_platform_time_idx ON audit.audit_logs (occurred_at DESC, id DESC);

-- An ordinary company transaction cannot use the platform policies, even for staff.
CREATE FUNCTION auth.has_platform_access() RETURNS boolean
LANGUAGE sql STABLE SET search_path = pg_catalog AS $$
    SELECT current_setting('app.platform_access', true) = 'true'
        AND NULLIF(current_setting('app.company_id', true), '') IS NULL
        AND EXISTS (
            SELECT FROM auth.users
            WHERE id = NULLIF(current_setting('app.user_id', true), '')::uuid
              AND is_platform_admin AND is_active AND email_verified_at IS NOT NULL
        );
$$;
REVOKE ALL ON FUNCTION auth.has_platform_access() FROM PUBLIC;
GRANT EXECUTE ON FUNCTION auth.has_platform_access() TO fin_app;

CREATE POLICY platform_company_read ON company.companies FOR SELECT TO fin_app, fin_owner
    USING ((SELECT auth.has_platform_access()));
CREATE POLICY platform_membership_read ON company.memberships FOR SELECT TO fin_app
    USING ((SELECT auth.has_platform_access()));
CREATE POLICY platform_audit_read ON audit.audit_logs FOR SELECT TO fin_app
    USING ((SELECT auth.has_platform_access()));

-- Keep lifecycle fields outside fin_app's normal UPDATE grants. The two functions
-- hold the same row lock used by company writes and touch only lifecycle fields.
CREATE POLICY platform_company_update ON company.companies FOR UPDATE TO fin_owner
    USING ((SELECT auth.has_platform_access())) WITH CHECK ((SELECT auth.has_platform_access()));

CREATE FUNCTION company.lock_platform_company(target_id uuid) RETURNS SETOF company.companies
LANGUAGE sql SECURITY DEFINER SET search_path = pg_catalog AS $$
    SELECT c.* FROM company.companies c
    WHERE c.id = target_id AND auth.has_platform_access()
    FOR NO KEY UPDATE;
$$;

CREATE FUNCTION company.set_platform_company_status(target_id uuid, next_status text, reason text)
RETURNS SETOF company.companies
LANGUAGE sql SECURITY DEFINER SET search_path = pg_catalog AS $$
    UPDATE company.companies c
    SET status = next_status,
        status_before_suspension = CASE WHEN next_status = 'suspended' THEN c.status END,
        reviewed_by = CASE WHEN c.status = 'pending_approval' THEN current_setting('app.user_id')::uuid ELSE c.reviewed_by END,
        reviewed_at = CASE WHEN c.status = 'pending_approval' THEN clock_timestamp() ELSE c.reviewed_at END,
        rejection_reason = CASE WHEN next_status = 'rejected' THEN reason ELSE c.rejection_reason END,
        updated_at = clock_timestamp()
    WHERE c.id = target_id AND auth.has_platform_access()
      AND CASE c.status
          WHEN 'pending_approval' THEN next_status IN ('trial', 'active')
              OR (next_status = 'rejected' AND char_length(btrim(reason)) BETWEEN 1 AND 2000)
          WHEN 'trial' THEN next_status = 'suspended'
          WHEN 'active' THEN next_status = 'suspended'
          WHEN 'suspended' THEN next_status = COALESCE(c.status_before_suspension, 'active')
          ELSE false
      END
    RETURNING c.*;
$$;

REVOKE ALL ON FUNCTION company.lock_platform_company(uuid), company.set_platform_company_status(uuid, text, text) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION company.lock_platform_company(uuid), company.set_platform_company_status(uuid, text, text) TO fin_app;

CREATE POLICY platform_company_audit_insert ON audit.audit_logs FOR INSERT TO fin_app
    WITH CHECK ((SELECT auth.has_platform_access()) AND actor_is_platform
                AND actor_user_id = NULLIF(current_setting('app.user_id', true), '')::uuid
                AND entity_type = 'company');

CREATE POLICY platform_provision_audit ON audit.audit_logs FOR INSERT TO fin_owner
    WITH CHECK (company_id IS NULL AND actor_user_id IS NULL AND actor_is_platform
                AND actor_role = 'platform_cli' AND entity_type = 'user'
                AND action IN ('platform_admin_created', 'platform_admin_promoted'));

COMMIT;
