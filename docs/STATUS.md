# Project status

## Phase 2

- Step 2.1 adds tenant-scoped fiscal years and periods with forced RLS and database overlap constraints.
- Company admins create consecutive fiscal years using Gregorian months or custom periods. Admins and finance members can list fiscal years and periods and read year details.
- Creation records a year audit entry and one entry per period in the same transaction. Integration tests cover calendar rules, roles, isolation, concurrency, and rollback.
- Step 2.2 adds tenant-scoped journal entries and lines with forced RLS, same-company foreign keys, and exact decimal amounts.
- Company admins and finance members can list and filter entries, read details, and create, replace, or delete any company draft. Replacements check the current version.
- Draft writes record the full header and lines in the same transaction. Account lifecycle rules now check journal usage in PostgreSQL.
- Step 2.3 lets admins and finance members post balanced drafts to open fiscal periods through `accounting.Poster`.
- Posting assigns a gap-free company journal number, records the actor and totals, and rolls back the number if the transaction fails.
- PostgreSQL enforces posted balances and immutability. Integration tests cover concurrent and duplicate posts, rollback, role checks, and tenant isolation.
- Step 2.3b adds audited posting-mode settings and tenant-scoped journal batches. Real-time creation posts by default, and `save_as_draft` keeps the entry editable.
- Admins and finance members can manage batches, review validation issues and totals, and post a batch atomically with consecutive journal numbers.
- Company admins can require a different member to post a batch. Open batches block the switch back to real-time mode.
- Step 2.4 lets admins post a linked reversal in either posting mode, records the reversal reason, and protects against duplicate reversals.
- Admins and finance members can copy an entry into a new draft. Tests cover net-zero balances, closed periods, tenant access, and audit rollback.
- Step 2.5 adds audited fiscal closing and reopening for admins. Drafts block period closing, and the error lists the draft and batch IDs.
- All periods must close before their year can close. Reopening requires a reason, and the year must be reopened before any of its periods.
- Step 2.6 adds the account ledger and trial balance API endpoints for admins and finance members.
- Both reports use posted lines across fiscal years and return company-wide draft and open batch counts. The ledger carries running balances across pages, and the trial balance offers header rollups.
- Integration tests cover the four-entry example, reversals, pagination, validation, roles, and tenant isolation.
- Step 2.7 lets company admins preview opening-balance CSVs and import them as one audited journal draft dated in an open fiscal period.
- The current entry can post individually in either mode. Deleting its draft or reversing its posting allows a replacement.
- Integration tests cover row errors, decimal totals, concurrent imports, audit rollback, roles, and tenant isolation.
- Step 2.8 adds fiscal-year and period views with monthly or custom year creation for admins.
- Journal screens include filters, a keyboard-friendly line editor, exact live totals, draft conflict recovery, reversal links, and entry audit history.
- Company admins can set the posting mode and second-poster rule. Batch screens support draft selection, control totals, and linked posting failures.
- Playwright covers the fiscal setup and posting flow, reversal permissions, batch validation, and draft reload after a version conflict.
- Step 2.9 adds account ledgers with date filters and journal links, plus a filterable trial balance with header rollups and CSV export.
- Both reports link to unposted drafts and open batches when the company uses batch posting.
- Admins can preview opening-balance CSVs and review the imported draft before posting. Fiscal closing and reopening are available with links to any blocking drafts and batches.
- Playwright covers import through posting and reporting, closed-period rejection, closing blockers, reopening, and finance access.
- Browser feedback confirms draft and batch deletion, distinguishes incorrect sign-in details from expired sessions, and displays errors without request IDs.
- Playwright provisions one verified accounting owner per test stack and creates a separate company for each case, keeping parallel fixtures within the signup limit.

## Phase 1 (Steps 0–12)

Phase 1 delivered company registration and approval, user access, company setup, audit history, and a chart of accounts. The changes run from the repository foundation (`67f2676`) through database-backed draft templates and CSV export (`bb4a914`).

### Modules and tables

- `platform` provides configuration, pgx transactions, SMTP, request IDs, structured logs, JSON errors, health checks, and Swagger. Migrations `000001`–`000010` define the PostgreSQL 16 schema and enable `citext` and `pgcrypto`.
- `auth` owns `auth.users`, `auth.refresh_tokens`, and `auth.email_tokens`. It supports verified signup, password recovery, rotating refresh tokens, and JWT access cookies. It uses Argon2id password hashing, SHA-256 token hashes, CSRF checks, rate limits, and login lockout.
- `company` owns `company.companies`, `company.memberships`, and `company.invitations`. It handles registration, company switching, profile and accounting settings, seven-day email invitations, and `admin` and `finance` memberships. Admins can change roles or disable members while keeping at least one active admin. Protected operations check live membership, role, and company status.
- Platform staff use `cmd/create-platform-admin` to create or promote admins. They can review registrations, approve or reject with email notification, suspend and reactivate companies, and read cross-company audit history.
- `audit` owns `audit.audit_logs`. Changes are recorded in the same transaction with actor, time, action, entity, request metadata, and allowlisted before and after values. A database trigger enforces append-only history. Company admins see all company activity. Finance members see their own unless `finance_can_view_all_activity` is enabled.
- `accounting` owns `accounting.accounts`, `accounting.account_templates`, and `accounting.account_template_lines`. Accounts have tenant-unique codes, derived normal balances, same-company parents, flat and tree views, and lifecycle controls. Admins can apply draft `service` and `trading` templates to an empty chart, preview row errors and warnings for UTF-8 CSV imports up to 2 MiB, and commit the batch if every row passes. Admins and finance members can export CSV, including inactive accounts.
- `web/` provides a themed Next.js workspace with a same-origin Go API proxy, authentication, company switching, setup, chart maintenance, team management, audit filters and diffs, and platform review. Playwright covers authentication and the registration-to-setup workflow. Go integration tests use PostgreSQL via Testcontainers.

### HTTP endpoints

Business paths are relative to `/api/v1`. See the [OpenAPI spec](../api/openapi.yaml).

- Operational routes are `GET /healthz`, `GET /readyz`, `GET /openapi.yaml`, `GET /swagger`, and `GET /swagger/`.
- Auth uses `GET /auth/me` and `POST` to `/auth/signup`, `/auth/login`, `/auth/logout`, `/auth/refresh`, `/auth/verify-email`, `/auth/forgot-password`, and `/auth/reset-password`.
- Tenancy uses `POST /companies`, `GET /me/companies`, `POST /me/active-company`, `GET` and `PATCH` on `/company`, and `GET /company/setup-status`.
- Team management uses `GET /company/users`, `PATCH /company/users/{id}`, `GET` and `POST` on `/company/invitations`, `DELETE /company/invitations/{id}`, and `POST /invitations/{token}/accept`.
- Company audit uses `GET /audit-logs` with filters and pagination.
- Accounts use `GET` and `POST` on `/accounts`, `GET`, `PATCH`, and `DELETE` on `/accounts/{id}`, and `POST` to `/accounts/{id}/deactivate` and `/accounts/{id}/reactivate`.
- Templates and CSV use `GET /account-templates`, `POST /accounts/apply-template`, `POST /accounts/import` (with `?dry_run=true` for preview), and `GET /accounts/export`. Deprecated paths are `POST /account-templates/{key}/apply` and `POST /accounts/import/preview`.
- Platform staff use `GET /platform/companies`, `GET /platform/companies/{id}`, and `GET /platform/audit-logs`. They can `POST` to `/platform/companies/{id}/approve`, `/platform/companies/{id}/reject`, `/platform/companies/{id}/suspend`, and `/platform/companies/{id}/reactivate`.

### Make targets

- `make up` starts PostgreSQL 16 and Mailpit and builds and starts the Go API and Next.js app with Docker Compose. It applies pending migrations before the API starts. `make down` stops the stack and keeps the database volume.
- `make migrate` applies pending migrations. `make migrate-version` shows the migration version and dirty flag.
- `make test` runs Go and Playwright tests. `make lint` runs golangci-lint, ESLint, and Prettier checks. `make build` builds both apps. GitHub Actions runs checks and exercises the Compose stack.
- `make seed` is a placeholder. Migration `000010` supplies the draft templates.

### Decisions already recorded

- PostgreSQL bootstraps both roles before migration. `fin_owner` owns the module schemas and runs numbered, forward-only `.up.sql` migrations. `fin_app` runs the API with schema usage and explicit grants.
- `platform/db.Pool.WithTx` carries request IDs and sets `app.company_id` and `app.user_id` transaction-locally. RLS policies handle empty settings with `NULLIF(current_setting(..., true), '')` before UUID casts.
- The company row's `id` is its tenant key. Memberships allow company discovery, registration creates the company and founding admin under a server-generated scope, and a signed access token selects the company. `public.enable_company_rls` enables and forces tenant policies. The company and membership policy follow-up is in `622797c`.
- Company audit rows use forced RLS in tenant scope. Global auth events, including company switches, retain a null `company_id`.
- Platform access requires an active, verified platform admin, a transaction-local flag, and empty tenant scope. Guarded functions handle company status changes. The CLI connects as `fin_owner` and records the affected user's ID with source `platform_cli`. HTTP actions record the staff user as actor.
- ESLint is pinned to major version 9 for Next.js plugin peer compatibility. See [DECISIONS.md](DECISIONS.md).
