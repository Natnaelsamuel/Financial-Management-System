# Phase 5 manual test guide (Steps 5.1–5.10)

Run the cases in order on a fresh local company. The walkthrough exercises bank and cash accounts, linked ledger account protection, deposits/withdrawals/transfers (including batch mode), CSV statement imports with saved mapping profiles, cutover reconciliation setup with an outstanding payment at the start date, month-end reconciliation (suggestions, manual matching, creating a transaction from a fee line, autosave, completion), cleared-line void/reverse refusal, Admin undo, historical reports, PDFs, and the dashboard cash position card. Expected numbers assume this guide supplies the company's first postings. For a failure, record the case, the action, the actual result, and the API request ID if available. [Phase 5 plan](PLAN.md) · [Project status](STATUS.md)

## Set up the test company

1. Start the stack with `make up` (Windows: `docker compose --project-directory . -f deploy/docker-compose.yml up --build --wait --wait-timeout 120`). Register and approve **Phase 5 Books A** as **Trial**, completing **Company setup** with **Service business**, **Accrual**, and **ETB**.

2. In **Chart of accounts**, confirm these active postable accounts exist (create any missing ones): `1021 CBE Operating GL` (asset, subtype `bank`), `1022 Awash Reserve GL` (asset, subtype `bank`), `1030 Petty Cash GL` (asset, subtype `cash`), `1200 Accounts receivable` (asset, subtype `accounts_receivable`), `3200 Opening equity` (equity), `4010 Service revenue` (revenue), `4020 Interest income` (revenue), `5010 Bank charges` (expense), and `5020 Office expense` (expense).

3. Open **Account mappings** (`/settings/account-mappings`) and map **Accounts receivable** to `1200 · Accounts receivable`.

4. As Admin, open **Fiscal years → New fiscal year** and create **FY 2026** from `2026-01-01` to `2026-12-31` with **Gregorian months**. All periods start **Open**.

5. Create one customer **Sheba Trading PLC** (`payment_terms_days: 30`) under **Customers**.

6. Invite a second user with the **Finance** role from **Employees**, accept the invite in a separate browser profile, and keep Admin and Finance open side by side.

## 1. Bank and cash accounts & GL protection (Step 5.1)

1. As Admin, open **Bank accounts** (`/bank-accounts`) and click **New bank account**. Create **CBE Main** (`kind: bank`), confirm `1021 · CBE Operating GL (Suggested)` appears at the top, enter bank name `Commercial Bank of Ethiopia`, account number `1000123456789`, **Default fee account** `5010 · Bank charges`, and **Default interest account** `4020 · Interest income`.

2. Create a second bank account **Awash Reserve** linked to `1022 · Awash Reserve GL`, and a cash account **Petty Cash** (`kind: cash`) linked to `1030 · Petty Cash GL`.

3. Open **Chart of accounts**, try to deactivate, delete, retype, or mark `1021 · CBE Operating GL` as a header account. Confirm the API refuses because it is linked to a bank account.

4. Create a temporary bank account linked to a spare bank GL account (or check **Petty Cash** while balance is `0.00`), deactivate and reactivate it as Admin, and verify Finance does not see **New bank account**, **Edit**, or **Deactivate**.

## 2. Deposits, withdrawals, transfers & partner picker order (Steps 5.2 & 5.9)

1. Open **Receipts → New receipt**, **Vendor payments → New payment**, and **Refunds → New refund**. Confirm registered bank and cash accounts (`Awash Reserve`, `CBE Main`, `Petty Cash`) appear before unlinked asset accounts.

2. Open **Bank transactions → New transaction** (`/bank-transactions/new`).
   - On **Deposit**, confirm `1200 · Accounts receivable` and `1022 · Awash Reserve GL` are excluded from **Counter account**. Post `1000.00` into **CBE Main** on `2026-01-05`, counter `4010 · Service revenue`, reference `DEP-REF-1`, description `Wire DEP-REF-1`. Confirm `DEP-000001` (`Posted`) and open its **Journal entry** and **Download PDF** voucher.
   - On **Withdrawal**, post `150.00` from **CBE Main** on `2026-01-08`, counter `5020 · Office expense`, description `Stationery`. Confirm `WDL-000001`.
   - On **Transfer**, confirm **CBE Main** is excluded from **To account**. Post `200.00` from **CBE Main** to **Awash Reserve** on `2026-01-10`, description `Reserve funding`. Confirm `TRF-000001`.

3. On the linked journal entry for `DEP-000001`, confirm **Reverse** and **Copy** are refused (`managed_by_document`).

4. Confirm **Deactivate** on **CBE Main** is blocked while its balance is non-zero (`650.00`).

5. Confirm Finance cannot see **Void** on `DEP-000001`. Do **not** void `DEP-000001` yet (or void a separate draft/test transaction if checking voiding, then keep `CBE Main` at a clean balance for cutover below).

## 3. Cutover reconciliation setup with an outstanding payment (Step 5.4)

To simulate a realistic cutover where a supplier cheque is recorded in the ledger on or before the start date (`2026-01-31`) but has not cleared the bank statement yet:

1. Record a posted manual opening balance entry (or journal entry) on `2026-01-01` debiting `1021 · CBE Operating GL` `5000.00` and crediting `3200 · Opening equity` `5000.00`. (CBE Main ledger balance on `2026-01-31` becomes `5650.00`.)

2. Post a withdrawal on **CBE Main** dated `2026-01-30` for `300.00` to `5020 · Office expense` with reference `CHQ-099`, description `Year-start cheque`. (CBE Main ledger balance on `2026-01-31` becomes `5350.00`, while the bank statement on `2026-01-31` still shows `5650.00` because `CHQ-099` has not cleared!)

3. As Finance, open `/bank-accounts/<cbe-id>/reconciliation-setup` and confirm you are redirected to `/dashboard`.

4. As Admin, open **Bank accounts → CBE Main → Setup** (`/bank-accounts/<cbe-id>/reconciliation-setup`).
   - Enter **Start date** `2026-01-31` and **Start balance** `5650.00`, then click **Save start point**.
   - Confirm **Ledger balance as of start** shows `5350.00` and **Difference** shows `300.00` (amber; **Activate** is disabled).
   - Under **Opening items**, add an **Outstanding payment**, date `2026-01-30`, reference `CHQ-099`, description `Year-start cheque`, amount `300.00`.
   - Confirm **Opening items net** is `-300.00`, **Difference** turns green at `0.00`, and **Activate** is enabled.
   - Click **Activate** and confirm in the dialog. Status switches to **Activated** and setup inputs are locked.

5. Try posting a bank deposit or journal line to `1021 · CBE Operating GL` dated `2026-01-31` (or earlier). Confirm it is refused with `409 before_reconciliation_start`.

## 4. February activity & CSV statement import (Step 5.3)

1. Post a customer receipt in **Receipts → New receipt** for **Sheba Trading PLC**, dated `2026-02-10`, deposit account **CBE Main**, method **Bank transfer**, amount `1000.00`, reference `RCT-FEB-1`. Note the receipt number (e.g. `RCT-000001`) and its linked journal entry number (e.g. `JE-000006`).

2. Post a bank deposit on **CBE Main** dated `2026-02-12`, counter `4010 · Service revenue`, amount `250.00`, reference `DEP-FEB-1`, description `Client wire DEP-FEB-1`.

3. Post a bank withdrawal on **CBE Main** dated `2026-02-20`, counter `5020 · Office expense`, amount `100.00`, reference `CHQ-105`, description `Courier cheque` (leave this uncleared at month-end to verify outstanding items!).

4. Create `feb-2026.csv` with the following rows (replace `<JE-NUM>` with the receipt's `JE-...` number):

```csv
Date,Description,Reference,Amount
2026-02-04,Cheque cleared CHQ-099,CHQ-099,-300.00
2026-02-10,Customer payment RCT-000001,<JE-NUM>,1000.00
2026-02-12,Client wire DEP-FEB-1,DEP-FEB-1,250.00
2026-02-25,Monthly service fee,FEE-02,-15.00
```

   (Starting balance `5650.00` − `300.00` + `1000.00` + `250.00` − `15.00` = `6585.00` ending balance.)

5. Open **Bank accounts → CBE Main → Statements** (`/bank-accounts/<cbe-id>/statements`). Upload `feb-2026.csv`, set **Opening balance** `5650.00`, **Closing balance** `6585.00`, map `Date` (`YYYY-MM-DD`), `Description`, `Reference`, `Amount` (single signed column), click **Preview import**. Confirm **Ready to import** (`4` lines, `0` errors, `0` duplicates).

6. Click **Confirm import**. Reload the page and confirm **Saved profile loaded** appears and the mapping fields stay pre-filled.

7. Re-upload the exact same `feb-2026.csv` and click **Confirm import**: confirm duplicate file import is refused (`409 conflict`).

## 5. Month-end reconciliation workspace (Steps 5.5 & 5.6)

1. Open **Bank accounts → CBE Main → Reconciliations** and click **New reconciliation**. Pick `feb-2026.csv`, verify **Statement date** `2026-02-25` (or set `2026-02-28`) and **Ending balance** `6585.00`, and click **Start reconciliation**.

2. On `/reconciliations/<rec-id>`, confirm **Beginning balance** is `5650.00`, **Ending balance** is `6585.00`, **Complete** is disabled, and the opening item `CHQ-099` (`-300.00`) appears on the right alongside February ledger items.

3. Click **Suggest matches**. Confirm `high` confidence badges appear for `CHQ-099`, the receipt, and `DEP-FEB-1`. Click **Accept all high**. Confirm those statement lines turn `matched` and the right-hand checkboxes auto-tick.

4. On the unmatched `Monthly service fee` (`-15.00`) row on the left panel, click **Create transaction**. Confirm **Counter account** auto-suggests `5010 · Bank charges` and click **Create and post**.

5. Tick the newly posted `WDL-... (FEE-02)` (`-15.00`) item on the right panel (use keyboard `Space` to test keyboard-friendly ticking and autosave; or click **Accept all high** in the refreshed suggestions list). Verify **Cleared balance** is `6585.00` and **Difference** turns green at `0.00`. (Leave `CHQ-105` `-100.00` unticked!)

6. Click **Complete**. Confirm the heading updates to `REC-000001`, status **Completed**, and **Proof difference** is `0.00` (`Adjusted ledger balance` `6485.00` = `Ledger balance` `6485.00` = `6585.00` − `100.00` outstanding cheque).

## 6. Cleared-line protection, PDFs & Admin undo (Steps 5.5 & 5.8)

1. Open the reconciled customer receipt (`RCT-000001`) and as Admin click **Void**, enter a reason, and submit. Confirm the Void dialog shows the `has_cleared_bank_lines` error referencing `REC-000001`.

2. Try voiding the reconciled bank deposit (`DEP-FEB-1`) as Admin. Confirm `has_cleared_bank_lines` shows inline with a clickable link back to `REC-000001`.

3. On `REC-000001`, click **Download PDF** and confirm `REC-000001.pdf` includes beginning/ending balance, cleared counts/totals, `CHQ-105` outstanding, proof difference `0.00`, and **Prepared by / Reviewed by / Date** lines.

4. As Finance, open `REC-000001` and confirm **Undo** is hidden.

5. As Admin, click **Undo**, enter reason `Month-end review correction`, and submit. Confirm status changes to **Undone** and the linked statement lines revert to `unmatched`.

6. Download `REC-000001.pdf` again and confirm the diagonal `UNDONE` watermark appears.

## 7. Banking reports & dashboard card (Step 5.7)

1. Open **Bank accounts → CBE Main → Register** (`/bank-accounts/<cbe-id>/register`). Verify running balances, filter **Status** between `All`, `Cleared`, and `Uncleared`, and click **Download PDF**.

2. Open **Reports → Outstanding items** (`/reports/outstanding-items`), pick **CBE Main**, set `as_of` `2026-02-28`, and verify `CHQ-105` (`-100.00`) appears under **Outstanding payments**.

3. Open **Reports → Cash position** (`/reports/cash-position`) with `as_of` `2026-02-28`. Confirm **CBE Main** (`6485.00`), **Awash Reserve** (`200.00`), **Petty Cash** (`0.00`), and grand totals (`Total cash & bank: 6685.00`).

4. Open **Overview** (`/dashboard`) and confirm the **Cash position** card displays live bank, cash, total, and outstanding counts with a **View report** link to `/reports/cash-position`.

## 8. Batch posting mode with bank transactions (Steps 5.2 & 5.9)

1. As Admin, switch **Company settings → Posting mode** to **Batch posting**. Create an open batch in **Journal batches**.

2. Create a draft bank deposit, select the open batch in **Add to batch**, and confirm the batch detail page lists `bank_transaction` alongside other item types.

3. Confirm posting the batch posts all items atomically with gap-free numbers. Switch posting mode back to **Real-time posting**.

