import { expect, test, type Page } from "@playwright/test";
import { post, prepareCompany } from "./accounting-fixtures";

async function createAccount(page: Page, body: object) {
  const response = await post(page.request, "/accounts", body, 201);
  return (await response.json()) as { id: string; code: string; name: string };
}

test("imports statement, activates reconciliation, accepts suggestions, completes at zero, blocks void of cleared receipt, undoes as admin, and views cash position", async ({
  page,
  request,
  browser,
  baseURL,
}) => {
  const financeContext = await browser.newContext({ baseURL });
  try {
    const finance = await financeContext.newPage();
    await prepareCompany(page, finance, request);

    await post(
      page.request,
      "/fiscal-years",
      {
        name: "Reconciliation 2026",
        start_date: "2026-01-01",
        end_date: "2026-12-31",
        mode: "monthly",
      },
      201,
    );

    const bankGL = await createAccount(page, {
      code: "1021",
      name: "CBE Operating GL",
      type: "asset",
      subtype: "bank",
    });
    const arGL = await createAccount(page, {
      code: "1200",
      name: "Accounts Receivable",
      type: "asset",
      subtype: "accounts_receivable",
    });
    const revGL = await createAccount(page, {
      code: "4010",
      name: "Service Revenue",
      type: "revenue",
    });
    const intGL = await createAccount(page, {
      code: "4020",
      name: "Interest Income",
      type: "revenue",
    });
    const feeGL = await createAccount(page, {
      code: "5010",
      name: "Bank Charges",
      type: "expense",
    });

    await page.request.put("/api/v1/account-mappings/accounts_receivable", {
      headers: { "X-CSRF-Protection": "1" },
      data: { account_id: arGL.id },
    });

    const custRes = await post(
      page.request,
      "/customers",
      { name: "Sheba Trading PLC", payment_terms_days: 30 },
      201,
    );
    const customer = (await custRes.json()) as { id: string };

    const bankRes = await post(
      page.request,
      "/bank-accounts",
      {
        name: "CBE Main",
        kind: "bank",
        account_id: bankGL.id,
        bank_name: "Commercial Bank of Ethiopia",
        account_number: "1000123456789",
        default_fee_account_id: feeGL.id,
        default_interest_account_id: intGL.id,
      },
      201,
    );
    const bankAccount = (await bankRes.json()) as { id: string };

    // Post a customer receipt and a bank deposit in Jan 2026
    const rctDraftRes = await post(
      page.request,
      "/receipts",
      {
        customer_id: customer.id,
        receipt_date: "2026-01-10",
        account_id: bankGL.id,
        payment_method: "bank_transfer",
        amount_received: "1000.00",
        reference: "RCT-REF-1",
      },
      201,
    );
    const rctDraft = (await rctDraftRes.json()) as { id: string };
    const rctPostRes = await post(
      page.request,
      `/receipts/${rctDraft.id}/post`,
      {},
      200,
    );
    const postedReceipt = (await rctPostRes.json()) as {
      id: string;
      receipt_number: string;
      journal_entry_id: string;
    };
    const rctJeRes = await page.request.get(
      `/api/v1/journal-entries/${postedReceipt.journal_entry_id}`,
    );
    expect(rctJeRes.status()).toBe(200);
    const rctJe = (await rctJeRes.json()) as { entry_number: string };

    const depDraftRes = await post(
      page.request,
      "/bank-transactions",
      {
        kind: "deposit",
        bank_account_id: bankAccount.id,
        counter_account_id: revGL.id,
        txn_date: "2026-01-12",
        amount: "250.00",
        reference: "DEP-REF-1",
        description: "Wire DEP-REF-1",
      },
      201,
    );
    const depDraft = (await depDraftRes.json()) as { id: string };
    await post(page.request, `/bank-transactions/${depDraft.id}/post`, {}, 200);

    await test.step("Admin activates reconciliation setup at zero difference", async () => {
      await finance.goto(
        `/bank-accounts/${bankAccount.id}/reconciliation-setup`,
      );
      await expect(finance).toHaveURL(/\/dashboard$/);

      await page.goto(`/bank-accounts/${bankAccount.id}/reconciliation-setup`);
      await expect(
        page.getByRole("heading", { name: "Reconciliation setup" }),
      ).toBeVisible();
      await page.getByLabel("Start date").fill("2026-01-01");
      await page.getByLabel("Start balance").fill("0.00");
      await page.getByRole("button", { name: "Save start point" }).click();
      await expect(page.getByText("0.00").first()).toBeVisible();
      await expect(
        page.getByRole("button", { name: "Activate" }),
      ).toBeEnabled();
      await page.getByRole("button", { name: "Activate" }).click();
      await page
        .getByRole("dialog", { name: "Activate reconciliation setup" })
        .getByRole("button", { name: "Activate" })
        .click();
      await expect(page.getByText("Activated")).toBeVisible();
    });

    await test.step("Imports a CSV statement with preview and saved mapping profile", async () => {
      await page.goto(`/bank-accounts/${bankAccount.id}/statements`);
      await expect(
        page.getByRole("heading", { name: "Bank statements" }),
      ).toBeVisible();

      const csv = [
        "Date,Description,Reference,Amount",
        `2026-01-10,Customer payment ${postedReceipt.receipt_number},${rctJe.entry_number},1000.00`,
        "2026-01-12,Wire deposit DEP-REF-1,DEP-REF-1,250.00",
        "2026-01-25,Monthly service fee,FEE-01,-15.00",
      ].join("\n");

      await page.getByLabel("CSV file").setInputFiles({
        name: "jan-2026.csv",
        mimeType: "text/csv",
        buffer: Buffer.from(csv, "utf8"),
      });

      await page.getByLabel("Date column").fill("Date");
      await page.getByLabel("Date format").selectOption("YYYY-MM-DD");
      await page.getByLabel("Description column").fill("Description");
      await page.getByLabel("Reference column").fill("Reference");
      await page.getByLabel("Amount column").fill("Amount");
      await page.getByLabel("Opening balance (optional)").fill("0.00");
      await page.getByLabel("Closing balance (optional)").fill("1235.00");

      await page.getByRole("button", { name: "Preview import" }).click();
      await expect(page.getByText("Ready to import")).toBeVisible();
      await expect(page.getByText("Monthly service fee").first()).toBeVisible();

      await page.getByRole("button", { name: "Confirm import" }).click();
      await expect(
        page.getByRole("cell", { name: "jan-2026.csv" }),
      ).toBeVisible();

      // Saved import profile loads back on reload
      await page.reload();
      await expect(page.getByLabel("Date column")).toHaveValue("Date");
      await expect(page.getByLabel("Description column")).toHaveValue(
        "Description",
      );
      await expect(page.getByLabel("Amount column")).toHaveValue("Amount");
    });

    let recUrl = "";
    await test.step("Creates reconciliation, accepts suggestions, creates fee transaction, and completes at zero", async () => {
      await page.goto(`/bank-accounts/${bankAccount.id}/reconciliations`);
      await page.getByRole("button", { name: "New reconciliation" }).click();
      const dlg = page.getByRole("dialog", { name: "New reconciliation" });
      await dlg.getByLabel("Statement date").fill("2026-01-31");
      await dlg.getByLabel("Ending balance").fill("1235.00");
      await dlg.getByRole("button", { name: "Start reconciliation" }).click();
      await expect(page).toHaveURL(/\/reconciliations\/[0-9a-f-]+$/);
      recUrl = page.url();

      await expect(
        page.getByRole("heading", { name: /Reconciliation/ }),
      ).toBeVisible();

      await page.getByRole("button", { name: "Suggest matches" }).click();
      await expect(page.getByText(/high/i).first()).toBeVisible();
      await page.getByRole("button", { name: "Accept all high" }).click();

      // Create fee withdrawal from unmatched statement line
      const feeRow = page.getByRole("row", { name: /Monthly service fee/ });
      await feeRow.getByRole("button", { name: "Create transaction" }).click();
      const createDlg = page.getByRole("dialog", {
        name: "Create transaction from statement line",
      });
      await expect(createDlg.getByLabel("Counter account")).toHaveValue(
        feeGL.id,
      );
      await createDlg.getByRole("button", { name: "Create and post" }).click();
      await expect(createDlg).toBeHidden();

      // Tick the newly created fee transaction in the right panel (autosaves)
      await page.getByRole("checkbox", { name: "Clear JE-000003" }).check();

      await expect(page.getByTestId("rec-difference")).toHaveText("0.00");
      await expect(
        page.getByRole("button", { name: "Complete" }),
      ).toBeEnabled();
      await page.getByRole("button", { name: "Complete" }).click();
      await expect(
        page.getByRole("heading", { name: "REC-000001" }),
      ).toBeVisible();
      await expect(page.getByText("Completed", { exact: true })).toBeVisible();
      await expect(page.getByTestId("rec-proof-difference")).toHaveText("0.00");
    });

    await test.step("Blocks voiding a cleared receipt with has_cleared_bank_lines", async () => {
      await page.goto(`/receipts/${postedReceipt.id}`);
      await page.getByRole("button", { name: "Void" }).click();
      const dlg = page.getByRole("dialog", { name: "Void receipt" });
      await dlg.getByLabel("Reason").fill("Attempt on cleared receipt");
      await dlg.getByRole("button", { name: "Void receipt" }).click();
      await expect(dlg.getByRole("alert")).toContainText(/reconcil|cleared/i);
      await dlg.getByRole("button", { name: "Cancel" }).click();
    });

    await test.step("Admin undoes completed reconciliation and Finance cannot undo", async () => {
      await finance.goto(recUrl);
      await expect(
        finance.getByRole("heading", { name: "REC-000001" }),
      ).toBeVisible();
      await expect(finance.getByRole("button", { name: "Undo" })).toHaveCount(
        0,
      );

      await page.goto(recUrl);
      await page.getByRole("button", { name: "Undo" }).click();
      const dlg = page.getByRole("dialog", { name: "Undo reconciliation" });
      await dlg.getByLabel("Reason").fill("Testing undo workflow");
      await dlg.getByRole("button", { name: "Undo reconciliation" }).click();
      await expect(dlg).toBeHidden();
      await expect(page.getByText("Undone", { exact: true })).toBeVisible();
    });

    await test.step("Views bank register, outstanding items, and cash position report & dashboard card", async () => {
      await page.goto(`/bank-accounts/${bankAccount.id}/register`);
      await expect(
        page.getByRole("heading", { name: "Bank register" }),
      ).toBeVisible();
      await expect(page.getByText("1235.00").first()).toBeVisible();

      await page.goto(
        `/reports/outstanding-items?bank_account_id=${bankAccount.id}&as_of=2026-01-31`,
      );
      await expect(
        page.getByRole("heading", { name: "Outstanding items" }),
      ).toBeVisible();

      await page.goto("/reports/cash-position?as_of=2026-01-31");
      await expect(
        page.getByRole("heading", { name: "Cash position" }),
      ).toBeVisible();
      await expect(page.getByRole("row", { name: /CBE Main/ })).toContainText(
        "1235.00",
      );

      await page.goto("/dashboard");
      await expect(
        page.getByRole("heading", { name: "Cash position" }),
      ).toBeVisible();
      await expect(page.getByText("1235.00").first()).toBeVisible();
    });
  } finally {
    await financeContext.close();
  }
});
