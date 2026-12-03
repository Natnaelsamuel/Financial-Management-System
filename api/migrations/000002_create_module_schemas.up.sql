BEGIN;

CREATE SCHEMA auth AUTHORIZATION fin_owner;
CREATE SCHEMA company AUTHORIZATION fin_owner;
CREATE SCHEMA accounting AUTHORIZATION fin_owner;
CREATE SCHEMA audit AUTHORIZATION fin_owner;

GRANT USAGE ON SCHEMA auth, company, accounting, audit TO fin_app;

COMMIT;
