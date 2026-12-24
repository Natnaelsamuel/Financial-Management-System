# Phase 4 manual test guide (Steps 4.1–4.12)

Run the cases in order on a fresh local company. The walkthrough exercises payable mappings and input VAT accounts, vendors, purchase bills, vendor payments with withholding, debit notes, customer and vendor refunds, vendor opening balances, mixed receivables/payables batches, PDF output, and payables reports (aging, statements, reconciliation). Expected document and journal numbers assume this guide supplies the company's first postings. For a failure, record the case, the action, the actual result, and the API request ID if available. [Phase 4 plan](PLAN.md) · [Project status](STATUS.md)

## Set up the test company

1. Start the stack with `make up` (Windows: `docker compose --project-directory . -f deploy/docker-compose.yml up --build --wait --wait-timeout 120`). Register and approve **Phase 4 Books A** as **Trial**, completing **Company setup** with **Service business**, **Accrual**, and **ETB**.

2. In **Chart of accounts**, confirm these active postable accounts exist: `1030 Cash On Hand` (asset, subtype `cash`; `1010 Cash` or `1020 Bank` also work), `1350 Input VAT` (asset, subtype `vat_input`), `2010 Accounts payable` (liability, subtype `accounts_payable`), `2150 Withholding payable` (liability, subtype `withholding_tax`), `2200 Output VAT` (liability, subtype `vat_output`), `3200 Opening equity` (equity), and `5100 Office supplies` (expense). Keep `1200 Accounts receivable` (asset, subtype `accounts_receivable`) available. (`2000 Liabilities` and `5000 Expenses` are header accounts and cannot be posted to.)

3. As Admin, open **Fiscal years → New fiscal year** and create **FY 2033 A** from `2033-01-01` to `2033-03-31` with **Gregorian months**. All three periods start **Open**.

4. Invite a second user with the **Finance** role from **Employees**, accept the invite in a separate browser profile, and keep Admin and Finance open side by side.

## 1. Payable mappings and input VAT accounts (Step 4.1)

1. As Admin, open **Tax rates** (`/settings/tax-rates`). Click **New tax rate** and create **Purchase VAT 15%** (`15`, kind **VAT**, applies to **Both**, Account `2200 · Output VAT`, Input VAT account blank). Confirm the table shows the warning **Missing input VAT account**.

2. Edit **Purchase VAT 15%**, set **Input VAT account** to `1350 · Input VAT`, and save. Confirm the warning disappears and `1350 · Input VAT` is shown.

3. Create **WHT 2%** (`2`, kind **Withholding**, applies to **Purchases**, no account).

4. Open **Account mappings** (`/settings/account-mappings`). Verify **Accounts payable** and **Withholding payable** appear alongside the receivable mappings. Map **Accounts payable** to `2010 · Accounts payable` (note it refuses manual lines) and **Withholding payable** to `2150 · Withholding payable` (note it allows manual settlement entries).

5. Verify from **Journal entries → New entry** that posting a manual line to `2010` is refused with `control_account_manual_entry`, whereas posting a manual line to `2150` succeeds.

## 2. Vendors (Step 4.2)

1. Open **Vendors → New vendor**. Create **Abay Supplies PLC** with TIN `0011223344`, bank name `CBE`, bank account `1000123456`, payment terms `30`, and **Default withholding rate** set to **WHT 2%**. Verify code `V-000001`, **Active**, and balance cards `0.00 / 0.00 / 0.00`.

2. Filter the list by **Active only**, search `Abay`, and test **Deactivate vendor** / **Reactivate vendor** as Admin. Confirm Finance does not see **Deactivate vendor**.

## 3. Purchase bills and duplicate warning (Step 4.3)

1. Open **Purchase bills → New bill**. Select `V-000001 · Abay Supplies PLC`, supplier invoice number `SUP-1001`, bill date `2033-01-10`. Confirm **Due date** auto-fills to `2033-02-09` (30 days later).

2. Add line 1: `Paper and toner`, qty `2`, unit price `100`, account `5100 · Office supplies`, tax rate **Purchase VAT 15%**. Confirm live totals show Subtotal `200.00`, VAT `30.00`, Total `230.00`.

3. Save draft and click **Post**. Confirm heading `BILL-000001`, badges **Posted**/**Unpaid**, and linked journal entry `JE-000001` debiting `5100` `200.00`, debiting `1350` `30.00`, and crediting `2010` `230.00`.

4. Open **Purchase bills → New bill**, pick `V-000001`, and enter supplier invoice number `sup-1001` (different casing). Confirm the inline warning **Duplicate supplier invoice number** appears.

5. On `BILL-000001`, confirm Finance does not see **Void bill**, while Admin does.

## 4. Vendor payment with withholding (Steps 4.4 & 4.10)

1. Open **Vendor payments → New payment**. Pick `V-000001 · Abay Supplies PLC`, payment date `2033-01-15`, account `1030 · Cash On Hand`, method **Bank transfer**, reference `TRX-77`.

2. Enter **Amount paid** `196.00` and click **Allocate oldest first** on `BILL-000001`. Confirm the form suggests **WHT 2%** of the net (before VAT) share of the allocated amount and offers **Apply suggested** (editable manually). Set **Withholding amount** to `4.00` so **Total settled** is `200.00`, allocate `150.00` to `BILL-000001`, and verify **Unapplied remainder: 50.00**.

3. Click **Save and post**. Confirm `PAY-000001` posts with linked JE debiting `2010` `200.00`, crediting `1030` `196.00`, and crediting `2150` `4.00`. Click **Download PDF** and verify `PAY-000001.pdf` lists `BILL-000001`, amounts paid/withheld/settled, and **Prepared by / Approved by / Received by** signature lines.

4. Apply part of the remaining `50.00` later from the payment detail page (`Apply to open bill`: `20.00` on `BILL-000001`), then click **Reverse** on that allocation and confirm `Unapplied` returns to `50.00`.

## 5. Debit notes (Steps 4.5 & 4.10)

1. Open **Debit notes → New debit note**. Pick `V-000001`, optional **Original bill** `BILL-000001`, date `2033-01-18`, reason `Damaged box`, and enter 1 line (`25.00` net on `5100`, **Purchase VAT 15%** -> `28.75` total).

2. Post the debit note (`DN-000001`), download `DN-000001.pdf`, and verify its unapplied balance and linked journal entry.

## 6. Refunds (Step 4.6)

1. Open **Refunds → New refund**. Keep direction **Vendor refund**, pick `V-000001`, and choose source `PAY-000001 (Remaining: 50.00)`. Enter refund date `2033-01-20`, account `1030 · Cash On Hand`, amount `30.00`, and click **Save and post**.

2. Confirm `RF-000001` posts, `PAY-000001` unapplied balance drops from `50.00` to `20.00`, and attempting to void `PAY-000001` while `RF-000001` is posted is refused with `409 has_refunds`.

3. Repeat for **Customer refund** against any posted customer receipt/credit note with an unapplied remainder.

4. Void `RF-000001` as Admin with void date `2033-01-21` and confirm `PAY-000001` unapplied balance returns to `50.00`.

## 7. Vendor opening balances wizard (Step 4.7)

1. Post a GL opening balance entry on `2033-01-01` debiting `3200 Opening equity` `500.00` and crediting `2010 Accounts payable` `500.00`.

2. Open **Vendor opening balances** (`/vendors/opening-balances`). Confirm the check shows **Difference found** (`0.00` vs `500.00`).

3. Upload a CSV with `vendor_code,external_number,bill_date,due_date,amount` containing one bad row (e.g. negative amount) and click **Preview import**: confirm row errors appear and **Confirm import** is disabled.

4. Fix the CSV to `V-000001,OB-SUP-1,2032-12-15,2033-01-15,500.00`, preview (`Ready to import`), and confirm import. Verify the check badge flips to **Matched**.

## 8. Payables aging, due this week, statements, and reconciliation (Step 4.8)

1. Open **Payables aging** (`/reports/payables-aging`), select `as_of 2033-02-01`, toggle **Basis** between **Due date** and **Bill date**, click **View bills** to drill down to open bills for `V-000001`, and click **Export CSV**.

2. On **Purchase bills**, click **Due this week** to verify the `due_from`/`due_to` weekly filter.

3. Open **Vendors → Abay Supplies PLC → Statement**, apply date range `2033-01-01` to `2033-01-31`, verify running balances match the balance cards, and click **Download PDF** (`statement-V-000001.pdf`).

4. Open **Payables reconciliation** (`/reports/payables-reconciliation`) with `as_of 2033-02-01`. Confirm status **Reconciled**, **Difference** `0.00`, and **Unattributed ledger AP** `500.00` (from the GL opening entry).

## 9. Mixed batches in batch posting mode (Step 4.9)

1. As Admin, switch **Company settings → Posting mode** to **Batch posting**. Create an open batch in **Journal batches**.

2. Create a draft purchase bill, vendor payment, debit note, and refund, and add them via **Add to batch** (or **Add existing draft** on the batch detail page) alongside a manual journal entry or sales invoice.

3. Confirm single-document **Post** is refused in batch mode (`409 batch_mode_requires_batch`), while posting the batch posts all items atomically in one transaction with gap-free numbers across every series.

4. Switch posting mode back to **Real-time posting** once no open batches remain.
