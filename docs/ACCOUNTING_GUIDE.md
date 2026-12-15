# Accounting & Finance Guide for Developers

This guide explains the accounting terms, rules, and workflows implemented in this project (Phases 1–3) using plain language and concrete examples. We will keep extending this document as later phases (vendors/bills, banking, financial statements, etc.) are built.

---

## 1. The Five Account Types (Chart of Accounts)

Every number in accounting lives in an **Account**. Accounts are grouped into five types. Think of the **Normal Balance** column as "which side makes this account go UP":

| Type | What it is in plain English | Examples in our app | Increases with | Decreases with |
| :--- | :--- | :--- | :--- | :--- |
| **Asset** | Things the company owns or is owed | Cash (`1030`), Bank, **Accounts Receivable (`1200`)**, Withholding Receivable (`1300`) | **Debit** | **Credit** |
| **Liability** | Things the company owes to others | **Output VAT (`2200`)**, Accounts Payable (Phase 4) | **Credit** | **Debit** |
| **Equity** | Owner's stake / starting capital | Owner Capital (`3000`), Opening Equity (`3100`) | **Credit** | **Debit** |
| **Revenue** | Money earned from selling goods/services | Consulting Revenue (`4000`), Training Revenue (`4100`) | **Credit** | **Debit** |
| **Expense** | Costs of running the business | Office Expense (`5000`), Rent, Salaries | **Debit** | **Credit** |

### Key Account Concepts in Our Code
- **Header vs. Postable accounts:** A header account (e.g., `1000 Assets`) is a folder for grouping child accounts. You **cannot** post money directly to a header account—only to active leaf ("postable") accounts.
- **Control accounts (e.g., `1200 Accounts receivable`):** Once an account is mapped as `accounts_receivable`, manual journal entries are **blocked** from touching it (`control_account_manual_entry`). Only sales documents (invoices, receipts, credit notes) and opening balances can post to it. This guarantees the General Ledger never drifts out of sync with the customer list.

---

## 2. Double-Entry Bookkeeping & Journal Entries (`JE-`)

In double-entry accounting, money never appears out of nowhere—it always moves **from** one account **to** another.
- Every **Journal Entry** (`JE-000001`) has at least **2 lines**.
- **The Golden Rule:** `Sum of Debits == Sum of Credits` (and total > 0).

### States of a Journal Entry
1. **Draft:** Editable, has no `JE-` number yet, and does **not** affect reports or balances.
2. **Posted:** Locked forever (immutable in PostgreSQL via triggers). Given a gap-free `JE-` number at posting time.
3. **Corrections (Reversals):** Because posted entries can never be edited or deleted, fixing a mistake means posting a **Reversal** entry with Debits and Credits flipped, which nets the original entry to zero while keeping the full history in the audit log.

### Posting Modes: Real-Time vs. Batch (`B-`)
- **Real-time mode (default):** Clicking **Save and post** (or **Post**) immediately assigns a `JE-` number and updates the ledger.
- **Batch mode:** Individual posting is blocked (`409 batch_mode_requires_batch`). Users attach drafts (manual journals, invoices, receipts, credit notes) to an open **Batch** (`B-000001`). Posting the batch validates **every item** first, optionally checks a **Control total** (expected sum of debits) and **Second-poster** rule (someone other than the batch creator must post), and then posts all items together in one all-or-nothing transaction.

---

## 3. Fiscal Years & Periods

Accounting divides time into **Fiscal Years** (e.g., `2032-01-01` to `2032-12-31`) and **Fiscal Periods** (usually monthly: Jan, Feb, Mar...).
- **Open period:** You can post entries/documents dated inside this period.
- **Closed period:** Locked (`period_closed`). Nobody can backdate a new invoice or journal entry into a closed month unless an Admin explicitly **reopens** the period with a logged reason.

---

## 4. Accrual Accounting & Opening Balances

- **Accrual method:** You record **Revenue** on the date you **invoice** the customer (`invoice_date`), even if they pay you 30 days later. While they haven't paid yet, the money they owe sits in **Accounts Receivable (AR)**.
- **GL Opening Balances:** When a business switches from Sage 50 / Peachtree to this system on a cutover date (say `2032-01-01`), they import a one-time `opening_balance` journal entry setting each account's starting balance (e.g., `Debit AR 500.00`, `Credit Opening Equity 500.00`).
- **Customer Opening Balances:** The GL opening balance only says *"customers owe us 500.00 total"*. It doesn't say *which* customers owe which invoices. So the Admin also imports a CSV of unpaid cutover invoices (`is_opening = true`)—e.g. `OB-100` for Selam Trading (`500.00`). These create posted invoices **without** creating new journal entries (because the 500.00 is already in the GL opening entry!). The **Opening Balance Check** compares the two totals so you know if they match.

---

## 5. Taxes Implemented So Far

### Output VAT (Sales VAT, e.g., `15%`)
When you sell a `200.00` service with `15% VAT`:
- You charge the customer **`230.00`**.
- **`200.00`** is your **Revenue**.
- **`30.00`** is **Output VAT**—you are just holding this tax for the government, so it goes into a **Liability** account (`2200 Output VAT`).

### Withholding Tax (WHT, e.g., `2%`)
In Ethiopia, certain companies are designated **Withholding Agents**. When a withholding agent pays your invoice, they are legally required to hold back a small percentage (e.g., `2%`) and remit it directly to the tax authority on your behalf:
- They pay you less cash, and give you a withholding receipt/certificate.
- For you, that withheld amount is an **Asset** (`1300 Withholding receivable`)—prepaid tax credit you can offset later.

---

## 6. End-to-End Sales Workflow (Worked Example)

Follow **Selam Trading (`C-000001`)** through the entire Phase 3 lifecycle:

### Step A: Sales Invoice (`INV-000001`)
You sell `2 × 100.00` consulting services + `15% VAT` on `2032-01-10` (due `2032-02-09`).
- **Invoice totals:** Subtotal `200.00`, VAT `30.00`, Total **`230.00`**.
- **Journal entry created automatically:**
  - **Debit** `1200 Accounts receivable` (Selam Trading): **`230.00`** *(customer owes us 230.00)*
  - **Credit** `4000 Consulting revenue`: **`200.00`** *(we earned 200.00)*
  - **Credit** `2200 Output VAT`: **`30.00`** *(we owe the tax authority 30.00)*
- **Customer balance:** Invoices outstanding = `230.00`, Unapplied credits = `0.00`, Net balance = **`230.00`**.

### Step B: Credit Note (`CN-000001`)
On `2032-01-12`, you give Selam Trading a `50.00` discount (+ `7.50` VAT = **`57.50`**) linked to `INV-000001`.
- **Journal entry created automatically:**
  - **Debit** `4000 Consulting revenue`: **`50.00`** *(reduces revenue)*
  - **Debit** `2200 Output VAT`: **`7.50`** *(reduces VAT owed)*
  - **Credit** `1200 Accounts receivable` (Selam Trading): **`57.50`** *(reduces what they owe)*
- **Allocation:** Applying `57.50` of `CN-000001` to `INV-000001` lowers `INV-000001`'s **Balance due** from `230.00` to **`172.50`**.
  - *(Rule: Credit notes linked to an invoice cannot exceed that invoice's total.)*

### Step C: Customer Receipt (`RCT-000001`) & Allocations
On `2032-01-20`, Selam Trading pays **`200.00`** cash (let's say with `0.00` WHT, so **Total settled = `200.00`**).
- **Journal entry created automatically:**
  - **Debit** `1030 Cash on hand`: **`200.00`** *(cash goes up)*
  - **Credit** `1200 Accounts receivable` (Selam Trading): **`200.00`** *(AR goes down)*
- **Allocating the receipt:**
  - `INV-000001` only has **`172.50`** remaining due, so **`172.50`** is allocated to `INV-000001` (`INV-000001` is now **Paid**, balance due `0.00`).
  - The leftover **`27.50`** stays on `RCT-000001` as **Unapplied amount** (an advance/credit you can apply to a future invoice later!).
- **Reversing an allocation:** If you allocated to the wrong invoice, clicking **Reverse** on the allocation row detaches the payment from that invoice (putting `172.50` back on `Unapplied` and reopening the invoice's balance due) **without** changing the cash/GL journal entry.

### Step D: Voiding a Document (`Void`)
If an Admin **Voids** a posted invoice, receipt, or credit note:
1. All active **allocations** on that document must be reversed first (otherwise voiding is blocked so balances stay consistent).
2. The API posts a **reversal journal entry** on the chosen `void_date` to cancel out the original GL impact.
3. The document stays visible with status **Void** and a **VOID** watermark on its PDF (document numbers are never reused).
*(Note: Opening invoices imported via CSV cannot be voided.)*

---

## 7. Reports Explained

| Report | What it answers | Key details in our app |
| :--- | :--- | :--- |
| **Account ledger** | *"Show every transaction that touched account X."* | Lists posted journal lines for one account with a running balance. |
| **Trial balance** | *"Do all our accounts balance right now?"* | Shows every account's debit/credit totals; total Debits must equal total Credits. |
| **Receivables aging** | *"Who owes us money, and how overdue is it?"* | Groups unpaid invoice balances into buckets (`Not due`, `1–30`, `31–60`, `61–90`, `>90` days overdue) by **Due date** or **Invoice date** as of any historical date `as_of`. **Unapplied credits** are shown in their own column, not subtracted from overdue buckets. Includes CSV export. |
| **Customer statement** | *"Send a customer their complete account history."* | Shows `Opening balance` before `from`, chronological invoices/receipts/credit notes/voids with a running balance, and `Closing balance`, with PDF download. |
| **Receivables reconciliation** | *"Does our General Ledger agree with our Customer list?"* | Compares the **GL balance of `1200 Accounts receivable`** against the **sum of all customer balances** as of `as_of`. When everything is healthy, `Difference` is **`0.00`** (`Reconciled`). A non-zero difference usually means your imported customer opening invoices don't match your GL opening-balance AR line. |
