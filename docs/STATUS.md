# Project status

Phase 1 (auth, tenancy, team, audit, COA), Phase 2 (Steps 2.1–2.9), Phase 3 (Steps 3.1–3.11), Phase 4 Steps 4.1–4.12, Phase 5 Steps 5.1–5.7 (bank accounts, transactions, statements, reconciliation setup/sessions, auto-match & statement shortcuts, banking reports), and Phase W Steps W.1–W.6 (marketing site polish, SEO/OG/icon assets, canonicals, JSON-LD, dynamic imports, global 404) are implemented across `api/`, migrations `000001`–`000037`, `web/`, and [openapi.yaml](../api/openapi.yaml).
Remaining: Step 2.10 hardening/demo items (200k-line benchmark, route-inventory test, `make seed`, README ledger section), Step 3.12, Step 4.13 (invariant test added in `partners/invariants_test.go`), Phase 5 Steps 5.8–5.11, and Phase W Steps W.7–W.8; see [HISTORY.md](HISTORY.md) for per-step history.

## Modules and tables

- `platform`: config, `db.Pool.WithTx` (`app.company_id`, `app.user_id`, request ID), SMTP, JSON errors, `/healthz`, `/readyz`, Swagger; migrations `000001`–`000002`, `000011` (`citext`, `pgcrypto`, `btree_gist`).
- `auth`: `auth.users`, `auth.refresh_tokens`, `auth.email_tokens`; verified signup, password reset, Argon2id, SHA-256 token hashes, JWT cookies, CSRF (`X-CSRF-Protection`), rate limits, lockout.
- `company` & `cmd/create-platform-admin`: `company.companies` (`posting_mode`, `batch_requires_second_poster`, `guard_posting_mode`), `company.memberships`, `company.invitations`; registration, switching, setup gating, 7-day invites, platform review.
- `audit`: `audit.audit_logs` (append-only trigger, forced tenant RLS, nullable `company_id`, `actor_is_platform`, allowlisted snapshots, `finance_can_view_all_activity`).
- `accounting`: `accounts`, `account_templates`, `account_template_lines`, `fiscal_years`, `fiscal_periods`, `journal_entries`, `journal_lines`, `number_sequences`, `journal_batches`, `tax_rates`, `account_mappings`; triggers/indexes, `Poster`, `BatchItemProvider`.
- `partners`: `customers`, `vendors`, `sales_invoices`, `sales_invoice_lines`, `purchase_bills`, `purchase_bill_lines`, `vendor_payments`, `payable_allocations`, `debit_notes`, `debit_note_lines`, `refunds`, `receipts`, `allocations`, `credit_notes`, `credit_note_lines`; customer/vendor/invoice/bill/receipt/payment/credit-note/debit-note/refund flows, allocations, opening balances, aging/statements/reconciliation, PDFs.
- `banking`: `bank_accounts`, `bank_transactions`, `bank_statements`, `bank_statement_lines`, `opening_items`, `reconciliations`, `reconciliation_items` (forced RLS, composite FKs, immutability, batch-assignment, balance-check, and cleared-bank-line triggers); Admin accounts/reconciliation-setup/voids/undo, Finance+Admin transactions (`DEP-`/`WDL-`/`TRF-`), CSV statements, reconciliations (`REC-`), batch provider, `IsAccountLinked`, `HasDraftTransactions`, `CheckBankPostingDate`, and `FindClearedReconciliations` guards.
- `web/`: Next.js App Router proxy, `(marketing)` public site (Steps W.1–W.5: home page, `/features`, `/pricing`, `/about`, `/contact`, `/privacy`, `/terms`), auth, workspace, setup, team, COA, audit, platform queue, fiscal years/periods, journals/batches (AR+AP items), ledger/trial balance, tax/mappings, customers, vendors, sales invoices, purchase bills, receipts, vendor payments, credit notes, debit notes, refunds, opening balance wizards, AR/AP reports, Playwright specs.

## HTTP endpoints

Paths under `/api/v1` unless noted; documented in [openapi.yaml](../api/openapi.yaml).

- **Ops**: `GET /healthz`, `/readyz`, `/openapi.yaml`, `/swagger`, `/swagger/`.
- **Auth**: `GET /auth/me`; `POST /auth/{signup,login,logout,refresh,verify-email,forgot-password,reset-password}`.
- **Tenancy, team, audit**: `POST /companies`, `GET /me/companies`, `POST /me/active-company`, `GET`/`PATCH /company`, `GET /company/setup-status`, `GET /company/users`, `PATCH /company/users/{id}`, `GET`/`POST /company/invitations`, `DELETE /company/invitations/{id}`, `POST /invitations/{token}/accept`, `GET /audit-logs`.
- **Platform**: `GET /platform/companies`, `GET /platform/companies/{id}`, `POST /platform/companies/{id}/{approve,reject,suspend,reactivate}`, `GET /platform/audit-logs`.
- **Accounts**: `GET`/`POST /accounts`, `GET`/`PATCH`/`DELETE /accounts/{id}`, `POST /accounts/{id}/{deactivate,reactivate}`, `GET /account-templates`, `POST /accounts/apply-template`, `POST /accounts/import` (`?dry_run=true`), `GET /accounts/export` (deprecated `/account-templates/{key}/apply`, `/accounts/import/preview`).
- **Fiscal & opening balances**: `GET`/`POST /fiscal-years`, `GET /fiscal-years/{id}`, `GET /fiscal-periods`, `POST /fiscal-{years,periods}/{id}/{close,reopen}`, `GET /opening-balances`, `POST /opening-balances/import` (`?dry_run=true`).
- **Journals, batches & reports**: `GET`/`POST /journal-entries`, `GET`/`PUT`/`DELETE /journal-entries/{id}`, `POST /journal-entries/{id}/{post,reverse,copy}`, `GET`/`POST /journal-batches`, `GET`/`PATCH`/`DELETE /journal-batches/{id}`, `POST /journal-batches/{id}/{entries,items}`, `DELETE /journal-batches/{id}/entries/{entry_id}`, `DELETE /journal-batches/{id}/items/{item_type}/{item_id}`, `POST /journal-batches/{id}/post`, `GET /accounts/{id}/ledger`, `GET /reports/trial-balance`.
- **Partners, tax & reports**: tax rates (`GET`/`POST /tax-rates`, `PATCH /tax-rates/{id}`, `POST /tax-rates/{id}/deactivate`, `POST /tax-rates/defaults`), `GET /account-mappings`, `PUT /account-mappings/{key}`, customers & vendors (CRUD, `balance`, `deactivate`/`reactivate`, `statement`/`statement/pdf`), sales invoices, purchase bills (`due_from`/`due_to`), receipts, vendor payments, credit notes, debit notes, refunds, allocations, payable allocations, PDFs, customer & vendor opening balances (`import`/`check`), `GET /reports/{receivables-aging,receivables-reconciliation,payables-aging,payables-reconciliation}`.
- **Banking**: `GET`/`POST /bank-accounts`, `GET`/`PATCH /bank-accounts/{id}`, `POST /bank-accounts/{id}/{deactivate,reactivate}`, `GET /bank-accounts/{id}/{balance,register}`, `PUT /bank-accounts/{id}/import-profile`, `POST /bank-accounts/{id}/statements/import`, `GET /bank-accounts/{id}/statements`, `GET`/`PUT /bank-accounts/{id}/reconciliation-setup`, `POST /bank-accounts/{id}/opening-items`, `POST /bank-accounts/{id}/reconciliation-setup/activate`, `DELETE /opening-items/{id}`, `GET`/`POST /bank-accounts/{id}/reconciliations`; `GET`/`PUT`/`DELETE /reconciliations/{id}`, `GET /reconciliations/{id}/{suggestions,report}`, `POST /reconciliations/{id}/{items,complete,undo,match,suggestions/accept}`; `GET`/`POST /bank-transactions`, `GET`/`PUT`/`DELETE /bank-transactions/{id}`, `POST /bank-transactions/{id}/{post,void}`; `GET`/`DELETE /bank-statements/{id}`, `PATCH /bank-statement-lines/{id}`, `POST /bank-statement-lines/{id}/create-transaction`; `GET /reports/{outstanding-items,cash-position}`.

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
- **Posting mode & batches**: `realtime` default; `batch` mode saves manual/document drafts and blocks single posting (`opening_balance`, `reversal`, voids exempt). Batches (`B-`) validate all items via `BatchItemProvider` before allocating `JE-` numbers, enforce optional `control_total` and `batch_requires_second_poster`, and block switching to `realtime` while open batches exist.
- **Reversals, opening balances & reports**: Admin-only reversals post immediately; copies create manual drafts. One non-reversed `opening_balance` entry per company via CSV preview/draft import. Ledger, trial balance, aging, statements, and reconciliation read repeatable-read snapshots.
- **Partners, control accounts & PDFs**: Control accounts (`accounts_receivable`, `accounts_payable`) block manual lines while `withholding_payable` allows them; `allocations_balance_guard` / `payable_allocations_balance_guard` / `refunds_balance_guard` enforce allocation/refund limits (source voids with refunds return `409 has_refunds`); server-side `go-pdf/fpdf` generates document/statement PDFs.
