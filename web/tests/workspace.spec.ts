import { readFile } from "node:fs/promises";
import { expect, test } from "@playwright/test";
import { mailBody, mailLink, signIn, staffCredentials } from "./fixtures";

test("registers and approves a company, builds its chart, invites a member, and reads the audit diff", async ({
  page,
  request,
  browser,
  baseURL,
}) => {
  const email = `founder-${Date.now()}@example.test`;
  const invitee = `finance-${Date.now()}@example.test`;
  const password = "Disposable company test password";
  const company = "Workspace Features Test Company";
  const staff = await browser.newContext({ baseURL });
  try {
    await page.goto("/signup");
    await page.getByLabel("Full name").fill("Workspace Founder");
    await page.getByLabel("Email address").fill(email);
    await page.getByLabel("New password", { exact: true }).fill(password);
    await page.getByRole("button", { name: "Create an account" }).click();
    await expect(
      page.getByRole("heading", { name: "Check your email" }),
    ).toBeVisible();
    await page.goto(
      await mailLink(request, email, "Verify your email", "/verify-email"),
    );
    await expect(page.getByLabel("Verification code")).toHaveValue(
      /^[A-Za-z0-9_-]{43}$/,
    );
    await page.getByRole("button", { name: "Verify email" }).click();
    await expect(
      page.getByRole("heading", { name: "Email verified" }),
    ).toBeVisible();

    await page.goto("/login");
    await signIn(page, email, password);
    await page
      .getByRole("main")
      .getByRole("link", { name: "Register a company" })
      .click();
    await page.getByLabel("Company name").fill(company);
    await page.getByLabel("Tax identification number (TIN)").fill("1234567890");
    await page.getByLabel("Address", { exact: true }).fill("Addis Ababa");
    await page.getByLabel("Contact phone").fill("+251911234567");
    await page.getByLabel("Registration notes").fill("Chart setup test");
    await page.getByRole("button", { name: "Submit registration" }).click();
    await expect(
      page.getByRole("heading", { name: "Your company is awaiting approval" }),
    ).toBeVisible();

    const reviewer = await staff.newPage();
    await reviewer.goto("/login");
    await signIn(reviewer, staffCredentials.email, staffCredentials.password);
    await expect(
      reviewer.getByRole("heading", { name: "Approval queue" }),
    ).toBeVisible();
    await reviewer
      .getByRole("row", { name: new RegExp(company) })
      .getByRole("button", { name: "Review registration" })
      .click();
    const review = reviewer.getByRole("dialog", {
      name: "Review registration",
    });
    await expect(
      review.getByText("Chart setup test", { exact: true }),
    ).toBeVisible();
    await review.getByRole("button", { name: "Approve company" }).click();
    await review.getByLabel("Approve as").selectOption("trial");
    await review.getByRole("button", { name: "Approve company" }).click();
    await expect(review).not.toBeVisible();

    await page.reload();
    await expect(
      page.getByRole("heading", { name: "Company setup", exact: true }),
    ).toBeVisible();
    await page.getByRole("button", { name: "Save and continue" }).click();
    await expect(
      page.getByRole("heading", { name: "Accounting preferences" }),
    ).toBeVisible();
    await page.getByLabel("Fiscal year starts").selectOption("7");
    await page.getByRole("button", { name: "Save and continue" }).click();
    await expect(page.getByText("Draft for finance review")).toHaveCount(2);
    await page.getByRole("radio", { name: /Service business/ }).check();
    await page.getByRole("button", { name: "Apply template" }).click();
    await expect(page.getByText("Your chart is ready.")).toBeVisible();
    await page.getByRole("button", { name: "Finish setup" }).click();
    await expect(page.getByText("July", { exact: true })).toBeVisible();

    await page
      .getByRole("navigation")
      .getByRole("link", { name: "Chart of accounts" })
      .click();
    await page.getByRole("button", { name: "Import CSV", exact: true }).click();
    const importing = page.getByRole("dialog", { name: "Import CSV" });
    const header = "code,name,type,parent_code,is_postable\n";
    await importing.getByLabel("CSV file").setInputFiles({
      name: "accounts.csv",
      mimeType: "text/csv",
      buffer: Buffer.from(header + "1000,Duplicate,asset,,false\n"),
    });
    await importing.getByRole("button", { name: "Preview import" }).click();
    await expect(
      importing.getByText("This code already exists in the chart"),
    ).toBeVisible();
    await expect(
      importing.getByRole("button", { name: "Confirm import" }),
    ).toBeDisabled();
    await importing.getByLabel("CSV file").setInputFiles({
      name: "accounts.csv",
      mimeType: "text/csv",
      buffer: Buffer.from(header + "1255,Prepaid insurance,asset,1000,true\n"),
    });
    await importing.getByRole("button", { name: "Preview import" }).click();
    await expect(
      importing.getByText("Prepaid insurance", { exact: true }),
    ).toBeVisible();
    await importing.getByRole("button", { name: "Confirm import" }).click();
    await expect(importing).not.toBeVisible();

    await page
      .getByRole("button", { name: "Add account", exact: true })
      .click();
    const editor = page.getByRole("dialog", { name: "Add account" });
    await editor.getByLabel("Account code").fill("1000");
    await editor.getByLabel("Account name").fill("Petty cash");
    await editor
      .getByLabel("Parent account")
      .selectOption({ label: "1000 · Assets" });
    await editor
      .getByRole("button", { name: "Add account", exact: true })
      .click();
    await expect(
      editor.getByText(/An account already uses this code/),
    ).toBeVisible();
    await editor.getByLabel("Account code").fill("1050");
    await editor
      .getByRole("button", { name: "Add account", exact: true })
      .click();
    await expect(editor).not.toBeVisible();
    await page
      .getByRole("button", { name: "Expand Assets", exact: true })
      .click();
    await expect(
      page.getByText("Prepaid insurance", { exact: true }),
    ).toBeVisible();
    await expect(page.getByText("Petty cash", { exact: true })).toBeVisible();
    await page
      .getByRole("row", { name: /Petty cash/ })
      .getByRole("button", { name: "Edit account" })
      .click();
    const edit = page.getByRole("dialog", { name: "Edit account" });
    await expect(
      edit.getByLabel("Parent account").locator("option:checked"),
    ).toHaveText("1000 · Assets");
    await edit.getByLabel("Account name").fill("Office petty cash");
    await edit.getByRole("button", { name: "Save changes" }).click();
    await expect(edit).not.toBeVisible();
    await expect(
      page.getByText("Office petty cash", { exact: true }),
    ).toBeVisible();

    const downloadReady = page.waitForEvent("download");
    await page.getByRole("button", { name: "Export CSV" }).click();
    const download = await downloadReady;
    expect(download.suggestedFilename()).toBe("chart-of-accounts.csv");
    const csv = await readFile(await download.path(), "utf8");
    expect(csv).toContain("code,name,type,subtype,parent_code,is_postable\n");
    expect(csv).toContain("1050,Office petty cash,asset,,1000,true\n");

    await page.getByRole("link", { name: "Employees", exact: true }).click();
    await page.getByRole("button", { name: "Invite user" }).click();
    const invite = page.getByRole("dialog", { name: "Invite user" });
    await invite.getByLabel("Email address").fill(invitee);
    await invite.getByRole("button", { name: "Send invitation" }).click();
    await expect(page.getByText(invitee, { exact: true })).toBeVisible();
    expect(await mailBody(request, invitee, "Company invitation")).toContain(
      "within seven days",
    );

    await page.getByRole("link", { name: "Audit log", exact: true }).click();
    await page.getByText("Filters", { exact: true }).click();
    await page.getByLabel("Action", { exact: true }).fill("account_updated");
    await page.getByRole("button", { name: "Apply filters" }).click();
    const rows = page.getByRole("row").filter({ hasText: "account updated" });
    await rows.first().getByRole("button", { name: "View changes" }).click();
    const changes = page.getByRole("dialog", { name: "Audit entry" });
    await expect(
      changes.getByRole("columnheader", { name: "Before" }),
    ).toBeVisible();
    await expect(
      changes.getByRole("columnheader", { name: "After" }),
    ).toBeVisible();
    await expect(
      changes.getByText("Petty cash", { exact: true }),
    ).toBeVisible();
    await expect(
      changes.getByText("Office petty cash", { exact: true }),
    ).toBeVisible();
  } finally {
    await staff.close();
  }
});
