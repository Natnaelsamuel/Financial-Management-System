BEGIN;

CREATE TABLE audit.audit_logs (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    company_id uuid REFERENCES company.companies(id),
    occurred_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    actor_user_id uuid REFERENCES auth.users(id),
    actor_email text NOT NULL DEFAULT '',
    actor_role text NOT NULL DEFAULT '',
    actor_is_platform boolean NOT NULL DEFAULT false,
    action text NOT NULL,
    entity_type text NOT NULL,
    entity_id uuid,
    before jsonb,
    after jsonb,
    ip inet,
    user_agent text NOT NULL DEFAULT '',
    request_id text NOT NULL DEFAULT ''
);

SELECT public.enable_company_rls('audit.audit_logs');

-- Account events can be recorded before a company scope exists.
CREATE POLICY global_audit_insert ON audit.audit_logs FOR INSERT TO fin_app
    WITH CHECK (company_id IS NULL);

CREATE INDEX audit_company_time_idx ON audit.audit_logs (company_id, occurred_at DESC, id DESC);
CREATE INDEX audit_company_actor_time_idx ON audit.audit_logs (company_id, actor_user_id, occurred_at DESC, id DESC);

REVOKE ALL ON audit.audit_logs FROM PUBLIC;
REVOKE UPDATE, DELETE, TRUNCATE ON audit.audit_logs FROM fin_app;
GRANT SELECT, INSERT ON audit.audit_logs TO fin_app;

CREATE FUNCTION audit.reject_log_mutation()
RETURNS trigger
LANGUAGE plpgsql SET search_path = pg_catalog AS $$
BEGIN
    RAISE EXCEPTION 'audit logs are append-only' USING ERRCODE = '55000';
END;
$$;

CREATE TRIGGER audit_logs_append_only
    BEFORE UPDATE OR DELETE OR TRUNCATE ON audit.audit_logs
    FOR EACH STATEMENT EXECUTE FUNCTION audit.reject_log_mutation();

COMMIT;
