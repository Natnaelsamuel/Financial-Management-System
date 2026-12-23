import { expect, test, type Page } from "@playwright/test";
import { post, prepareCompany } from "./accounting-fixtures";

async function accountCode(page: Page, body: object) {
  const response = await post(page.request, "/accounts", body, 201);
  return (await response.json()) as { id: string; code: string };
}

test("imports vendor opening bills, posts a payment with withholding, and reviews aging, statement, and reconciliation", async ({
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
        name: "Payables 2046",
        start_date: "2046-01-01",
        end_date: "2046-12-31",
        mode: "monthly",
      },
      201,
    );

    const ap = await accountCode(page, {
      code: "2000",
      name: "Accounts payable",
      type: "liability",
      subtype: "accounts_payable",
    });
    const whtPayable = await accountCode(page, {
      code: "2150",
      name: "Withholding payable",
      type: "liability",
      subtype: "withholding_tax",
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

    await page.request.put("/api/v1/account-mappings/accounts_payable", {
      headers: { "X-CSRF-Protection": "1" },
      data: { account_id: ap.id },
    });
    await page.request.put("/api/v1/account-mappings/withholding_payable", {
      headers: { "X-CSRF-Protection": "1" },
      data: { account_id: whtPayable.id },
    });

    const whtRateRes = await post(
      page.request,
      "/tax-rates",
      {
        name: "WHT 2%",
        rate: "2.0000",
        kind: "withholding",
        applies_to: "purchases",
      },
      201,
    );
    const whtRate = (await whtRateRes.json()) as { id: string };

    // Post GL opening balance with AP = 500.00 (credit normal)
    const glCsv = `account_code,debit,credit\n${equity.code},500.00,0.00\n${ap.code},0.00,500.00\n`;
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

    // Create a vendor with default 2% withholding rate
    const vendRes = await post(
      page.request,
      "/vendors",
      {
        name: "Nile Logistics PLC",
        payment_terms_days: 30,
        default_withholding_rate_id: whtRate.id,
      },
      201,
    );
    const vendor = (await vendRes.json()) as { id: string; code: string };

    await test.step("Import vendor opening bills via wizard and verify check", async () => {
      await page.goto("/vendors/opening-balances");
      await page.getByLabel("Opening date").fill("2046-01-01");
      const vendCsv = `vendor_code,external_number,bill_date,due_date,amount\n${vendor.code},OB-SUP-100,2045-12-15,2046-01-15,500.00\n`;
      await page.getByLabel("CSV file").setInputFiles({
        name: "vendor-opening.csv",
        mimeType: "text/csv",
        buffer: Buffer.from(vendCsv, "utf8"),
      });
      await page.getByRole("button", { name: "Preview import" }).click();
      await expect(page.getByText("OB-SUP-100")).toBeVisible();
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

    await test.step("Post a vendor payment with withholding allocating part of the opening bill", async () => {
      await finance.goto("/vendor-payments/new");
      await finance
        .getByLabel("Vendor", { exact: true })
        .selectOption(vendor.id);
      await finance.getByLabel("Payment date").fill("2046-01-20");
      await finance.getByLabel("Payment account").selectOption(cash.id);
      await finance.getByLabel("Amount paid").fill("196.00");
      await finance.getByLabel("Withholding amount").fill("4.00");
      await finance
        .getByRole("button", { name: "Allocate oldest first" })
        .click();
      await expect(
        finance.getByText("Unapplied remainder: 0.00"),
      ).toBeVisible();
      await finance.getByRole("button", { name: "Save and post" }).click();
      await expect(finance).toHaveURL(/\/vendor-payments\/[0-9a-f-]+/, {
        timeout: 20_000,
      });
      await expect(
        finance.getByRole("heading", { name: /PAY-000001/ }),
      ).toBeVisible({ timeout: 20_000 });

      const pdfPromise = finance.waitForEvent("download");
      await finance.getByRole("button", { name: "Download PDF" }).click();
      const pdfDownload = await pdfPromise;
      expect(pdfDownload.suggestedFilename()).toBe("PAY-000001.pdf");
    });

    await test.step("View payables aging report and export CSV", async () => {
      await finance.goto("/reports/payables-aging");
      await finance.getByLabel("As of").fill("2046-02-01");
      await finance.getByRole("button", { name: "Apply" }).click();
      await expect(
        finance.getByRole("row", { name: /Nile Logistics PLC/ }),
      ).toContainText("300.00");

      const csvPromise = finance.waitForEvent("download");
      await finance.getByRole("button", { name: "Export CSV" }).click();
      const csvDownload = await csvPromise;
      expect(csvDownload.suggestedFilename()).toContain("payables-aging");
    });

    await test.step("View vendor statement and download PDF", async () => {
      await finance.goto(`/vendors/${vendor.id}`);
      await finance.getByRole("tab", { name: "Statement" }).click();
      await expect(
        finance
          .getByRole("group", { name: "Statement balances" })
          .getByText("300.00"),
      ).toBeVisible();
      const stmtPdfPromise = finance.waitForEvent("download");
      await finance.getByRole("button", { name: "Download PDF" }).click();
      const stmtPdf = await stmtPdfPromise;
      expect(stmtPdf.suggestedFilename()).toBe(`statement-${vendor.code}.pdf`);
    });

    await test.step("Check payables reconciliation shows zero difference", async () => {
      await finance.goto("/reports/payables-reconciliation");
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
