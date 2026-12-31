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

## Fiscal years and periods

Fiscal years and periods use inclusive Gregorian dates. The 13-month cap uses the date 13 months after the start as the exclusive limit, clamped to the last day of the target month. Monthly periods use Gregorian month names and end the final period on the fiscal year's end date. Companies enter Ethiopian-calendar schedules in `custom` mode by supplying all periods in date order, including the short 13th period. The server assigns period numbers from 1.

The year list starts with the earliest year. Creating or fetching a year returns all its periods. The paginated period list requires `fiscal_year_id` and returns `not_found` when that year is unavailable in the selected company.

Creation uses the existing company-row lock to serialize the check that each year starts the day after the preceding year ends. PostgreSQL exclusion constraints enforce non-overlapping years and periods per company. The year and each period have their own audit entry in the same transaction as creation.

## Journal entry drafts

Manual drafts accept zero lines and an optional description. Each supplied line must use an active postable account and exactly one positive decimal amount. Go validates amounts with `pgtype.Numeric`, and PostgreSQL computes the totals returned as two-decimal strings. `is_balanced` requires equal, positive totals.

The journal list sorts by entry date descending, breaking ties by descending ID. Date filters `from` and `to` are inclusive. `account_id` matches any line while totals include all lines. `q` searches descriptions, entry numbers, and line memos by case-insensitive substring.

Draft writes go through `accounting.Poster` under the company lock shared with account changes. A replacement uses the current version and replaces the entire line list in request order. An omitted line list clears the draft's lines. Each create, replace, or delete records one audit event with the full applicable header and line snapshots and the writer's current role.

Deleting an account with journal lines deactivates it under the existing account API behavior. Accounts with posted lines keep their code, type, and postable status. Each draft save checks current account eligibility.

## Journal posting

`accounting.Poster.Post` accepts an existing draft ID or creates a new entry in the caller's company-scoped transaction. It rechecks the actor's current membership under the same company lock used for draft and account changes. A savepoint rolls back all changes made by a failed call, including audit records and number allocation. The caller controls the outer commit.

The `journal` counter starts at 1 for each company and advances through a transactional upsert. Entry numbers use `JE-` and at least six digits. Posting preserves the last draft version and edit metadata. `posted_by` and `posted_at` record finalization. A date with no fiscal period returns `400 validation_failed`, a closed period returns `409 period_closed`, and a repeated post returns `409 conflict`.

The database checks the balance again at posting and holds a shared lock on the selected fiscal period until commit. Every line mutation writes a new version of the parent row, so posting cannot use a stale set of lines. Posted headers allow one assignment to `reversed_by_entry_id`, with every other field preserved.

## Posting modes and batches

Companies default to real-time posting. `POST /journal-entries` posts in the creation transaction unless `save_as_draft` is true. In batch mode it always saves a draft and accepts an optional open `batch_id`. Batch endpoints are available to authorized company members in either mode. Assigned drafts post through their batch. Unassigned opening-balance and reversal drafts can post individually in batch mode.

Batch posting uses the company lock shared with draft and settings writes, then locks the batch and its entries in creation order with ID as a tie-breaker. It validates all entries before allocating journal numbers. Batch numbers use a separate `batch` counter. The optional control total compares with the sum of debits, and the error difference is actual minus expected. A failed post rolls back the batch, journal numbers, and audit events together.

Batch detail reads use one repeatable-read snapshot. Company mode changes and batch immutability also have database guards. Draft attachment and removal are audited against each entry and preserve its content version. Batch metadata patches increment the batch version. Adding an already assigned draft to the same batch is idempotent. An explicit null clears the control total.

## Journal reversals and copies

Both endpoints return `201` with the new entry. An omitted reversal date uses today's UTC date and must pass the normal posting period check. The admin's reversal posts through `Poster` in either posting mode. The original row lock and unique reversal reference prevent a duplicate. Its reversal link, the new entry, numbering, and audit events commit together. The original's audit event includes the reason.

Copy preserves the description, accounts, amounts, and memos. It creates a manual, unassigned draft with today's UTC date and a new creation audit event. Copy and reversal use the existing account eligibility checks for active, postable accounts.

## Fiscal closing and reopening

Status changes return `200` with the updated period or the updated year and its periods. Repeating a transition returns `409 conflict`. A blocked period close returns `409 conflict` with one details object containing `draft_ids` and distinct `batch_ids`. The date check includes both period boundaries.

Closing and reopening use the company lock shared with draft and posting operations. Each status change and its audit event commit in the same transaction. Fiscal year details read the year and its periods from one repeatable-read snapshot.

Closing sets `closed_by` and `closed_at`. Reopening clears both and records the trimmed reason as `reopen_reason` in the audit event. Reopening a year keeps its periods closed.

## Account ledger and trial balance

Report dates are optional inclusive Gregorian bounds. Omitting `from` starts at the beginning of the books with a zero opening balance. Omitting `to` includes all later posted dates. A ledger shows lines booked directly to its account and sorts by entry date, posting sequence, then line number. Every page returns the same whole-range opening and closing balances. Running balances include earlier pages.

The trial balance retains rows with a nonzero opening balance or any period activity by default. Historical postings on inactive accounts still count. Header rollups use the current chart and sum all descendant activity, netting the opening and closing balances before choosing a debit or credit column. Totals use postable accounts once. The `balanced` flag compares debit and credit totals for opening, period activity, and closing.

Each report reads one repeatable-read snapshot. Draft and open batch counts cover the selected company across all accounts and dates.

## Opening balance imports

Preview and confirmation accept multipart `file` and `opening_date` fields. Both require an open fiscal period. The UTF-8 CSV contains 1 to 200 data rows with `account_code`, `debit`, and `credit` columns in any order. Blank amounts count as zero. Each row needs one positive amount and an active postable account. Repeated codes create separate lines in file order.

Preview returns `200` with row errors, totals for valid rows, and the signed difference of debits minus credits. It is read-only and available while a current entry exists. An imbalance adds a warning and still allows a draft. Confirmation with row errors returns `400 validation_failed` with the affected rows in `details`.

Confirmation returns `201` with an unassigned opening-balance draft. The company lock covers date and chart validation through the `Poster` save and its audit event. A partial unique index enforces one current entry per company and a duplicate confirmation returns `409 conflict`.

`GET /opening-balances` returns the current draft or posted entry with its lines and totals from one repeatable-read snapshot. With no current entry it returns `404 not_found`. Normal journal deletion or reversal frees the slot for another import. The normal journal post endpoint handles balance checks and posts the unassigned draft in either mode.

## Fiscal setup and journal screens

Fiscal setup uses Gregorian dates for both schedules. Custom periods are entered in date order. A new journal entry defaults to today's UTC date. The editor keeps amounts as text for the API and calculates totals in integer cents. Empty lines are skipped. Tab or Enter in the memo of the last populated line adds a row and focuses the account picker.

New real-time entries use the API's atomic create-and-post path. Posting an edited draft saves its loaded version first, then posts through the normal journal endpoint. A failed post leaves the saved draft available for retry. When a version conflict occurs, explicit reload replaces the local edits and loads the server version.

New batch-mode entries select an open batch when saved. Existing unassigned drafts can be added from the batch page. The control total is saved explicitly, and the difference is total debits minus that amount. Batch failures use the server's per-entry issues and link to the drafts. Entry audit history uses the existing company audit endpoint filtered by journal entry ID.

## Report and fiscal management screens

Ledger and trial balance use inclusive Gregorian date filters. Trial balance CSV export uses the applied date range and rollup setting. It includes the displayed accounts and takes totals and exact decimal strings from the API. Account names that start like spreadsheet formulas are escaped.

In batch mode, both reports show company-wide unposted activity counts and link to lists filtered to drafts or open batches. Ledger lines link to their source journal entries.

Opening balance confirmation uses the file and date from the successful preview. Editing either field clears the preview. The wizard sends users to the normal journal detail to review and post the imported draft.

Admins confirm before closing a fiscal period or year and enter a reason when reopening. A closed year must reopen before its periods. A blocked close links directly to the draft and batch IDs in the API response.

## Browser error feedback

Toasts and inline errors share the API message for client errors such as a posting conflict. A `401` from sign-in uses incorrect-credentials copy. A `401` shown after session recovery asks the user to sign in again. Request IDs remain in API responses and diagnostic metadata.

Successful journal draft and batch deletions cancel any active detail fetch and mark the cached detail stale while refreshing the list and related accounting views. The detail query is skipped during that refresh so the outgoing page cannot trigger a missing-resource error.

## Accounting browser fixtures

Playwright creates and verifies one accounting owner during disposable stack setup. Each accounting case signs in separately, registers its own company, and invites a unique Finance user. The authentication and workspace cases exercise public signup through the browser.

## Tax rates, account mappings, and control accounts

`accounting.Service` accepts a `WithTaxRateUsageChecker` option so Step 3.1 enforces and tests the used-VAT-rate lock (`409 conflict` on rate or account changes) before Step 3.3 adds `partners.sales_invoices`. `GET /tax-rates` uses standard `page`/`page_size` pagination, and `GET /account-mappings` returns configured mappings alongside `suggestions.accounts_receivable` when an unmapped active postable asset has subtype `accounts_receivable`.

`control_account_manual_entry` and `managed_by_document` map to `409 Conflict` in the accounting handler, matching `period_closed` and `batch_mode_requires_batch`. Output VAT rates on sales (`kind = 'vat'`, `applies_to = 'sales'`) require a postable active `liability` account when an account is supplied.

## Partners and customers

`partners` allocates `C-000001` customer codes through `accounting.Service.NextNumber` (`partners.Numberer` interface) inside the caller's transaction so `partners` never writes `accounting` tables directly. `partners.Service` accepts `WithBalanceCalculator`, returning `"0.00"` totals until sales invoices, receipts, and credit notes are added in Steps 3.3–3.5.

`PATCH /customers/{id}` uses `OptionalString` for `credit_limit` so an explicit `null` clears the limit while omitting the field preserves it. Duplicate non-empty TINs within a company return a warning in `warnings` rather than failing the write.

## Sales invoices and document posting

`accounting.Poster` accepts internal `SourceType`, `SourceID`, and `PartnerID` fields (`json:"-"` on HTTP input structs) and exports `ReverseDocument` so `partners` posts and voids document entries through `Poster` without exposing those fields to manual journal HTTP callers. Document posting bypasses batch mode until Step 3.8.

`partners.Service` uses `WithAllocationChecker` to reject voiding when active allocations exist until Step 3.4 adds `partners.allocations`. `main.go` wires `partners.IsTaxRateUsed` into `accounting.WithTaxRateUsageChecker` so posted/voided invoice lines lock VAT rate and account edits without introducing a package cycle. Line net and VAT amounts round half-up to 2 decimals per line before summing invoice totals.

## Receipts and allocations

`partners.allocations` uses a deferred constraint trigger (`allocations_balance_guard`) to enforce that active allocations never exceed an invoice's `total` or a receipt's `total_settled`, alongside a delete guard permitting deletion only for `pending` draft allocations. Receipt posting and allocation lock `customer`, then target `sales_invoices` ordered by `id`, then `receipt`, then `number_sequences`.

`force_withholding` is stored on `partners.receipts` (Admin-only) and audited, allowing withholding tax for non-agent customers only when an Admin creates/updates the receipt and posts it. Allocation reversal (`DELETE /allocations/{id}`) sets `status = 'reversed'` and `reversed_on` in UTC without deleting rows.

## Credit notes

`partners.credit_notes` enforces the cumulative linked-credit limit (`prior posted credit notes + new total <= original invoice total`) under customer and invoice row locks at posting as well as on draft saves. `allocations_balance_guard` is extended in `000022` to enforce active allocation totals against posted credit notes, and customer `unapplied_credits` and `IsTaxRateUsed` include posted/voided credit notes.

## Customer opening balances

Opening invoices share the `sales_invoice` `INV-` sequence and `partners.sales_invoices` table (`is_opening = true`, `external_number` unique per `(company_id, customer_id)`) with `journal_entry_id = NULL`, enabled by updating `sales_invoices_check1` in `000023` and refusing voids on opening invoices.

CSV import enforces `invoice_date <= opening_date`, while allowing `due_date` after `opening_date` (defaulting from `payment_terms_days`). `GET /api/v1/customers/opening-balances/check` compares posted opening invoices against posted non-reversed `opening_balance` journal lines mapped to `accounts_receivable` via `accounting.Service.GetOpeningBalanceARAmountInTx`, returning a warning rather than an error on mismatch.

## Aging, statements, and reconciliation

Historical void dates are resolved from the void reversal journal entry's `entry_date` via `accounting.Service.GetEntryDatesInTx` (falling back to UTC `voided_at` date only if absent), matching ledger posting dates when `as_of` falls before or after a backdated/future void. All three reports run inside `RepeatableRead` transactions.

Customer statements compute `opening_balance` as of `from - 1 day` and emit document voids as reversal lines (`invoice_void`, `receipt_void`, `credit_note_void`) on their void date so opening balances remain historically invariant and `opening_balance + sum(debit - credit) == closing_balance`.

Receivables reconciliation queries `accounting.Service.GetARReconciliationInTx` for total AR balance, unattributed AR (`partner_id IS NULL`, e.g., `opening_balance` entries), and per-partner balances (`journal_lines.partner_id`). Top-level `reconciled` is true when `ledger_ar_balance - customer_balances_total == 0.00`.

## Document batches and posting mode

`accounting.Service` exposes `RegisterBatchItemType(itemType, BatchItemProvider)` with `"journal_entry"` registered by default, and `partners.RegisterBatchItemTypes` registers `"sales_invoice"`, `"receipt"`, and `"credit_note"` without creating an import cycle.

Each document table (`partners.sales_invoices`, `partners.receipts`, `partners.credit_notes`) gains a nullable `batch_id` (`000024`) with a composite FK to `accounting.journal_batches(company_id, id)` and a `guard_document_batch_assignment` trigger requiring an open batch and draft document. When a document posts inside a batch, `accounting.Poster` attaches `BatchID` to the generated `journal_entry` so `accounting.guard_journal_batch` continues to enforce batch completeness, while `journalEntryBatchProvider` skips `isDocumentSourceType` entries so `items` and `total_debit` are never double-counted.

`JournalBatchDetail` retains `entries` (manual/journal-entry items) for Phase 2 compatibility alongside unified `items` sorted by `(created_at, item_id)` with `preview_lines`, `validation_issues`, `control_total`, and `batch_requires_second_poster` checks. In `batch` mode, single `post` calls on sales invoices, receipts, and credit notes return `409 batch_mode_requires_batch`; voids always post immediately.

## PDF output

Server-side PDFs for sales invoices, credit notes, receipts, and customer statements are generated with `github.com/go-pdf/fpdf` (pure Go, no CGO or headless browser), using built-in Helvetica Latin fonts (`Amharic` glyphs are out of scope).

Documents use a generic business template showing company/customer details, line items, VAT summary by rate, totals, notes, safe `Content-Disposition` filenames, and diagonal `DRAFT`/`VOID` watermarks. Required tax-authority formats (fiscal machine or e-invoice) are not built.

## Step 3.10 frontend decisions

Tax-rate and account-mapping management live under `/settings/tax-rates` and `/settings/account-mappings`, rendered only for Admins (workspace redirect mirrors the API's admin-only writes) and linked from the Admin navigation. Mapping rows explain each key's posting role, restrict choices to active postable `asset` accounts, and preselect the `accounts_receivable` subtype suggestion when unmapped.

Sales-invoice "Copy as draft" is implemented client-side: the detail action routes to `/sales-invoices/new?copy={id}`, and the editor prefills header and lines from that invoice, because the API exposes no invoice copy endpoint (journal entries keep their server-side copy). The editor previews subtotal, VAT, and total with BigInt math scaled by 1e4 (quantity/unit price) and half-up rounding per line, matching the server's per-line rounding; posting still relies on server validation.

In batch posting mode the invoice editor offers an open-batch picker and `Add to batch`, which creates the draft and attaches it through `POST /journal-batches/{id}/items` before routing to the batch detail, since single-document posting returns `409 batch_mode_requires_batch`. Batch detail screens now render document items alongside journal entries and gate Post/Delete on any item type; `accounting` now serializes empty batch `items` as `[]` (previously `null`), and the web client also guards a null `items` array defensively.


## Step 3.11 frontend decisions

Receipts and credit notes share the batch-mode editor pattern introduced in Step 3.10 (`Save and post` in real-time mode, open-batch picker + `Add to batch` in batch mode) and link directly from customer tabs and batch detail tables. Receipt editors pre-fill withholding from active `withholding` tax rates when the customer is a withholding agent, while credit-note editors auto-suggest an allocation up to `min(credit_note_total, balance_due)` when an original invoice is chosen.

Receivables aging CSV export runs client-side with formula-injection quoting (`csvCell`) matching the trial balance export, and customer statements add a `Download PDF` action directly to the existing customer Statement tab.

## Payable mappings, input VAT, and control accounts

`accounting.tax_rates.input_account_id` (`000025`) is nullable on create/update and validated as an active postable `asset` account when provided on a VAT rate, while `account_id` on `sales`/`both` VAT rates requires an active postable `liability` account; requirement of `input_account_id` for positive purchase VAT rates is deferred to bill posting in Step 4.3.

`accounts_payable` and `withholding_payable` require active postable `liability` accounts, with `accounts_payable` subtype suggestions enabled in `GET /account-mappings`. Only `accounts_receivable` and `accounts_payable` are enforced as control accounts rejecting manual journal lines (`control_account_manual_entry`); `withholding_payable` permits manual settlement entries, and `purchase_bill`, `vendor_payment`, `debit_note`, and `refund` are enforced as `managed_by_document` on reverse and copy.

## Vendors

`partners.vendors` (`000026`) allocates `V-000001` codes via `accounting.Service.NextNumber` (`vendor` key) and stores `bank_name` and `bank_account_number` as plain text without format validation. `PATCH /vendors/{id}` uses `OptionalUUID` for `default_withholding_rate_id` so explicit `null` clears it while omitting preserves it, and validates an active `withholding` rate applying to `purchases` or `both`. `GET /vendors/{id}/balance` returns `"0.00"` totals via `WithVendorBalanceCalculator` until purchase bills, payments, debit notes, and refunds are added.

## Purchase bills

`partners.purchase_bills` (`000027`) enforces unique non-void supplier invoice numbers per `(company_id, vendor_id, lower(btrim(vendor_invoice_number)))` (`409 duplicate_vendor_invoice` on save and post) and rejects mapped `accounts_receivable` control accounts on expense/asset lines. Positive purchase VAT rates are allowed on draft save without `input_account_id` and checked at posting, and `IsTaxRateUsedOnPostedInvoice` covers `purchase_bill_lines` so posted/voided bills lock tax rate and account edits. `VoidPurchaseBill` uses `WithBillAllocationChecker` until `partners.payable_allocations` is added in Step 4.4.

## Vendor payments and payable allocations

`partners.vendor_payments` and `partners.payable_allocations` (`000028`) enforce active allocation totals on bills and payments via the deferred `payable_allocations_balance_guard` constraint trigger and lock `vendor`, `purchase_bills` ordered by `id`, `vendor_payment`, and `number_sequences`. Inactive-vendor payments are restricted to Admins, `VoidVendorPayment` uses `WithPaymentRefundChecker` until Step 4.6 adds refunds, and `GetVendorBalance` now computes live `bills_outstanding` and `unapplied_credits`.

## Debit notes

`partners.debit_notes` and `partners.debit_note_lines` (`000029`) reduce what is owed to a vendor (`DN-000001`), enforcing the cumulative linked-bill limit (`prior posted debit notes + new total <= original bill total`) under vendor and bill row locks at posting as well as on draft saves. `payable_allocations_balance_guard` is extended to enforce active allocation totals against posted debit notes, and `GetVendorBalanceAmounts` and `IsTaxRateUsedOnPostedInvoice` include posted/voided debit notes. `VoidDebitNote` requires no active allocations and uses `WithDebitNoteRefundChecker` until Step 4.6 adds refunds.

## Refunds

`partners.refunds` (`000030`) supports both `customer` (from receipt or credit note) and `vendor` (from vendor payment or debit note) refunds (`RF-000001`) against each source document's unapplied remainder (`total - active allocations - posted refunds`). Deferred constraint triggers (`refunds_balance_guard`, plus updated `allocations_balance_guard` and `payable_allocations_balance_guard`) reject any state where allocations plus posted refunds exceed a source's total. Phase 3 customer balances, aging unapplied credits, customer statements (`refund`/`refund_void`), receivables reconciliation, and Phase 4 vendor balances/allocations all subtract posted refunds; voiding any source document (receipt, credit note, vendor payment, or debit note) with posted refunds returns `409 has_refunds`.

## Vendor opening balances

`POST /vendors/opening-balances/import` (`?dry_run=true`) and `GET /vendors/opening-balances/check` (`000031`) create posted opening `partners.purchase_bills` (`is_opening = true`, `journal_entry_id = NULL`, `BILL-000001`) with `vendor_invoice_number` set from `external_number` and no journal entries. `GetOpeningBalanceAPAmountInTx` shares a helper with `GetOpeningBalanceARAmountInTx` and sums `credit - debit` on the mapped `accounts_payable` account in the company's posted non-reversed `opening_balance` entry.


## Payables aging, statements, and reconciliation

`GetAPReconciliationInTx` shares `getControlAccountReconciliationInTx` with `GetARReconciliationInTx`, summing `credit - debit` on the mapped `accounts_payable` control account (`partner_id IS NULL` for `unattributed_ledger_ap`). `VendorStatement` uses credit-normal AP signs (`bill`, `refund`, `vendor_payment_void`, `debit_note_void` as credits; `vendor_payment`, `debit_note`, `bill_void`, `refund_void` as debits) so `opening_balance + sum(credit - debit) == closing_balance`. Payables aging, statements, and reconciliation run in repeatable-read transactions, include opening bills, exclude drafts, and derive historical void dates via `GetEntryDatesInTx`.

## Payable document batches and posting mode

`000032` adds nullable `batch_id` (composite FK to `accounting.journal_batches(company_id, id)`), partial batch index, column grants, and the existing `partners.guard_document_batch_assignment` trigger to `purchase_bills`, `vendor_payments`, `debit_notes`, and `refunds`. `partners.RegisterBatchItemTypes` registers all four providers with `accounting`'s batch registry (reusing `setDocumentBatch`, `detachDocumentBatch`, and `previewJournalLines`, with `buildRefundJournalLines` extracted). In `batch` mode, single `post` calls on these four document types return `409 batch_mode_requires_batch`, while voids post immediately in both modes. For already-posted or void debit notes, preview lines reconstruct directly from saved lines and tax rates instead of re-running cumulative linked-bill checks.

## Payables PDF output

`GET /vendor-payments/{id}/pdf` (payment voucher), `GET /debit-notes/{id}/pdf`, and `GET /vendors/{id}/statement/pdf` reuse Phase 3's `go-pdf/fpdf` Helvetica Latin-only pipeline with `DRAFT`/`VOID` watermarks and safe `Content-Disposition` filenames. The payment voucher resolves settled bill numbers, lists amount paid, withholding tax, total settled, and unapplied amount, and prints signature lines for Prepared by, Approved by, and Received by. A formal withholding tax certificate for the vendor is not built; the voucher shows the withholding amount only.

## Step 4.11 frontend decisions

Account mappings now include `accounts_payable` and `withholding_payable` (filtering active postable `liability` accounts, noting `withholding_payable` permits manual lines), and tax rates add `input_account_id` (active postable `asset` accounts) with inline warnings in both the form and list when a positive purchase VAT rate lacks an input VAT account. Vendor pages (`/vendors`) mirror customers with bank details, default withholding rate, balance summary, Bills/Payments/Debit notes/Statement tabs (including statement PDF download), and Admin-only deactivate/reactivate.

Purchase bill pages (`/purchase-bills`) auto-populate `due_date` from the selected vendor's `payment_terms_days` until manually edited, check existing non-void bills for the vendor client-side (`staleTime: 0`) for inline duplicate supplier-invoice warnings alongside server-side `409 duplicate_vendor_invoice`, use controlled `Controller` selects for `vendor_id`/`batch_id`, and display the allocation summary card (`amount_allocated`, `balance_due`, link to vendor payments/debit notes) because `GET /purchase-bills/{id}` returns totals rather than inline allocation rows. `refreshJournal` now also invalidates `vendors`, `purchase-bills`, `vendor-payments`, and `debit-notes`.

## Step 4.12 frontend decisions

Vendor payments (`/vendor-payments`) mirror receipts with `Allocate oldest first`, live `Total settled` and `Unapplied remainder`, and a suggested withholding amount computed as the vendor's `default_withholding_rate` times the net (before VAT) share of each allocated bill (`allocCents * subtotal / total`, rounded half-up to cents) with an `Apply suggested` control that stops auto-overwriting once edited. Debit notes (`/debit-notes`), refunds (`/refunds` for both `customer` and `vendor` directions showing source `unapplied_amount`), vendor opening balances (`/vendors/opening-balances`), and payables aging/reconciliation (`/reports/payables-aging`, `/reports/payables-reconciliation`) follow the Phase 3 component patterns, with `View bills` drill-down from aging and a `Due this week` filter on `/purchase-bills`.

`journal-batches.tsx` and `unassignedBatchDrafts` now handle all seven document types (`sales_invoice`, `receipt`, `credit_note`, `purchase_bill`, `vendor_payment`, `debit_note`, `refund`), `refreshJournal` also invalidates `refunds`, and [PHASE_4_MANUAL_TESTS.md](PHASE_4_MANUAL_TESTS.md) documents Steps 4.1–4.12 end to end.


## Public marketing site foundations (Step W.1)

The repository places Next.js App Router files under `web/app/` rather than `web/src/app/`, with `@/*` mapped to `web/*`. Marketing routes, components, copy, and brand configuration therefore live at `web/app/(marketing)/`, `web/components/marketing/`, `web/content/marketing.ts`, and `web/config/brand.ts` using the existing project layout.

`/` and the other public marketing routes (`/features`, `/pricing`, `/about`, `/contact`, `/privacy`, `/terms`, `/robots.txt`, `/sitemap.xml`) are public and excluded from `web/proxy.ts` redirects. The marketing layout checks the presence of `access_token` or `refresh_token` cookies server-side to render **Open app** instead of **Sign in** for signed-in visitors without triggering anonymous `401` console errors. `web/tests/auth.spec.ts` was updated to begin its signup flow at `/login` instead of `/`.

Marketing styles are scoped under `.mk-root` in `web/app/(marketing)/marketing.css` with `--mk-*` tokens and fixed light/dark sections so the app's theme toggle cannot leak into public pages and marketing styles cannot alter app screens. Fonts (`Plus Jakarta Sans`, `Inter`, `JetBrains Mono`) load via `next/font/google` only in the marketing layout, and `NEXT_PUBLIC_SITE_URL` configures `metadataBase`, `robots.txt`, and `sitemap.xml`.


## Marketing hero product demo (Step W.2)

The home hero (`HeroSection` and `HeroProductDemo`) uses a dark gradient background with a CSS-only grid and slowly drifting emerald/indigo glows. Glow drift and timeline clocks pause whenever the hero leaves the viewport (`IntersectionObserver`) or the tab is hidden (`visibilitychange`).

The mock journal entry reserves fixed heights for every line, status badge, action bar, and floating card so animating only `transform` and `opacity` (plus tabular-nums count-up amounts) causes zero layout shift across 360px–1920px viewports. It plays through three full loops before holding the final state (`Posted JE-000042`, audit toast for `Selam K.`, and balanced `Trial balance` card), applies pointer parallax only at `>= 1024px`, and renders the static final state immediately under `prefers-reduced-motion: reduce` (backed by both `useMotionOk()` and CSS overrides).


## Home sections, part 1 (Step W.3)

`CapabilityStrip`, `AccountabilitySection`, `FeatureBentoSection`, and `HowItWorksSection` follow the Phase W copy deck and honesty rules using content from `web/content/marketing.ts`. The accountability timeline labels its five events (including a posted entry reversal) as `Sample data` with highlighted before/after diffs.

The 12-column feature bento grid pairs eight built cards with two dashed, muted `Coming soon` cards (`Bank reconciliation`, `Financial statements`) so every desktop row fills 12 columns with no gaps. Pointer-following glow borders run only at `>= 1024px` via CSS custom properties (`--mk-mx`, `--mk-my`) with zero React re-renders. `HowItWorksSection` draws its connecting line with `useScroll`/`useTransform` (`scaleX` on desktop, `scaleY` on mobile) and renders it statically complete under `prefers-reduced-motion: reduce`.


## Home sections, part 2 (Step W.4)

Reusable mock screens (`MockJournalList`, `MockAgingTable`, `MockBillsList`, `MockAuditFeed`) live in `web/components/marketing/mocks.tsx` with a shared `MockFrame` carrying the `Sample data` badge so Step W.5's `/features` page can reuse them directly.

`ProductShowcaseSection` cross-fades panels with `AnimatePresence mode="wait"` and supports roving `tabIndex` plus `ArrowLeft`, `ArrowRight`, `Home`, and `End` navigation. `AccountingTrustSection` animates two `scaleY` balance bars settling at equal height; `SecuritySection` draws its SVG shield/lock paths on scroll via `pathLength`; `FaqSection` keeps one item open at a time with full `aria-expanded` / `aria-controls` wiring. All Step W.4 motion honors `useMotionOk()` and renders statically under `prefers-reduced-motion: reduce`.


## Marketing inner pages (Step W.5)

Implemented all six inner marketing pages using `web/content/marketing.ts`: `/features` (seven areas reusing `MockJournalList`, `MockAgingTable`, `MockBillsList`, and `MockAuditFeed`), `/pricing` (single Early access card, included vs. Coming soon lists, pricing FAQ, no prices), `/about` (three-paragraph mission and Accountability/Accuracy/Simplicity principles, omitting a Built in Ethiopia note until owner confirmation), `/contact` (`mailto:` link plus `ContactForm` opening a prefilled email draft), and `/privacy` & `/terms` (draft notices with visible `Draft, pending legal review.` banners).

## Marketing editorial redesign

Replaced the dark glowing hero and rounded card grids with a warm-neutral architectural canvas (`.mk-hero-canvas` with faint vertical ledger rules), a clean light frosted navbar using a geometric `BrandMark` (balanced horizontal bars), flat hairline-divided sections, and a deep-ink `.mk-demo-stage` framing the animated `HeroProductDemo` as a crisp white paper ledger sheet. Kept all existing animations, loops, reduced-motion fallbacks, and honesty rules unchanged.

Added `About` to the primary navigation and introduced `AboutStripSection` (`#about-preview`) on `/` linking to `/about`. Updated `/features` with a sticky left-hand **On this page** jump rail and three new dedicated mocks (`MockTaxBreakdown`, `MockRoleMatrix`, `MockImportPdfCard`) so each of the seven feature areas renders its own tailored preview. All inner page headers now share `EditorialPageHeader`.

The home hero demo now sits directly on the light `#f6f7f5` architectural canvas inside a pure-CSS Space Black MacBook Pro frame (anodized lid rim, centered camera notch with lens hidden below `sm`, subtle glass sheen, recessed hinge, brushed aluminum base overhang with thumb notch and rubber feet, and grounded two-layer desk shadow). On desktop (`lg:`), the `Trial balance` and `Audit log` cards float off the lower hardware corners with pointer parallax without covering the ledger sheet, and stack cleanly below on smaller screens. Unused `.mk-demo-stage` and `.mk-demo-paper` rules were removed.

## Marketing polish, SEO, and performance (Step W.6)

Added `web/app/icon.svg`, `web/app/apple-icon.tsx`, `web/app/(marketing)/opengraph-image.tsx`, and `web/app/(marketing)/twitter-image.tsx` using `next/og` `ImageResponse`, plus a styled root `web/app/not-found.tsx` matching the Mizan palette. Added `alternates.canonical` across all seven public routes, `twitter` summary-large-image metadata, and `Organization` JSON-LD in `web/app/(marketing)/layout.tsx`.

Lazy-loaded below-the-fold home sections (`AccountabilitySection` through `CtaBand`) via `next/dynamic` in `web/app/(marketing)/page.tsx` while keeping `HeroSection` and `CapabilityStrip` eager, and ensured the footer brand link meets the 44px tap target. Production `next build --webpack` succeeded across all 63 routes; Playwright (`tests/marketing.spec.ts`) and Lighthouse mobile scoring (`/`, `/features`, `/pricing`) were skipped here because Docker Desktop was not running in this environment.

## Bank accounts (Step 5.1)

`000033` creates schema `banking` and table `banking.bank_accounts` with forced RLS, composite FKs to `accounting.accounts`, `UNIQUE (company_id, account_id)` and `UNIQUE (company_id, name)`, a `CHECK` keeping reconciliation and import-profile fields null on `kind = 'cash'` rows, and column-level `fin_app` grants (no `DELETE` grant; `reconcile_*` and `import_profile` update grants deferred to Steps 5.3/5.4). `banking` uses direct parameterized `pgx` queries matching Phase 4's `partners` files because `sqlc` is not installed locally.

`accounting` gains `LinkedAccountChecker` (wired to `banking.IsAccountLinked` in `main.go` to block deactivation, deletion, retyping, and header conversion of linked accounts), `ClearedLineChecker` (default no-op until Step 5.5), `IsControlAccountInTx`, and `GetAccountBalanceInTx` (reusing `GetAccountLedgerBalances`; `asOf = nil` checks all-time posted balance for deactivation). `PATCH /bank-accounts/{id}` requires `version`, keeps `kind` and `account_id` immutable, and supports clearing optional fee/interest accounts with JSON `null`. `DraftTransactionChecker` defaults to false until Step 5.2 registers real draft checks.

## Bank transactions (Step 5.2)

`000034` adds `'bank_transaction'` to `accounting.journal_entries`'s `journal_entries_source_type_check` constraint and creates `banking.bank_transactions` with forced RLS, composite FKs, kind-specific account check constraints, `UNIQUE (company_id, kind, number_seq)` (per-series numbering for `bank_deposit`/`DEP-`, `bank_withdrawal`/`WDL-`, `bank_transfer`/`TRF-`), immutability trigger (`guard_bank_transaction`), and batch-assignment trigger (`guard_bank_txn_batch_assignment` mirroring `partners` without cross-schema coupling).

`accounting.isDocumentSourceType` now includes `'bank_transaction'`, so manual reverse/copy return `409 managed_by_document` and voids route through `Poster.ReverseDocument` (posting immediately even in `batch` mode). `banking.NewService` now defaults `DraftTransactionChecker` to `HasDraftTransactions` (checking both `bank_account_id` and `to_bank_account_id`), and `banking.RegisterBatchItemTypes` registers `bank_transaction` in `main.go`. Posting locks bank accounts ordered by UUID before locking the transaction row and allocates numbers inside the same transaction so failed posts leave no gaps.

## Bank statements (Step 5.3)

`000035` grants `UPDATE (import_profile)` on `banking.bank_accounts` and creates `banking.bank_statements` and `banking.bank_statement_lines` with forced RLS, composite FKs, `UNIQUE (company_id, bank_account_id, file_hash)`, and `UNIQUE (company_id, bank_account_id, line_hash)`. `fin_app` receives no `UPDATE` grant on `bank_statements` (immutable reference headers) and only `UPDATE (status)` on `bank_statement_lines`; statement deletion runs under `WithMemberWriteTx` without `FOR UPDATE`.

`file_hash` hashes UTF-8 CSV bytes after stripping an optional BOM (`\xEF\xBB\xBF`), and `line_hash` includes an in-file occurrence counter so identical rows inside one file are kept while overlapping imports skip already-imported lines. Supports `YYYY-MM-DD`, `DD/MM/YYYY`, and `MM/DD/YYYY`, `.`/`,` decimal and thousands separators, single signed `amount_column` or separate `debit_column`/`credit_column`, `dry_run` preview (first 20 lines, row errors, duplicate count, balance-check warning), and saves the mapping to `import_profile` on real imports.

## Reconciliation setup (Step 5.4)

`000036` grants `UPDATE` on the `reconcile_*` columns of `banking.bank_accounts`, adds the `guard_reconcile_activation` trigger preventing edits once `reconcile_activated_at` is set, and creates `banking.opening_items` with forced RLS and composite FKs (`cleared_in_reconciliation_id` FK deferred to Step 5.5). All five setup endpoints are Admin-only and restricted to `kind = 'bank'`, proving `start_balance + (+deposits_in_transit - outstanding_payments) - ledger_balance = 0.00` before activation and auditing proof figures in `reconciliation_setup_activated`.

`accounting` adds `BankPostingGuard` stored in an `atomic.Pointer` via `WithBankPostingGuard` so zero-value `accounting.Poster{}` calls and `ValidateDraftJournalLinesInTx` both invoke `banking.CheckBankPostingDate` in the caller's transaction. Posting to an activated bank account's ledger account dated on or before `reconcile_start_date` returns `409 before_reconciliation_start` (added to `accounting`, `partners`, and `banking` error switches).

## Reconciliation sessions (Step 5.5)

`000037` creates `banking.reconciliations` (`REC-000001`, key `reconciliation`, one-draft partial unique index) and `banking.reconciliation_items` (one-active partial unique indexes for `journal_line_id` and `opening_item_id`), adds the composite FK on `opening_items.cleared_in_reconciliation_id`, and adds triggers enforcing zero-difference completion, completed/undone immutability (allowing only `completed -> undone` and deactivating items after `undone`), and blocking `reversed_by_entry_id` on `accounting.journal_entries` whenever any line has an active reconciliation item (`is_active = true`). On `DELETE` of a draft reconciliation, `guard_reconciliation_item` allows cascade deletes once the parent row is removed (`v_status IS NULL`).

`fin_app` has no `UPDATE` privilege on immutable `accounting.journal_lines`, so PostgreSQL row locks (`FOR SHARE`) cannot be taken on `journal_lines`; instead, `CompleteReconciliation` locks `bank_account`, `reconciliation`, and `reconciliation_items` ordered by `journal_line_id` (`FOR UPDATE`), while partial unique indexes enforce single active clearing (`409 already_cleared`). `accounting` stores `ClearedLineChecker` in an `atomic.Pointer` (wired to `banking.FindClearedReconciliations` in `main.go`) and exports `ErrorDetails` so `accounting`, `partners`, and `banking` handlers preserve `reconciliation_numbers` in `409 has_cleared_bank_lines` responses. Draft creation pre-ticks qualifying reversal pairs netting to zero.

## Auto-match and statement shortcuts (Step 5.6)

No new migration is needed because `banking.reconciliation_items.statement_line_id` (non-unique composite FK supporting manual many-to-one matching) and `banking.bank_statement_lines.status` already exist. `GET /reconciliations/{id}/suggestions` is read-only (`RepeatableRead`) and greedily pairs unmatched statement lines within `(reconcile_start_date, statement_date]` to unticked candidates with exact amounts (`high`: reference match in ledger description/number; `medium`: `<= 3` days; `low`: `<= 10` days), ordered best score then smallest date diff.

`resolveAndLinkItem` refuses overwriting an item already linked to another statement line (`409 conflict`), and `releaseUnlinkedStatementLines` reverts linked statement lines back to `unmatched` (audited) whenever unticking, draft deletion, or undo leaves no active `reconciliation_items` referencing the line. `POST /bank-statement-lines/{id}/create-transaction` creates a draft deposit or withdrawal dated on the statement line and suggests `default_fee_account_id` or `default_interest_account_id` from in-code keyword lists when `counter_account_id` is omitted.

## Banking reports (Step 5.7)

All four reports (`register`, `outstanding-items`, `reconciliations/{id}/report`, `cash-position`) execute inside one `RepeatableRead` transaction and are readable by both Admin and Finance. Historical cleared status for `register` (using `to` or today UTC), `outstanding-items`, and `cash-position` checks `(completed_at AT TIME ZONE 'UTC')::date <= as_of AND (undone_at IS NULL OR (undone_at AT TIME ZONE 'UTC')::date > as_of)` (with lines dated `<= reconcile_start_date` counting as cleared once activated).

`GET /bank-accounts/{id}/register` computes true `running_balance` across all lines in ledger order (`entry_date, number_seq, line_number`) before applying `status` (`all`/`cleared`/`uncleared`) and pagination. `GET /reconciliations/{id}/report` partitions items against the reconciliation's own cleared set plus prior completed reconciliations with `statement_date <= rec.statement_date` (independent of completion timestamp) so `adjusted_ledger_balance - ledger_balance = proof_difference = 0.00`.

## Banking PDF output (Step 5.8)

`GET /reconciliations/{id}/pdf`, `GET /bank-transactions/{id}/pdf`, and `GET /bank-accounts/{id}/register/pdf` reuse `github.com/go-pdf/fpdf` with Helvetica Latin-only fonts (non-ASCII replaced with spaces), safe `Content-Disposition` filenames, diagonal watermarks (`DRAFT`, `VOID`, `UNDONE`), and signature lines (`Prepared by` / `Reviewed by` / `Date` on reconciliations; `Prepared by` / `Approved by` / `Received by` on vouchers). All three endpoints are readable by Admin and Finance with full tenant isolation.

## Frontend, bank accounts and transactions (Step 5.9)

Bank accounts live at `/bank-accounts` and transactions at `/bank-transactions` under a `Banking` navigation group. `orderCashAccounts` in `web/lib/banking.ts` sorts registered bank accounts ahead of other cash/bank GL accounts in receipt, vendor payment, and refund pickers, while keeping `kind`/`account_id` immutable on edit and excluding control and linked accounts from bank transaction counter pickers.

Real-time **Save and post** creates a draft via `POST /bank-transactions` and posts it via `/bank-transactions/{id}/post`; batch mode attaches `bank_transaction` items via `POST /journal-batches/{id}/items`, with `bank_transaction` integrated into `journal-batches.tsx`, `unassignedBatchDrafts`, and `refreshJournal`. On `409 has_cleared_bank_lines`, `BankTransactionDetail` reads `details[].reconciliation_numbers`, resolves completed `REC-...` numbers via `GET /bank-accounts/{id}/reconciliations` (handling `draft:` prefixes directly), and links to `/reconciliations/{id}` (built in Step 5.10).

## Frontend, statements, reconciliation, and reports (Step 5.10)

Exposed nullable `import_profile` on `banking.BankAccount` (`api/internal/banking/bank_accounts.go` and `api/openapi.yaml`) so the statement import wizard reloads saved CSV column mappings across sessions without adding a separate GET endpoint. Placed bank-account sub-views under `/bank-accounts/[id]/{statements,reconciliation-setup,reconciliations,register}` (with `reconciliation-setup` gated to Admin in `workspace.tsx`), dual-mode draft workspace / completed report at `/reconciliations/[id]`, reports at `/reports/{outstanding-items,cash-position}`, and a `CashPositionCard` on `/dashboard`.

`ReconciliationWorkspace` keeps optimistic `pendingTicks` state so checkbox autosaves reflect clicks immediately and roll back on error, while `receipts.tsx` renders `<ErrorNotice error={action.error} />` inside the Void dialog so `409 has_cleared_bank_lines` is immediately visible without closing the modal. Added [PHASE_5_MANUAL_TESTS.md](PHASE_5_MANUAL_TESTS.md) covering Steps 5.1–5.10, including a cutover scenario with an outstanding payment and a month-end reconciliation.
