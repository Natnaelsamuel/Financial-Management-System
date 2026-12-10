import { readFile } from "node:fs/promises";
import { expect, test, type Page } from "@playwright/test";
import { csrf, post, prepareCompany } from "./accounting-fixtures";

async function accountIds(page: Page) {
  const response = await page.request.get("/api/v1/accounts");
  expect(response.status()).toBe(200);
  const { items } = (await response.json()) as {
    items: { code: string; id: string }[];
  };
  return Object.fromEntries(items.map(({ code, id }) => [code, id]));
}

test("posts opening balances, reviews reports, and manages fiscal closing", async ({
  page,
  browser,
  baseURL,
  request,
}) => {
  const financeContext = await browser.newContext({ baseURL });
  try {
    const finance = await financeContext.newPage();
    await prepareCompany(page, finance, request);
    await test.step("Import opening balances, post, and verify the reports and closed-period error", () =>
      reviewOpeningAndReports(page));
    await test.step("Review batch warnings, resolve closing blockers, and reopen the year and period", () =>
      reviewBatchActivityAndClose(page, finance));
  } finally {
    await financeContext.close();
  }
});

async function reviewOpeningAndReports(page: Page) {
  await post(
    page.request,
    "/fiscal-years",
    {
      name: "First 2043",
      start_date: "2043-01-01",
      end_date: "2043-02-28",
      mode: "monthly",
    },
    201,
  );
  const ids = await accountIds(page);
  const header = await post(
    page.request,
    "/accounts",
    {
      code: "0990",
      name: "Assets, current",
      type: "asset",
      is_postable: false,
    },
    201,
  );
  const updated = await page.request.patch(`/api/v1/accounts/${ids["1000"]}`, {
    headers: csrf,
    data: { parent_id: (await header.json()).id },
  });
  expect(updated.status(), await updated.text()).toBe(200);

  await page.goto("/dashboard");
  const nav = page.getByRole("navigation");
  const openingBalances = nav.getByRole("link", {
    name: "Opening balances",
    exact: true,
  });
  await expect(openingBalances).toBeVisible();
  await openingBalances.click();
  await page.getByLabel("Opening date").fill("2043-01-01");
  const upload = page.getByLabel("CSV file");
  const uploadCSV = (contents: string) =>
    upload.setInputFiles({
      name: "opening.csv",
      mimeType: "text/csv",
      buffer: Buffer.from(`account_code,debit,credit\n${contents}`),
    });
  await uploadCSV("MISSING,1500.50,\n3000,,1500.50\n");
  await page.getByRole("button", { name: "Preview import" }).click();
  await expect(
    page.getByRole("row", { name: /MISSING.*Unknown account code/ }),
  ).toBeVisible();
  await expect(
    page.getByRole("button", { name: "Create draft" }),
  ).toBeDisabled();

  await uploadCSV("1000,1500.50,\n3000,,1500.50\n");
  await expect(page.getByRole("button", { name: "Create draft" })).toHaveCount(
    0,
  );
  await page.getByRole("button", { name: "Preview import" }).click();
  await expect(page.getByRole("row", { name: /1000.*1500\.50/ })).toBeVisible();
  await expect(
    page.getByRole("group", { name: "Preview totals" }),
  ).toContainText("0.00");
  await page.getByRole("button", { name: "Create draft" }).click();
  await page.getByRole("link", { name: "Review draft" }).click();
  await expect(
    page.getByRole("heading", { name: "Draft journal entry" }),
  ).toBeVisible();
  await page.getByRole("button", { name: "Post", exact: true }).click();
  await expect(page.getByRole("heading", { name: "JE-000001" })).toBeVisible();
  const entryPath = new URL(page.url()).pathname;

  await nav.getByRole("link", { name: "Trial balance", exact: true }).click();
  await expect(page.getByText("Balanced", { exact: true })).toBeVisible();
  await page.getByLabel("From date").fill("2043-01-02");
  await page.getByLabel("To date").fill("2043-01-31");
  await page.getByLabel("Roll up headers").check();
  await page.getByRole("button", { name: "Apply filters" }).click();
  await expect(
    page
      .getByRole("row", { name: /0990.*Assets, current/ })
      .getByRole("cell")
      .nth(1),
  ).toHaveText("1500.50");
  const downloadReady = page.waitForEvent("download");
  await page.getByRole("button", { name: "Export CSV" }).click();
  const download = await downloadReady;
  expect(download.suggestedFilename()).toBe("trial-balance.csv");
  const lines = (await readFile(await download.path(), "utf8"))
    .trim()
    .split(/\r?\n/);
  expect(lines).toContain(
    '0990,"Assets, current",false,1500.50,0.00,0.00,0.00,1500.50,0.00',
  );
  expect(lines).toContain(
    "1000,Cash on hand,true,1500.50,0.00,0.00,0.00,1500.50,0.00",
  );
  expect(lines.at(-1)).toBe(
    ",Totals,,1500.50,1500.50,0.00,0.00,1500.50,1500.50",
  );

  await page.getByRole("link", { name: "1000 · Cash on hand" }).click();
  await expect(
    page.getByRole("heading", { name: "Account ledger" }),
  ).toBeVisible();
  await page.getByLabel("From date").fill("2043-01-01");
  await page.getByLabel("To date").fill("2043-01-01");
  await page.getByRole("button", { name: "Apply filters" }).click();
  const ledgerRow = page.getByRole("row", { name: /JE-000001/ });
  await expect(ledgerRow.getByRole("cell").last()).toHaveText("1500.50");
  await expect(
    ledgerRow.getByRole("link", { name: "JE-000001" }),
  ).toHaveAttribute("href", entryPath);

  await nav.getByRole("link", { name: "Fiscal years", exact: true }).click();
  await page.getByRole("button", { name: "First 2043" }).click();
  await page
    .getByRole("row", { name: /January/ })
    .getByRole("button", { name: "Close period" })
    .click();
  await page
    .getByRole("dialog", { name: "Close fiscal period" })
    .getByRole("button", { name: "Close period" })
    .click();
  await expect(
    page.getByRole("row", { name: /January.*Closed/ }),
  ).toBeVisible();

  const created = await post(
    page.request,
    "/journal-entries",
    {
      entry_date: "2043-01-12",
      description: "Late adjustment",
      save_as_draft: true,
      lines: [
        { account_id: ids["1000"], debit: "5.25" },
        { account_id: ids["3000"], credit: "5.25" },
      ],
    },
    201,
  );
  const { id } = (await created.json()) as { id: string };
  await page.goto(`/journal-entries/${id}`);
  const rejected = page.waitForResponse(
    (response) =>
      response.url().endsWith(`/journal-entries/${id}/post`) &&
      response.request().method() === "POST",
  );
  await page.getByRole("button", { name: "Post", exact: true }).click();
  const response = await rejected;
  expect(response.status()).toBe(409);
  expect(await response.json()).toMatchObject({
    error: { code: "period_closed" },
  });
  await expect(page.getByRole("main").getByRole("alert")).toContainText(
    "The fiscal period is closed",
  );
  await expect(
    page.getByRole("heading", { name: "Draft journal entry" }),
  ).toBeVisible();
  const removed = await page.request.delete(`/api/v1/journal-entries/${id}`, {
    headers: csrf,
  });
  expect(removed.status(), await removed.text()).toBe(204);
}

async function reviewBatchActivityAndClose(page: Page, finance: Page) {
  const settings = await page.request.patch("/api/v1/company", {
    headers: csrf,
    data: { posting_mode: "batch" },
  });
  expect(settings.status(), await settings.text()).toBe(200);
  const batch = await post(
    page.request,
    "/journal-batches",
    { name: "February receipts" },
    201,
  );
  const { id: batchId } = (await batch.json()) as { id: string };
  const first = await post(
    page.request,
    "/journal-entries",
    {
      entry_date: "2043-02-05",
      description: "Unassigned receipt",
    },
    201,
  );
  const second = await post(
    page.request,
    "/journal-entries",
    {
      entry_date: "2043-02-10",
      description: "Batched receipt",
      batch_id: batchId,
    },
    201,
  );
  const draftIds = [
    (await first.json()).id,
    (await second.json()).id,
  ] as string[];

  await finance.goto("/trial-balance");
  const warnings = finance.getByRole("region", { name: "Unposted activity" });
  await expect(
    warnings.getByRole("link", { name: "1 open batch" }),
  ).toHaveAttribute("href", "/journal-batches?status=open");
  await warnings.getByRole("link", { name: "2 unposted drafts" }).click();
  await expect(finance.getByLabel("Status", { exact: true })).toHaveValue(
    "draft",
  );
  await expect(
    finance.getByRole("row", { name: /Unassigned receipt/ }),
  ).toBeVisible();
  await finance.goto("/accounts");
  await finance.getByRole("button", { name: "Expand Assets, current" }).click();
  await finance
    .getByRole("row", { name: /Cash on hand/ })
    .getByRole("link", { name: "View ledger" })
    .click();
  await expect(
    warnings.getByRole("link", { name: "2 unposted drafts" }),
  ).toBeVisible();
  await warnings.getByRole("link", { name: "1 open batch" }).click();
  await expect(finance).toHaveURL(/\/journal-batches\?status=open$/);
  await expect(
    finance.getByRole("link", { name: "February receipts" }),
  ).toBeVisible();
  await finance
    .getByRole("navigation")
    .getByRole("link", { name: "Fiscal years", exact: true })
    .click();
  await finance.getByRole("button", { name: "First 2043" }).click();
  await expect(
    finance.getByRole("row", { name: /February.*Open/ }),
  ).toBeVisible();
  await expect(
    finance.getByRole("button", { name: "Close period" }),
  ).toHaveCount(0);
  await expect(finance.getByRole("button", { name: "Close year" })).toHaveCount(
    0,
  );
  await expect(
    finance.getByRole("link", { name: "Opening balances", exact: true }),
  ).toHaveCount(0);

  await page.goto("/fiscal-years");
  await page.getByRole("button", { name: "First 2043" }).click();
  const period = page.getByRole("row", { name: /February/ });
  const year = page.getByRole("row", { name: /First 2043/ });
  await period.getByRole("button", { name: "Close period" }).click();
  const closePeriod = page.getByRole("dialog", {
    name: "Close fiscal period",
  });
  await closePeriod.getByRole("button", { name: "Close period" }).click();
  const drafts = closePeriod.getByRole("list", { name: "Blocking drafts" });
  const batches = closePeriod.getByRole("list", { name: "Blocking batches" });
  await expect(drafts.getByRole("link")).toHaveCount(2);
  for (const draftId of draftIds) {
    await expect(drafts.getByRole("link", { name: draftId })).toHaveAttribute(
      "href",
      `/journal-entries/${draftId}`,
    );
    const removed = await page.request.delete(
      `/api/v1/journal-entries/${draftId}`,
      { headers: csrf },
    );
    expect(removed.status(), await removed.text()).toBe(204);
  }
  await expect(batches.getByRole("link", { name: batchId })).toHaveAttribute(
    "href",
    `/journal-batches/${batchId}`,
  );
  await closePeriod.getByRole("button", { name: "Close period" }).click();
  await expect(period.getByText("Closed", { exact: true })).toBeVisible();

  await year.getByRole("button", { name: "Close year" }).click();
  await page
    .getByRole("dialog", { name: "Close fiscal year" })
    .getByRole("button", { name: "Close year" })
    .click();
  await expect(year.getByText("Closed", { exact: true })).toBeVisible();
  await expect(
    period.getByRole("button", { name: "Reopen period" }),
  ).toBeDisabled();

  await year.getByRole("button", { name: "Reopen year" }).click();
  const reopenYear = page.getByRole("dialog", { name: "Reopen fiscal year" });
  await reopenYear.getByRole("button", { name: "Reopen year" }).click();
  await expect(
    reopenYear.getByText("Enter a reason for reopening."),
  ).toBeVisible();
  await reopenYear.getByLabel("Reason").fill("Adjust year-end accruals");
  await reopenYear.getByRole("button", { name: "Reopen year" }).click();
  await expect(year.getByText("Open", { exact: true })).toBeVisible();
  await period.getByRole("button", { name: "Reopen period" }).click();
  const reopenPeriod = page.getByRole("dialog", {
    name: "Reopen fiscal period",
  });
  await reopenPeriod.getByLabel("Reason").fill("Correct a February receipt");
  await reopenPeriod.getByRole("button", { name: "Reopen period" }).click();
  await expect(period.getByText("Open", { exact: true })).toBeVisible();
}
