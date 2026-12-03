# Financial Management System

Build a multi-tenant SaaS for financial accounting. Small companies register, receive platform approval, configure their company, and invite their team. Subscriptions will be monthly or yearly, with pricing still open. The Ethiopian pilot is moving from Peachtree (Sage 50). Accountability is the product's main differentiator. Its append-only audit trail records the actor, time, action, and old and new values.

Phase 1 covers tenancy, users and access, company setup, and the chart of accounts. Journal entries, ledger, fiscal periods, invoices, bills, banking, reports, subscription billing, payments, Amharic translation, Ethiopian calendar conversion, mobile apps, SSO, and two-factor login are out of scope. Leave room for SSO and two-factor login. Inventory, payroll, HR, and CRM are outside the product scope.

## Architecture and stack

- `api/` contains one Go module, `cmd/server`, `cmd/create-platform-admin`, `internal/` modules, `migrations/`, and `openapi.yaml`. One Go process uses one PostgreSQL 16 database with one schema per module and the `citext` and `pgcrypto` extensions.
- `platform` owns config, logging, errors, database helpers, middleware, email, and ID generation. `auth` owns users, passwords, tokens, email verification, and resets. `company` owns companies, memberships, invitations, settings, and platform admin operations. `accounting` owns the chart of accounts, templates, import, and export. `audit` owns the audit log. Later modules include `partners`, `banking`, and `reporting`. Keep HTTP handlers thin and put business rules in services and SQL in repositories.
- Access another module through its exported Go interface. Avoid dependency cycles. Auth, company, and accounting may call audit.
- Use latest stable Go, chi, pgx v5, sqlc, golang-migrate, `golang.org/x/crypto/argon2`, golang-jwt, go-playground/validator, slog, and testcontainers-go as features need them.
- `web/` talks only to the Go API. Use Next.js App Router, TypeScript, Tailwind CSS, shadcn/ui, TanStack Query, React Hook Form with Zod, and Playwright. `deploy/` holds Docker Compose. `docs/` holds `PLAN.md` and `DECISIONS.md`.

## Data and access rules

1. Give every company-owned table a `company_id UUID NOT NULL` and forced PostgreSQL RLS. Enable and force RLS in the same migration that creates the table, and cover each table with an isolation test. Derive company scope only from the verified access token.
2. Run migrations as `fin_owner` and the API as `fin_app`. The API role has no table ownership or `BYPASSRLS`.
3. Access tenant data inside transactions opened by `platform/db.WithTx`. Set `app.company_id` and `app.user_id` transaction-locally with `set_config(..., true)`.
4. Record every create, update, deactivate, role change, login, and settings change with `audit.Record(ctx, tx, entry)` in the same transaction. Flag and audit all platform-admin actions.
5. Deactivate business data. Hard deletes are reserved for expired tokens and unused, childless accounts.
6. Enforce roles server-side. Declare required roles on each protected route and test wrong roles for `403`. Cover success, validation, and cross-tenant access for every endpoint where those cases apply.
7. Store Gregorian dates as `DATE` and timestamps in UTC. Ethiopian calendar display belongs in the frontend. Store future monetary values as `NUMERIC(18,2)` and use a Go decimal type.
8. Hash passwords with Argon2id and store only SHA-256 token hashes. Keep secrets and tokens out of logs and audit entries.
9. Use numbered, forward-only plain SQL migrations. Keep applied migration files immutable.

## Roles and accounting

- A user may have several company memberships, each with an `admin` or `finance` role. The separate `is_platform_admin` flag identifies platform staff.
- Company admins may view and manage accounts, apply templates and imports, manage users and invitations, edit settings, and view all company audit entries. Finance users may view accounts and their own audit entries. `finance_can_view_all_activity` extends their audit access to all company entries.
- Platform admins may list and review companies, approve or reject them, change their status, and read company metadata, registrations, and audit logs across companies. Phase 1 keeps company account data outside platform-admin access.
- Accounts have a code, name, and type. Derive debit normal balance for asset and expense, and credit for liability, equity, and revenue. Accounts with children must be headers. Postable accounts receive transactions in later phases.
- Keep subtypes extensible. Initial candidates are `cash`, `bank`, `accounts_receivable`, `accounts_payable`, `vat_input`, `vat_output`, `withholding_tax`, and `retained_earnings`.
- Store a fiscal year start month from 1 to 12 and an accounting method of `accrual` or `cash`.

## API and tooling

- Use REST and JSON under `/api/v1`. Use snake_case JSON fields and return `X-Request-ID` on each API response. Errors use an `error` object with `code`, `message`, `details`, and `request_id`. Keep service errors typed and map them to HTTP centrally. Stable codes include `validation_failed`, `forbidden`, `not_found`, and `conflict`.
- Use `page` and `page_size` for pagination. Default to 25 and cap at 100.
- Keep OpenAPI current. Document environment configuration in `.env.example`. Use `make up`, `make down`, `make migrate`, `make test`, `make lint`, and `make seed`.
