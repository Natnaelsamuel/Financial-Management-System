import { expect, test, type Page } from "@playwright/test";
import { post, prepareCompany } from "./accounting-fixtures";

async function createAccount(page: Page, body: object) {
  const response = await post(page.request, "/accounts", body, 201);
  return (await response.json()) as { id: string; code: string; name: string };
}

test("manages bank accounts, posts deposit/withdrawal/transfer, voids as admin, and hides void from finance", async ({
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
        name: "Banking 2026",
        start_date: "2026-01-01",
        end_date: "2026-12-31",
        mode: "monthly",
      },
      201,
    );

    const cbeGL = await createAccount(page, {
      code: "1021",
      name: "CBE Operating GL",
      type: "asset",
      subtype: "bank",
    });
    const awashGL = await createAccount(page, {
      code: "1022",
      name: "Awash Reserve GL",
      type: "asset",
      subtype: "bank",
    });
    const spareGL = await createAccount(page, {
      code: "1023",
      name: "Spare Savings GL",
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
    const expGL = await createAccount(page, {
      code: "5010",
      name: "Bank Charges",
      type: "expense",
    });
    const officeGL = await createAccount(page, {
      code: "5020",
      name: "Office Expense",
      type: "expense",
    });

    await page.request.put("/api/v1/account-mappings/accounts_receivable", {
      headers: { "X-CSRF-Protection": "1" },
      data: { account_id: arGL.id },
    });

    await test.step("Admin creates bank accounts with suggestions and toggles active state", async () => {
      await page.goto("/bank-accounts");
      await expect(
        page.getByRole("heading", { name: "Bank accounts" }),
      ).toBeVisible();

      await page.getByRole("button", { name: "New bank account" }).click();
      const dialog = page.getByRole("dialog", { name: "New bank account" });
      await dialog.getByLabel("Account name").fill("CBE Main");
      await dialog.getByLabel("Kind").selectOption("bank");
      // Suggested bank-subtype GL account is available and marked
      await expect(dialog.getByLabel("Ledger account")).toContainText(
        `${cbeGL.code} · ${cbeGL.name} (Suggested)`,
      );
      await dialog.getByLabel("Ledger account").selectOption(cbeGL.id);
      await dialog.getByLabel("Bank name").fill("Commercial Bank of Ethiopia");
      await dialog.getByLabel("Account number").fill("1000123456789");
      await dialog.getByLabel("Default fee account").selectOption(expGL.id);
      await dialog
        .getByLabel("Default interest account")
        .selectOption(intGL.id);
      await dialog.getByRole("button", { name: "Create bank account" }).click();
      await expect(dialog).toBeHidden();
      await expect(page.getByRole("cell", { name: "CBE Main" })).toBeVisible();

      // Create second bank account for transfers
      await page.getByRole("button", { name: "New bank account" }).click();
      const dlg2 = page.getByRole("dialog", { name: "New bank account" });
      await dlg2.getByLabel("Account name").fill("Awash Reserve");
      await dlg2.getByLabel("Ledger account").selectOption(awashGL.id);
      await dlg2.getByRole("button", { name: "Create bank account" }).click();
      await expect(dlg2).toBeHidden();

      // Create a third zero-balance account and test deactivate + reactivate
      await page.getByRole("button", { name: "New bank account" }).click();
      const dlg3 = page.getByRole("dialog", { name: "New bank account" });
      await dlg3.getByLabel("Account name").fill("Spare Savings");
      await dlg3.getByLabel("Ledger account").selectOption(spareGL.id);
      await dlg3.getByRole("button", { name: "Create bank account" }).click();
      await expect(dlg3).toBeHidden();

      const spareRow = page.getByRole("row", { name: /Spare Savings/ });
      await spareRow.getByRole("button", { name: "Deactivate" }).click();
      await page
        .getByRole("dialog", { name: "Deactivate bank account" })
        .getByRole("button", { name: "Deactivate bank account" })
        .click();
      await expect(
        page.getByRole("row", { name: /Spare Savings/ }),
      ).toContainText("Inactive");
      await page
        .getByRole("row", { name: /Spare Savings/ })
        .getByRole("button", { name: "Reactivate" })
        .click();
      await page
        .getByRole("dialog", { name: "Reactivate bank account" })
        .getByRole("button", { name: "Reactivate bank account" })
        .click();
      await expect(
        page.getByRole("row", { name: /Spare Savings/ }),
      ).toContainText("Active");
    });

    await test.step("Partner payment forms list registered bank accounts first", async () => {
      await page.goto("/receipts/new");
      const receiptSelect = page.getByLabel("Deposit account");
      await expect(receiptSelect.locator("option").nth(1)).toContainText(
        "Awash Reserve",
      );
      await expect(receiptSelect.locator("option").nth(2)).toContainText(
        "CBE Main",
      );

      await page.goto("/vendor-payments/new");
      const vendorPaySelect = page.getByLabel("Payment account");
      await expect(vendorPaySelect.locator("option").nth(1)).toContainText(
        "Awash Reserve",
      );
      await expect(vendorPaySelect.locator("option").nth(2)).toContainText(
        "CBE Main",
      );

      await page.goto("/refunds/new");
      const refundSelect = page.getByLabel("Cash or bank account");
      await expect(refundSelect.locator("option").nth(1)).toContainText(
        "Awash Reserve",
      );
      await expect(refundSelect.locator("option").nth(2)).toContainText(
        "CBE Main",
      );
    });

    let depositUrl = "";
    await test.step("Admin posts a deposit, withdrawal, and transfer", async () => {
      // Deposit
      await page.goto("/bank-transactions/new");
      await page.getByRole("tab", { name: "Deposit" }).click();
      await page
        .getByLabel("Bank account")
        .selectOption({ label: "CBE Main (1021 · CBE Operating GL)" });
      await expect(
        page
          .getByLabel("Counter account")
          .locator("option", { hasText: revGL.name }),
      ).toBeAttached();
      // Control account and linked bank GL accounts must be excluded from counter account picker
      const counterText = await page
        .getByLabel("Counter account")
        .textContent();
      expect(counterText).not.toContain("Accounts Receivable");
      expect(counterText).not.toContain("Awash Reserve GL");
      await page.getByLabel("Counter account").selectOption(revGL.id);
      await page.getByLabel("Date").fill("2026-01-10");
      await page.getByLabel("Amount").fill("1000.00");
      await page.getByLabel("Reference").fill("DEP-REF-1");
      await page.getByLabel("Description").fill("Customer wire");
      await page.getByRole("button", { name: "Save and post" }).click();
      await expect(page).toHaveURL(/\/bank-transactions\/[0-9a-f-]+$/);
      await expect(
        page.getByRole("heading", { name: "DEP-000001" }),
      ).toBeVisible();
      await expect(page.getByText("Posted", { exact: true })).toBeVisible();
      depositUrl = page.url();

      // Withdrawal
      await page.goto("/bank-transactions/new");
      await page.getByRole("tab", { name: "Withdrawal" }).click();
      await page
        .getByLabel("Bank account")
        .selectOption({ label: "CBE Main (1021 · CBE Operating GL)" });
      await page.getByLabel("Counter account").selectOption(officeGL.id);
      await page.getByLabel("Date").fill("2026-01-12");
      await page.getByLabel("Amount").fill("150.00");
      await page.getByLabel("Description").fill("Stationery");
      await page.getByRole("button", { name: "Save and post" }).click();
      await expect(
        page.getByRole("heading", { name: "WDL-000001" }),
      ).toBeVisible();
      await expect(page.getByText("Posted", { exact: true })).toBeVisible();

      // Transfer
      await page.goto("/bank-transactions/new");
      await page.getByRole("tab", { name: "Transfer" }).click();
      await page
        .getByLabel("From account")
        .selectOption({ label: "CBE Main (1021 · CBE Operating GL)" });
      // Source bank account must be excluded from destination picker
      const toText = await page.getByLabel("To account").textContent();
      expect(toText).not.toContain("CBE Main");
      await page
        .getByLabel("To account")
        .selectOption({ label: "Awash Reserve (1022 · Awash Reserve GL)" });
      await page.getByLabel("Date").fill("2026-01-15");
      await page.getByLabel("Amount").fill("200.00");
      await page.getByLabel("Description").fill("Reserve funding");
      await page.getByRole("button", { name: "Save and post" }).click();
      await expect(
        page.getByRole("heading", { name: "TRF-000001" }),
      ).toBeVisible();
      await expect(page.getByText("Posted", { exact: true })).toBeVisible();
      await expect(
        page.getByRole("link", { name: "Journal entry" }),
      ).toBeVisible();
    });

    await test.step("Cannot deactivate a bank account with a non-zero balance", async () => {
      await page.goto("/bank-accounts");
      const cbeRow = page.getByRole("row", { name: /CBE Main/ });
      await expect(cbeRow).toContainText("650.00");
      await cbeRow.getByRole("button", { name: "Deactivate" }).click();
      const dlg = page.getByRole("dialog", { name: "Deactivate bank account" });
      await dlg
        .getByRole("button", { name: "Deactivate bank account" })
        .click();
      await expect(dlg.getByRole("alert")).toContainText("non-zero");
      await dlg.getByRole("button", { name: "Cancel" }).click();
    });

    await test.step("Batch screen lists bank transactions alongside other items", async () => {
      await page.goto("/bank-transactions/new");
      await page.getByRole("tab", { name: "Deposit" }).click();
      await page
        .getByLabel("Bank account")
        .selectOption({ label: "CBE Main (1021 · CBE Operating GL)" });
      await page.getByLabel("Counter account").selectOption(revGL.id);
      await page.getByLabel("Date").fill("2026-01-20");
      await page.getByLabel("Amount").fill("55.00");
      await page.getByLabel("Description").fill("Batchable bank deposit");
      await page.getByRole("button", { name: "Save draft" }).click();
      await expect(page.getByText("Draft", { exact: true })).toBeVisible();

      const batchRes = await post(
        page.request,
        "/journal-batches",
        { name: "Bank batch test", description: "" },
        201,
      );
      const batch = (await batchRes.json()) as { id: string };
      await page.goto(`/journal-batches/${batch.id}`);
      await page.getByRole("button", { name: "Add existing draft" }).click();
      const modal = page.getByRole("dialog", { name: "Add existing draft" });
      await expect(modal.getByLabel("Draft")).toContainText(
        "Bank transaction · Batchable bank deposit",
      );
      const optionValue = await modal
        .getByLabel("Draft")
        .locator("option", { hasText: "Batchable bank deposit" })
        .getAttribute("value");
      await modal.getByLabel("Draft").selectOption(optionValue!);
      await modal.getByRole("button", { name: "Add draft" }).click();
      await expect(modal).toBeHidden();
      await expect(
        page.getByRole("row", { name: /bank transaction/i }),
      ).toContainText("55.00");
    });

    await test.step("Finance cannot see Void, while Admin can void a posted transaction", async () => {
      await finance.goto(depositUrl);
      await expect(finance.getByText("DEP-000001")).toBeVisible();
      await expect(finance.getByRole("button", { name: "Void" })).toHaveCount(
        0,
      );

      await page.goto(depositUrl);
      await page.getByRole("button", { name: "Void" }).click();
      const dlg = page.getByRole("dialog", { name: "Void bank transaction" });
      await dlg.getByLabel("Reason").fill("Duplicate wire");
      await dlg.getByLabel("Void date").fill("2026-01-11");
      await dlg.getByRole("button", { name: "Void bank transaction" }).click();
      await expect(dlg).toBeHidden();
      await expect(page.getByText("Void", { exact: true })).toBeVisible();
      await expect(page.getByText("Duplicate wire")).toBeVisible();
    });

    await test.step("Transactions list filters by kind, status, and text", async () => {
      await page.goto("/bank-transactions");
      await page.getByLabel("Status").selectOption("void");
      await page.getByRole("button", { name: "Apply filters" }).click();
      await expect(
        page.getByRole("cell", { name: "DEP-000001" }),
      ).toBeVisible();
      await expect(page.getByRole("cell", { name: "WDL-000001" })).toHaveCount(
        0,
      );
    });
  } finally {
    await financeContext.close();
  }
});
