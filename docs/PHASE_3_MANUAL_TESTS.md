# Phase 3 manual test guide (Steps 3.1–3.11)

Run the cases in order on a fresh local company. The walkthrough exercises the tax/mapping settings pages, the customer directory, customer opening balances, sales invoices, receipts, credit notes, mixed document batches, PDF output, and receivables reports (aging, statements, reconciliation) that Phase 3 implements. Expected document and journal numbers assume this guide supplies the company's first postings. For a failure, record the case, the action, the actual result, and the API request ID if available. [Phase 3 plan](PLAN.md) · [Project status](STATUS.md)

## Set up the test company

1. Start the stack with `make up` (Windows: `docker compose --project-directory . -f deploy/docker-compose.yml up --build --wait --wait-timeout 120`). In the web app, create a founder account, verify the email in Mailpit, and sign in. Register **Phase 3 Books A** and approve it as **Trial** as the platform account. Complete **Company setup** with **Service business** applied to the chart, **Accrual**, and **ETB**.

2. In **Chart of accounts**, add these postable accounts (keep them active): `1030 Cash on hand` (asset, subtype `cash`), `1300 Withholding receivable` (asset, subtype `withholding_tax`), `2200 Output VAT` (liability, subtype `vat_output`), `3200 Opening equity` (equity), `4020 Consulting revenue` (revenue), and `4100 Training revenue` (revenue). Keep the template's `1200 Accounts receivable` (asset, subtype `accounts_receivable`) available.

3. As Admin, open **Fiscal years → New fiscal year** and create **FY 2032 A** from `2032-01-01` to `2032-03-31` with **Gregorian months**. All three periods start **Open**.

4. Invite a second account with the **Finance** role from **Employees**, accept the token from Mailpit in a separate browser profile, and sign in as Finance selecting Books A. Keep the Admin and Finance profiles in separate browser profiles for the role checks.

## 1. Tax rates and account mappings (Admin settings)

1. As Admin, confirm the sidebar groups pages into sections: **Overview**, **Books** (Chart of accounts, Fiscal years, Journal entries, Journal batches), **Customers & sales** (Customers, Sales invoices, Receipts, Credit notes), **Reports** (Trial balance, Receivables aging, Receivables reconciliation, Audit log), and an **Administration** section (Opening balances, Customer opening balances, Tax rates, Account mappings, Employees, Company setup, Company settings). As Finance, the **Administration** section is absent, and visiting `http://localhost:3000/settings/tax-rates`, `/settings/account-mappings`, or `/customers/opening-balances` directly returns you to **Overview**.

2. Open **Tax rates** on a fresh company. The table is empty with the empty-state copy. Click **Add default rates**. Rows **VAT 15%** (`15%`, VAT, Sales, no account) and **Zero-rated 0%** (`0%`) appear. Clicking **Add default rates** again is idempotent: still exactly two rows.

3. Click **Edit** on **VAT 15%**. Save with an empty name: the dialog shows "Enter a tax rate name." Save with rate `15.5` and account `2200 · Output VAT`. The row now shows the account name. Try saving rate `1500`: the rate hint blocks it. From Swagger, `PATCH /api/v1/tax-rates/{id}` with rate `18` after this rate is used on a posted invoice returns `409 conflict`.

4. Click **New tax rate** and create **WHT 2%** with kind **Withholding**, applies to **Purchases**, and no account. Verify a duplicate-name create returns a field-level conflict message inline in the dialog. Click **Deactivate** on **WHT 2%**; its status badge becomes **Inactive** and the action disappears (deactivation is idempotent server-side).

5. Open **Account mappings**. Two regions render: **Accounts receivable** and **Withholding receivable**, each with its one-line posting explanation. On a fresh chart the accounts-receivable region says it is not configured and preselects the suggested `1200` account from its subtype. Choose `1200 · Accounts receivable` and click **Save mapping**; the region now reads `Mapped to 1200 · Accounts receivable`. Repeat for **Withholding receivable** with any active asset account you create for it.

6. Try mapping a revenue account (`4020`) for accounts receivable: the save fails with the account field error, since only active postable asset accounts are accepted. As Finance, none of these pages are reachable (see case 1).

## 2. Customers

1. Open **Customers**. The sidebar link exists for both roles. With no customers the empty state shows. Apply the **Active only** and **Inactive only** filters and clear them; each returns to the full list without pagination noise.

2. Click **New customer**. Submit with an empty name: "Enter a customer name." appears. Create **Selam Trading** with TIN `0044556677`, contact `Abebe Kebede`, email `abebe@selam.test`, address `Bole Road, Addis Ababa`, terms `30`, credit limit `1000.00`, and notes. Expect the detail page for **Selam Trading** showing code `C-000001`, **Active**, terms `30 days`, credit limit `1000.00`, withholding agent **No**, and balance cards `0.00 / 0.00 / 0.00`.

3. Create **Meron plc** with the same TIN. Its detail shows a duplicate-TIN warning row (the write succeeds with a warning). Search `Selam` in the list and confirm only that customer matches; searching by code `C-0000` also matches.

4. On Selam Trading, click **Edit customer**. Clear the credit limit and save; the detail shows **No limit**. Set it back to `1000.00`. As Finance, open the same detail: **Edit customer** and **New invoice** are visible, while **Deactivate customer** and **Reactivate customer** are absent.

5. As Admin, click **Deactivate customer** on Meron plc and confirm. The badge flips to **Inactive**, the inactive note appears, and the list filter **Inactive only** now lists it. Click **Reactivate customer** to restore it.

## 3. Sales invoices in real-time mode

1. Confirm **Company settings** still shows **Real-time posting**, then open **Sales invoices → New invoice**. With no customer chosen, saving shows "Select a customer." The customer picker lists only active customers (deactivated ones are absent).

2. Choose **C-000001 · Selam Trading**, invoice date `2032-01-10`, reference `SO-77`. Enter line 1: description `Consulting services`, quantity `2`, unit price `100`, revenue account `4020 · Consulting revenue`, tax rate **VAT 15%**. The live **Invoice totals** show Subtotal `200.00`, VAT `30.00`, Total `230.00`. Press Tab in the last description to append a line; enter quantity `1`, unit price `1.0005`, account `4100 · Training revenue`, no tax. Totals update to Subtotal `201.00`, VAT `30.00`, Total `231.00` (half-up per line: `1.0005 → 1.00`).

3. Validation checks before saving: a blank quantity shows "Enter a quantity above zero."; unit price `1.5.5` shows the four-decimal hint; choosing the `1200` AR account is impossible because the revenue picker lists revenue accounts only. Remove line 2 and save with **Save draft**.

4. The draft detail shows heading **Draft sales invoice**, badges **Draft**/**Unpaid**, totals `200.00 / 30.00 / 230.00`, allocated `0.00`, balance due `230.00`, an **Edit draft** link, **Copy as draft**, **Delete draft**, **Download PDF**, and (real-time mode) **Post**. Click **Download PDF**: the browser saves `draft-sales-invoice-########.pdf` and the file opens with a diagonal **DRAFT** watermark.

5. Click **Post**. The heading becomes `INV-000001` with badges **Posted**/**Unpaid**, totals unchanged, and links **View customer** and **View journal entry**. Follow **View journal entry**: expect `JE-000001`, balanced debit `230.00` (AR line, memo `INV-000001`) against credits `200.00` on `4020` and `30.00` on `2200`. Go back to the invoice.

6. Credit-limit warning: temporarily set Selam Trading's credit limit to `100.00`, then copy the posted invoice with **Copy as draft** (prefilled header and lines) and post the copy as `INV-000002`. The posted invoice shows the banner "This customer now exceeds their credit limit." Restore the limit to `1000.00` and void `INV-000002` (see case 6) to clean up.

7. Invoice list filters: open **Sales invoices**. Apply status **Draft**, then **Posted**, then **Void**; each filters correctly. Filter by customer **Selam Trading**, then dates from/to `2032-01-10`, then search `SO-77`; the row set narrows to the matching invoices. After its due date passes (or by temporarily setting a past due date on a new draft), the **Overdue only** checkbox returns exactly that invoice with an **Overdue** payment badge.

8. Edit conflict: open a draft invoice's **Edit draft** in two tabs. Change the description in one and save; in the other, edit and save: the card "This invoice has changed since you loaded it." appears with **Reload invoice**, which replaces local edits with the server version.

## 4. Void, copy, delete, and isolation

1. As Finance, open `INV-000001`. **Download PDF** is available and saves `INV-000001.pdf` (no watermark). **Void invoice** is absent. As Admin, the button is present.

2. As Admin, click **Void invoice**. Leave the reason empty: the dialog blocks with "Enter a reason for voiding the invoice." Enter reason `Canceled by the customer`, void date `2032-01-11` (any date inside an open period; leaving it blank uses today and fails with "A fiscal period must contain the journal entry date" when the fixture year does not cover today). Confirm.

3. The invoice stays at heading `INV-000001` but now shows badge **Void**, balance due `0.00`, and the reason text. Its PDF downloads with a **VOID** watermark. The journal list shows the voiding reversal entry netting the original to zero, and the customer balance cards return to `0.00`.

4. Create one more draft invoice and click **Delete draft**, confirming the dialog. The list returns with the draft gone and a success toast.

5. Cross-tenant isolation: copy the URL of a Books A invoice. Register/approve a second company **Phase 3 Books B** in another profile, sign in there, and open the Books A URL. The invoice detail resolves to the not-found error state, not the other company's document.

## 5. Sales invoices in batch mode

1. As Admin, switch **Company settings → Posting mode** to **Batch posting**. Open **Sales invoices → New invoice**: the editor now shows an **Open batch** picker instead of **Save and post**, and the detail page of any draft invoice hides **Post** and links to **journal batches** instead.

2. With no open batch, the editor links to **Journal batches** to create one. Create batch **January sales** there. Back in the invoice editor, select `B-000001 · January sales`, enter one valid line (`2 × 100`, VAT 15%, account `4020`, date `2032-01-15`), and click **Add to batch**. You land on the batch detail, where the new **Batch documents** section lists the sales invoice with type `sales invoice`, its date, **Draft**, and debit/credit totals `230.00`.

3. Post the batch. The document row becomes `INV-000003` (next gap-free number) with a **View journal entry** link to the entry posted in the same transaction; the batch shows **Posted**. A single-document post attempt from Swagger in batch mode returns `409 batch_mode_requires_batch`.

4. Repeat with an invalid document: create a draft invoice dated `2032-05-01` (outside the fiscal year) and add it to a new open batch. The batch detail lists its validation issue; clicking **Post batch** fails with the per-item issue list linking the invoice, nothing posts, and no `INV-` number is consumed (the next valid posting reuses the expected sequence).

5. Switch posting mode back to **Real-time posting** only after the open batches are posted or deleted; while an open batch exists, the mode switch is refused with `open_batches_exist`.

## 6. Customer detail tabs

1. Open Selam Trading with at least one posted invoice, receipt, and credit note. The tabs render: **Invoices**, **Receipts**, **Credit notes**, **Statement**.

2. **Invoices** lists this customer's invoices with number, date, total, balance due, status, and payment badges; other customers' invoices are absent. **Receipts** and **Credit notes** show that customer's documents with clickable links to each receipt and credit note detail page.

3. Switch to **Statement**. With blank dates the statement covers full history: opening balance `0.00`, posted documents in date order with running balance, and closing balance matching the balance cards. Apply `from 2032-01-11` and `to 2032-01-31` and click **Apply filters**, then click **Download PDF** to download `statement-C-000001.pdf` and confirm it renders the customer, period, lines, and balances.

4. Confirm the balance-card figures reconcile: net balance equals outstanding invoices minus unapplied credits, and the AR control account ledger balance equals the sum of customer balances (checkable on **Trial balance** for `1200` and **Receivables reconciliation**).

## 7. Customer opening balances wizard (Admin)

1. Ensure the **GL opening balance** (`Opening balances` in Administration) has a posted entry on `2032-01-01` debiting `1200 Accounts receivable` for `500.00` and crediting `3200 Opening equity` for `500.00`.

2. Open **Customer opening balances** (`/customers/opening-balances`). The **Ledger reconciliation check** card initially shows **Difference found** (`0.00` opening invoices vs `500.00` GL opening balance AR).

3. Upload a CSV with `customer_code,external_number,invoice_date,due_date,amount` containing one invalid row (e.g. `invoice_date` after `2032-01-01` or negative amount) and click **Preview import**. Confirm the dry-run table shows the row error and **Fix row errors**, and **Confirm import** is disabled.

4. Replace with a valid CSV (`C-000001,OB-100,2031-12-15,2032-01-15,500.00`), click **Preview import** (shows **Ready to import**, total `500.00`), then click **Confirm import**. Confirm the check badge flips to **Matched** with difference `0.00`, and the imported opening invoice appears in **Sales invoices** (and cannot be voided).

## 8. Receipts and allocations

1. Edit **Selam Trading** to enable **Withholding agent**, and create an active **Withholding** tax rate (`WHT 2%`, `2.00`, mapped to `1300 · Withholding receivable`).

2. Open **Receipts → New receipt**. Select **C-000001 · Selam Trading**, date `2032-01-20`, deposit account `1030 · Cash on hand`, method **Cash**, and amount received `200.00`. Confirm **Withholding amount** is suggested automatically (adjust to `0.00` if testing exact `200.00` cash), click **Allocate oldest first**, and verify `Unapplied remainder` updates live (`0.00` when fully allocated, or positive if `Amount received` exceeds open invoice balances).

3. Click **Save and post** (in real-time mode). On `RCT-000001`, verify **Download PDF** saves `RCT-000001.pdf` without a watermark.

4. Post another receipt for `100.00` with no allocations (`Unapplied: 100.00`). From its detail page, use **Apply unapplied amount** to allocate `50.00` to an open invoice, then click **Reverse** on that allocation row (`Status` becomes reversed and `Unapplied` returns to `100.00`).

5. As Admin, test **Void** with a reason on the unallocated receipt (confirming Finance does not see **Void**), and verify its PDF now shows a **VOID** watermark. In **Batch posting** mode, verify **New receipt** offers **Open batch** + **Add to batch** and the batch detail lists `receipt` items alongside invoices and journal entries.

## 9. Credit notes

1. Open **Credit notes → New credit note**. Select **C-000001 · Selam Trading**, choose an open **Original invoice**, enter date `2032-01-22`, reason `Service discount`, and one line (`1 × 50.00`, `4020 · Consulting revenue`, `VAT 15%` -> total `57.50`). Confirm the totals preview and click **Save and post**.

2. On `CN-000001`, verify **Download PDF** saves `CN-000001.pdf`, lines and allocations display, and Admin can **Void** (after reversing any active allocations) while Finance cannot.

3. In **Batch posting** mode, add a draft credit note to an open batch and post the mixed batch (`journal_entry`, `sales_invoice`, `receipt`, `credit_note`) from **Journal batches**, verifying gap-free numbering and all-or-nothing validation.

## 10. Receivables aging and reconciliation reports

1. Open **Reports → Receivables aging**. Set **As of** to `2032-02-01`, test toggling **Basis** between **Due date** and **Invoice date**, and click **Apply**. Verify bucket columns (`Not due`, `1–30`, `31–60`, `61–90`, `>90`), `Balance due`, `Unapplied`, and `Net balance` match the open invoices and unapplied credits as of that date.

2. Click a customer name to drill down to their customer profile, and click **Export CSV** to verify `receivables-aging-2032-02-01.csv` downloads cleanly.

3. Open **Reports → Receivables reconciliation**, set **As of** to `2032-02-01`, and click **Apply**. Verify **Reconciled** displays with **Difference** `0.00` (`Ledger AR balance == Customer balances total`), and the per-customer table lists each customer's sub-ledger and ledger partner balances.
