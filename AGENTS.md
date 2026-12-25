# Financial Management System

Build a multi-tenant SaaS for financial accounting. Small companies register, receive platform approval, configure their company, and invite their team. Subscriptions will be monthly or yearly, with pricing still open. The Ethiopian pilot is moving from Peachtree (Sage 50). Accountability is the product's main differentiator. Its append-only audit trail records the actor, time, action, and old and new values.

Phase 1 (tenancy, users and access, company setup, chart of accounts) is done. Phase 2 (core ledger) is in progress: fiscal years and periods, journal entries, posting, reversal, period closing, account ledger, trial balance, opening balances. Full step specs are in `docs/PLAN.md`.

Later phases, not to be built yet: customers and invoices, vendors and bills, banking, reports, subscription billing and payments. Also out of scope: Amharic translation, Ethiopian calendar conversion, mobile apps, SSO, two-factor login (leave room for SSO and two-factor). Inventory, payroll, HR, and CRM are outside the product scope.

## Architecture and stack

- `api/` contains one Go module, `cmd/server`, `cmd/create-platform-admin`, `internal/` modules, `migrations/`, and `openapi.yaml`. One Go process uses one PostgreSQL 16 database with one schema per module and the `citext`, `pgcrypto`, and `btree_gist` extensions.
- `platform` owns config, logging, errors, database helpers, middleware, email, and ID generation. `auth` owns users, passwords, tokens, email verification, and resets. `company` owns companies, memberships, invitations, settings, and platform admin operations. `accounting` owns the chart of accounts, templates, import and export, fiscal years and periods, journal entries, posting, ledger, and trial balance. `audit` owns the audit log. Later modules include `partners`, `banking`, and `reporting`. Keep HTTP handlers thin and put business rules in services and SQL in repositories.
- Access another module through its exported Go interface. Avoid dependency cycles. Auth, company, and accounting may call audit.
- Use latest stable Go, chi, pgx v5, sqlc, golang-migrate, `golang.org/x/crypto/argon2`, golang-jwt, go-playground/validator, slog, and testcontainers-go as features need them.
- `web/` talks only to the Go API. Use Next.js App Router, TypeScript, Tailwind CSS, shadcn/ui, TanStack Query, React Hook Form with Zod, and Playwright. `deploy/` holds Docker Compose. `docs/` holds `PLAN.md`, `STATUS.md`, and `DECISIONS.md`.

## Data and access rules

1. Give every company-owned table a `company_id UUID NOT NULL` and forced PostgreSQL RLS. Enable and force RLS in the same migration that creates the table, and cover each table with an isolation test. Derive company scope only from the verified access token.
2. Run migrations as `fin_owner` and the API as `fin_app`. The API role has no table ownership or `BYPASSRLS`.
3. Access tenant data inside transactions opened by `platform/db.WithTx`. Set `app.company_id` and `app.user_id` transaction-locally with `set_config(..., true)`.
4. Record every create, update, delete, deactivate, post, reverse, close, reopen, role change, login, and settings change with `audit.Record(ctx, tx, entry)` in the same transaction. Flag and audit all platform-admin actions.
5. Deactivate business data instead of deleting it. Hard deletes are reserved for expired tokens, unused childless accounts, and draft journal entries (audited with a full snapshot). Posted entries are never deleted.
6. Enforce roles server-side. Declare required roles on each protected route and test wrong roles for `403`. Cover success, validation, and cross-tenant access for every endpoint where those cases apply.
7. Store Gregorian dates as `DATE` and timestamps in UTC. Ethiopian calendar display belongs in the frontend. Store money as `NUMERIC(18,2)`, use a Go decimal type, and send amounts in JSON as strings (for example `1500.50`). Never use floats.
8. Hash passwords with Argon2id and store only SHA-256 token hashes. Keep secrets and tokens out of logs and audit entries.
9. Use numbered, forward-only plain SQL migrations. Keep applied migration files immutable.
10. Posted journal entries and their lines are immutable. Enforce this with database triggers, not only in the service. Corrections are reversal entries.
11. Every posted entry balances: debits equal credits, at least two lines, total above zero. Check this in the service and again in the database.
12. Create and post all journal entries through `accounting.Poster`. No other module writes the journal tables.
13. Assign entry numbers at posting, in the same transaction, from a per-company sequence row, so numbers are gap-free. A rollback must never leave a gap.
14. Tenant tables reference each other with composite foreign keys on `(company_id, id)`, so a row can never point at another company's row.
15. Posting mode (`realtime` or `batch`) is a company setting. All posting still goes through `accounting.Poster`. Batch posting is all-or-nothing in one transaction, and a failure consumes no entry numbers.
16. Journal entries generated by documents (source types other than manual, opening_balance, and reversal) are managed only by their document. They cannot be reversed or copied directly. Void through the document.
17. Control accounts: an account mapped as accounts_receivable (and later accounts_payable) refuses manual journal lines. Only documents and opening-balance entries may post to it.
18. The sub-ledger always agrees with its control account. Accounts receivable in the ledger equals the sum of customer balances. Treat this as an invariant that tests check.
19. A document's state change, its journal entry, its number, and its audit record are saved in one transaction. Document numbers are gap-free and assigned at posting. Voided numbers stay visible and are never reused.
20. Allocations never exceed the balance due or the receipt or credit note amount. Enforce this in the service and with a database trigger.
21. Lock order in any transaction: customer, then invoices ordered by id, then number sequences. Never the reverse. Round half-up to 2 decimals per line.
22. The control account rule covers accounts_payable as well as accounts_receivable. Only documents, refunds, and opening-balance entries may post to them. withholding_payable is not a control account.
23. The sub-ledger invariants for both receivables and payables must always hold: AR equals the sum of customer balances, AP equals the sum of vendor balances, and the credits that vendor payments post to withholding_payable (net of voids) equal the withholding taken on posted, non-void payments. The account's balance can be lower, because manual settlement entries debit it.
24. Refunds consume the unapplied remainder of a source document. Allocations plus refunds never exceed the source's total, in the service and by a database trigger.
25. Lock order in any transaction: customer or vendor, then documents ordered by id, then number sequences. Never the reverse.
26. A duplicate supplier invoice number for the same vendor is refused, ignoring voided bills.
27. Bank accounts link one-to-one to a ledger account of type asset. A linked ledger account cannot be deactivated, deleted, retyped, or made a header. Counter accounts of bank transactions cannot be control accounts or other linked accounts.
28. Bank transactions post only through accounting.Poster with source_type bank_transaction. They are managed by document: reverse and copy are refused, and void goes through the document.
29. Cleared status lives only in banking tables. Ledger lines never change. A ledger line can be actively cleared at most once (partial unique index).
30. A reconciliation completes only at a difference of exactly 0.00, checked in the service and by a trigger. Completed reconciliations are immutable. Only the latest can be undone, by an Admin with a reason.
31. An entry with an actively cleared bank line cannot be reversed or voided (409 has_cleared_bank_lines), in the service and by a trigger.
32. After a bank account's reconciliation is activated, posting to its ledger account on or before the start date is refused.
33. Lock order: bank account, then reconciliation, then ledger lines ordered by id, then number sequences.

## Roles and accounting

- A user may have several company memberships, each with an `admin` or `finance` role. The separate `is_platform_admin` flag identifies platform staff.
- Company admins may manage accounts, apply templates and imports, manage users and invitations, edit settings, view all company audit entries, create fiscal years, reverse entries, close and reopen periods and years, and create opening balances. Finance users may view accounts, create, edit, delete, and post draft entries, and read the ledger and trial balance. They cannot reverse entries or close periods. They see their own audit entries unless `finance_can_view_all_activity` is on.
- Platform admins may list and review companies, approve or reject them, change their status, and read company metadata, registrations, and audit logs across companies. They do not access companies' account or ledger data.
- Accounts have a code, name, and type. Normal balance is debit for asset and expense, credit for liability, equity, and revenue, and is derived from type. Accounts with children must be headers. Only active postable accounts may appear on journal lines.
- Keep subtypes extensible. Initial candidates are `cash`, `bank`, `accounts_receivable`, `accounts_payable`, `vat_input`, `vat_output`, `withholding_tax`, and `retained_earnings`.
- Store a fiscal year start month from 1 to 12 and an accounting method of `accrual` or `cash`.
- A journal entry is a draft until posted. Posting needs an open fiscal period that contains the entry date. A closed period rejects postings with `period_closed`.

## API and tooling

- Use REST and JSON under `/api/v1`. Use snake_case JSON fields and return `X-Request-ID` on each API response. Errors use an `error` object with `code`, `message`, `details`, and `request_id`. Keep service errors typed and map them to HTTP centrally. Stable codes include `validation_failed`, `forbidden`, `not_found`, `conflict`, `version_conflict`, and `period_closed`.
- Use `page` and `page_size` for pagination. Default to 25 and cap at 100.
- Keep OpenAPI current. Document environment configuration in `.env.example`. Use `make up`, `make down`, `make migrate`, `make test`, `make lint`, and `make seed`.

## Marketing site
- The public website lives in web/src/app/(marketing) and web/src/components/marketing. Copy is in web/src/content/marketing.ts and brand details in web/src/config/brand.ts.
- Mention only features that are built. Unbuilt features say "Coming soon". No invented statistics, customers, prices, or certifications.
- Animate only transform and opacity, use the `motion` package, and always honor prefers-reduced-motion. Marketing CSS uses the --mk- prefix and must not change app screens.

## Workflow

- At the start of a session, read `docs/STATUS.md` and `docs/DECISIONS.md`.
- Do only the step you are given. Write tests first.
- Run only the relevant tests while working. Run the full suite once at the end.
- At the end, update `docs/STATUS.md` with what the step added (under 10 lines), log new decisions in `docs/DECISIONS.md`, and keep the final reply under 10 lines.