# Decisions

## Local database roles

The PostgreSQL container initializes `fin_owner` and `fin_app` with separate credentials. The migration service connects as `fin_owner` and finishes before the API starts. The API connects as `fin_app`. This initializes the role boundary before tenant tables are added.

## Forward-only migrations

Use numbered `*.up.sql` files under `api/migrations/`. Apply pending migrations locally with `make migrate`. Apply corrections through a new migration.

## Frontend lint compatibility

Pin ESLint 9 while Next.js's React, import, and JSX accessibility plugins declare peer support through that major version.
