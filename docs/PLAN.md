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