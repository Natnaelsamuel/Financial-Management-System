import {
  expect,
  test,
  type APIRequestContext,
  type Page,
} from "@playwright/test";

const mailbox = "http://127.0.0.1:18125/api/v1";

async function mailLink(
  request: APIRequestContext,
  address: string,
  subject: string,
  path: string,
) {
  let url: string | undefined;
  await expect
    .poll(
      async () => {
        const inbox = await request.get(`${mailbox}/messages`);
        const { messages } = (await inbox.json()) as {
          messages: {
            ID: string;
            Subject: string;
            To: { Address: string }[];
          }[];
        };
        const message = messages.find(
          (item) =>
            item.Subject === subject &&
            item.To.some((to) => to.Address === address),
        );
        if (!message) return false;
        const full = await request.get(`${mailbox}/message/${message.ID}`);
        const { Text } = (await full.json()) as { Text: string };
        url = Text.split(/\s+/).find((value) =>
          value.startsWith(`http://127.0.0.1:3100${path}#token=`),
        );
        return Boolean(url);
      },
      { timeout: 20_000 },
    )
    .toBe(true);
  if (!url) throw new Error("Expected email link was missing");
  return url;
}

async function signIn(page: Page, email: string, password: string) {
  await page.getByLabel("Email address").fill(email);
  await page.getByLabel("Password", { exact: true }).fill(password);
  await page.getByRole("button", { name: "Sign in", exact: true }).click();
}

test("protects workspace routes and persists both color themes", async ({
  page,
  context,
}) => {
  await page.goto("/accounts");
  await expect(page).toHaveURL(/\/login\?next=%2Faccounts/);
  await expect(page.getByRole("heading", { name: "Sign in" })).toBeVisible();

  await page.emulateMedia({ colorScheme: "light" });
  await expect(page.locator("html")).toHaveClass(/light/);
  await page.getByRole("button", { name: "Toggle color theme" }).click();
  await expect(page.locator("html")).toHaveClass(/dark/);
  await page.reload();
  await expect(page.locator("html")).toHaveClass(/dark/);
  await page.getByRole("button", { name: "Toggle color theme" }).click();
  await expect(page.locator("html")).toHaveClass(/light/);

  await context.addCookies([
    {
      name: "access_token",
      value: "invalid",
      url: "http://127.0.0.1:3100",
      httpOnly: true,
      secure: true,
    },
  ]);
  await page.goto("/platform/companies");
  await expect(page).toHaveURL(/\/login\?/);
});

test("signs up, verifies email, renews a session, and signs out", async ({
  page,
  request,
  context,
}) => {
  const email = `browser-${Date.now()}@example.test`;
  const password = "Workspace test password 123";
  await page.goto("/");
  await page.getByRole("link", { name: "Create an account" }).click();
  await page.getByLabel("Full name").fill("Browser Tester");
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
  await page.getByRole("link", { name: "Sign in", exact: true }).click();
  await signIn(page, email, password);
  await expect(page).toHaveURL(/\/dashboard$/);
  await expect(
    page.getByRole("heading", { name: "Set up your workspace" }),
  ).toBeVisible();
  const access = (await context.cookies()).find(
    ({ name }) => name === "access_token",
  );
  expect(access).toMatchObject({
    path: "/",
    httpOnly: true,
    secure: true,
    sameSite: "Lax",
  });

  await context.clearCookies({ name: "access_token" });
  await page.goto("/dashboard");
  await expect(
    page.getByRole("heading", { name: "Set up your workspace" }),
  ).toBeVisible();
  expect(
    (await context.cookies()).some(({ name }) => name === "access_token"),
  ).toBe(true);

  await page
    .getByRole("main")
    .getByRole("link", { name: "Register a company" })
    .click();
  await page.getByLabel("Company name").fill("Browser Test Company");
  await page.getByLabel("Address", { exact: true }).fill("Addis Ababa");
  await page.getByRole("button", { name: "Submit registration" }).click();
  await expect(page).toHaveURL(/\/awaiting-approval$/);
  await expect(
    page.getByRole("heading", { name: "Your company is awaiting approval" }),
  ).toBeVisible();
  await expect(page.getByLabel("Company", { exact: true })).toContainText(
    "Browser Test Company",
  );
  await expect(
    page.getByRole("link", { name: "Chart of accounts" }),
  ).toHaveCount(0);

  await page.getByRole("button", { name: "Sign out" }).click();
  await expect(page).toHaveURL(/\/login$/);
  expect(
    (await context.cookies()).filter(({ name }) =>
      ["access_token", "refresh_token"].includes(name),
    ),
  ).toHaveLength(0);
  await page.goto("/dashboard");
  await expect(page).toHaveURL(/\/login\?/);

  await page.getByRole("link", { name: "Forgot password?" }).click();
  await expect(page).toHaveURL(/\/forgot-password$/);
  await expect(
    page.getByRole("heading", { name: "Forgot your password?" }),
  ).toBeVisible();
  await page.getByLabel("Email address").fill(email);
  await page.getByRole("button", { name: "Send reset link" }).click();
  await expect(
    page.getByRole("heading", { name: "Check your email" }),
  ).toBeVisible();
  await page.goto(
    await mailLink(request, email, "Reset your password", "/reset-password"),
  );
  const newPassword = "Updated workspace password 456";
  await page.getByLabel("New password", { exact: true }).fill(newPassword);
  await page.getByRole("button", { name: "Reset password" }).click();
  await expect(
    page.getByRole("heading", { name: "Password updated" }),
  ).toBeVisible();
  await page.getByRole("link", { name: "Sign in", exact: true }).click();
  await signIn(page, email, newPassword);
  await expect(page).toHaveURL(/\/dashboard$/);
  await expect(
    page.getByRole("heading", { name: "Choose a company" }),
  ).toBeVisible();
});
