import { readFile } from "node:fs/promises";
import { expect, test, type Page } from "@playwright/test";
import { post, prepareCompany } from "./accounting-fixtures";

async function accountCode(page: Page, body: object) {
  const response = await post(page.request, "/accounts", body, 201);
  return (await response.json()) as { id: string };
}

test("configures tax settings, invoices a customer, and voids it as Admin", async ({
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
        name: "Sales 2044",
        start_date: "2044-01-01",
        end_date: "2044-12-31",
        mode: "monthly",
      },
      201,
    );
    await accountCode(page, {
      code: "1100",
      name: "Accounts receivable",
      type: "asset",
      subtype: "accounts_receivable",
    });
    await accountCode(page, {
      code: "4000",
      name: "Sales revenue",
      type: "revenue",
    });
    const vatAccount = await accountCode(page, {
      code: "2200",
      name: "Output VAT",
      type: "liability",
    });

    await test.step("Set up tax rates and the receivable mapping", async () => {
      await page.goto("/settings/tax-rates");
      await page.getByRole("button", { name: "Add default rates" }).click();
      await expect(page.getByRole("row", { name: /VAT 15%/ })).toBeVisible();
      await expect(
        page.getByRole("row", { name: /Zero-rated 0%/ }),
      ).toBeVisible();
      await page
        .getByRole("row", { name: /VAT 15%/ })
        .getByRole("button", { name: "Edit", exact: true })
        .click();
      const edit = page.getByRole("dialog", { name: "Edit tax rate" });
      await edit.getByLabel("Account").selectOption(vatAccount.id);
      await edit.getByRole("button", { name: "Save tax rate" }).click();
      await expect(
        page.getByRole("row", { name: /VAT 15%.*Output VAT/ }),
      ).toBeVisible();

      await page.getByRole("link", { name: "Account mappings" }).click();
      const receivable = page.getByRole("region", {
        name: "Accounts receivable",
      });
      await receivable
        .getByLabel("Accounts receivable account")
        .selectOption({ label: "1100 · Accounts receivable" });
      await receivable.getByRole("button", { name: "Save mapping" }).click();
      await expect(
        receivable.getByText("Mapped to 1100 · Accounts receivable"),
      ).toBeVisible();
    });

    await test.step("Create a customer from the workspace", async () => {
      await page
        .getByRole("navigation")
        .getByRole("link", { name: "Customers", exact: true })
        .click();
      await page.getByRole("link", { name: "New customer" }).click();
      await expect(
        page.getByRole("heading", { name: "New customer" }),
      ).toBeVisible();
      await page.getByLabel("Customer name").fill("Selam Trading");
      await page.getByLabel("TIN").fill("0044556677");
      await page.getByLabel("Payment terms days").fill("30");
      await page.getByLabel("Credit limit").fill("1000.00");
      await page.getByRole("button", { name: "Create customer" }).click();
      await expect(
        page.getByRole("heading", { name: "Selam Trading" }),
      ).toBeVisible();
      await expect(page.getByText("C-000001")).toBeVisible();
    });

    const invoiceUrl =
      await test.step("Create and post a sales invoice", async () => {
        await page
          .getByRole("navigation")
          .getByRole("link", { name: "Sales invoices", exact: true })
          .click();
        await page.getByRole("link", { name: "New invoice" }).click();
        await page.getByLabel("Customer", { exact: true }).selectOption({
          label: "C-000001 · Selam Trading",
        });
        await page.getByLabel("Invoice date").fill("2044-02-05");
        await page.getByLabel("Reference").fill("SO-77");
        await page.getByLabel("Description 1").fill("Consulting services");
        await page.getByLabel("Quantity 1").fill("2");
        await page.getByLabel("Unit price 1").fill("100");
        await page
          .getByRole("combobox", { name: "Revenue account 1" })
          .fill("4000");
        await page
          .getByRole("option", { name: "4000 · Sales revenue", exact: true })
          .click();
        await page.getByLabel("Tax rate 1").selectOption({ label: "VAT 15%" });
        const totals = page.getByRole("group", { name: "Invoice totals" });
        await expect(totals).toContainText("200.00");
        await expect(totals).toContainText("30.00");
        await expect(totals).toContainText("230.00");
        await page.getByRole("button", { name: "Save draft" }).click();
        await expect(
          page.getByRole("heading", { name: "Draft sales invoice" }),
        ).toBeVisible();
        await page.getByRole("button", { name: "Post", exact: true }).click();
        await expect(
          page.getByRole("heading", { name: "INV-000001" }),
        ).toBeVisible();
        await expect(page.getByText("Posted", { exact: true })).toBeVisible();
        await page.getByRole("link", { name: "View journal entry" }).click();
        await expect(
          page.getByRole("heading", { name: "JE-000001" }),
        ).toBeVisible();
        await page.goBack();
        await expect(
          page.getByRole("heading", { name: "INV-000001" }),
        ).toBeVisible();
        return page.url();
      });

    await test.step("Download the invoice PDF and review the customer tabs", async () => {
      const downloadReady = page.waitForEvent("download");
      await page.getByRole("button", { name: "Download PDF" }).click();
      const download = await downloadReady;
      expect(download.suggestedFilename()).toBe("INV-000001.pdf");
      const pdf = await readFile(await download.path());
      expect(pdf.byteLength).toBeGreaterThan(0);

      await page
        .getByRole("navigation")
        .getByRole("link", { name: "Customers", exact: true })
        .click();
      await page.getByRole("link", { name: "Selam Trading" }).click();
      const tabs = page.getByRole("tablist", { name: "Customer documents" });
      await expect(
        tabs.getByRole("tab", { name: "Invoices", exact: true }),
      ).toBeVisible();
      await expect(
        page.getByRole("group", { name: "Customer balance" }),
      ).toContainText("230.00");
      await tabs.getByRole("tab", { name: "Statement", exact: true }).click();
      await expect(
        page.getByText("Opening balance", { exact: true }),
      ).toBeVisible();
      await expect(
        page.getByRole("row", { name: /INV-000001.*230\.00/ }),
      ).toBeVisible();
    });

    await test.step("Hide Void from Finance and void the invoice as Admin", async () => {
      await finance.goto(invoiceUrl);
      await expect(
        finance.getByRole("heading", { name: "INV-000001" }),
      ).toBeVisible();
      await expect(
        finance.getByRole("button", { name: "Void invoice" }),
      ).toHaveCount(0);
      await expect(
        finance.getByRole("button", { name: "Download PDF" }),
      ).toBeVisible();

      await page.goto(invoiceUrl);
      await page.getByRole("button", { name: "Void invoice" }).click();
      const voiding = page.getByRole("dialog", { name: "Void invoice" });
      await voiding.getByLabel("Void date").fill("2044-02-06");
      await voiding.getByLabel("Reason").fill("Canceled by the customer");
      await voiding
        .getByRole("button", { name: "Void invoice", exact: true })
        .click();
      await expect(
        page.getByRole("heading", { name: "INV-000001" }),
      ).toBeVisible();
      await expect(page.getByText("Void", { exact: true })).toBeVisible();
      await expect(page.getByText("Canceled by the customer")).toBeVisible();
    });
  } finally {
    await financeContext.close();
  }
});
