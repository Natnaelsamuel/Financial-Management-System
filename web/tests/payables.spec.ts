import { expect, test, type Page } from "@playwright/test";
import { post, prepareCompany } from "./accounting-fixtures";

async function accountCode(page: Page, body: object) {
  const response = await post(page.request, "/accounts", body, 201);
  return (await response.json()) as { id: string };
}

test("configures payable settings, creates a vendor, posts a bill, warns on duplicates, and voids as Admin", async ({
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
        name: "Payables 2044",
        start_date: "2044-01-01",
        end_date: "2044-12-31",
        mode: "monthly",
      },
      201,
    );
    await accountCode(page, {
      code: "2000",
      name: "Accounts payable",
      type: "liability",
      subtype: "accounts_payable",
    });
    await accountCode(page, {
      code: "2150",
      name: "Withholding payable",
      type: "liability",
      subtype: "withholding_tax",
    });
    const outputVat = await accountCode(page, {
      code: "2200",
      name: "Output VAT",
      type: "liability",
    });
    const inputVat = await accountCode(page, {
      code: "1350",
      name: "Input VAT",
      type: "asset",
    });
    await accountCode(page, {
      code: "5000",
      name: "Office supplies",
      type: "expense",
    });

    await test.step("Set up payable mappings and input VAT account", async () => {
      await page.goto("/settings/tax-rates");
      await page.getByRole("button", { name: "New tax rate" }).click();
      const createVat = page.getByRole("dialog", { name: "New tax rate" });
      await createVat.getByLabel("Name").fill("Purchase VAT 15%");
      await createVat.getByLabel("Rate").fill("15");
      await createVat.getByLabel("Kind").selectOption("vat");
      await createVat.getByLabel("Applies to").selectOption("both");
      await createVat
        .getByLabel("Account", { exact: true })
        .selectOption(outputVat.id);
      await createVat.getByRole("button", { name: "Create tax rate" }).click();

      const vatRow = page.getByRole("row", { name: /Purchase VAT 15%/ });
      await expect(vatRow).toBeVisible();
      await expect(
        vatRow.getByText(/Missing input VAT account/i),
      ).toBeVisible();

      await vatRow.getByRole("button", { name: "Edit", exact: true }).click();
      const edit = page.getByRole("dialog", { name: "Edit tax rate" });
      await edit.getByLabel("Input VAT account").selectOption(inputVat.id);
      await edit.getByRole("button", { name: "Save tax rate" }).click();
      await expect(
        page.getByRole("row", { name: /Purchase VAT 15%.*Input VAT/ }),
      ).toBeVisible();
      await expect(
        page
          .getByRole("row", { name: /Purchase VAT 15%/ })
          .getByText(/Missing input VAT account/i),
      ).toHaveCount(0);

      await page.getByRole("button", { name: "New tax rate" }).click();
      const createWht = page.getByRole("dialog", { name: "New tax rate" });
      await createWht.getByLabel("Name").fill("Withholding 2%");
      await createWht.getByLabel("Rate").fill("2");
      await createWht.getByLabel("Kind").selectOption("withholding");
      await createWht.getByLabel("Applies to").selectOption("purchases");
      await createWht.getByRole("button", { name: "Create tax rate" }).click();
      await expect(
        page.getByRole("row", { name: /Withholding 2%/ }),
      ).toBeVisible();

      await page.getByRole("link", { name: "Account mappings" }).click();
      const ap = page.getByRole("region", { name: "Accounts payable" });
      await ap
        .getByLabel("Accounts payable account")
        .selectOption({ label: "2000 · Accounts payable" });
      await ap.getByRole("button", { name: "Save mapping" }).click();
      await expect(
        ap.getByText("Mapped to 2000 · Accounts payable"),
      ).toBeVisible();

      const wht = page.getByRole("region", { name: "Withholding payable" });
      await wht
        .getByLabel("Withholding payable account")
        .selectOption({ label: "2150 · Withholding payable" });
      await wht.getByRole("button", { name: "Save mapping" }).click();
      await expect(
        wht.getByText("Mapped to 2150 · Withholding payable"),
      ).toBeVisible();
    });

    await test.step("Create a vendor with payment terms and default withholding rate", async () => {
      await page
        .getByRole("navigation")
        .getByRole("link", { name: "Vendors", exact: true })
        .click();
      await page.getByRole("link", { name: "New vendor" }).click();
      await expect(
        page.getByRole("heading", { name: "New vendor" }),
      ).toBeVisible();
      await page.getByLabel("Vendor name").fill("Abay Supplies PLC");
      await page.getByLabel("TIN").fill("0011223344");
      await page.getByLabel("Payment terms days").fill("30");
      await page
        .getByLabel("Default withholding rate")
        .selectOption({ label: "Withholding 2%" });
      await page.getByRole("button", { name: "Create vendor" }).click();
      await expect(
        page.getByRole("heading", { name: "Abay Supplies PLC" }),
      ).toBeVisible();
      await expect(page.getByText("V-000001")).toBeVisible();
      await expect(page.getByText("Withholding 2%")).toBeVisible();
    });

    const billUrl =
      await test.step("Create and post a purchase bill", async () => {
        await page
          .getByRole("navigation")
          .getByRole("link", { name: "Purchase bills", exact: true })
          .click();
        await page.getByRole("link", { name: "New bill" }).click();
        await page.getByLabel("Vendor", { exact: true }).selectOption({
          label: "V-000001 · Abay Supplies PLC",
        });
        await page.getByLabel("Supplier invoice number").fill("SUP-1001");
        await page.getByLabel("Bill date").fill("2044-02-05");
        // Due date follows the vendor's 30-day payment terms.
        await expect(page.getByLabel("Due date")).toHaveValue("2044-03-06");
        await page.getByLabel("Description 1").fill("Paper and toner");
        await page.getByLabel("Quantity 1").fill("2");
        await page.getByLabel("Unit price 1").fill("100");
        await page
          .getByRole("combobox", { name: "Expense or asset account 1" })
          .fill("5000");
        await page
          .getByRole("option", { name: "5000 · Office supplies", exact: true })
          .click();
        await page
          .getByLabel("Tax rate 1")
          .selectOption({ label: "Purchase VAT 15%" });
        const totals = page.getByRole("group", { name: "Bill totals" });
        await expect(totals).toContainText("200.00");
        await expect(totals).toContainText("30.00");
        await expect(totals).toContainText("230.00");

        await page.getByRole("button", { name: "Save draft" }).click();
        await expect(
          page.getByRole("heading", { name: "Draft purchase bill" }),
        ).toBeVisible();
        await page.getByRole("button", { name: "Post", exact: true }).click();
        await expect(
          page.getByRole("heading", { name: "BILL-000001" }),
        ).toBeVisible();
        await expect(page.getByText("Posted", { exact: true })).toBeVisible();
        await page.getByRole("link", { name: "View journal entry" }).click();
        await expect(
          page.getByRole("heading", { name: "JE-000001" }),
        ).toBeVisible();
        await page.goBack();
        await expect(
          page.getByRole("heading", { name: "BILL-000001" }),
        ).toBeVisible();
        return page.url();
      });

    await test.step("Warn inline on duplicate supplier invoice number and check vendor tabs", async () => {
      await page
        .getByRole("navigation")
        .getByRole("link", { name: "Purchase bills", exact: true })
        .click();
      await expect(
        page.getByRole("row", { name: /BILL-000001.*230\.00/ }),
      ).toBeVisible();
      await page.getByRole("link", { name: "New bill" }).click();
      await expect(
        page.getByRole("heading", { name: "New bill" }),
      ).toBeVisible();
      const vendorSelect = page.getByLabel("Vendor", { exact: true });
      await expect(vendorSelect).toBeEnabled();
      await vendorSelect.selectOption({
        label: "V-000001 · Abay Supplies PLC",
      });
      await expect(vendorSelect).not.toHaveValue("");
      await page.getByLabel("Supplier invoice number").fill("sup-1001");
      await expect(vendorSelect).not.toHaveValue("");
      await expect(
        page.getByText(/Duplicate supplier invoice number/i),
      ).toBeVisible();

      await page
        .getByRole("navigation")
        .getByRole("link", { name: "Vendors", exact: true })
        .click();
      await page.getByRole("link", { name: "Abay Supplies PLC" }).click();
      const tabs = page.getByRole("tablist", { name: "Vendor documents" });
      await expect(tabs.getByRole("tab", { name: "Bills" })).toBeVisible();
      await expect(tabs.getByRole("tab", { name: "Payments" })).toBeVisible();
      await expect(
        tabs.getByRole("tab", { name: "Debit notes" }),
      ).toBeVisible();
      await expect(tabs.getByRole("tab", { name: "Statement" })).toBeVisible();
      await expect(
        page.getByRole("group", { name: "Vendor balance" }),
      ).toContainText("230.00");
      await tabs.getByRole("tab", { name: "Statement", exact: true }).click();
      await expect(
        page.getByRole("row", { name: /BILL-000001.*230\.00/ }),
      ).toBeVisible();
    });

    await test.step("Hide Void from Finance and void the bill as Admin", async () => {
      await finance.goto(billUrl);
      await expect(
        finance.getByRole("heading", { name: "BILL-000001" }),
      ).toBeVisible();
      await expect(
        finance.getByRole("button", { name: "Void bill" }),
      ).toHaveCount(0);

      await page.goto(billUrl);
      await page.getByRole("button", { name: "Void bill" }).click();
      const voiding = page.getByRole("dialog", { name: "Void bill" });
      await voiding.getByLabel("Void date").fill("2044-02-06");
      await voiding.getByLabel("Reason").fill("Duplicate supplier bill");
      await voiding
        .getByRole("button", { name: "Void bill", exact: true })
        .click();
      await expect(
        page.getByRole("heading", { name: "BILL-000001" }),
      ).toBeVisible();
      await expect(page.getByText("Void", { exact: true })).toBeVisible();
      await expect(page.getByText("Duplicate supplier bill")).toBeVisible();
    });
  } finally {
    await financeContext.close();
  }
});
