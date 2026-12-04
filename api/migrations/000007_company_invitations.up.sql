BEGIN;

CREATE TABLE company.invitations (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    company_id uuid NOT NULL REFERENCES company.companies(id),
    email public.citext NOT NULL,
    role text NOT NULL CHECK (role IN ('admin', 'finance')),
    token_hash bytea NOT NULL UNIQUE CHECK (octet_length(token_hash) = 32),
    invited_by uuid NOT NULL REFERENCES auth.users(id),
    expires_at timestamptz NOT NULL DEFAULT (clock_timestamp() + interval '168 hours'),
    accepted_at timestamptz,
    revoked_at timestamptz,
    CHECK (accepted_at IS NULL OR revoked_at IS NULL)
);

SELECT public.enable_company_rls('company.invitations');
CREATE INDEX invitations_company_id_idx ON company.invitations (company_id);
GRANT SELECT, INSERT ON company.invitations TO fin_app;
GRANT UPDATE (accepted_at, revoked_at) ON company.invitations TO fin_app;

-- Acceptance is limited to one invitation digest and never sets tenant scope.
CREATE POLICY invitation_recipient_read ON company.invitations FOR SELECT TO fin_app
    USING (token_hash = decode(NULLIF(current_setting('app.invitation_hash', true), ''), 'hex'));

CREATE POLICY invitation_recipient_accept ON company.invitations FOR UPDATE TO fin_app
    USING (token_hash = decode(NULLIF(current_setting('app.invitation_hash', true), ''), 'hex')
           AND accepted_at IS NULL AND revoked_at IS NULL AND expires_at > clock_timestamp())
    WITH CHECK (token_hash = decode(NULLIF(current_setting('app.invitation_hash', true), ''), 'hex')
                AND accepted_at IS NOT NULL AND revoked_at IS NULL
                AND EXISTS (SELECT FROM auth.users u
                            WHERE u.id = NULLIF(current_setting('app.user_id', true), '')::uuid
                              AND u.email = invitations.email AND u.is_active AND u.email_verified_at IS NOT NULL));

CREATE POLICY company_invitation_read ON company.companies FOR SELECT TO fin_app
    USING (EXISTS (SELECT FROM company.invitations i
                   WHERE i.company_id = companies.id
                     AND i.token_hash = decode(NULLIF(current_setting('app.invitation_hash', true), ''), 'hex')
                     AND i.accepted_at IS NULL AND i.revoked_at IS NULL AND i.expires_at > clock_timestamp()));

CREATE POLICY membership_invitation_insert ON company.memberships FOR INSERT TO fin_app
    WITH CHECK (user_id = NULLIF(current_setting('app.user_id', true), '')::uuid
                AND status = 'active'
                AND EXISTS (SELECT FROM company.invitations i JOIN auth.users u ON u.email = i.email
                            WHERE i.company_id = memberships.company_id AND i.role = memberships.role
                              AND u.id = memberships.user_id AND u.is_active AND u.email_verified_at IS NOT NULL
                              AND i.token_hash = decode(NULLIF(current_setting('app.invitation_hash', true), ''), 'hex')
                              AND i.accepted_at IS NULL AND i.revoked_at IS NULL AND i.expires_at > clock_timestamp()));

CREATE POLICY audit_invitation_acceptance ON audit.audit_logs FOR INSERT TO fin_app
    WITH CHECK (action = 'invitation_accepted' AND entity_type = 'invitation'
                AND actor_user_id = NULLIF(current_setting('app.user_id', true), '')::uuid
                AND EXISTS (SELECT FROM company.invitations i
                            JOIN company.memberships m ON m.company_id = i.company_id AND m.role = i.role
                            WHERE i.id = audit_logs.entity_id AND i.company_id = audit_logs.company_id
                              AND m.user_id = audit_logs.actor_user_id AND m.status = 'active'
                              AND i.token_hash = decode(NULLIF(current_setting('app.invitation_hash', true), ''), 'hex')
                              AND i.accepted_at >= transaction_timestamp() AND i.revoked_at IS NULL));

ALTER TABLE company.companies ADD COLUMN accounting_setup_fields integer NOT NULL DEFAULT 0
    CHECK (accounting_setup_fields BETWEEN 0 AND 15);
GRANT UPDATE (accounting_setup_fields) ON company.companies TO fin_app;

COMMIT;
