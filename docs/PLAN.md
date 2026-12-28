# Phase 1 plan

A company can sign up, set itself up, invite its team, and use a chart of accounts. Phase 1 is done when two companies can use the app side by side with strict tenant isolation, every change is audited, and the cross-tenant tests pass for all endpoints that access tenant data.

## Step 0. Repository and tooling

- Lay out the Go API, Next.js app, deployment files, and project docs.
- Run PostgreSQL 16, Mailpit, the API, and the web app through Docker Compose. Document environment variables and provide the Make targets.
- Configure golangci-lint, ESLint, Prettier, and a GitHub Actions workflow that lints, tests, and builds both apps.
- Expose `GET /healthz` for process liveness and `GET /readyz` for database readiness. Generate request IDs and write structured API request logs.

Step 0 is done when `make up` starts the stack, `make test` runs the suite, and GitHub Actions is green.

## Step 1. Database foundation

- Bootstrap the PostgreSQL roles and run the module schema and extension migrations as `fin_owner`.
- Use `platform/db.WithTx` to scope the company and user IDs to a transaction and commit or roll back the callback's work.
- Verify the role grants, rollback behavior, and connection isolation against PostgreSQL 16 with Testcontainers.

## Step 2. Authentication

- Store global users, hashed refresh tokens, and hashed email tokens in the `auth` schema.
- Provide signup, email verification, login, logout, refresh, current user, and password reset routes under `/api/v1/auth`.
- Use secure session cookies, CSRF headers, IP limits, and account lockout. Deliver development mail through Mailpit and connect audit events when the audit module is implemented in Step 5.

## Step 3. Companies, memberships, and request context

- Register companies with an initial admin membership, and let users list and switch between their memberships.
- Scope company requests to the active company in the access JWT. Check live membership, company status, and role before protected operations.
- Allow status reads for pending, rejected, and suspended companies. Start registrations in trial when approval is disabled.

## Step 5. Audit log

- Append audit entries in the same transaction as auth and company changes. Store snapshots using an entity-specific field allowlist.
- Apply forced RLS to company audit rows and reject updates and deletes. Record account-level auth actions with a null company ID.
- Expose filtered, paginated company history to admins and finance members according to company settings.

## Step 6. Company setup and invitations

- Collect review information at registration. After approval, let company admins save company details and accounting settings and check setup progress.
- Email seven-day invitations. Require the existing verified account to match the invited email, or create and verify the invited account even when public signup is disabled.
- Let admins list users, revoke invitations, change membership roles, and disable memberships. Keep at least one active admin in each company.
- Audit invitation and membership changes in their transactions and verify setup gating, tenant isolation, and invitation expiry and revocation against PostgreSQL.

## Step 7. Chart of accounts

- Store accounts under forced company RLS with unique codes, derived normal balances, and same-company parent references.
- Expose flat and tree reads to company admins and finance members. Restrict account writes to company admins.
- Enforce header, type, cycle, and depth rules when adding or moving accounts. Protect system accounts and check for postings before changing a code or type or deleting an account.
- Audit account changes in their transactions and verify hierarchy, roles, tenant isolation, deletion, and deactivation against PostgreSQL.

## Step 8. Templates, import, and export

- Seed the global `service` and `trading` templates as drafts for finance review. Let company admins apply them to an empty chart.
- Accept UTF-8 CSV uploads up to 2 MiB. Preview row errors and warnings without writes. Confirm and audit valid imports in one transaction. Warn if the resulting chart lacks a required subtype.
- Let company admins and finance members download the selected company's chart in the import format. Test round trips, roles, and tenant isolation against PostgreSQL.

## Step 9. Platform admin and company review

- Create or promote platform admins through the operator CLI. Check the live platform flag on platform routes.
- List registrations with a status filter and show company metadata and membership counts.
- Approve pending registrations into trial or active, or reject them with a reason. Email the original applicant and keep rejected registrations in history.
- Suspend and reactivate companies. Enforce the new status on the next protected company request.
- Audit platform reads and writes and expose cross-company audit history to platform admins.

## Step 10. Frontend foundation

- Use Next.js App Router, TypeScript, Tailwind, shadcn/ui components, and a persistent light and dark theme.
- Rewrite same-origin API requests to Go. Verify protected page sessions through Next.js Proxy and keep server-side Go authorization on API requests.
- Provide sign-up, sign-in, verification, password recovery, company registration, and company status pages.
- Add a role-aware workspace shell and company switcher. Centralize English UI text and Gregorian date formatting.
- Exercise authentication, session renewal, workspace protection, and email links in Playwright against the local API and Mailpit.

## Step 11. Frontend features

- Guide approved company admins through profile, accounting preferences, and chart setup.
- Add account hierarchy editing and lifecycle controls, starter templates, and a CSV preview with row-level errors and warnings.
- Expose member and invitation management, company settings, and audit filters with before and after values.
- Use the platform queue to review registrations and change company status. Test the workflow from signup through setup and audit in Playwright.

---

# Phase 2: Core Ledger (Steps 2.1 to 2.10)

**Goal:** record transactions and see the books. A finance user can create journal entries, post them, and read the ledger and trial balance. An Admin can reverse mistakes and close and reopen months.

**Done when:** every posted entry balances, posted entries cannot be changed, closed periods cannot receive postings, numbering has no gaps even under concurrent use, and the trial balance always balances.

Step numbers use the phase first (Step 2.1, 2.2, and so on). The rules for this phase (immutability, balanced entries, the single posting path, gap-free numbering, composite foreign keys, money as strings) are in `AGENTS.md`.

## Roles for Phase 2

| Action | Admin | Finance |
|---|:---:|:---:|
| View fiscal years, periods, entries, ledger, trial balance | Yes | Yes |
| Create fiscal years | Yes | No |
| Create, edit, delete draft entries | Yes | Yes |
| Post an entry | Yes | Yes |
| Reverse a posted entry | Yes | No |
| Close or reopen a period or year | Yes | No |
| Create or import opening balances | Yes | No |
| Change posting mode or the second-poster setting | Yes | No |
| Create and edit batches, add drafts to them | Yes | Yes |
| Post a batch | Yes | Yes (unless the second-poster rule blocks it) |

## Step 2.1: Fiscal years and periods

**Tables** (tenant tables: `company_id`, RLS in the same migration, isolation tests, unique `(company_id, id)`):
- `accounting.fiscal_years`: id, company_id, name, start_date, end_date, status (`open` or `closed`), closed_by, closed_at, created_at, updated_at. Years of one company must not overlap (exclusion constraint on a date range, which needs the `btree_gist` extension).
- `accounting.fiscal_periods`: id, company_id, fiscal_year_id, number, name, start_date, end_date, status (`open` or `closed`), closed_by, closed_at, created_at, updated_at. Unique on (fiscal_year_id, number). Periods of one company must not overlap.

**Endpoints:** `GET /fiscal-years`, `POST /fiscal-years`, `GET /fiscal-years/{id}` (includes its periods), `GET /fiscal-periods?fiscal_year_id=`.

`POST /fiscal-years` takes name, start_date, end_date, and a `mode`: `monthly` (generate calendar-month periods) or `custom` (the caller sends the `periods` list).

**Rules**
- Admin creates, Finance reads.
- A year may not be longer than 13 months.
- Periods must be contiguous, must not overlap, and must cover the year exactly.
- `monthly` mode requires the year to start on the 1st of a month.
- A new year must start the day after the previous year ends. Only the company's first year may start anywhere.
- Ethiopian-calendar period generation (12 months of 30 days plus a short 13th) is not built now. `custom` mode covers it. Record this in `docs/DECISIONS.md`.
- Creating a year is audited.

**Tests:** monthly generation, custom periods, gaps and overlaps rejected, year overlap rejected, Finance cannot create, cross-tenant isolation, audit row written.

## Step 2.2: Journal entry drafts

**Tables** (tenant tables, RLS and isolation tests as above):
- `accounting.journal_entries`: id, company_id, entry_number (nullable), number_seq (nullable), entry_date, fiscal_period_id (nullable until posting), description, source_type (`manual`, `opening_balance`, or `reversal`), source_id (nullable), status (`draft` or `posted`), version (integer, starts at 1), reverses_entry_id (nullable), reversed_by_entry_id (nullable), created_by, created_at, updated_by, updated_at, posted_by, posted_at.
- `accounting.journal_lines`: id, company_id, entry_id, line_number, account_id, debit `NUMERIC(18,2)` default 0, credit `NUMERIC(18,2)` default 0, memo.
- Constraints: debit and credit are not negative; a line has a debit or a credit but not both; a line has exactly one non-zero amount. Composite foreign keys on `(company_id, account_id)` and `(company_id, entry_id)`.
- Indexes: lines on `(company_id, account_id)` and `(entry_id)`; entries on `(company_id, entry_date)` and `(company_id, status)`.

**Endpoints:** `GET /journal-entries` (filters: status, date range, account, text search; paginated), `POST /journal-entries`, `GET /journal-entries/{id}`, `PUT /journal-entries/{id}` (replaces header and lines, drafts only, needs `version`), `DELETE /journal-entries/{id}` (drafts only).

**Rules**
- A draft may be unbalanced while it is being edited. Responses include `total_debit`, `total_credit`, and `is_balanced`.
- Every line's account must belong to the company, be active, and be postable. Reject otherwise.
- At most 200 lines. Memo at most 500 characters.
- A save with an old `version` fails with 409 `version_conflict`. Each save increments the version.
- Admin and Finance can edit any draft in the company. The audit log records who.
- Deleting a draft is allowed because it never touched the books. It is audited with a full snapshot.
- Replace the Phase 1 `PostingChecker` stub with a real check: an account that appears on any journal line cannot be deleted, and one that appears on a posted line cannot change type or code or become a header.

**Tests:** create, edit, delete, version conflict, inactive or header account rejected, account from another company rejected, constraint checks through raw SQL, `PostingChecker` behavior, roles, cross-tenant isolation, audit rows.

## Step 2.3: Posting and immutability

**Table:** `accounting.number_sequences`: company_id, key, next_value. Primary key on (company_id, key). Tenant table with RLS and isolation tests.

**Endpoint:** `POST /journal-entries/{id}/post`. In one transaction it:
1. Locks the entry with `FOR UPDATE` and checks that it is a draft.
2. Validates: at least two lines, debits equal credits, total above zero, every account active and postable.
3. Finds the fiscal period that contains `entry_date`. It must exist and be open.
4. Locks the company's `journal` sequence row, takes the next number, and formats it as `JE-` plus six digits (for example `JE-000001`).
5. Sets number, period, status `posted`, posted_by, and posted_at.
6. Writes the audit record, including the number and totals.

**Poster interface:** `accounting.Poster.Post(ctx, tx, NewEntry)` creates and posts an entry inside the caller's transaction. Manual posting uses it, and later modules (invoices, bills) will too. Nothing else writes journal tables.

**Database backstop (triggers):**
- Moving an entry to `posted` requires at least two lines, balanced totals, and an open period.
- A posted entry cannot be updated, except that `reversed_by_entry_id` may be set once from null. A posted entry cannot be deleted.
- Lines of a posted entry cannot be inserted, updated, or deleted.

**Tests**
- Post a valid draft. Unbalanced, single-line, zero-total, inactive-account, and missing-period cases are rejected.
- Posting twice fails the second time.
- **Concurrency:** 20 simultaneous posts in one company produce unique numbers 1 to 20 with no gaps. Two simultaneous posts of the same draft succeed exactly once.
- A failed post does not consume a number.
- Raw SQL as `fin_app`: updating or deleting a posted entry or its lines fails; posting into a closed period fails (close the period directly in the test setup).
- Both roles can post. Cross-tenant isolation. Audit row.

## Step 2.3b: Posting mode and batches

**Goal:** each company chooses how entries reach the ledger: `realtime` or `batch`. Build this right after Step 2.3, because it reuses `Poster`.

**Schema changes**
- `company.companies`: add `posting_mode` (`realtime` or `batch`, default `realtime`) and `batch_requires_second_poster` (boolean, default false). Both are editable through `PATCH /company` by Admin only, and changes are audited.
- `accounting.journal_batches` (tenant table: RLS in the same migration and an isolation test): id, company_id, batch_number, name, description, status (`open` or `posted`), control_total (nullable `NUMERIC(18,2)`), version, created_by, created_at, updated_at, posted_by, posted_at. Unique on (company_id, id) and (company_id, batch_number).
- `accounting.journal_entries`: add nullable `batch_id` with a composite foreign key on `(company_id, batch_id)`, and an index on it.
- Batch numbers look like `B-000001`. They come from `number_sequences` with key `batch`, taken when the batch is created. Gaps in batch numbers are acceptable. Only entry numbers must be gap-free.

**Real-time mode**
- `POST /journal-entries` creates and posts the entry in one transaction through `Poster`. The response is the posted entry with its number.
- A body option `save_as_draft: true` saves a draft instead. Drafts remain available in both modes.

**Batch mode**
- `POST /journal-entries` always creates a draft. An optional `batch_id` must be an open batch of the same company.
- `POST /journal-entries/{id}/post` is refused with 409 `batch_mode_requires_batch`. Entries with `source_type` `opening_balance` or `reversal` are exempt and post individually.
- A draft can belong to at most one batch. Drafts in an open batch can still be edited or deleted. A deleted draft leaves the batch.

**Endpoints**
- `GET /journal-batches` (filters: status, text; paginated).
- `POST /journal-batches` (name, description, optional `control_total`).
- `GET /journal-batches/{id}`: the batch, its entries, `entry_count`, `total_debit`, `total_credit`, and for each entry the validation issues that would block posting, so the UI can show what would fail.
- `PATCH /journal-batches/{id}` (name, description, control_total; open batches only; needs `version`).
- `DELETE /journal-batches/{id}` (open and empty only).
- `POST /journal-batches/{id}/entries` (body: `entry_ids`, drafts only) and `DELETE /journal-batches/{id}/entries/{entry_id}`.
- `POST /journal-batches/{id}/post`.

**Posting a batch** runs in one transaction:
1. Lock the batch with `FOR UPDATE`. It must be open and must contain at least one entry.
2. If `batch_requires_second_poster` is on and the caller created the batch, refuse with 403 `same_user_cannot_post`.
3. Lock all its entries ordered by (created_at, id). Validate each one with the same rules as Step 2.3: balanced, accounts active and postable, and an open period for its date. Collect all failures. If there are any, refuse with 422 `batch_validation_failed`, listing each entry and reason. Nothing changes.
4. If the batch has a `control_total`, it must equal the sum of all entries' debits. Otherwise refuse with 422 `control_total_mismatch`, showing expected, actual, and the difference.
5. Post each entry through `Poster` in order, so numbers are consecutive and gap-free.
6. Mark the batch `posted` with posted_by and posted_at.
7. Write one batch audit record (batch number, entry numbers, totals) in addition to the usual per-entry records.

**Rules**
- Batch posting is all-or-nothing. A failure leaves every entry as a draft and consumes no numbers.
- A posted batch cannot be edited or deleted. Entries in it are corrected by reversal like any other posted entry.
- Switching `posting_mode` from `batch` to `realtime` is refused with `open_batches_exist` while any open batch exists. Switching to `batch` keeps existing drafts, which must be added to a batch before they can post.
- Admin and Finance can create and edit batches, add drafts, and post, subject to the second-poster setting.
- Keep batch items behind a small interface (validate and post) so Phase 3 documents such as invoices can join batches later. Do not build that registry now.

**Tests**
- Real-time: create-and-post works, `save_as_draft` works, and the number is assigned.
- Batch mode: creates drafts only, and individual posting is refused. Opening-balance and reversal entries still post individually.
- Add and remove entries, deleting a draft removes it from the batch, and deleting only works on an empty open batch.
- Post a batch with several entries: numbers are consecutive and gap-free.
- One invalid entry leaves everything unposted, all problems are listed, and no numbers are consumed.
- Control total match and mismatch.
- Second-poster rule on and off.
- **Concurrency:** two simultaneous posts of the same batch succeed exactly once. Two different batches posting at once yield unique, gap-free numbers.
- Mode switch is refused while open batches exist.
- Roles, cross-tenant isolation (including `batch_id` pointing at another company), the RLS guard test for the new table, and audit rows.

## Step 2.4: Reversal and copy

**Endpoints:** `POST /journal-entries/{id}/reverse` (body: `reversal_date`, `reason`), `POST /journal-entries/{id}/copy`.

**Rules**
- Reverse is Admin only. A reason is required.
- The reversal is a new posted entry with debits and credits swapped, `source_type = reversal`, `reverses_entry_id` set, and a description that names the original number and the reason. It goes through `Poster`, so it gets its own number.
- The original gets `reversed_by_entry_id`. Its lines stay unchanged.
- `reversal_date` must fall in an open period. The original's period may be closed. Default the date to today if it falls in an open period.
- An entry that is already reversed cannot be reversed again. A reversal entry cannot itself be reversed. To undo one, post a new entry.
- `copy` creates a new draft from any entry (same lines, today's date, no number). The UI uses it for the correct-by-reversal-and-recopy flow.
- Reports use all posted entries, so an original and its reversal cancel out.
- A reversal always posts immediately in both posting modes.

**Tests:** reverse a posted entry and check that balances return to zero; double reverse rejected; reversing a reversal rejected; closed original period allowed; closed reversal period rejected; Finance gets 403; copy produces a balanced draft; audit rows.

## Step 2.5: Closing and reopening periods and years

**Endpoints:** `POST /fiscal-periods/{id}/close`, `POST /fiscal-periods/{id}/reopen` (body: `reason`), `POST /fiscal-years/{id}/close`, `POST /fiscal-years/{id}/reopen` (body: `reason`).

**Rules**
- Admin only. Reopen requires a reason. All four actions are audited.
- Closing a period is refused while draft entries dated in that period exist. The error lists their IDs.
- Periods can be closed in any order.
- Closing a year requires all its periods to be closed.
- Reopening a period inside a closed year is refused until the year is reopened.
- Posting into a closed period fails with the error code `period_closed`. This was already enforced in Step 2.3, so add tests that prove it end to end.
- Draft entries inside an open batch also block closing. The error lists the draft IDs and batch IDs.

**Tests:** close, reopen, drafts block closing, year rules, post rejected after close and accepted after reopen, Finance gets 403, audit rows include the reason.

## Step 2.6: Ledger and trial balance

**Endpoints**
- `GET /accounts/{id}/ledger?from=&to=&page=&page_size=`: the opening balance before `from`, then each posted line in date order (entry number, date, description, memo, debit, credit, running balance), then the closing balance.
- `GET /reports/trial-balance?from=&to=&include_zero=&rollup=`: for each account, opening balance, period debits, period credits, and closing balance, plus totals and a `balanced` flag.

**Rules**
- Only posted lines count. Originals and reversals both count, so they net to zero.
- Amounts are strings. The ledger's running balance is expressed in the account's normal direction, so an asset with more debits shows positive.
- The trial balance shows opening and closing as a net amount in either the debit or the credit column. Opening balances are cumulative from the beginning of the books. They do not reset at year start, because year-end closing entries are not posted (see the decisions table).
- `rollup=true` adds header accounts with the sum of their children. The default lists postable accounts only.
- `include_zero` defaults to false.
- Order by account code. The date range may span fiscal years.
- Finance and Admin can read both.
- Both responses include `unposted_draft_count` and `open_batch_count`, so reports can warn that unposted entries are not included.

**Tests:** known fixtures with hand-calculated answers; the worked example from the roadmap document (four entries: owner invests 200,000, rent 30,000, a sale of 100,000 plus 15,000 VAT on credit, and the customer's 115,000 payment, giving 315,000 on each side) as a test; running balance correct across pages; reversal nets to zero; rollup totals; `balanced` is always true; cross-tenant isolation.

## Step 2.7: Opening balances

**Endpoints:** `POST /opening-balances/import` (CSV with `account_code,debit,credit`; supports `?dry_run=true`), `GET /opening-balances`.

**Rules**
- Admin only.
- A real import creates one **draft** entry with `source_type = opening_balance`, dated `opening_date` (a form field, which must fall in an open period). The user reviews it and posts it through the normal post endpoint.
- The dry run returns per-row errors (unknown code, header account, both amounts set, bad number) and the totals, and saves nothing. It warns when debits and credits differ and shows the difference.
- The draft may be unbalanced. Posting enforces balance as usual.
- Only one non-reversed opening-balance entry (draft or posted) may exist per company. A second import is refused until the first is deleted (draft) or reversed (posted).
- Customer and vendor sub-ledger balances are added in Phases 3 and 4. Accounts receivable and payable control balances come in here as plain lines for now.
- The opening-balance entry can be posted individually in either posting mode.

**Tests:** dry run changes nothing; valid import creates a draft; errors reported by row; second import refused; reversal allows a new import; posting works; roles; isolation; audit.

## Step 2.8: Frontend, fiscal setup and journal entries

- Fiscal years page: create a year (monthly or custom), and see periods with status badges.
- Journal entries list with filters for status, date range, account, and text, plus pagination.
- Entry form: header (date, description) and a line grid. The account picker searches by code or name and shows only active postable accounts. Debit and credit inputs accept decimals safely. The form shows live totals and the difference, supports keyboard entry (Tab and Enter to add a line), and saves drafts. The Post button is disabled until the entry balances. A version conflict shows a clear message with a reload option.
- Entry detail: number, status, lines, and this entry's audit history. Actions depend on role and state: Post, Reverse (Admin, with a reason dialog), Copy as draft, Delete draft.
- Show a clear badge for reversed and reversal entries, with links between them.
- Company settings: a posting mode toggle (Admin only) with a clear explanation of each mode, and the second-poster option.
- In real-time mode the entry form has Post and Save draft. In batch mode it has Save to batch with a batch picker.
- Batches list and a batch page: its entries, running totals, the control total input with the difference shown, per-entry issues, and a Post batch button. A failed post shows the list of problem entries with links.

**Tests:** Playwright flow covering create a year, create an entry, post it, reverse it as Admin, and confirm Finance cannot see the Reverse action.

## Step 2.9: Frontend, ledger, trial balance, opening balances, closing

- Account ledger page with a date range, running balance, and a link from each line to its entry.
- Trial balance page with a date range, rollup toggle, a balanced indicator, and CSV export.
- Period management: close and reopen with a confirmation and a reason, and a clear message listing blocking drafts.
- Year close and reopen.
- Opening balances wizard: choose date, upload CSV, review the dry-run table, create the draft, then review and post it.
- Trial balance and ledger show a banner in batch mode when unposted drafts or open batches exist, with a link to them.
- Period close shows blocking drafts and batches.

**Tests:** Playwright flow covering import opening balances, post, view the trial balance, close a period, and see a post rejected.

## Step 2.10: Hardening and demo data

- Property-style test: generate random valid entries, post and reverse some, and assert that the trial balance always balances and that account balances equal a plain sum of lines.
- Performance test: seed about 200,000 lines across two companies and measure the ledger and trial balance. The target is under one second each. Add indexes if needed and record the query plans in `docs/DECISIONS.md`.
- Extend the route inventory test so every new route has role and cross-tenant tests.
- Update the OpenAPI file. Extend `make seed` with a fiscal year, a template chart, and sample entries for two companies.
- Update `docs/STATUS.md` and the README ledger section.

## Phase 2 acceptance checklist

- [ ] A finance user can create, edit, post, and copy entries. An Admin can reverse them.
- [ ] A posted entry and its lines cannot be changed by the application, proven by raw SQL tests.
- [ ] Unbalanced entries cannot be posted, even by bypassing the service.
- [ ] Concurrent posting produces gap-free unique numbers.
- [ ] Posting into a closed period fails, and reopening allows it.
- [ ] The trial balance always balances and matches the hand-calculated fixtures.
- [ ] Opening balances can be imported, reviewed, and posted.
- [ ] Every new action is audited, and every new table has RLS and an isolation test.
- [ ] The performance targets are met.
- [ ] Real-time mode posts on save, and batch mode posts only through a batch.
- [ ] A failed batch post changes nothing and lists every problem.
- [ ] Batch posting keeps entry numbers consecutive and gap-free.

## Phase 2 decisions with defaults

Codex should use these defaults and log any change in `docs/DECISIONS.md`. Take the starred items to the finance specialist before building the step they affect.

| Decision | Default |
|---|---|
| Period generation | Gregorian monthly or custom ranges. Ethiopian 13-period generator deferred. * |
| Entry numbering | One continuous sequence per company, format `JE-000001`. * |
| Who can reverse | Admin only. A Finance request and approval flow is deferred. * |
| Year-end closing entries | Not posted. Reports will compute prior-year earnings. * |
| Deleting drafts | Allowed and audited. Posted entries are never deleted. |
| Closing a period with drafts | Refused until the drafts are posted or deleted. |
| Back-dating | Any date inside an open period is allowed. |
| Opening balances | One entry per company, imported as a draft, then posted. |
| Attachments on entries | Not in Phase 2. |
| Currency | Base currency only. |
| Posting mode | Company setting, default `realtime`. Batch mode groups drafts and posts them together. * |
| Batch posting failure | All-or-nothing, with every problem listed. * |
| Control total | Optional per batch. * |
| Second poster | Optional company setting, off by default. * |
| Batch numbering | `B-000001`, taken at creation, gaps allowed. |
| Batch mode exemptions | Opening-balance entries and reversals post individually. |
| Batches in later phases | Journal entries only now. Invoices and payments can join in Phase 3. |

---

# Phase 3: Customers and Sales (Receivables) (Steps 3.1 to 3.12)

**Goal:** bill customers and collect money. A finance user can set up customers and tax rates, issue invoices, record receipts, issue credit notes, and see who owes what and for how long. Every document posts a journal entry automatically.

**Done when:** every posted document creates a balanced journal entry, the accounts receivable balance in the ledger always equals the sum of customer balances, no allocation can exceed what is owed, and invoice, receipt, and credit note numbers have no gaps.

Step numbers use the phase first (Step 3.1, 3.2, and so on). The rules for this phase are in `AGENTS.md`. Before each step, read `docs/STATUS.md` and `docs/DECISIONS.md`.

## New module

A new module `partners` (schema `partners`) holds customers now and vendors in Phase 4. It calls `accounting` only through exported interfaces: `Poster` (create and post an entry), a reverser for document entries, and an account lookup and validation interface. It calls `audit` for every change. It never writes accounting tables.

## Roles for Phase 3

| Action | Admin | Finance |
|---|:---:|:---:|
| View customers, documents, aging, statements, reconciliation | Yes | Yes |
| Create and edit customers | Yes | Yes |
| Deactivate or reactivate customers | Yes | No |
| Create and edit draft invoices, receipts, credit notes | Yes | Yes |
| Post documents and allocate receipts or credit notes | Yes | Yes |
| Void a posted document | Yes | No |
| Manage tax rates and account mappings | Yes | No |
| Import customer opening balances | Yes | No |

## Money rules for all documents

- Line net = quantity times unit price, rounded half-up to 2 decimals.
- Line VAT = line net times rate divided by 100, rounded half-up to 2 decimals.
- Document totals are the sums of the rounded line values. The server is the source of truth for totals. The UI may preview them.
- Quantity and unit price use `NUMERIC(18,4)`. All other amounts use `NUMERIC(18,2)` and travel as strings in JSON.
- A document total must be above zero.

## Step 3.1: Tax rates, account mappings, control accounts

**Tables** (tenant tables: RLS in the same migration, isolation tests, unique `(company_id, id)`):
- `accounting.tax_rates`: id, company_id, name, rate `NUMERIC(7,4)` (a percentage, 0 to 100), kind (`vat` or `withholding`), applies_to (`sales`, `purchases`, `both`), account_id (nullable; for VAT on sales it is the output VAT liability account), is_active, created_at, updated_at. Unique on (company_id, name). A rate of 0 means zero-rated.
- `accounting.account_mappings`: company_id, key, account_id. Primary key on (company_id, key). Keys now: `accounts_receivable` (asset, postable) and `withholding_receivable` (asset, postable). Phase 4 adds the payable keys. The service validates the account type for each key.

**Endpoints:** `GET /tax-rates`, `POST /tax-rates`, `PATCH /tax-rates/{id}`, `POST /tax-rates/{id}/deactivate`, `POST /tax-rates/defaults` (creates `VAT 15%` and `Zero-rated 0%`, without an account until the Admin sets one), `GET /account-mappings`, `PUT /account-mappings/{key}`.

**Rules**
- Admin writes, Finance reads.
- A VAT rate used on a posted document cannot change its rate or account. Deactivate it and create a new one.
- Withholding rates are stored now so the UI can suggest withholding on receipts. They are used for posting in Phase 4.
- **Control accounts:** an account mapped as `accounts_receivable` refuses manual journal lines (error `control_account_manual_entry`). Only documents and opening-balance entries may post to it. Add the check inside the shared journal validation, based on the entry's `source_type`.
- A mapped account cannot be deactivated, deleted, retyped, or made a header.
- If the company has an account with subtype `accounts_receivable`, suggest it as the default mapping.
- Add nullable `partner_id` (a plain UUID, no foreign key) to `accounting.journal_lines`. Only document posting fills it.
- Extend the journal entry `source_type` values with `sales_invoice`, `receipt`, and `credit_note`. The manual reverse and copy endpoints must refuse entries whose source type is a document type (409 `managed_by_document`).

**Tests:** CRUD and roles; mapping type validation; manual line on the AR account refused, opening-balance entry allowed; mapped account cannot be deactivated; used VAT rate locked; reverse and copy refused for document entries; RLS guard and isolation; audit rows.

## Step 3.2: Customers

**Table:** `partners.customers` (tenant table): id, company_id, code (auto, `C-000001` from `number_sequences` key `customer`), name, tin, vat_registration_number, contact_name, phone, email, address, payment_terms_days (default 0), credit_limit (nullable), is_withholding_agent (boolean, default false), is_active, notes, created_by, created_at, updated_at. Unique on (company_id, code). Name is required.

**Endpoints:** `GET /customers` (search by name, code, TIN; filter active; paginated), `POST /customers`, `GET /customers/{id}`, `PATCH /customers/{id}`, `POST /customers/{id}/deactivate`, `POST /customers/{id}/reactivate`, `GET /customers/{id}/balance`.

**Rules**
- Customers are never deleted. An inactive customer cannot receive new documents but keeps its history.
- A duplicate TIN within a company returns a warning in the response, not an error.
- `balance` returns the invoices outstanding, the unapplied credits, and the net balance. It is computed from documents and allocations, never stored.
- The credit limit is a warning only. Posting an invoice that exceeds it succeeds and returns the warning `credit_limit_exceeded`.

**Tests:** CRUD, search, code sequencing, deactivation rules, balance computation (stubbed until documents exist), roles, isolation, audit rows.

## Step 3.3: Sales invoices

**Tables** (tenant tables, RLS and isolation tests):
- `partners.sales_invoices`: id, company_id, customer_id, invoice_number (nullable until posted), number_seq, invoice_date, due_date, status (`draft`, `posted`, `void`), reference, notes, subtotal, vat_total, total, journal_entry_id (nullable), is_opening (boolean, default false), external_number (nullable), version, created_by, created_at, updated_at, posted_by, posted_at, voided_by, voided_at, void_reason, void_entry_id. Composite foreign keys on `(company_id, customer_id)`.
- `partners.sales_invoice_lines`: id, company_id, invoice_id, line_number, description, quantity, unit_price, line_net, account_id (a revenue account), tax_rate_id (nullable), vat_amount, line_total.

**Endpoints:** `GET /sales-invoices` (filters: status, customer, date range, overdue, text; paginated), `POST /sales-invoices` (draft), `GET /sales-invoices/{id}`, `PUT /sales-invoices/{id}` (drafts only, needs `version`), `DELETE /sales-invoices/{id}` (drafts only), `POST /sales-invoices/{id}/post`, `POST /sales-invoices/{id}/void` (Admin, body: `reason`, optional `void_date`).

**Posting** runs in one transaction:
1. Lock the customer, then the invoice (`FOR UPDATE`). It must be a draft. The customer must be active.
2. Validate: at least one line (at most 200), every line account active, postable, and of type revenue, every tax rate active and applying to sales with an account set when the rate is above zero, the `accounts_receivable` mapping present, and `invoice_date` in an open period.
3. Recompute totals on the server.
4. Take the next number `INV-000001` from `number_sequences` key `sales_invoice`.
5. Post through `Poster` with `source_type = sales_invoice`. Debit accounts receivable for the total. Credit each revenue account for its net amount (aggregated by account). Credit each VAT account for its VAT (aggregated). Set `partner_id` on the AR line. The description names the invoice number and customer.
6. Store `journal_entry_id`, status `posted`, posted_by, and posted_at. Write the audit record.

**Void** (Admin only): requires status `posted`, no active allocations, and an open period for the void date (default today). Reverse the entry through the accounting reverser, set status `void`, and fill the void fields. The invoice number stays visible and is never reused. If the invoice has allocations, the user must issue a credit note or reverse the allocations first.

**Rules**
- Drafts are editable and deletable. Posted invoices are immutable. A mistake is corrected by void and re-issue, or by a credit note.
- `due_date` defaults to `invoice_date` plus the customer's payment terms. It cannot be earlier than the invoice date.
- Responses include `amount_allocated`, `balance_due`, and a derived `payment_status` (`unpaid`, `partially_paid`, `paid`, `overdue`). These are never stored.
- Lock order for any transaction touching several rows: customer, then invoices ordered by id, then number sequences. Never the reverse.
- Until Step 3.8 exists, posting mode is not enforced for documents.

**Tests:** create, edit, delete drafts; totals and rounding with hand-calculated fixtures (multiple lines, multiple VAT rates, zero-rated); post produces the expected balanced entry; numbers gap-free under 20 concurrent posts; a failed post consumes no number; closed period, inactive customer, bad account, and missing mapping rejected; void creates a reversal and keeps the number; void refused with allocations; posted invoice cannot be edited; roles; isolation; audit rows.

## Step 3.4: Receipts and allocation

**Tables** (tenant tables):
- `partners.receipts`: id, company_id, customer_id, receipt_number (nullable until posted), number_seq, receipt_date, account_id (cash or bank ledger account, an active postable asset), payment_method (`cash`, `bank_transfer`, `cheque`, `mobile_money`, `other`), reference, amount_received, withholding_amount (default 0), total_settled (amount received plus withholding, stored), status (`draft`, `posted`, `void`), journal_entry_id, notes, version, created_by, created_at, updated_at, posted_by, posted_at, voided_by, voided_at, void_reason, void_entry_id.
- `partners.allocations`: id, company_id, customer_id, invoice_id, receipt_id (nullable), credit_note_id (nullable), amount, status (`pending`, `active`, `reversed`), applied_on (date), reversed_on (nullable date), created_by, created_at. Exactly one of `receipt_id` and `credit_note_id` is set. Composite foreign keys on every reference.

**Endpoints:** `GET /receipts`, `POST /receipts` (draft, may include proposed `allocations`), `GET /receipts/{id}`, `PUT /receipts/{id}` (drafts only), `DELETE /receipts/{id}` (drafts only), `POST /receipts/{id}/post`, `POST /receipts/{id}/void` (Admin), `POST /receipts/{id}/allocations` (body: `invoice_id`, `amount`; posted receipts with an unapplied balance), `DELETE /allocations/{id}` (reverses an active allocation).

**Posting:** number `RCT-000001` (key `receipt`). Journal: debit the chosen cash or bank account for `amount_received`. Debit the `withholding_receivable` account for `withholding_amount` when it is above zero (the mapping must exist). Credit accounts receivable for `total_settled`, with `partner_id` set. Pending allocations become active with `applied_on = receipt_date`.

**Rules**
- An allocation must target a posted invoice of the same customer, and its amount cannot exceed the invoice's current balance due. The sum of a receipt's allocations cannot exceed `total_settled`. Lock the invoices in id order before checking.
- The unallocated remainder of a receipt stays as an unapplied credit on the customer. The AR credit is already posted. Allocating later changes no journal entry.
- Void (Admin only): refused unless... the receipt is posted. It reverses the entry and reverses all its allocations (`reversed_on` set), so the invoices become due again.
- Reversing an allocation sets `status = reversed` and `reversed_on`. Allocations are never deleted.
- `withholding_amount` is only allowed when the customer is a withholding agent, or when an Admin sets `force_withholding: true` (audited).
- **Database backstop:** a deferred constraint trigger rejects any state where active allocations on an invoice exceed its total, or allocations on a receipt exceed its `total_settled`.
- A receipt can be created for an inactive customer only by an Admin.

**Tests:** post a receipt with full, partial, and no allocation; overpayment leaves unapplied credit; withholding posts to the right accounts; allocation exceeding the balance rejected; **concurrency:** two receipts allocating to the same invoice at once cannot over-allocate; void reverses allocations and re-opens invoices; reverse a single allocation; trigger backstop through raw SQL; numbering gap-free; roles; isolation; audit rows.

## Step 3.5: Credit notes

**Tables:** `partners.credit_notes` (same columns as invoices, plus `original_invoice_id` nullable and `reason` required, number `CN-000001`, key `credit_note`) and `partners.credit_note_lines` (same shape as invoice lines). Tenant tables, RLS, composite foreign keys. Credit note allocations use `partners.allocations`.

**Endpoints:** the same set as invoices: `GET /credit-notes`, `POST /credit-notes`, `GET /credit-notes/{id}`, `PUT`, `DELETE` (drafts), `POST /credit-notes/{id}/post`, `POST /credit-notes/{id}/void` (Admin), plus `POST /credit-notes/{id}/allocations`.

**Posting:** debit each revenue account for its net amount, debit each VAT account for its VAT, credit accounts receivable for the total with `partner_id` set. The source type is `credit_note`.

**Rules**
- A credit note linked to an invoice cannot, together with earlier credit notes for it, exceed that invoice's total.
- Allocation works as for receipts. Pending allocations (for example to the original invoice) become active at posting. The sum cannot exceed the credit note total, and an invoice's balance due cannot go below zero.
- The unallocated remainder is an unapplied credit on the customer.
- Void (Admin only) needs no active allocations and reverses the entry.
- Refunding cash to a customer is out of scope. Record it as a manual journal entry for now. Refunds need the Phase 4 payments machinery.

**Tests:** post, allocate, partial and over-credit limits, void rules, VAT correctness on credits, numbering, roles, isolation, audit rows.

## Step 3.6: Customer opening balances

**Endpoints:** `POST /customers/opening-balances/import` (CSV with `customer_code,external_number,invoice_date,due_date,amount`, supports `?dry_run=true`), `GET /customers/opening-balances/check`.

**Rules**
- Admin only.
- Each row creates a posted invoice with `is_opening = true`, the given `external_number`, a single total and no lines, and **no journal entry**. The company's opening-balance journal entry (Step 2.7) already holds the AR total.
- Dates must be on or before the opening date. Only positive amounts are accepted. Customers' opening credits are out of scope. Record them as a credit note dated after cut-over.
- The dry run reports per-row errors (unknown customer, bad date, bad amount, duplicate external number for the same customer) and the total, and saves nothing.
- `check` compares the sum of opening invoices with the AR amount in the posted opening-balance entry and shows the difference. A difference is a warning, not an error. The reconciliation report in Step 3.7 will show it as well.
- Opening invoices are included in aging, statements, allocation, and receipts like normal invoices. They cannot be voided.

**Tests:** dry run saves nothing; import creates the invoices; row errors; duplicate rows; check matches and mismatches; receipts can be allocated to opening invoices; roles; isolation; audit rows.

## Step 3.7: Aging, statements, and reconciliation

**Endpoints**
- `GET /reports/receivables-aging?as_of=&customer_id=&basis=`: one row per customer with buckets Not yet due, 1 to 30, 31 to 60, 61 to 90, and over 90 days overdue, the balance due, unapplied credits, and net balance, plus grand totals. `basis` is `due_date` (default) or `invoice_date`.
- `GET /customers/{id}/statement?from=&to=`: opening balance, then invoices, receipts, and credit notes in date order with a running balance, then the closing balance.
- `GET /reports/receivables-reconciliation?as_of=`: the accounts receivable balance from the ledger, the total of customer balances, the difference, and the same figures per customer using `journal_lines.partner_id`. A `reconciled` flag is true when the difference is zero.

**Rules**
- Historical results must be correct. An invoice counts if `invoice_date` is on or before `as_of` and it was not voided on or before `as_of`. An allocation counts if `applied_on` is on or before `as_of` and it was not reversed on or before `as_of`.
- Unapplied credits are shown in their own column and are not netted into the age buckets.
- Draft documents are excluded.
- Opening invoices are included.
- Finance and Admin can read all three.

**Tests:** hand-calculated fixtures for every bucket boundary; as-of dates before and after receipts, voids, and allocation reversals; statement running balance; reconciliation equals zero after any sequence of invoices, receipts, credits, and voids; reconciliation shows a difference when opening invoices do not match; isolation.

## Step 3.8: Posting mode and batches for documents

Depends on Step 2.3b. Before starting, read `docs/STATUS.md` and `docs/DECISIONS.md` to see how batches were actually built, and adapt this step to that design. Record the adaptation in `docs/DECISIONS.md`.

**Tasks**
- Add a small registry in `accounting`: a batch item type provides `Preview` (the journal lines it would create), `Validate`, and `Post`. `partners` registers `sales_invoice`, `receipt`, and `credit_note`. Journal entries are an item type too.
- Add nullable `batch_id` (composite foreign key on `(company_id, batch_id)`) to the three document tables.
- In batch mode, `post` on a document is refused with 409 `batch_mode_requires_batch`. In real-time mode, documents keep posting individually, and the create form offers Save and post.
- The batch endpoints list items of all types. `POST /journal-batches/{id}/entries` is generalized, or a sibling `POST /journal-batches/{id}/items` takes `{item_type, item_id}`.
- Batch posting validates every item of every type, collecting all failures. It then posts items ordered by `(created_at, id)` in one transaction, all-or-nothing, as in Step 2.3b. Document numbers and entry numbers are all gap-free.
- The control total compares against the sum of the debit totals of the journal entries the items will create.
- The second-poster setting applies.
- Voids always post immediately in both modes.

**Tests:** batch with mixed items posts in order; one invalid document blocks the whole batch and consumes no numbers; batch mode refuses single posting; real-time unaffected; control total with documents; concurrency on one batch; roles; isolation; audit rows.

## Step 3.9: PDF output

**Endpoints:** `GET /sales-invoices/{id}/pdf`, `GET /credit-notes/{id}/pdf`, `GET /receipts/{id}/pdf`, `GET /customers/{id}/statement/pdf?from=&to=`.

**Rules**
- Generate PDFs on the server with a pure-Go library (record the choice in `docs/DECISIONS.md`). Do not add a headless browser.
- An invoice shows the company name, TIN, and address; the customer name, TIN, and address; invoice number, date, and due date; lines with quantity, price, net, VAT, and total; a VAT summary by rate; the grand total; and the notes. Draft documents carry a DRAFT watermark and void documents a VOID watermark.
- Latin text only for now. Amharic fonts are out of scope.
- The layout is a generic template. Required tax-authority formats (fiscal machine or e-invoice) are not built. Record that in `docs/DECISIONS.md`.
- Finance and Admin can download. The response sets a safe filename such as `INV-000012.pdf`.

**Tests:** the PDF is generated and non-empty for each type; watermark for draft and void; filename; roles; cross-tenant access denied; text extraction check for the number and total.

## Step 3.10: Frontend, customers, tax settings, invoices

- Settings pages (Admin): tax rates with the defaults button, and account mappings with a clear explanation of each key.
- Customers: list with search and an active filter, create and edit form, a detail page with balance, tabs for invoices, receipts, credit notes, and statement, and deactivate or reactivate for Admin.
- Invoice form: customer picker (active customers only), invoice and due dates (due date follows the customer's terms), a line grid with description, quantity, unit price, a revenue account picker, and a tax rate select, live totals as a preview, and Save draft, Save and post (real-time mode), or Add to batch (batch mode).
- Invoice list with filters for status, customer, date range, and overdue, and payment status badges.
- Invoice detail: lines, totals, the linked journal entry, allocations, PDF download, and Post, Void (Admin, reason dialog), Copy as draft, and Delete draft actions that depend on role and state. Void invoices are clearly marked.
- Show credit-limit warnings after posting.

**Tests:** Playwright flow covering set up a mapping and rates, create a customer, create and post an invoice, download the PDF, void it as Admin, and confirm Finance cannot see Void.

## Step 3.11: Frontend, receipts, credit notes, opening balances, reports

- Receipt form: customer, date, bank or cash account, method, reference, amount received, withholding amount (suggested from withholding rates when the customer is a withholding agent), and an allocation grid listing the customer's open invoices with a Allocate oldest first button. It shows the unapplied remainder clearly.
- Apply an unapplied receipt or credit note later from its detail page, and reverse an allocation.
- Credit note form, built like the invoice form, with an optional original invoice and auto-suggested allocation.
- Receipts and credit notes lists and detail pages with PDF, Post, and Void.
- Opening balances wizard: upload CSV, review the dry-run table, import, and view the check against the ledger.
- Receivables aging report with bucket table, a toggle for the aging basis, drill-down to a customer's open items, and CSV export.
- Customer statement page with a date range and PDF download.
- Reconciliation panel: ledger AR balance, customer total, difference, and a per-customer table of differences.
- Batch screens now list documents of all types (when Step 3.8 is done).

**Tests:** Playwright flow covering import opening invoices, post a receipt that allocates part of an invoice, view the aging report, view the statement, and check that the reconciliation shows zero.

## Step 3.12: Hardening and demo data

- Invariant test: generate random sequences of invoices, receipts (with withholding and overpayments), credit notes, allocations, reversals of allocations, and voids. After every operation assert that the AR balance in the ledger equals the sum of customer balances, that no invoice has a negative balance due, and that the trial balance still balances.
- Concurrency suite: simultaneous allocations on the same invoice, simultaneous posts in the same company, and a batch post running alongside single posts. There must be no deadlocks, no over-allocation, and no gaps in any number series.
- Performance: seed about 20,000 invoices and 20,000 allocations across two companies. Aging, statements, and reconciliation should each take under one second. Add indexes if needed and record the query plans in `docs/DECISIONS.md`.
- Extend the route inventory test so every new route has role and cross-tenant tests.
- Update the OpenAPI file. Extend `make seed` with customers, tax rates, mappings, and sample documents for two companies.
- Update `docs/STATUS.md` and the README.

## Phase 3 acceptance checklist

- [ ] A finance user can create customers, invoices, receipts, and credit notes, and post and allocate them. An Admin can void them.
- [ ] Every posted document creates a balanced journal entry, and document entries cannot be reversed or edited directly.
- [ ] Manual journal lines on the accounts receivable account are refused.
- [ ] The AR balance in the ledger equals the sum of customer balances after any sequence of operations, proven by the invariant test.
- [ ] No allocation can exceed what is owed, even under concurrency, and the database backstop holds.
- [ ] Invoice, receipt, and credit note numbers are gap-free, and voided numbers stay visible.
- [ ] Aging and statements are correct for historical dates.
- [ ] Customer opening balances can be imported and checked against the opening journal entry.
- [ ] PDFs download for invoices, credit notes, receipts, and statements.
- [ ] Real-time and batch posting modes both work for documents.
- [ ] Every new action is audited, and every new table has RLS and an isolation test.

## Phase 3 decisions with defaults

Use these defaults and log any change in `docs/DECISIONS.md`. Take the starred items to the finance specialist before building the step they affect.

| Decision | Default |
|---|---|
| VAT | Standard rate 15% plus a zero-rated option. The Admin enters rates and accounts. * |
| Withholding by customers | Recorded on the receipt as an amount, posted to a withholding receivable account. * |
| Withholding rates | Not preloaded. The Admin enters them. * |
| Rounding | Half-up to 2 decimals, per line. * |
| Invoice numbering | One continuous sequence per company, `INV-000001`. * |
| Receipt and credit note numbering | `RCT-000001` and `CN-000001`, one sequence each. * |
| Aging basis | Days overdue from the due date. Invoice date is available as an option. * |
| Aging buckets | Not due, 1 to 30, 31 to 60, 61 to 90, over 90. * |
| Credit limit | Warning only. |
| Overpayments | Stay as unapplied credit on the customer. Refunds are manual journal entries for now. |
| Void | Admin only, only when no active allocations exist. The number stays visible. |
| Invoice revenue accounts | Revenue-type accounts only. * |
| Opening customer balances | Open invoices only, no journal entry. Opening credits are out of scope. |
| Tax-authority invoice format | Not built. Generic PDF template. * |
| Currency | Base currency only. |
| Attachments on documents | Not in Phase 3. |

---

# Phase 4: Vendors and Purchases (Payables) (Steps 4.1 to 4.13)

**Goal:** record what the company owes and pay it. A finance user can set up vendors, enter purchase bills, pay them with the right withholding tax, issue debit notes, record refunds, and see who the company owes and when it is due. Every document posts a journal entry automatically.

**Done when:** every posted document creates a balanced journal entry, the accounts payable balance in the ledger always equals the sum of vendor balances, the credits posted to the withholding payable account by vendor payments always equal the withholding taken on posted payments, no allocation can exceed what is owed, and bill, payment, and debit note numbers have no gaps.

Step numbers use the phase first (Step 4.1, 4.2, and so on). The rules for this phase are in `AGENTS.md`. Before each step, read `docs/STATUS.md` and `docs/DECISIONS.md`. Phase 4 reuses the Phase 3 patterns (documents, allocations, numbering, batches, PDFs). If the existing code differs from what this plan assumes, adapt to the code and log the difference in `docs/DECISIONS.md`.

## Module

Vendors and payables documents live in the existing `partners` module. It calls `accounting` only through exported interfaces (`Poster`, the document reverser, account validation) and calls `audit` for every change.

## Roles for Phase 4

| Action | Admin | Finance |
|---|:---:|:---:|
| View vendors, documents, aging, statements, reconciliation | Yes | Yes |
| Create and edit vendors | Yes | Yes |
| Deactivate or reactivate vendors | Yes | No |
| Create and edit draft bills, payments, debit notes, refunds | Yes | Yes |
| Post documents and allocate payments or debit notes | Yes | Yes |
| Void a posted document | Yes | No |
| Manage payable account mappings and input VAT accounts | Yes | No |
| Import vendor opening balances | Yes | No |

## Money rules

The Phase 3 money rules apply unchanged: line net is quantity times unit price, VAT is calculated per line, all rounding is half-up to 2 decimals per line, totals are the sums of the rounded lines, the server is the source of truth, and amounts travel as strings.

## Step 4.1: Payable mappings, input VAT, control accounts

**Schema changes**
- `accounting.tax_rates`: add nullable `input_account_id` (composite foreign key). For a VAT rate that applies to purchases, this is the **input VAT** account (an asset, postable). The existing `account_id` stays the output VAT account for sales.
- `accounting.account_mappings`: allow two new keys. `accounts_payable` (liability, postable) and `withholding_payable` (liability, postable). The service validates the type for each key.

**Rules**
- A VAT rate above zero that applies to purchases (or both) needs an `input_account_id` before it can be used on a bill. Check this at posting, not at save.
- A rate that is used on a posted document cannot change its rate or either account.
- **Control accounts:** extend the Phase 3 rule. An account mapped as `accounts_payable` refuses manual journal lines (`control_account_manual_entry`). Only documents, refunds, and opening-balance entries may post to it.
- `withholding_payable` is **not** a control account. The company settles it with the tax authority through an ordinary manual journal entry (debit withholding payable, credit bank).
- Mapped accounts cannot be deactivated, deleted, retyped, or made a header.
- Suggest an account with subtype `accounts_payable` as the default payable mapping.
- Extend journal `source_type` with `purchase_bill`, `vendor_payment`, `debit_note`, and `refund`. Reverse and copy are refused for these (409 `managed_by_document`).

**Endpoints:** `PUT /account-mappings/{key}` accepts the new keys. `PATCH /tax-rates/{id}` accepts `input_account_id`.

**Tests:** mapping type validation; manual line on the payable account refused, opening-balance entry allowed; withholding payable accepts manual lines; mapped account cannot be deactivated; used rate locked including the input account; reverse and copy refused for the new source types; RLS guard and isolation; audit rows; roles.

## Step 4.2: Vendors

**Table:** `partners.vendors` (tenant table: RLS in the same migration, isolation tests, unique `(company_id, id)`): id, company_id, code (`V-000001` from `number_sequences` key `vendor`), name, tin, vat_registration_number, contact_name, phone, email, address, bank_name, bank_account_number, payment_terms_days (default 0), default_withholding_rate_id (nullable), is_active, notes, created_by, created_at, updated_at. Unique on (company_id, code). Name is required.

**Endpoints:** `GET /vendors` (search by name, code, TIN; filter active; paginated), `POST /vendors`, `GET /vendors/{id}`, `PATCH /vendors/{id}`, `POST /vendors/{id}/deactivate`, `POST /vendors/{id}/reactivate`, `GET /vendors/{id}/balance`.

**Rules**
- Vendors are never deleted. An inactive vendor cannot receive new documents and keeps its history.
- `default_withholding_rate_id` must be a withholding rate that applies to purchases or both.
- A duplicate TIN within a company returns a warning, not an error.
- `balance` returns bills outstanding, unapplied credits, and the net balance. It is computed from documents, allocations, and refunds, never stored.
- Bank details are plain text. Do not validate them.

**Tests:** CRUD, search, code sequencing, default withholding rate validation, deactivation rules, balance (stubbed until documents exist), roles, isolation, audit rows.

## Step 4.3: Purchase bills

**Tables** (tenant tables, RLS and isolation tests):
- `partners.purchase_bills`: id, company_id, vendor_id, bill_number (nullable until posted, `BILL-000001`), number_seq, vendor_invoice_number (the supplier's own number, required), bill_date, due_date, status (`draft`, `posted`, `void`), notes, subtotal, vat_total, total, journal_entry_id, is_opening (default false), version, created_by, created_at, updated_at, posted_by, posted_at, voided_by, voided_at, void_reason, void_entry_id. Composite foreign keys on `(company_id, vendor_id)`.
- `partners.purchase_bill_lines`: id, company_id, bill_id, line_number, description, quantity, unit_price, line_net, account_id (an expense or asset account), tax_rate_id (nullable), vat_amount, line_total.
- A partial unique index on `(company_id, vendor_id, lower(vendor_invoice_number))` for bills whose status is not `void`.

**Endpoints:** `GET /purchase-bills` (filters: status, vendor, date range, due date range, overdue, text; paginated), `POST /purchase-bills` (draft), `GET /purchase-bills/{id}`, `PUT /purchase-bills/{id}` (drafts only, needs `version`), `DELETE /purchase-bills/{id}` (drafts only), `POST /purchase-bills/{id}/post`, `POST /purchase-bills/{id}/void` (Admin, body: `reason`, optional `void_date`).

**Posting** runs in one transaction:
1. Lock the vendor, then the bill (`FOR UPDATE`). It must be a draft and the vendor must be active.
2. Validate: at least one line (at most 200); every line account active, postable, of type expense or asset, and not a mapped control account; every tax rate active, applying to purchases, with an `input_account_id` when the rate is above zero; the `accounts_payable` mapping present; `bill_date` in an open period.
3. Recompute totals on the server.
4. Take the next number from `number_sequences` key `purchase_bill`.
5. Post through `Poster` with `source_type = purchase_bill`. Debit each line account for its net amount (aggregated by account). Debit each input VAT account for its VAT (aggregated). Credit accounts payable for the total, with `partner_id` set to the vendor. The description names the bill number and vendor.
6. Store `journal_entry_id`, status `posted`, posted_by, posted_at, and write the audit record.

**Void** (Admin only): requires status `posted`, no active allocations, and an open period for the void date (default today). Reverse the entry through the document reverser. The bill number stays visible and is never reused.

**Rules**
- A duplicate vendor invoice number for the same vendor (case-insensitive, ignoring voided bills) is refused with 409 `duplicate_vendor_invoice`, on both save and post.
- `due_date` defaults to `bill_date` plus the vendor's payment terms and cannot be earlier than the bill date.
- Responses include `amount_allocated`, `balance_due`, and a derived `payment_status` (`unpaid`, `partially_paid`, `paid`, `overdue`).
- Input VAT is always treated as recoverable and posts to the rate's input account. Non-recoverable VAT is not handled.
- Lock order: vendor, then bills ordered by id, then number sequences.

**Tests:** create, edit, delete drafts; totals and rounding fixtures; post produces the expected balanced entry; duplicate vendor invoice refused; numbers gap-free under 20 concurrent posts; failed post consumes no number; closed period, inactive vendor, bad account type, missing mapping, and missing input account rejected; void creates a reversal and keeps the number; void refused with allocations; posted bill cannot be edited; roles; isolation; audit rows.

## Step 4.4: Vendor payments and allocation (with withholding)

**Tables** (tenant tables):
- `partners.vendor_payments`: id, company_id, vendor_id, payment_number (`PAY-000001`, key `vendor_payment`), number_seq, payment_date, account_id (cash or bank, an active postable asset), payment_method (`cash`, `bank_transfer`, `cheque`, `mobile_money`, `other`), reference, amount_paid, withholding_amount (default 0), total_settled (amount paid plus withholding, stored), status (`draft`, `posted`, `void`), journal_entry_id, notes, version, created_by, created_at, updated_at, posted_by, posted_at, voided_by, voided_at, void_reason, void_entry_id.
- `partners.payable_allocations`: id, company_id, vendor_id, bill_id, payment_id (nullable), debit_note_id (nullable), amount, status (`pending`, `active`, `reversed`), applied_on, reversed_on (nullable), created_by, created_at. Exactly one of `payment_id` and `debit_note_id` is set. Composite foreign keys on every reference.

**Endpoints:** `GET /vendor-payments`, `POST /vendor-payments` (draft, may include proposed `allocations`), `GET /vendor-payments/{id}`, `PUT /vendor-payments/{id}` (drafts only), `DELETE /vendor-payments/{id}` (drafts only), `POST /vendor-payments/{id}/post`, `POST /vendor-payments/{id}/void` (Admin), `POST /vendor-payments/{id}/allocations` (body: `bill_id`, `amount`), `DELETE /payable-allocations/{id}` (reverses an active allocation).

**Posting:** number `PAY-000001`. Journal: debit accounts payable for `total_settled` with `partner_id` set to the vendor. Credit the chosen cash or bank account for `amount_paid`. Credit `withholding_payable` for `withholding_amount` when it is above zero (the mapping must exist). Pending allocations become active with `applied_on = payment_date`.

**Rules**
- An allocation must target a posted bill of the same vendor, and its amount cannot exceed the bill's current balance due. The sum of a payment's allocations cannot exceed `total_settled`. Lock bills in id order before checking.
- The unallocated remainder stays as an unapplied credit on the vendor (a prepayment). Allocating it later changes no journal entry.
- `withholding_amount` must be zero or more and cannot exceed `total_settled`. The server does not check it against a rate. The form suggests it (see Step 4.12).
- Void (Admin only) requires a posted payment. It reverses the entry and reverses all its allocations, so the bills become due again. A payment with a posted refund cannot be voided.
- Allocations are never deleted. Reversing one sets `status = reversed` and `reversed_on`.
- **Database backstop:** a deferred constraint trigger rejects any state where active allocations on a bill exceed its total, or allocations on a payment exceed its `total_settled`.
- A payment for an inactive vendor can be created only by an Admin.
- No bank balance check. Paying more than the account holds is allowed.

**Tests:** post a payment with full, partial, and no allocation; prepayment leaves unapplied credit; withholding posts to the right accounts and the withholding payable balance matches; allocation exceeding the balance rejected; **concurrency:** two payments allocating to the same bill at once cannot over-allocate; void reverses allocations and reopens bills; reverse a single allocation; trigger backstop through raw SQL; numbering gap-free; roles; isolation; audit rows.

## Step 4.5: Debit notes

**Tables:** `partners.debit_notes` (same columns as bills, plus `original_bill_id` nullable and `reason` required, number `DN-000001`, key `debit_note`, and the supplier's reference as optional `vendor_reference`) and `partners.debit_note_lines` (same shape as bill lines). Tenant tables, RLS, composite foreign keys. Allocations use `partners.payable_allocations`.

**Endpoints:** the same set as bills: `GET /debit-notes`, `POST /debit-notes`, `GET /debit-notes/{id}`, `PUT`, `DELETE` (drafts), `POST /debit-notes/{id}/post`, `POST /debit-notes/{id}/void` (Admin), plus `POST /debit-notes/{id}/allocations`.

**Posting:** debit accounts payable for the total with `partner_id` set. Credit each line account for its net amount. Credit each input VAT account for its VAT. Source type `debit_note`.

**Rules**
- In this system a **debit note reduces what the company owes a vendor** (a return or price correction). It does not mean an extra charge.
- A debit note linked to a bill cannot, together with earlier debit notes for it, exceed the bill's total.
- Allocation works as for payments. The sum cannot exceed the debit note total, and a bill's balance due cannot go below zero. The unallocated remainder is an unapplied credit on the vendor.
- Void (Admin only) needs no active allocations and no posted refund against it.

**Tests:** post, allocate, partial and over-credit limits, VAT correctness, void rules, numbering, roles, isolation, audit rows.

## Step 4.6: Refunds (customer and vendor)

This step also fixes a gap in Phase 3: customer refunds could not be recorded, because accounts receivable refuses manual journal lines. It changes Phase 3 code, so review the diff for balances, statements, and aging carefully.

**Table:** `partners.refunds` (tenant table): id, company_id, direction (`customer` or `vendor`), customer_id (nullable), vendor_id (nullable, exactly one set to match the direction), refund_number (`RF-000001`, key `refund`), number_seq, refund_date, account_id (cash or bank, an active postable asset), payment_method, reference, amount, source_receipt_id, source_credit_note_id, source_payment_id, source_debit_note_id (exactly one set, and it must match the direction and the partner), status (`draft`, `posted`, `void`), journal_entry_id, notes, version, created_by, created_at, updated_at, posted_by, posted_at, voided_by, voided_at, void_reason, void_entry_id. Composite foreign keys on every reference.

**Endpoints:** `GET /refunds`, `POST /refunds`, `GET /refunds/{id}`, `PUT`, `DELETE` (drafts), `POST /refunds/{id}/post`, `POST /refunds/{id}/void` (Admin).

**Posting:** a customer refund pays cash back to a customer: debit accounts receivable (`partner_id` = customer), credit the bank or cash account. A vendor refund receives cash from a vendor: debit the bank or cash account, credit accounts payable (`partner_id` = vendor). Source type `refund`.

**Rules**
- A refund consumes the **unapplied remainder** of its source document. Remainder = source total (for a receipt or payment, `total_settled`) minus its active allocations minus its posted, non-void refunds. A refund amount cannot exceed the remainder. Lock the source before checking.
- Update Phase 3 code so customer balances, statements, aging unapplied credits, and the receivables reconciliation use the remainder and include refunds. A receipt or credit note with a posted refund cannot be voided (409 `has_refunds`).
- Void (Admin only) reverses the entry and returns the remainder.
- **Database backstop:** a deferred constraint trigger rejects any state where a source's allocations plus refunds exceed its total.
- Refunds go through `Poster` and the document reverser. Reverse and copy are refused.

**Tests:** customer refund against an unapplied receipt and an unapplied credit note; vendor refund against a prepayment and a debit note; refund larger than the remainder rejected; allocating after a partial refund respects the smaller remainder; void restores the remainder; void of the source refused while a refund exists; the receivables reconciliation stays at zero after refunds; trigger backstop through raw SQL; concurrency (a refund and an allocation racing on the same source); numbering; roles; isolation; audit rows.

## Step 4.7: Vendor opening balances

**Endpoints:** `POST /vendors/opening-balances/import` (CSV with `vendor_code,external_number,bill_date,due_date,amount`, supports `?dry_run=true`), `GET /vendors/opening-balances/check`.

**Rules**
- Admin only.
- Each row creates a posted bill with `is_opening = true`, `vendor_invoice_number` set from `external_number`, a single total and no lines, and **no journal entry**. The company's opening-balance entry (Step 2.7) already holds the AP total.
- Dates must be on or before the opening date. Only positive amounts. Opening prepayments to vendors are out of scope: record them as a payment dated after cut-over.
- The dry run reports per-row errors (unknown vendor, bad date, bad amount, duplicate external number for the same vendor) and the total, and saves nothing.
- `check` compares the sum of opening bills with the accounts payable amount in the posted opening-balance entry and shows the difference as a warning.
- Opening bills appear in aging, statements, and allocation. They cannot be voided.

**Tests:** dry run saves nothing; import creates the bills; row errors; duplicates; check matches and mismatches; payments can be allocated to opening bills; roles; isolation; audit rows.

## Step 4.8: Aging, statements, and reconciliation

**Endpoints**
- `GET /reports/payables-aging?as_of=&vendor_id=&basis=`: one row per vendor with buckets Not yet due, 1 to 30, 31 to 60, 61 to 90, and over 90 days overdue, balance due, unapplied credits, and net balance, plus grand totals. `basis` is `due_date` (default) or `bill_date`.
- `GET /vendors/{id}/statement?from=&to=`: opening balance, then bills, payments, debit notes, and refunds in date order with a running balance, then the closing balance.
- `GET /reports/payables-reconciliation?as_of=`: the accounts payable balance from the ledger, the total of vendor balances, the difference, and the same per vendor using `partner_id`, with a `reconciled` flag.
- The bills list also accepts `due_from` and `due_to`, so users can see what is due in a given week.

**Rules**
- Historical results must be correct, using the same as-of rules as receivables: a bill counts if its date is on or before `as_of` and it was not voided on or before it; an allocation or refund counts if applied on or before `as_of` and not reversed or voided on or before it.
- Unapplied credits are shown in their own column. Drafts are excluded. Opening bills are included.
- Finance and Admin can read all of these.

**Tests:** hand-calculated fixtures for every bucket boundary; as-of dates around payments, voids, refunds, and allocation reversals; statement running balance; reconciliation equals zero after any sequence of operations; mismatch shown when opening bills differ from the opening entry; isolation.

## Step 4.9: Posting mode and batches for payables documents

Depends on Steps 2.3b and 3.8. Read `docs/STATUS.md` and `docs/DECISIONS.md` to see how the batch registry was built, and adapt this step to it.

**Tasks**
- Implement BatchItemProvider for purchase_bill, vendor_payment, debit_note, and refund, the same way partners does for sales documents. Use the existing /journal-batches/{id}/items endpoints.
- Add nullable `batch_id` (composite foreign key) to those four tables.
- In batch mode, `post` on these documents is refused with 409 `batch_mode_requires_batch`. In real-time mode they post individually.
- Batch posting validates every item of every type, collects all failures, posts in `(created_at, id)` order in one transaction, and is all-or-nothing. All number series stay gap-free.
- Voids always post immediately in both modes.

**Tests:** a batch with mixed receivables and payables items posts in order; one invalid item blocks the whole batch and consumes no numbers; batch mode refuses single posting; real-time unaffected; concurrency on one batch; roles; isolation; audit rows.

## Step 4.10: PDF output

**Endpoints:** `GET /vendor-payments/{id}/pdf` (payment voucher), `GET /debit-notes/{id}/pdf`, `GET /vendors/{id}/statement/pdf?from=&to=`.

**Rules**
- Use the same PDF approach as Phase 3.
- The **payment voucher** shows the company and vendor, payment number, date, method, and reference, the bills settled with the amount applied to each, the amount paid, the withholding amount, the total settled, and signature lines for prepared by, approved by, and received by.
- Draft documents carry a DRAFT watermark and void documents a VOID watermark.
- A formal withholding certificate for the vendor is not built. The voucher shows the amount only. Record this in `docs/DECISIONS.md`.
- Latin text only. Finance and Admin can download.

**Tests:** each PDF is generated and non-empty; watermarks; filename; roles; cross-tenant access denied; text extraction check for the number and amounts.

## Step 4.11: Frontend, vendors, settings, bills

- Settings (Admin): add the payable mappings to the account mappings screen, and an input VAT account field on tax rates. Warn clearly when a rate cannot be used on bills because the input account is missing.
- Vendors: list with search and an active filter, create and edit form (including the default withholding rate), a detail page with balance and tabs for bills, payments, debit notes, and statement, and deactivate or reactivate for Admin.
- Bill form: vendor picker (active vendors only), supplier invoice number with an inline duplicate warning, bill and due dates (due date follows the vendor's terms), a line grid with description, quantity, unit price, an expense or asset account picker, and a tax rate select, live totals as a preview, and Save draft, Save and post (real-time mode), or Add to batch (batch mode).
- Bills list with filters for status, vendor, date range, due date range, and overdue, and payment status badges.
- Bill detail: lines, totals, the linked journal entry, allocations, and Post, Void (Admin, reason dialog), Copy as draft, and Delete draft actions that depend on role and state.

**Tests:** Playwright flow covering set up mappings and rates, create a vendor, create and post a bill, see the duplicate warning, void it as Admin, and confirm Finance cannot see Void.

## Step 4.12: Frontend, payments, debit notes, refunds, opening balances, reports

- Payment form: vendor, date, bank or cash account, method, reference, amount paid, withholding amount, and an allocation grid listing the vendor's open bills with Allocate oldest first. The form **suggests** the withholding amount: the vendor's default withholding rate times the net (before VAT) part of the allocated bills, which the user can overwrite. It shows the unapplied remainder.
- Apply an unapplied payment or debit note later from its detail page, and reverse an allocation.
- Debit note form, built like the bill form, with an optional original bill.
- Refund form for both directions: pick the customer or vendor, then the source document with its remaining amount.
- Lists and detail pages for payments, debit notes, and refunds with PDF, Post, and Void.
- Vendor opening balances wizard: upload CSV, review the dry-run table, import, and view the check against the ledger.
- Payables aging report with bucket table, a toggle for the aging basis, drill-down to open bills, and CSV export. A due-this-week view from the bills list filters.
- Vendor statement page with a date range and PDF download.
- Payables reconciliation panel.
- Batch screens list payables documents too.
- Write docs/PHASE_4_MANUAL_TESTS.md in the same style as the Phase 3 guide, covering Steps 4.1 to 4.12 end to end, including a withholding payment, a refund, and the reconciliation check.

**Tests:** Playwright flow covering import opening bills, post a payment with withholding that allocates part of a bill, view the aging report, view the statement, and check that the reconciliation shows zero.

## Step 4.13: Hardening and demo data

- **Invariant test (also covers Phase 3):** generate random sequences of invoices, bills, receipts, payments (with withholding and overpayments), credit and debit notes, allocations, allocation reversals, refunds, and voids. After every operation assert that the AR balance equals the sum of customer balances, the AP balance equals the sum of vendor balances, the credits posted to withholding payable by vendor-payment entries, net of voids, equal the sum of withholding on posted, non-void payments (manual settlement entries are excluded because they debit the account), no document has a negative balance due, and the trial balance still balances.
- **Concurrency suite:** simultaneous allocations to one bill, a refund racing an allocation, simultaneous posts in one company, and a batch post alongside single posts. No deadlocks, no over-allocation, no gaps in any number series.
- **Performance:** seed about 20,000 bills and 20,000 allocations across two companies. Aging, statements, and reconciliation should each take under one second. Add indexes if needed and record the query plans in `docs/DECISIONS.md`.
- Extend the route inventory test so every new route has role and cross-tenant tests.
- Update the OpenAPI file. Extend `make seed` with vendors, bills, payments, and a withholding rate for two companies.
- Update `docs/STATUS.md` and the README.

## Phase 4 acceptance checklist

- [ ] A finance user can create vendors, bills, payments, debit notes, and refunds, and post and allocate them. An Admin can void them.
- [ ] Every posted document creates a balanced journal entry. Document entries cannot be reversed or edited directly.
- [ ] Manual journal lines on the accounts payable account are refused. The withholding payable account accepts them.
- [ ] The AP balance equals the sum of vendor balances, and the AR balance equals the sum of customer balances, after any sequence of operations.
- [ ] The credits posted to withholding payable by vendor payments (net of voids) equal the withholding taken on posted, non-void payments. The account's balance itself can be lower, because manual settlement entries debit it.
- [ ] No allocation or refund can exceed what is owed or available, even under concurrency, and the database backstop holds.
- [ ] A duplicate supplier invoice number is refused.
- [ ] Bill, payment, debit note, and refund numbers are gap-free.
- [ ] Aging and statements are correct for historical dates.
- [ ] Vendor opening balances can be imported and checked against the opening entry.
- [ ] Payment vouchers, debit notes, and statements download as PDFs.
- [ ] Real-time and batch modes both work for payables documents.
- [ ] Every new action is audited, and every new table has RLS and an isolation test.

## Phase 4 decisions with defaults

Use these defaults and log any change in `docs/DECISIONS.md`. Take the starred items to the finance specialist before building the step they affect.

| Decision | Default |
|---|---|
| When withholding is applied | At payment time, not at the bill. * |
| Withholding base | The net amount before VAT. The form suggests it and the user can overwrite. * |
| Withholding rates | Not preloaded. The Admin enters them, and each vendor can have a default. * |
| Withholding settlement with the tax authority | A manual journal entry against the withholding payable account. * |
| Input VAT | Always recoverable. Non-recoverable VAT is not handled. * |
| Bill and payment approval | No approval workflow. The batch second-poster setting is the only control. * |
| Duplicate supplier invoice | Refused. * |
| Numbering | `BILL-000001`, `PAY-000001`, `DN-000001`, `RF-000001`, one sequence each. * |
| Debit note meaning | Reduces what is owed to a vendor. * |
| Refunds | Supported in both directions against the unapplied remainder of a source document. |
| Prepayments to vendors | Supported as an unapplied payment remainder. |
| Bank balance check on payments | None. |
| Withholding certificates | Not built. The voucher shows the amount. * |
| Opening vendor balances | Open bills only, no journal entry. Opening prepayments are out of scope. |
| Cheque printing and payment runs | Not built. |
| Attachments (scanned supplier invoices) | Not in Phase 4. |
| Currency | Base currency only. |

---

# Phase W: Public Website (Steps W.1 to W.8)

**Goal:** a public marketing site that explains the product, looks polished and modern, and sends visitors to sign up. It should impress in a live demo on a laptop and on a phone.

**Done when:** the home page, features, pricing, about, contact, privacy, and terms pages are live in the web app, the hero and sections animate smoothly, every page works with animations switched off, Lighthouse scores are at least 90 for performance and 95 for accessibility and SEO on mobile, and no page claims a feature that is not built.

Step numbers use the phase letter (Step W.1, W.2, and so on). Marketing work changes only `web/`, except the optional Step W.8.

## Where it lives

- Same Next.js app, in a route group `web/src/app/(marketing)/` with its own layout. Public routes: `/`, `/features`, `/pricing`, `/about`, `/contact`, `/privacy`, `/terms`, plus `sitemap.xml` and `robots.txt`.
- The app's authentication middleware must treat these as public. A signed-in visitor sees an Open app button instead of Sign in. Existing Playwright specs that assume `/` redirects to login must be updated, and the change logged in `docs/DECISIONS.md`.
- Components live in `web/src/components/marketing/`. All text lives in `web/src/content/marketing.ts` so copy can change without touching components. The product name, tagline, contact email, and links live in `web/src/config/brand.ts`.
- Marketing CSS variables are prefixed `--mk-` and scoped to the marketing layout, so nothing leaks into the app screens.
- Use the `motion` package (Framer Motion) as the only animation library, plus CSS keyframes. Do not add three.js, GSAP, Lottie, or video.

## Honesty rules

- Mention only what is built: double-entry ledger with posted-entry locking, fiscal periods, journal batches and real-time or batch posting, customers and invoices, vendors and bills, receipts and payments with withholding, credit and debit notes, refunds, VAT, aging, statements, trial balance, opening-balance and chart CSV import, multi-company isolation, roles, audit trail, PDFs.
- Mark as **Coming soon**: bank reconciliation, financial statements (income statement, balance sheet, cash flow), subscription billing, Ethiopian calendar display.
- No customer logos, testimonials, user counts, certifications, uptime figures, or encryption claims. No prices. Any sample numbers inside mock screens carry a small "Sample data" label.
- Working product name: `Mizan` (Amharic for balance), stored only in `brand.ts`. Confirm the real name before launch.

## Design direction

| Token | Value |
|---|---|
| Ink (dark background) | `#0B1220` |
| Deep teal (dark gradient end) | `#0F2A3A` |
| Primary emerald | `#0E7C66` (text and buttons on light) |
| Bright emerald | `#34D399` (accents on dark) |
| Indigo highlight | `#6366F1` (secondary accents) |
| Light background | `#F7F8FA`, cards `#FFFFFF`, borders `#E5E7EB` |
| Warning amber | `#F59E0B` |

- Fonts through `next/font`: Plus Jakarta Sans for headings, Inter for body, JetBrains Mono for numbers (use `tabular-nums`). Include a system fallback stack.
- Layout: max width 1200px, 8px spacing grid, generous whitespace, 16px to 24px radius on cards, soft layered shadows. H1 uses `clamp(2.5rem, 5vw + 1rem, 4.5rem)`.
- Rhythm: dark hero, light sections, one dark section (security), light FAQ, dark call-to-action band.
- Contrast must meet WCAG AA. Visible keyboard focus rings everywhere.

## Motion rules

- Easing `cubic-bezier(0.22, 1, 0.36, 1)`. Durations 400 to 700 ms. Stagger children by 60 to 80 ms.
- Scroll reveal: opacity 0 to 1 and translateY 24px to 0, once per element, through one shared `Reveal` component.
- Animate only `transform` and `opacity` (plus CSS gradients). No layout-shifting animation.
- Count-up numbers take 1.2 s and start when visible.
- Pointer parallax and tilt only on screens 1024px and wider.
- Pause looping animations when they leave the viewport or the tab is hidden.
- A `useMotionOk()` hook returns false when `prefers-reduced-motion` is set. In that case every component renders its final static state with no movement.

## Page map

**Home (`/`)**, in order:
1. Sticky navigation: logo, Features, How it works, Security, Pricing, Sign in, Get started. Solid background after scrolling 40px. Mobile menu.
2. Hero (Step W.2).
3. Capability strip: four short claims with icons.
4. Accountability story: "Who changed this?" (Step W.3).
5. Feature bento grid (Step W.3).
6. How it works in four steps (Step W.3).
7. Product showcase with tabs (Step W.4).
8. Accounting you can trust, with the balance animation (Step W.4).
9. Security and isolation, dark section (Step W.4).
10. Moving from Peachtree and working in birr (Step W.4).
11. Roadmap strip: Now, Next, Later (Step W.4).
12. FAQ accordion, call-to-action band, footer (Step W.4).

**Other pages:** Features (every area in detail), Pricing (early access, no prices), About, Contact, Privacy and Terms (clearly marked draft, pending legal review).

## Copy deck

Use this copy. Do not invent statistics.

- **Hero headline:** Books you can trust. Every change on the record.
- **Hero subhead:** Cloud accounting for growing companies. A double-entry ledger, receivables, payables, and an audit trail that shows who did what, and when.
- **Calls to action:** Get started (primary), See how it works (secondary).
- **Capability strip:** Audit trail on every change. Each company's data kept apart. VAT and withholding built in. Post as you go, or in batches.
- **Accountability story:** title Who changed this number? Body: In most small-company software, nobody can say. Here every create, edit, post, and void is written to an append-only log: who, when, and the old and new values.
- **Accounting-first:** title Debits equal credits. Always. Body: Entries must balance before they post. Posted entries can never be edited, only reversed. Closed months stay closed.
- **Security:** title Your data stays yours. Points: Companies are isolated at the database level. Roles enforced on the server. An audit log nobody can edit. Passwords stored with Argon2id hashing.
- **Peachtree section:** title Moving from Peachtree? Body: Bring your chart of accounts, customers, vendors, and opening balances with CSV import, then run side by side before you switch. Works in birr, with VAT and withholding tax.
- **Pricing page:** Early access. We are finalizing monthly and yearly plans. Tell us about your company and we will get in touch.
- **FAQ questions:** Who is it for? How do I get access? Can I import from Peachtree? How are my records protected? What happens when I make a mistake in a posted entry? Does it support VAT and withholding tax? What is coming next? How will pricing work?

## Step W.1: Foundations

**Tasks**
- Create the `(marketing)` route group, layout, navigation (with mobile menu and scrolled state), and footer.
- Add `brand.ts`, `marketing.ts`, the design tokens scoped under the marketing layout, and the three fonts.
- Install `motion`. Build `useMotionOk`, `Reveal`, `Section`, `Container`, `Button`, `Badge`, and `SectionHeading` components.
- Update middleware so the public routes need no login. Show Open app for signed-in visitors.
- Add `metadata` defaults (title template, description, Open Graph, `metadataBase` from an env variable), `robots.ts`, `sitemap.ts`, and a styled `not-found` page for marketing routes.
- Stub pages for every route with real headings so navigation works.

**Done when:** all routes load with the navigation and footer, existing app screens look unchanged, existing Playwright specs pass, and `make lint` and `make build` pass.

## Step W.2: Hero

**Layout:** dark gradient background with a faint grid and a slow drifting emerald glow (CSS only). Two columns on desktop: headline, subhead, two buttons, and three small badges on the left. On mobile the visual stacks below the text.

**Animated product visual (`HeroProductDemo`):** a browser-style window containing a mock journal entry, built from HTML and CSS (no images, no screenshots). It plays this timeline:
1. 0.0 s: the window scales in and fades up.
2. 0.8 s: the title New journal entry appears and three lines enter one after another: Bank, debit 115,000.00; Sales, credit 100,000.00; VAT payable, credit 15,000.00. Amounts count up.
3. 2.6 s: a totals row shows Debits and Credits. A badge changes from amber Unbalanced to green Balanced with one soft pulse.
4. 3.4 s: the Post button presses, and a stamp Posted JE-000042 scales in.
5. 4.0 s: an audit toast slides in from the right with initials and the text Selam K. posted JE-000042, just now. A floating Trial balance card nearby counts up and shows a Balanced check.
6. After a pause the sequence resets. Loop three times, then hold the final state.

**Details**
- Mark the mock `aria-hidden` and give the section a plain-text description for screen readers. Add a small Sample data label.
- Pointer parallax on the floating cards (desktop only).
- Reduced motion shows the final state with no movement.
- Pause when off-screen or when the tab is hidden.

**Done when:** the hero looks polished at 360px, 768px, 1280px, and 1920px widths, the timeline matches the above, and there is no layout shift while it plays.

## Step W.3: Home sections, part 1

- **Capability strip** with four icon items (use lucide-react icons).
- **Who changed this?** A vertical timeline of five audit events that reveal one by one while scrolling, with a before and after value highlighted in each. One event shows a posted entry being reversed. Sample data label.
- **Feature bento grid** with eight cards of varied sizes: Audit trail, Multi-company isolation, Real-time or batch posting, Receivables, Payables, VAT and withholding, Period locking, and Imports. Each card has an icon, a two-line description, and a small animated detail on hover (a glow border that follows the pointer, or a mini illustration). Two further cards, Bank reconciliation and Financial statements, carry a Coming soon badge and a muted style.
- **How it works:** four numbered steps (Register your company, We review and approve it, Set up and invite your team, Start recording). A connecting line draws itself as the section scrolls into view.

**Done when:** all sections reveal smoothly, keyboard focus order is sensible, and the layout holds from 360px to 1920px.

## Step W.4: Home sections, part 2

- **Product showcase:** a tabbed panel (Journal entries, Receivables, Payables, Audit log). Each tab shows a mock screen built from components (`MockJournalList`, `MockAgingTable`, `MockBillsList`, `MockAuditFeed`) with a short caption. Tab content cross-fades. Arrow-key navigation between tabs.
- **Debits equal credits:** an animated balance scale, or two bars that grow and settle at equal height when scrolled into view, with a checklist (entries must balance, posted entries are locked, closed months stay closed).
- **Security section (dark):** four cards with the points from the copy deck. A subtle animated lock or shield graphic made from SVG paths that draw on scroll.
- **Peachtree and birr section:** a simple graphic of CSV files flowing into the app, plus the three bullets.
- **Roadmap strip:** three columns (Now, Next, Later) with items and badges.
- **FAQ accordion** (accessible, one open at a time), **call-to-action band** with the headline Ready to see your books clearly?, and a footer with links, a copyright line, and a draft legal note.

**Done when:** the full home page scrolls top to bottom without jank, and every tab, accordion, and button works with the keyboard.

## Step W.5: Inner pages

- **Features:** one section per area (Accounting core, Receivables, Payables, Tax, Controls and audit, Team and roles, Imports and PDFs), each with a short explanation, a bullet list of capabilities, and a mock visual. Reuse the mock components.
- **Pricing:** a single Early access card, a what-is-included list (everything in the product), a Coming soon list, and the pricing FAQ. No prices.
- **About:** the mission in three short paragraphs, and the principles (accountability, accuracy, simplicity). Add a Built in Ethiopia note only if the owner confirms the wording.
- **Contact:** the contact email from `brand.ts` as a mailto link, plus a form that opens a prefilled mailto. If Step W.8 is done, the form posts to the real lead endpoint instead.
- **Privacy and Terms:** short draft texts, each with a visible banner: Draft, pending legal review.

**Done when:** every page has a unique title, description, and heading structure, and no page makes a claim outside the honesty rules.

## Step W.6: Polish and performance

- Responsive pass at 360, 768, 1024, 1440, and 1920px. Fix overflow, tap targets (at least 44px), and navigation behavior.
- Performance budget: first-load JS for the home route under 200 KB gzipped, no large hero images, fonts through `next/font`, heavy sections lazy-loaded with `next/dynamic`.
- Accessibility: heading order, landmarks, labels, focus rings, contrast, alt text, skip link.
- SEO assets: Open Graph and Twitter image generated with `next/og`, favicon and app icons, canonical URLs, structured data for the organization.
- Style the 404 page.

**Done when:** Lighthouse mobile on the production build gives at least 90 performance and 95 accessibility, best practices, and SEO for `/`, `/features`, and `/pricing`. Record the scores in `docs/DECISIONS.md`.

## Step W.7: Tests and demo checklist

- Playwright: each public route returns 200, shows its main heading, has no console errors, and has working internal links. Navigation works on a mobile viewport. Signed-in visitors see Open app. The Get started button leads to the sign-up page.
- A reduced-motion test: with `prefers-reduced-motion` emulated, the hero shows its final state and nothing animates.
- An accessibility check with `@axe-core/playwright` on `/`, `/features`, and `/pricing`, with no serious or critical violations.
- Write `docs/DEMO_CHECKLIST.md`: run `next build && next start`, test on a phone on the same network, clear caches, prepare a 30-second screen recording as a backup, and list the pages to show in order.

## Step W.8 (optional): Demo data and lead capture

**Demo data.** Make `make seed` create an already-approved demo company, `Demo Trading PLC`. Refuse to run when `APP_ENV=production`, and make it idempotent. Create an Admin and a Finance user (credentials from environment variables, printed once), the trading template chart, a fiscal year, tax rates and mappings, three customers, three vendors, and about ten posted documents (invoices, a receipt with partial allocation, a bill, a payment with withholding, a credit note) plus one draft of each, so every screen has content. Seed through the same service functions the API uses, not raw SQL. Write `docs/DEMO_SCRIPT.md` with a five-minute walkthrough.

**Lead capture.** Add a global table `platform.leads` (id, name, email, company, message, source, created_at), `POST /api/v1/public/leads` (no login, strict validation, per-IP rate limit, a honeypot field, and an email notification to `LEADS_NOTIFY_EMAIL`), and a platform-admin list endpoint `GET /platform/leads`. Tests for validation, rate limit, and roles.

## Phase W acceptance checklist

- [ ] The seven public pages are live, responsive, and consistent in design.
- [ ] The hero demo plays the full sequence and holds its final state.
- [ ] Every animation has a reduced-motion fallback, and nothing animates while off-screen.
- [ ] No claim on any page goes beyond what is built, and unbuilt features say Coming soon.
- [ ] Lighthouse and axe targets are met, with scores recorded.
- [ ] The app's existing screens and tests are unaffected.
- [ ] The demo checklist exists, and (if W.8 is done) `make seed` produces a complete demo company.

## Phase W decisions with defaults

| Decision | Default |
|---|---|
| Location | Same Next.js app, route group `(marketing)`. |
| Product name | Working name `Mizan`, changed only in `brand.ts`. * |
| Pricing | No prices. Early access page. * |
| Animation library | `motion` plus CSS. No 3D, video, or Lottie. |
| Imagery | Coded mock screens, no stock photos. |
| Theme | Fixed light and dark sections, no theme toggle. |
| Languages | English only. |
| Contact | mailto link, real lead capture only in Step W.8. |
| Legal pages | Drafts, flagged for legal review. * |

---

# Phase 5: Banking and Cash (Steps 5.1 to 5.11)

**Goal:** know what is in every bank and cash account and prove it against the bank. A finance user can register bank accounts, record deposits, withdrawals, and transfers, import bank statements, and reconcile each month until the difference is zero.

**Done when:** every bank transaction posts a balanced journal entry, a completed reconciliation proves that the ledger balance equals the statement balance plus outstanding deposits minus outstanding payments, a ledger line can be cleared only once, a transaction that has been reconciled cannot be voided without first undoing the reconciliation, and bank transaction numbers have no gaps.

Step numbers use the phase first (Step 5.1, 5.2, and so on). The rules for this phase are in `AGENTS.md`. Before each step, read `docs/STATUS.md`, and read `docs/DECISIONS.md` only where it applies. If the existing code differs from what this plan assumes, adapt to the code and log the difference in `docs/DECISIONS.md`.

## New module

A new module `banking` (schema `banking`). It posts only through `accounting.Poster` and the document reverser. It reads ledger data only through exported `accounting` functions (list posted lines for an account, balance as of a date). It never writes accounting tables. It calls `audit` for every change. `accounting` learns about banking only through small interfaces that `banking` implements and `main.go` wires (the same pattern as the tax rate usage checker).

## How reconciliation works here

All money movements on a bank account already reach the ledger: receipts, vendor payments, refunds, bank transactions, manual entries, and the opening balance. Reconciliation matches those **ledger lines on the bank's ledger account** against the bank statement. It never needs to know which document created a line.

- **Signed amount of a ledger line** = debit minus credit on the bank account. Money in is positive, money out is negative.
- **Starting point.** Each bank account is activated for reconciliation with a start date and the bank statement balance at that date. Deposits in transit and outstanding payments at that date are entered as opening items. The system proves the start: statement balance plus signed opening items must equal the ledger balance at the start date.
- **Session.** For a statement date and ending balance, the user ticks the items that appear on the statement. Cleared balance = beginning balance + sum of ticked items. Difference = statement ending balance minus cleared balance. Completion requires a difference of zero.
- **Beginning balance** = the previous completed reconciliation's statement ending balance, or the starting statement balance for the first one.
- **Proof.** For any completed reconciliation: ledger balance as of the statement date = statement ending balance + uncleared items as of that date (deposits positive, payments negative).
- Cleared status lives only in banking tables. Ledger lines never change.

## Roles for Phase 5

| Action | Admin | Finance |
|---|:---:|:---:|
| View bank accounts, transactions, statements, reconciliations, reports | Yes | Yes |
| Create, edit, deactivate bank accounts | Yes | No |
| Set up and activate reconciliation (start point, opening items) | Yes | No |
| Create and edit draft bank transactions, post them | Yes | Yes |
| Void a bank transaction | Yes | No |
| Import statements, delete an unmatched statement | Yes | Yes |
| Create, tick, and complete a reconciliation | Yes | Yes |
| Undo a completed reconciliation | Yes | No |

## Step 5.1: Bank accounts

**Table** `banking.bank_accounts` (tenant table: RLS in the same migration, isolation tests, unique `(company_id, id)`): id, company_id, name, kind (`bank` or `cash`), account_id (the ledger account, composite foreign key), bank_name, account_number, default_fee_account_id (nullable), default_interest_account_id (nullable), import_profile (JSONB, nullable), reconcile_start_date, reconcile_start_balance, reconcile_activated_by, reconcile_activated_at (all nullable), is_active, notes, version, created_by, created_at, updated_at. Unique on (company_id, account_id) and (company_id, name).

**Endpoints:** `GET /bank-accounts`, `POST /bank-accounts`, `GET /bank-accounts/{id}`, `PATCH /bank-accounts/{id}` (needs `version`), `POST /bank-accounts/{id}/deactivate`, `POST /bank-accounts/{id}/reactivate`, `GET /bank-accounts/{id}/balance?as_of=`.

**Rules**
- Admin writes, Finance reads.
- The ledger account must be active, postable, of type asset, not mapped as a control account, and not linked to another bank account. Suggest accounts with subtype `bank` or `cash` in the create form.
- A linked ledger account cannot be deactivated, deleted, retyped, or made a header. Add this to the existing mapped-account guard through a `LinkedAccountChecker` interface that `banking` implements.
- Default fee accounts must be active postable expense accounts. Default interest accounts must be active postable revenue accounts.
- Cash accounts (`kind = cash`) cannot have statements or reconciliations. They can be used in transactions and transfers.
- Deactivation requires a zero ledger balance and no draft transactions. Return the blocking reason.
- `balance` returns the ledger balance as of the date (default today) from the ledger, never stored.
- Add the `ClearedLineChecker` interface to `accounting` with a default that always answers no. It is implemented in Step 5.5.

**Tests:** CRUD and roles; account type and control account rules; linked account guard; duplicate links refused; deactivation rules; balance as of dates; isolation; RLS guard; audit rows.

## Step 5.2: Bank transactions (deposits, withdrawals, transfers)

**Table** `banking.bank_transactions` (tenant table): id, company_id, kind (`deposit`, `withdrawal`, `transfer`), bank_account_id, counter_account_id (nullable), to_bank_account_id (nullable), txn_date, amount (above zero), reference, description, number (nullable until posted), number_seq, status (`draft`, `posted`, `void`), journal_entry_id, batch_id (nullable, composite foreign key to journal batches), version, created_by, created_at, updated_at, posted_by, posted_at, voided_by, voided_at, void_reason, void_entry_id. Check constraints per kind: deposit and withdrawal need `counter_account_id` and no `to_bank_account_id`; transfer needs `to_bank_account_id`, a different account, and no counter account.

**Endpoints:** `GET /bank-transactions` (filters: kind, status, bank account, date range, text; paginated), `POST /bank-transactions` (draft), `GET /bank-transactions/{id}`, `PUT /bank-transactions/{id}` (drafts only, needs `version`), `DELETE /bank-transactions/{id}` (drafts only), `POST /bank-transactions/{id}/post`, `POST /bank-transactions/{id}/void` (Admin, body: `reason`).

**Posting** (one transaction): lock the bank accounts (by id), then the transaction, validate, take a number (`DEP-000001`, `WDL-000001`, `TRF-000001`, keys `bank_deposit`, `bank_withdrawal`, `bank_transfer`), and post through `Poster` with `source_type = bank_transaction`:
- Deposit: debit the bank account's ledger account, credit the counter account.
- Withdrawal: debit the counter account, credit the bank account's ledger account.
- Transfer: debit the destination bank account's ledger account, credit the source's.

**Rules**
- Bank accounts must be active. The counter account must be active and postable, must not be a control account (use receipts and payments for those), and must not be linked to a bank account (use a transfer).
- The date must fall in an open period. Amounts are strings.
- Void (Admin only) reverses the entry through the document reverser and keeps the number. Once Step 5.5 exists, it is refused with `has_cleared_bank_lines` when the line is cleared.
- Reverse and copy on these journal entries are refused with `managed_by_document`. Add `bank_transaction` to the document source types.
- Batch mode: register `bank_transaction` as a batch item type. In batch mode a single post is refused with `batch_mode_requires_batch`. Voids post immediately.
- Bank charges and VAT on charges are posted gross to the counter account. No tax split.
- No balance check. An overdrawn account is allowed.

**Tests:** create, edit, delete drafts; posting entries for each kind; invalid counter accounts; same-account transfer refused; closed period; numbering gap-free under 20 concurrent posts; failed post consumes no number; void keeps the number; batch mode refusal and mixed batch posting; roles; isolation; audit rows; reverse and copy refused.

## Step 5.3: Bank statements

**Tables** (tenant tables):
- `banking.bank_statements`: id, company_id, bank_account_id, period_from, period_to, opening_balance (nullable), closing_balance (nullable), file_name, file_hash, line_count, imported_by, imported_at. Unique on (bank_account_id, file_hash).
- `banking.bank_statement_lines`: id, company_id, statement_id, bank_account_id, line_number, txn_date, description, reference, amount (signed: in positive, out negative), balance_after (nullable), line_hash, status (`unmatched`, `matched`, `ignored`). Unique on (bank_account_id, line_hash) to avoid duplicates across overlapping files. The hash covers date, amount, description, reference, balance, and an occurrence counter, so identical lines inside one file are kept.

**Endpoints:** `PUT /bank-accounts/{id}/import-profile`, `POST /bank-accounts/{id}/statements/import` (multipart: `file`, `mapping`, `dry_run`), `GET /bank-accounts/{id}/statements`, `GET /bank-statements/{id}` (paginated lines), `PATCH /bank-statement-lines/{id}` (set `ignored` or `unmatched`), `DELETE /bank-statements/{id}`.

**Rules**
- Bank accounts of kind `bank` only. File: UTF-8 CSV (a byte order mark is allowed), at most 5 MB and 5,000 lines.
- The mapping names the columns: date (with a format such as `DD/MM/YYYY`, `YYYY-MM-DD`, or `MM/DD/YYYY`), description, reference (optional), balance (optional), and either one amount column (signed) or separate debit (money out) and credit (money in) columns. It sets the decimal and thousands separators. The mapping is saved as the account's import profile.
- Dry run returns the first 20 parsed lines, row errors, the number of lines that would be skipped as duplicates, and a check of opening balance plus sum of amounts against the closing balance (a warning only).
- A real import is all-or-nothing. Lines whose hash already exists are skipped and counted, not errors.
- Statement lines are reference data. They never change the ledger and are never edited, except for the ignored flag.
- A statement can be deleted only when none of its lines are matched in a completed reconciliation. The deletion is audited.
- Both roles can import. All dates are Gregorian.

**Tests:** signed amounts and separate debit and credit columns; date formats; separators; byte order mark; duplicate file refused; overlapping files skip duplicate lines; identical lines in one file kept; dry run saves nothing; bad rows reported; balance check warning; delete rules; cash account refused; roles; isolation; audit rows.

## Step 5.4: Reconciliation setup

**Table** `banking.opening_items` (tenant table): id, company_id, bank_account_id, kind (`deposit_in_transit` or `outstanding_payment`), item_date, reference, description, amount (above zero; the signed value is positive for deposits and negative for payments), cleared_in_reconciliation_id (nullable), created_by, created_at.

**Endpoints:** `GET /bank-accounts/{id}/reconciliation-setup`, `PUT /bank-accounts/{id}/reconciliation-setup` (start_date, start_balance), `POST /bank-accounts/{id}/opening-items`, `DELETE /opening-items/{id}`, `POST /bank-accounts/{id}/reconciliation-setup/activate`.

**Rules**
- Admin only. Bank accounts of kind `bank` only.
- The setup response shows the ledger balance as of the start date, the start statement balance, the signed total of opening items, and `difference = start_balance + opening items total - ledger balance`.
- Activation requires a difference of exactly zero, and then sets the activation fields. After activation the start date, start balance, and opening items can no longer change, and ledger lines dated on or before the start date count as cleared.
- Opening items must be dated on or before the start date and can be deleted only before activation.
- **Back-dating guard.** After activation, posting a journal line to the bank's ledger account dated on or before the start date is refused with `before_reconciliation_start`. Add a `BankPostingGuard` interface to `accounting` that `Poster` calls for each line, implemented by `banking`.
- Activation is audited, with the proof figures in the audit entry.

**Tests:** difference calculation; activation refused when not zero and allowed when zero; locked after activation; back-dated posting refused after activation and allowed before; item validation; roles; isolation; audit rows.

## Step 5.5: Reconciliation sessions

**Tables** (tenant tables):
- `banking.reconciliations`: id, company_id, bank_account_id, reconciliation_number (nullable until completed, `REC-000001`, key `reconciliation`), statement_id (nullable), statement_date, statement_ending_balance, beginning_balance, status (`draft`, `completed`, `undone`), version, created_by, created_at, updated_at, completed_by, completed_at, undone_by, undone_at, undo_reason.
- `banking.reconciliation_items`: id, company_id, reconciliation_id, bank_account_id, journal_line_id (nullable), opening_item_id (nullable), signed_amount, statement_line_id (nullable), is_active (true while the reconciliation is draft or completed). Exactly one of `journal_line_id` and `opening_item_id` is set.
- Partial unique indexes: one active item per (company_id, journal_line_id) and per (company_id, opening_item_id), and only one draft reconciliation per bank account.

**Endpoints:** `POST /bank-accounts/{id}/reconciliations` (statement_date, statement_ending_balance, optional statement_id), `GET /bank-accounts/{id}/reconciliations`, `GET /reconciliations/{id}`, `PUT /reconciliations/{id}` (statement_date, ending balance; drafts only, needs `version`), `POST /reconciliations/{id}/items` (body: `tick` and `untick` lists of `{type, id}`), `POST /reconciliations/{id}/complete`, `DELETE /reconciliations/{id}` (drafts only), `POST /reconciliations/{id}/undo` (Admin, body: `reason`).

**Candidate items:** posted ledger lines on the bank's ledger account with an entry date after the start date and on or before the statement date, that are not cleared in another active reconciliation, plus uncleared opening items dated on or before the statement date. The response gives each item's date, number, description, source, signed amount, and ticked state, and the totals: beginning balance, cleared total, cleared balance, difference, and counts of ticked and unticked items.

**Rules**
- The statement date must be after the previous completed reconciliation's date and not before the start date.
- A draft is created with **reversal pairs** pre-ticked: when an entry and its reversal both qualify, they net to zero and are ticked together (the user can untick).
- Ticking a line already cleared elsewhere fails with `already_cleared`. When two sessions tick the same line at once, exactly one wins, enforced by the unique index.
- **Complete** (Admin or Finance) requires `difference = 0.00`. In one transaction it locks the bank account, the reconciliation, and the ticked lines (ordered by id), rechecks the sums, assigns `REC-000001`, marks the items final, sets `cleared_in_reconciliation_id` on ticked opening items, and writes the audit record with the totals.
- **Undo** (Admin only, reason required) works only on the latest completed reconciliation of the bank account. It frees its items and marks it `undone`. Completed reconciliations are otherwise immutable.
- **Void guard.** Implement `ClearedLineChecker`: reversing or voiding any entry that has an actively cleared bank line is refused with 409 `has_cleared_bank_lines`, with the reconciliation numbers in `details`. This covers manual reversal and the void endpoints of invoices, bills, receipts, vendor payments, refunds, credit notes, debit notes, and bank transactions.
- **Database backstops:** a trigger refuses moving a reconciliation to `completed` unless `statement_ending_balance = beginning_balance + sum of its active item amounts`; a trigger refuses any change to items of a completed reconciliation; a trigger on `accounting.journal_entries` refuses setting `reversed_by_entry_id` when any line of the entry is actively cleared.
- Lock order: bank account, then reconciliation, then ledger lines ordered by id, then number sequences.

**Tests**
- Draft creation, candidate list, ticking, difference arithmetic, completion refused with a nonzero difference and allowed at zero.
- Reversal pairs pre-ticked.
- A cleared line cannot be ticked in a second reconciliation.
- **Concurrency:** two sessions ticking the same line; two completions of the same reconciliation; a completion racing a void of a ticked entry. Exactly one outcome wins and no state is inconsistent.
- Voids of a receipt, a vendor payment, and a bank transaction are refused once cleared, and allowed again after undo.
- Undo only on the latest; completed items immutable; trigger backstops through raw SQL.
- Proof: for a completed reconciliation, the ledger balance as of the date equals the statement balance plus uncleared items.
- Numbering; roles (Finance cannot undo); isolation; audit rows.

## Step 5.6: Auto-match and statement shortcuts

**Endpoints:** `GET /reconciliations/{id}/suggestions`, `POST /reconciliations/{id}/suggestions/accept` (body: list of `{statement_line_id, item}` pairs), `POST /reconciliations/{id}/match` (manual: one statement line to one or more items whose signed total equals the line amount), `POST /bank-statement-lines/{id}/create-transaction` (body: `counter_account_id`, optional `description`).

**Rules**
- Suggestions pair one statement line with one ledger item, within the reconciliation window. Score: exact amount and the reference appears in the ledger description or reference (high); exact amount and date within 3 days (medium); exact amount and date within 10 days (low). Each ledger item and each statement line is suggested at most once, best score first. Nothing is applied until the user accepts.
- Accepting ticks the item, links the statement line to it, and marks the line `matched`. Unticking clears the link.
- Manual matching supports several ledger items against one statement line. The signed totals must be equal.
- `create-transaction` creates a **draft** bank transaction from an unmatched statement line (money in becomes a deposit, money out a withdrawal), dated on the line. It suggests the bank account's default fee or interest account when the description contains a fee or interest keyword (a short list kept in code). The user reviews and posts it, and it then appears as a candidate item.
- A statement line is `matched` only while its reconciliation is active.

**Tests:** scoring and ordering fixtures; one-to-one exclusivity; accept and unaccept; manual many-to-one; unequal totals refused; create-transaction produces the right draft and counter suggestion; a completed reconciliation marks lines matched and undo reverts them; roles; isolation; audit rows.

## Step 5.7: Banking reports

**Endpoints**
- `GET /bank-accounts/{id}/register?from=&to=&status=`: ledger lines on the account with date, number, description, source, signed amount, running balance, cleared state, and the reconciliation number. `status` is `all`, `cleared`, or `uncleared`.
- `GET /reports/outstanding-items?bank_account_id=&as_of=`: uncleared deposits and payments as of a date, with totals.
- `GET /reconciliations/{id}/report`: statement date and ending balance, cleared deposits and payments (with counts and totals), outstanding items as of the statement date, the adjusted ledger balance, and a `proof_difference` that must be 0.00.
- `GET /reports/cash-position?as_of=`: for every bank and cash account, the ledger balance, the last reconciled date and statement balance, the number and total of outstanding items, and grand totals.

**Rules:** all reads use one repeatable-read snapshot. Historical results are correct: a line counts as cleared as of a date only if its reconciliation was completed on or before that date and not undone on or before it. Finance and Admin can read all.

**Tests:** hand-calculated fixtures; as-of cases around completion and undo; proof difference zero after any sequence; cash position totals match the ledger; isolation.

## Step 5.8: PDF output

**Endpoints:** `GET /reconciliations/{id}/pdf`, `GET /bank-transactions/{id}/pdf` (a voucher), `GET /bank-accounts/{id}/register/pdf?from=&to=`.

**Rules:** same PDF approach as before. The reconciliation PDF follows the report layout and ends with prepared by, reviewed by, and date lines. Vouchers show the number, kind, accounts, amount, reference, and signature lines. Drafts and voids carry watermarks. Latin text only.

**Tests:** each PDF generates and is non-empty; watermarks; filenames; roles; cross-tenant access denied; text extraction of the number and amounts.

## Step 5.9: Frontend, bank accounts and transactions

- Bank accounts list and form (Admin): ledger account picker with suggestions, kind, bank details, default fee and interest accounts, and a balance column. Deactivate and reactivate, with the blocking reason shown.
- Transactions list with filters (kind, status, account, date, text) and status badges. New transaction form with kind tabs (Deposit, Withdrawal, Transfer), account pickers that exclude invalid choices, and real-time or batch behavior (Save and post, or Add to batch). Detail page with the linked journal entry, PDF, Post, Void (Admin, reason dialog), and Delete draft. Show the `has_cleared_bank_lines` error clearly, with a link to the reconciliation.
- Batch screens list bank transactions with the other item types.
- Update the receipt, vendor payment, and refund forms so the cash or bank account picker lists registered bank accounts first.

**Tests:** Playwright flow covering create a bank account, post a deposit, a withdrawal, and a transfer, void one as Admin, and confirm Finance cannot see Void.

## Step 5.10: Frontend, statements, reconciliation, reports

- Statement import wizard: upload, column mapping with a live preview and a saved profile, the dry-run result (errors, duplicates, balance check), then confirm.
- Reconciliation setup (Admin): start date and balance, opening items table, the live difference with a clear explanation, then Activate.
- **Reconciliation workspace:** a header with statement date, ending balance, beginning balance, cleared balance, and a prominent difference that turns green at zero. Two panels: statement lines on the left (matched, unmatched, ignored) and ledger items on the right with checkboxes, sortable and searchable. Buttons: Suggest matches (with a confidence badge, Accept selected, and Accept all high), Match selected, Create transaction from this line, Tick all visible, and Complete (enabled at zero difference). Keyboard-friendly ticking. Autosave of ticks.
- Reconciliation list and detail pages with the report, PDF, and Undo (Admin, reason dialog).
- Reports: bank register, outstanding items, and cash position (also as a card on the workspace home).

**Tests:** Playwright flow covering import a statement, activate reconciliation, accept suggestions, complete at zero, try to void a cleared receipt and see the error, undo as Admin, and view the cash position.

## Step 5.11: Hardening and manual tests

- **Invariant test:** random sequences of receipts, vendor payments, refunds, bank transactions (all kinds), manual entries on the bank account, voids, reconciliation ticking, completion, and undo. After every operation assert: each bank account's ledger balance equals the sum of its lines; for every completed reconciliation the proof difference is zero; no ledger line is cleared twice; no entry with an active cleared line has been reversed; the trial balance is balanced; bank transaction and reconciliation numbers have no gaps.
- **Concurrency suite:** simultaneous ticks, simultaneous completions, a completion racing a void, and a batch post racing single posts, with no deadlocks.
- **Performance:** seed about 50,000 ledger lines on one bank account and 5,000 statement lines. The candidate list, register, and reports should each take under one second. Record query plans in `docs/DECISIONS.md`.
- Write `docs/PHASE_5_MANUAL_TESTS.md` in the style of the earlier guides, including a full cutover scenario (an outstanding payment at the start date) and a month-end reconciliation.
- Update the OpenAPI file, `docs/STATUS.md`, and the README. If Step W.8 was done, extend `make seed` with a bank account, a statement, and a completed reconciliation.

## Phase 5 acceptance checklist

- [ ] Bank and cash accounts link one-to-one to ledger accounts, and linked accounts are protected.
- [ ] Deposits, withdrawals, and transfers post balanced entries and have gap-free numbers. Reverse and copy are refused for them.
- [ ] Statements import from CSV with a saved mapping, without duplicates.
- [ ] The reconciliation start point is proven before activation.
- [ ] A reconciliation completes only at zero difference, and the proof difference of every completed reconciliation is zero.
- [ ] A ledger line can be cleared only once, even under concurrency.
- [ ] A reconciled transaction cannot be voided or reversed until the reconciliation is undone.
- [ ] Only the latest reconciliation can be undone, by an Admin with a reason.
- [ ] Back-dated posting before the start date is refused.
- [ ] Reports and PDFs are correct for historical dates.
- [ ] Every new action is audited, and every new table has RLS and an isolation test.

## Phase 5 decisions with defaults

Use these defaults and log any change in `docs/DECISIONS.md`. Take the starred items to the finance specialist before building the step they affect.

| Decision | Default |
|---|---|
| Reconciliation method | Tick ledger items against the statement, difference must be zero. * |
| Cutover | Starting statement balance plus opening items, proven against the ledger. * |
| Cheque register and post-dated cheques | Not built. Outstanding cheques appear as uncleared items. * |
| Bank charges and interest | Entered as bank transactions to default accounts, no VAT split. * |
| Transfers | Immediate. Transfers in transit are not modeled. |
| Who can reconcile | Admin and Finance. Undo is Admin only. * |
| Who posts and who reconciles | No separation rule. |
| Statement format | CSV with a saved column mapping. Bank-specific formats and PDF statements are not parsed. * |
| Statement dates | Gregorian. |
| Many-to-one matching | Manual only. Automatic matching is one-to-one. |
| Cash accounts | Transactions and transfers only, no reconciliation. |
| Foreign currency accounts | Not supported. Base currency only. |
| Bank feeds and online banking | Not built. |
| Attachments (scanned statements) | Not in Phase 5. |