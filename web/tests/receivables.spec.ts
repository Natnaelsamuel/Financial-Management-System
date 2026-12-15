import { expect, test, type Page } from "@playwright/test";
import { post, prepareCompany } from "./accounting-fixtures";

async function accountCode(page: Page, body: object) {
  const response = await post(page.request, "/accounts", body, 201);
  return (await response.json()) as { id: string; code: string };
}

test("imports customer opening invoices, posts a receipt, and reviews aging, statement, and reconciliation", async ({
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
        name: "Receivables 2046",
        start_date: "2046-01-01",
        end_date: "2046-12-31",
        mode: "monthly",
      },
      201,
    );

    const ar = await accountCode(page, {
      code: "1200",
      name: "Accounts receivable",
      type: "asset",
      subtype: "accounts_receivable",
    });
    const cash = await accountCode(page, {
      code: "1030",
      name: "Cash drawer",
      type: "asset",
      subtype: "cash",
    });
    const equity = await accountCode(page, {
      code: "3100",
      name: "Opening equity",
      type: "equity",
    });
    await accountCode(page, {
      code: "4000",
      name: "Sales revenue",
      type: "revenue",
    });

    await page.request.put("/api/v1/account-mappings/accounts_receivable", {
      headers: { "X-CSRF-Protection": "1" },
      data: { account_id: ar.id },
    });

    // Post GL opening balance with AR = 500.00
    const glCsv = `account_code,debit,credit\n${ar.code},500.00,0.00\n${equity.code},0.00,500.00\n`;
    const obImport = await page.request.post(
      "/api/v1/opening-balances/import",
      {
        headers: { "X-CSRF-Protection": "1" },
        multipart: {
          opening_date: "2046-01-01",
          file: {
            name: "gl-opening.csv",
            mimeType: "text/csv",
            buffer: Buffer.from(glCsv, "utf8"),
          },
        },
      },
    );
    expect(obImport.status(), await obImport.text()).toBe(201);
    const obEntry = (await obImport.json()) as { id: string };
    await post(page.request, `/journal-entries/${obEntry.id}/post`, {}, 200);

    // Create a customer
    const custRes = await post(
      page.request,
      "/customers",
      { name: "Abebe Trading", payment_terms_days: 30 },
      201,
    );
    const customer = (await custRes.json()) as { id: string; code: string };

    await test.step("Import customer opening invoices via wizard and verify check", async () => {
      await page.goto("/customers/opening-balances");
      await page.getByLabel("Opening date").fill("2046-01-01");
      const custCsv = `customer_code,external_number,invoice_date,due_date,amount\n${customer.code},OB-100,2045-12-15,2046-01-15,500.00\n`;
      await page.getByLabel("CSV file").setInputFiles({
        name: "customer-opening.csv",
        mimeType: "text/csv",
        buffer: Buffer.from(custCsv, "utf8"),
      });
      await page.getByRole("button", { name: "Preview import" }).click();
      await expect(page.getByText("OB-100")).toBeVisible();
      await expect(
        page.getByRole("heading", {
          name: /Dry-run preview \(Total: 500\.00\)/,
        }),
      ).toBeVisible();

      await page.getByRole("button", { name: "Confirm import" }).click();
      await expect(
        page.getByRole("status").filter({ hasText: "Matched" }),
      ).toBeVisible();
    });

    await test.step("Post a receipt allocating part of the opening invoice", async () => {
      await finance.goto("/receipts/new");
      await finance
        .getByLabel("Customer", { exact: true })
        .selectOption(customer.id);
      await finance.getByLabel("Receipt date").fill("2046-01-20");
      await finance.getByLabel("Deposit account").selectOption(cash.id);
      await finance.getByLabel("Amount received").fill("200.00");
      await finance
        .getByRole("button", { name: "Allocate oldest first" })
        .click();
      await expect(
        finance.getByText("Unapplied remainder: 0.00"),
      ).toBeVisible();
      await finance.getByRole("button", { name: "Save and post" }).click();
      await expect(
        finance.getByRole("heading", { name: /RCT-000001/ }),
      ).toBeVisible();

      const pdfPromise = finance.waitForEvent("download");
      await finance.getByRole("button", { name: "Download PDF" }).click();
      const pdfDownload = await pdfPromise;
      expect(pdfDownload.suggestedFilename()).toBe("RCT-000001.pdf");
    });

    await test.step("View receivables aging report and export CSV", async () => {
      await finance.goto("/reports/receivables-aging");
      await finance.getByLabel("As of").fill("2046-02-01");
      await finance.getByRole("button", { name: "Apply" }).click();
      await expect(
        finance.getByRole("row", { name: /Abebe Trading/ }),
      ).toContainText("300.00");

      const csvPromise = finance.waitForEvent("download");
      await finance.getByRole("button", { name: "Export CSV" }).click();
      const csvDownload = await csvPromise;
      expect(csvDownload.suggestedFilename()).toContain("receivables-aging");
    });

    await test.step("View customer statement and download PDF", async () => {
      await finance.goto(`/customers/${customer.id}`);
      await finance.getByRole("tab", { name: "Statement" }).click();
      await expect(
        finance
          .getByRole("group", { name: "Statement balances" })
          .getByText("300.00"),
      ).toBeVisible();
      const stmtPdfPromise = finance.waitForEvent("download");
      await finance.getByRole("button", { name: "Download PDF" }).click();
      const stmtPdf = await stmtPdfPromise;
      expect(stmtPdf.suggestedFilename()).toBe(
        `statement-${customer.code}.pdf`,
      );
    });

    await test.step("Check receivables reconciliation shows zero difference", async () => {
      await finance.goto("/reports/receivables-reconciliation");
      await finance.getByLabel("As of").fill("2046-02-01");
      await finance.getByRole("button", { name: "Apply" }).click();
      await expect(finance.getByText("Reconciled")).toBeVisible();
      await expect(
        finance.getByRole("group", { name: "Reconciliation summary" }),
      ).toContainText("0.00");
    });
  } finally {
    await financeContext.close();
  }
});
