# Project status

Phase 1 (company onboarding, auth, team, audit, chart of accounts), Phase 2 Steps 2.1–2.9, and Phase 3 Steps 3.1–3.10 are implemented across the Go API (`api/`), PostgreSQL 16 migrations (`000001`–`000024`), Next.js app (`web/`), and `api/openapi.yaml`. Remaining work: Step 2.10 hardening/demo items and Steps 3.11–3.12.

- `TestLedgerAndTrialBalanceProperties` verifies trial balance and account line-sum invariants across random posted entries and reversals.
- Step 3.1 adds `accounting.tax_rates` and `accounting.account_mappings` (`000018`, forced RLS), tax rate CRUD/defaults/deactivation, AR/withholding mappings with subtype suggestions, mapped-account and control-account guards (`control_account_manual_entry`), `journal_lines.partner_id`, and `managed_by_document` reversal/copy locks.
- Step 3.2 adds the `partners` module and `partners.customers` (`000019`, forced RLS), `C-000001` sequencing via `accounting.Service.NextNumber`, customer CRUD/search/filtering, duplicate TIN warnings, Admin-only deactivation/reactivation, and computed balance endpoint.
- Step 3.3 adds `partners.sales_invoices` and `partners.sales_invoice_lines` (`000020`, forced RLS + immutability triggers), draft/post/void endpoints (`INV-000001`), half-up VAT rounding, `accounting.Poster` document/reversal support, credit-limit warnings, and wired VAT-usage & customer-balance checks.
- Step 3.4 adds `partners.receipts` and `partners.allocations` (`000021`, forced RLS, immutability + deferred allocation-balance triggers), receipt draft/post/void (`RCT-000001`), withholding tax, post-posting allocations, non-destructive allocation reversal, and live invoice/customer allocation balances.
- Step 3.5 adds `partners.credit_notes` and `partners.credit_note_lines` (`000022`, forced RLS + immutability triggers, extended `allocations_balance_guard`), credit-note draft/post/void (`CN-000001`), original-invoice over-credit limits, allocations, and credit-note unapplied credits & VAT-usage checks.
- Step 3.6 adds CSV customer opening balance import (`POST /api/v1/customers/opening-balances/import`, `?dry_run=true`) and AR reconciliation (`GET /api/v1/customers/opening-balances/check`), updating `sales_invoices_check1` (`000023`) for posted opening invoices without journal entries or voiding.
- Step 3.7 adds `GET /api/v1/reports/receivables-aging`, `GET /api/v1/customers/{id}/statement`, and `GET /api/v1/reports/receivables-reconciliation` (Finance & Admin), using `accounting.Service.GetEntryDatesInTx`/`GetARReconciliationInTx` and `RepeatableRead` snapshots for historical `as_of` aging, voids, and allocation reversals.
- Step 3.8 generalizes `accounting` batches via `BatchItemProvider` (`POST /journal-batches/{id}/items`, `DELETE /journal-batches/{id}/items/{item_type}/{item_id}`), adds `batch_id` (`000024`) to `sales_invoices`, `receipts`, and `credit_notes`, enforces `409 batch_mode_requires_batch` on single document posts (voids remain immediate), and posts mixed batches atomically in `(created_at, id)` order.
- Step 3.9 adds server-side pure-Go PDF downloads (`GET /sales-invoices/{id}/pdf`, `GET /credit-notes/{id}/pdf`, `GET /receipts/{id}/pdf`, `GET /customers/{id}/statement/pdf`, Finance & Admin) using `github.com/go-pdf/fpdf` with `DRAFT`/`VOID` watermarks, VAT rate summaries, and safe attachment filenames.
- Step 3.10 adds the Phase 3 frontend: Admin-only `/settings/tax-rates` (CRUD, defaults button, deactivation) and `/settings/account-mappings` (per-key explanation, asset-account select, subtype suggestions); customer list/search/active filter, create/edit forms, and detail pages with balance totals plus Invoices/Receipts/Credit notes/Statement tabs (Admin deactivate/reactivate).
- Step 3.10 also adds the sales-invoice list (status/customer/date/overdue/search filters, payment-status badges) and detail page (lines, totals, linked journal entry, `Download PDF`, Post, Admin Void with reason dialog, Copy-as-draft, Delete draft, credit-limit warning), plus a batch-aware invoice editor (`Save and post` in realtime, batch picker + `Add to batch` via `POST /journal-batches/{id}/items` in batch mode).
- Batch detail screens now list document items (`sales_invoice`/`receipt`/`credit_note`) with per-item issues and removal links; empty batches serialize `items: []` instead of `null`. Playwright `sales.spec.ts` covers mapping/rate setup, customer creation, invoice post/PDF/void, and Finance's hidden Void action.
- Step 3.11 adds receipts & credit-notes lists/editors/details (withholding suggestions, "Allocate oldest first", unapplied remainder, post-posting allocations, allocation reversal, PDF, Post/Void/batch), Admin `/customers/opening-balances` CSV wizard & GL check, `/reports/receivables-aging` (basis toggle, drill-down, CSV export), customer statement PDF download, `/reports/receivables-reconciliation`, and Playwright `receivables.spec.ts`.

## Modules and tables

- `platform`: config, `db.Pool.WithTx` (`app.company_id`, `app.user_id`, request ID), SMTP, JSON errors, `/healthz`, `/readyz`, Swagger; migrations `000001`–`000002` and `000011` enable `citext`, `pgcrypto`, `btree_gist`, and module schemas.
- `auth`: `auth.users`, `auth.refresh_tokens`, `auth.email_tokens`; verified signup, password reset, Argon2id, SHA-256 token hashes, JWT cookies, CSRF (`X-CSRF-Protection`), rate limits, lockout.
- `company` & `cmd/create-platform-admin`: `company.companies` (including `posting_mode`, `batch_requires_second_poster`, `guard_posting_mode` trigger), `company.memberships` (`admin`, `finance`), `company.invitations`; registration, switching, setup gating, 7-day invites, platform review.
- `audit`: `audit.audit_logs` (append-only trigger, forced tenant RLS, nullable `company_id` for global auth, `actor_is_platform` flag, allowlisted snapshots, `finance_can_view_all_activity`).
- `accounting`: `accounting.accounts`, `account_templates`, `account_template_lines`, `fiscal_years`, `fiscal_periods`, `journal_entries`, `journal_lines`, `number_sequences` (`journal` `JE-000001`, `batch` `B-000001`), `journal_batches`. Enforces posted immutability, balance, open-period lock, batch guards, unique reversals, and one non-reversed opening balance via DB triggers/indexes; exports `Poster` and internal `batchItem` interface.
- `web/`: Next.js App Router proxy to `/api/v1`, auth, workspace, setup, team, COA/templates/CSV, audit diffs, platform queue, fiscal years/periods, journal editor/detail/reversals/copies, posting settings/batches, account ledger, trial balance (+ CSV export), opening-balance wizard, fiscal close/reopen, tax-rate and account-mapping settings, customer list/form/detail tabs, sales-invoice list/editor/detail (PDF, post, void, copy), and Playwright specs (`auth`, `workspace`, `accounting`, `period-end`, `sales`).

## HTTP endpoints

Paths under `/api/v1` unless noted; documented in [openapi.yaml](../api/openapi.yaml).

- **Ops**: `GET /healthz`, `/readyz`, `/openapi.yaml`, `/swagger`, `/swagger/`.
- **Auth**: `GET /auth/me`; `POST /auth/{signup,login,logout,refresh,verify-email,forgot-password,reset-password}`.
- **Tenancy, team, audit**: `POST /companies`, `GET /me/companies`, `POST /me/active-company`, `GET`/`PATCH /company`, `GET /company/setup-status`, `GET /company/users`, `PATCH /company/users/{id}`, `GET`/`POST /company/invitations`, `DELETE /company/invitations/{id}`, `POST /invitations/{token}/accept`, `GET /audit-logs`.
- **Platform**: `GET /platform/companies`, `GET /platform/companies/{id}`, `POST /platform/companies/{id}/{approve,reject,suspend,reactivate}`, `GET /platform/audit-logs`.
- **Accounts**: `GET`/`POST /accounts`, `GET`/`PATCH`/`DELETE /accounts/{id}`, `POST /accounts/{id}/{deactivate,reactivate}`, `GET /account-templates`, `POST /accounts/apply-template`, `POST /accounts/import` (`?dry_run=true`), `GET /accounts/export` (deprecated `/account-templates/{key}/apply`, `/accounts/import/preview`).
- **Fiscal & opening balances**: `GET`/`POST /fiscal-years`, `GET /fiscal-years/{id}`, `GET /fiscal-periods`, `POST /fiscal-{years,periods}/{id}/{close,reopen}`, `GET /opening-balances`, `POST /opening-balances/import` (`?dry_run=true`).
- **Journals, batches & reports**: `GET`/`POST /journal-entries`, `GET`/`PUT`/`DELETE /journal-entries/{id}`, `POST /journal-entries/{id}/{post,reverse,copy}`, `GET`/`POST /journal-batches`, `GET`/`PATCH`/`DELETE /journal-batches/{id}`, `POST /journal-batches/{id}/entries`, `DELETE /journal-batches/{id}/entries/{entry_id}`, `POST /journal-batches/{id}/post`, `GET /accounts/{id}/ledger`, `GET /reports/trial-balance`.
- **Partners, tax & receivables reports** (Steps 3.1–3.9): tax rates (`GET`/`POST /tax-rates`, `PATCH /tax-rates/{id}`, `POST /tax-rates/{id}/deactivate`, `POST /tax-rates/defaults`), `GET /account-mappings`, `PUT /account-mappings/{key}`, customers (CRUD, `balance`, `deactivate`/`reactivate`, `statement`), sales invoices, receipts, credit notes, allocations, customer opening balances (`import`/`check`), `GET /reports/{receivables-aging,receivables-reconciliation}`, and document PDF endpoints; see [openapi.yaml](../api/openapi.yaml).

## Make targets

- `up` / `down`: Docker Compose stack (PostgreSQL 16, Mailpit, API, Next.js); `up` runs migrations first.
- `migrate` / `migrate-version`: apply pending `fin_owner` migrations and inspect version/dirty state.
- `test`, `lint`, `build`: run Go + Playwright suites, `golangci-lint` + ESLint 9 + Prettier, and app builds.
- `seed`: still a Step 0 no-op placeholder; `000010` provides starter account templates.

## Key decisions

See [DECISIONS.md](DECISIONS.md) for full rationale.

- **Roles & RLS**: `fin_owner` owns schemas and runs forward-only `.up.sql` migrations; `fin_app` runs the API without `BYPASSRLS`. Tenant tables use `public.enable_company_rls` and `NULLIF(current_setting(...), '')::uuid`. Platform actions require `is_platform_admin` with empty tenant scope (CLI uses `fin_owner`, `platform_cli`).
- **Fiscal calendar & closing**: Gregorian inclusive dates (13-month cap; `custom` covers Ethiopian 13-period calendars) with `btree_gist` exclusion constraints; closing periods blocks on dated drafts/open batches (`draft_ids`, `batch_ids`), years close after all periods, reopening requires a reason and open parent year.
- **Posting & immutability**: `NUMERIC(18,2)` serialized as strings; `accounting.Poster.Post` posts via savepoint inside caller tx under company lock, assigning gap-free `JE-` numbers with zero-consumption rollback and DB immutability/balance/period triggers.
- **Posting mode & batches**: `realtime` default (`POST /journal-entries` posts immediately unless `save_as_draft: true`); `batch` mode saves manual entries as drafts and blocks individual posting (`opening_balance` and `reversal` exempt). Batches (`B-`) validate all entries before allocating consecutive `JE-` numbers, enforce optional `control_total` and `batch_requires_second_poster`, and block switching back to `realtime` while open batches exist.
- **Reversals, opening balances & reports**: Admin-only reversals post immediately; copies create manual drafts. One non-reversed `opening_balance` entry per company via CSV preview/draft import. Ledger and trial balance read repeatable-read snapshots across years without closing entries, include draft/open-batch warning counts, and support header rollups.

## Not implemented from Phase 2 (`PLAN.md`)

From Step 2.10 (OpenAPI and the property-style test are implemented):

- ~200,000-line performance benchmark across two companies (<1s target) and query plans in `DECISIONS.md`.
- Automated route inventory test verifying role and cross-tenant coverage for every route.
- `make seed` demo data (fiscal year, template chart, sample entries for two companies).
- Ledger section in `README.md`.
- Manual walkthroughs: [Phase 2 guide](PHASE_2_MANUAL_TESTS.md) and [Phase 3 guide](PHASE_3_MANUAL_TESTS.md) (covers Steps 3.1–3.11 screens end to end).
