# Decisions

## Local database roles

PostgreSQL initializes `fin_owner` and `fin_app` with separate credentials before golang-migrate connects. Role creation requires bootstrap privileges. Numbered migrations run as `fin_owner`, which owns the module schemas. The API connects as `fin_app` with schema `USAGE`. Future migrations grant the specific table privileges each module needs.

## Forward-only migrations

Use numbered `*.up.sql` files under `api/migrations/`. Apply pending migrations locally with `make migrate`. Apply corrections through a new migration.

## Transaction scope

Pass request IDs through `platform/db.Pool.WithTx`. PostgreSQL may return an empty string for a previously set custom variable after the transaction ends. Access policies that cast these settings to UUID should use `NULLIF(current_setting('app.company_id', true), '')::uuid` and the equivalent expression for `app.user_id`.

## Company discovery and row-level security

The root company row uses its primary key as the tenant key. Membership rows use `company_id`. RLS lets the API read the scoped company or discover companies through the authenticated user's memberships. Company writes require a company scope. Registration generates the company ID server-side and uses it as scope for the company and its initial membership in one transaction. A selected company enters request scope through a signed access token.

Call `SELECT public.enable_company_rls('schema.table');` in the migration that creates a company-owned table. The helper enables and forces RLS and creates a company-scoped policy for reads and writes.

## Frontend lint compatibility

Pin ESLint 9 while Next.js's React, import, and JSX accessibility plugins declare peer support through that major version.

## Audit scope

The audit table stores both company history and global account events. Company entries use the transaction's tenant scope and forced RLS. Auth events, including session switches, retain their account-level history with a null company ID. The company audit endpoint reads the company selected in the access token.

## Platform administration

Platform transactions use the verified user's ID and a transaction-local platform flag. Their RLS policies check the user's active, verified platform-admin record and require an empty tenant scope. They allow cross-company reads of company metadata, membership counts, and audit history. Guarded company functions lock and update status fields while the API role retains its existing column-level update privileges.

The create-platform-admin CLI connects separately as `fin_owner`. Its audit rows identify the source as `platform_cli` and record the affected user's ID. HTTP platform actions record the authenticated staff user as the actor.
