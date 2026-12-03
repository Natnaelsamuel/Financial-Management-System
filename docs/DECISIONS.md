# Decisions

## Local database roles

PostgreSQL initializes `fin_owner` and `fin_app` with separate credentials before golang-migrate connects. Role creation requires bootstrap privileges. Numbered migrations run as `fin_owner`, which owns the module schemas. The API connects as `fin_app` with schema `USAGE`. Future migrations grant the specific table privileges each module needs.

## Forward-only migrations

Use numbered `*.up.sql` files under `api/migrations/`. Apply pending migrations locally with `make migrate`. Apply corrections through a new migration.

## Transaction scope

Pass request IDs through `platform/db.Pool.WithTx`. PostgreSQL may return an empty string for a previously set custom variable after the transaction ends. Access policies that cast these settings to UUID should use `NULLIF(current_setting('app.company_id', true), '')::uuid` and the equivalent expression for `app.user_id`.

## Company discovery and row-level security

The root company row uses its primary key as the tenant key. Membership rows use `company_id`. Both tables enforce forced row-level security for ordinary API queries. Company registration, membership listing, and scope selection use owner-run functions constrained to the authenticated user. A selected company enters request scope through a signed access token.

## Frontend lint compatibility

Pin ESLint 9 while Next.js's React, import, and JSX accessibility plugins declare peer support through that major version.
