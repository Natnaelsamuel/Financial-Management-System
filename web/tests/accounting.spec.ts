import { expect, test, type Page } from "@playwright/test";
import { csrf, post, prepareCompany } from "./accounting-fixtures";

const cash = "1000 · Cash on hand";
const equity = "3000 · Owner capital";

async function chooseAccount(
  page: Page,
  line: number,
  search: string,
  account: string,
) {
  await page
    .getByRole("combobox", { name: `Account ${line}`, exact: true })
    .fill(search);
  await page.getByRole("option", { name: account, exact: true }).click();
}

test("reports successful journal deletions and explains an expired session", async ({
  page,
  request,
  browser,
  baseURL,
}) => {
  const financeContext = await browser.newContext({ baseURL });
  try {
    await prepareCompany(page, await financeContext.newPage(), request);
    const createDraft = async () => {
      const response = await post(
        page.request,
        "/journal-entries",
        { entry_date: "2040-01-10", save_as_draft: true, lines: [] },
        201,
      );
      return (await response.json()) as { id: string };
    };
    const draft = await createDraft();
    const batchResponse = await post(
      page.request,
      "/journal-batches",
      { name: "Empty batch" },
      201,
    );
    const batch = (await batchResponse.json()) as { id: string };
    const deletedPaths = new Set<string>();
    const refetchedPaths: string[] = [];
    page.on("response", (response) => {
      if (response.request().method() === "DELETE" && response.status() === 204)
        deletedPaths.add(new URL(response.url()).pathname);
    });
    page.on("request", (request) => {
      const path = new URL(request.url()).pathname;
      if (request.method() === "GET" && deletedPaths.has(path))
        refetchedPaths.push(path);
    });

    for (const { list, id, button, message, empty } of [
      {
        list: "/journal-entries",
        id: draft.id,
        button: "Delete draft",
        message: "Draft deleted.",
        empty: "No journal entries match these filters.",
      },
      {
        list: "/journal-batches",
        id: batch.id,
        button: "Delete batch",
        message: "Batch deleted.",
        empty: "No journal batches on this page.",
      },
    ]) {
      const path = `${list}/${id}`;
      await page.goto(path);
      await page.getByRole("button", { name: button, exact: true }).click();
      await page
        .getByRole("dialog", { name: button })
        .getByRole("button", { name: button, exact: true })
        .click();

      await expect(page.getByText(message, { exact: true })).toBeVisible();
      await expect(page).toHaveURL(new RegExp(`${list}$`));
      await expect(page.getByText(empty, { exact: true })).toBeVisible();
      await expect(page.getByText(/couldn’t complete|Request ID /)).toHaveCount(
        0,
      );
      expect(deletedPaths.has(`/api/v1${path}`)).toBe(true);
      expect(refetchedPaths).toEqual([]);
    }

    const remainingDraft = await createDraft();
    await page.goto(`/journal-entries/${remainingDraft.id}`);
    await page
      .getByRole("button", { name: "Delete draft", exact: true })
      .click();
    await page.context().clearCookies({ name: /^(access|refresh)_token$/ });
    const confirm = page.getByRole("dialog", { name: "Delete draft" });
    await confirm.getByRole("button", { name: "Delete draft" }).click();
    await expect(confirm.getByRole("alert")).toHaveText(
      "Your session has expired. Sign in again.",
    );
    await expect(page.getByText("Draft deleted.", { exact: true })).toHaveCount(
      0,
    );
  } finally {
    await financeContext.close();
  }
});

test("sets up fiscal periods and posts and reverses a journal entry with role-based actions", async ({
  page,
  request,
  browser,
  baseURL,
}) => {
  const financeContext = await browser.newContext({ baseURL });
  try {
    const finance = await financeContext.newPage();
    await prepareCompany(page, finance, request);
    await page.goto("/dashboard");
    const nav = page.getByRole("navigation");
    await nav.getByRole("link", { name: "Fiscal years", exact: true }).click();
    await page.getByRole("button", { name: "New fiscal year" }).click();
    let year = page.getByRole("dialog", { name: "New fiscal year" });
    await year.getByLabel("Fiscal year name").fill("Early 2040");
    await year.getByLabel("Start date", { exact: true }).fill("2040-01-01");
    await year.getByLabel("End date", { exact: true }).fill("2040-02-29");
    const created = page.waitForResponse(
      (response) =>
        response.url().endsWith("/api/v1/fiscal-years") &&
        response.request().method() === "POST",
    );
    await year.getByRole("button", { name: "Create fiscal year" }).click();
    const { periods } = (await (await created).json()) as {
      periods: { id: string }[];
    };
    await expect(
      page.getByRole("row", { name: /January.*Open/ }),
    ).toBeVisible();
    await expect(
      page.getByRole("row", { name: /February.*Open/ }),
    ).toBeVisible();
    await post(page.request, `/fiscal-periods/${periods[1].id}/close`, {}, 200);
    await page.reload();
    await page.getByRole("button", { name: "Early 2040" }).click();
    await expect(
      page.getByRole("row", { name: /February.*Closed/ }),
    ).toBeVisible();

    await page.getByRole("button", { name: "New fiscal year" }).click();
    year = page.getByRole("dialog", { name: "New fiscal year" });
    await year.getByLabel("Fiscal year name").fill("Custom 2040");
    await year.getByLabel("Start date", { exact: true }).fill("2040-03-01");
    await year.getByLabel("End date", { exact: true }).fill("2040-03-10");
    await year.getByLabel("Period schedule").selectOption("custom");
    await year.getByLabel("Period name 1").fill("Period One");
    await year.getByLabel("Period start date 1").fill("2040-03-01");
    await year.getByLabel("Period end date 1").fill("2040-03-05");
    await year.getByRole("button", { name: "Add period" }).click();
    await year.getByLabel("Period name 2").fill("Period Two");
    await year.getByLabel("Period start date 2").fill("2040-03-06");
    await year.getByLabel("Period end date 2").fill("2040-03-10");
    await year.getByRole("button", { name: "Create fiscal year" }).click();
    await expect(
      page.getByRole("row", { name: /Period Two.*Open/ }),
    ).toBeVisible();

    await nav
      .getByRole("link", { name: "Journal entries", exact: true })
      .click();
    await page.getByRole("link", { name: "New journal entry" }).click();
    const postButton = page.getByRole("button", { name: "Post", exact: true });
    await expect(postButton).toBeDisabled();
    await page.getByLabel("Entry date").fill("2040-01-10");
    await page
      .getByLabel("Description", { exact: true })
      .fill("Owner investment");
    await page.getByRole("combobox", { name: "Account 1" }).fill("Cash");
    await expect(
      page.getByRole("option", { name: /Cash header|Cash unavailable/ }),
    ).toHaveCount(0);
    await page.getByRole("option", { name: cash }).click();
    await page.getByLabel("Debit 1").fill("0.10");
    const memo = page.getByLabel("Memo 1");
    await memo.fill("First contribution");
    await memo.press("Tab");
    const account2 = page.getByRole("combobox", { name: "Account 2" });
    await expect(account2).toBeFocused();
    await account2.fill("1000");
    await account2.press("ArrowDown");
    await account2.press("Enter");
    await expect(account2).toHaveValue(cash);
    await page.getByLabel("Debit 2").fill("0.20");
    await page.getByLabel("Memo 2").press("Enter");
    await expect(
      page.getByRole("combobox", { name: "Account 3" }),
    ).toBeFocused();
    await chooseAccount(page, 3, "capital", equity);
    await page.getByLabel("Credit 3").fill("0.29");
    await expect(postButton).toBeDisabled();
    await page.getByLabel("Credit 3").fill("0.30");
    await expect(postButton).toBeEnabled();
    await expect(
      page.getByRole("group", { name: "Journal totals" }),
    ).toContainText("0.00");
    await page.getByRole("button", { name: "Save draft" }).click();
    await expect(
      page.getByRole("heading", { name: "Draft journal entry" }),
    ).toBeVisible();
    await page.getByRole("button", { name: "Post", exact: true }).click();
    await expect(
      page.getByRole("heading", { name: "JE-000001" }),
    ).toBeVisible();

    const original = page.url();
    await finance.goto(original);
    await expect(
      finance.getByRole("heading", { name: "JE-000001" }),
    ).toBeVisible();
    await expect(
      finance.getByRole("button", { name: "Copy as draft" }),
    ).toBeVisible();
    await expect(
      finance.getByRole("button", { name: "Reverse", exact: true }),
    ).toHaveCount(0);

    await page.getByRole("button", { name: "Reverse", exact: true }).click();
    const reversing = page.getByRole("dialog", {
      name: "Reverse journal entry",
    });
    await reversing.getByLabel("Reversal date").fill("2040-01-11");
    await reversing.getByLabel("Reason").fill("Duplicate investment");
    await reversing.getByRole("button", { name: "Post reversal" }).click();
    await expect(
      page.getByRole("heading", { name: "JE-000002" }),
    ).toBeVisible();
    await expect(page.getByText("Reversal", { exact: true })).toBeVisible();
    await page.getByRole("link", { name: "View original entry" }).click();
    await expect(page.getByText("Reversed", { exact: true })).toBeVisible();
    await expect(
      page.getByRole("link", { name: "View reversal" }),
    ).toBeVisible();
    await expect(
      page.getByRole("heading", { name: "Audit history" }),
    ).toBeVisible();
    await expect(
      page.getByRole("row", { name: /journal entry reversed/i }),
    ).toBeVisible();

    await nav
      .getByRole("link", { name: "Journal entries", exact: true })
      .click();
    await page.getByLabel("Status", { exact: true }).selectOption("posted");
    await page.getByLabel("From date").fill("2040-01-10");
    await page.getByLabel("To date").fill("2040-01-10");
    await page
      .getByLabel("Account", { exact: true })
      .selectOption({ label: cash });
    await page.getByLabel("Search entries").fill("Owner investment");
    await page.getByRole("button", { name: "Apply filters" }).click();
    await expect(page.getByRole("link", { name: "JE-000001" })).toBeVisible();
    await expect(page.getByRole("link", { name: "JE-000002" })).toHaveCount(0);
  } finally {
    await financeContext.close();
  }
});

test("reviews batch failures and reloads an edited draft after a version conflict", async ({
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
        name: "January 2041",
        start_date: "2041-01-01",
        end_date: "2041-01-31",
        mode: "monthly",
      },
      201,
    );
    await page.goto("/company-settings");
    await page
      .getByLabel("Posting mode", { exact: true })
      .selectOption("batch");
    await page.getByLabel("Require a different batch poster").check();
    const settings = page.waitForResponse(
      (response) =>
        response.url().endsWith("/api/v1/company") &&
        response.request().method() === "PATCH",
    );
    await page.getByRole("button", { name: "Save posting settings" }).click();
    expect(await (await settings).json()).toMatchObject({
      posting_mode: "batch",
      batch_requires_second_poster: true,
    });

    const nav = page.getByRole("navigation");
    await nav
      .getByRole("link", { name: "Journal batches", exact: true })
      .click();
    await page.getByRole("button", { name: "New batch" }).click();
    const batchForm = page.getByRole("dialog", { name: "New batch" });
    await batchForm.getByLabel("Batch name").fill("Month-end adjustments");
    await batchForm.getByLabel("Control total").fill("10.10");
    await batchForm.getByRole("button", { name: "Create batch" }).click();
    await expect(
      page.getByRole("heading", { name: "Month-end adjustments" }),
    ).toBeVisible();
    const batchUrl = page.url();

    await nav
      .getByRole("link", { name: "Journal entries", exact: true })
      .click();
    await page.getByRole("link", { name: "New journal entry" }).click();
    await page.getByLabel("Entry date").fill("2041-01-15");
    await page
      .getByLabel("Description", { exact: true })
      .fill("Batch adjustment");
    await page
      .getByLabel("Batch", { exact: true })
      .selectOption({ label: "B-000001 · Month-end adjustments" });
    await chooseAccount(page, 1, "1000", cash);
    await page.getByLabel("Debit 1").fill("10.11");
    await page.getByRole("button", { name: "Add line", exact: true }).click();
    await chooseAccount(page, 2, "capital", equity);
    await page.getByLabel("Credit 2").fill("10.00");
    await page.getByRole("button", { name: "Save to batch" }).click();
    await expect(
      page.getByRole("heading", { name: "Draft journal entry" }),
    ).toBeVisible();
    const entryId = new URL(page.url()).pathname.split("/").at(-1);
    await page.getByRole("link", { name: "View batch" }).click();
    await expect(
      page.getByRole("button", { name: "Post batch" }),
    ).toBeDisabled();
    await expect(
      page.getByText("A different company member must post this batch."),
    ).toBeVisible();

    await finance.goto(batchUrl);
    await expect(
      finance.getByText(/Posting requires at least two lines with equal/),
    ).toBeVisible();
    await expect(
      finance.getByRole("group", { name: "Batch totals" }),
    ).toContainText("0.01");
    await finance.getByRole("button", { name: "Post batch" }).click();
    const failures = finance
      .getByRole("alert")
      .filter({ hasText: "Resolve the listed journal entry issues" });
    await failures.getByRole("link", { name: "Batch adjustment" }).click();
    await finance.getByRole("link", { name: "Edit draft" }).click();
    const description = finance.getByLabel("Description", { exact: true });
    await description.fill("My stale edit");

    const original = await page.request.get(
      `/api/v1/journal-entries/${entryId}`,
    );
    expect(original.ok()).toBe(true);
    const draft = (await original.json()) as {
      entry_date: string;
      version: number;
      lines: {
        account_id: string;
        debit: string;
        credit: string;
        memo: string;
      }[];
    };
    const changed = await page.request.put(
      `/api/v1/journal-entries/${entryId}`,
      {
        headers: csrf,
        data: {
          entry_date: draft.entry_date,
          version: draft.version,
          description: "Admin revision",
          lines: draft.lines.map(({ account_id, debit, credit, memo }) => ({
            account_id,
            debit,
            credit,
            memo,
          })),
        },
      },
    );
    expect(changed.status(), await changed.text()).toBe(200);
    await finance.getByRole("button", { name: "Save draft" }).click();
    await expect(finance.getByText(/This draft has changed/)).toBeVisible();
    await expect(description).toHaveValue("My stale edit");
    await finance.getByRole("button", { name: "Reload draft" }).click();
    await expect(description).toHaveValue("Admin revision");
    await finance.getByLabel("Credit 2").fill("10.11");
    await finance.getByRole("button", { name: "Save draft" }).click();
    await expect(
      finance.getByRole("heading", { name: "Draft journal entry" }),
    ).toBeVisible();
    await finance.getByRole("link", { name: "View batch" }).click();
    await finance.getByRole("button", { name: "Post batch" }).click();
    const controlError = finance.getByRole("main").getByRole("alert").filter({
      hasText: "The batch debit total must match its control total",
    });
    await expect(controlError).toContainText("Difference 0.01");
    await finance.getByLabel("Control total", { exact: true }).fill("10.11");
    await finance.getByRole("button", { name: "Save control total" }).click();
    await expect(
      finance.getByRole("group", { name: "Batch totals" }),
    ).toContainText("0.00");
    await finance.getByRole("button", { name: "Post batch" }).click();
    await expect(
      finance.getByRole("link", { name: "JE-000001" }),
    ).toBeVisible();
  } finally {
    await financeContext.close();
  }
});
