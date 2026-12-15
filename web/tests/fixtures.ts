import { expect, type APIRequestContext, type Page } from "@playwright/test";

const mailbox = "http://127.0.0.1:18125/api/v1";
export const staffCredentials = {
  email: "platform-e2e@example.test",
  password: "Disposable platform test password",
};

export async function mailBody(
  request: APIRequestContext,
  address: string,
  subject: string,
) {
  let id: string | undefined;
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
        id = messages.find(
          (item) =>
            item.Subject === subject &&
            item.To.some((to) => to.Address === address),
        )?.ID;
        return Boolean(id);
      },
      { timeout: 20_000 },
    )
    .toBe(true);
  const response = await request.get(`${mailbox}/message/${id}`);
  const { Text } = (await response.json()) as { Text: string };
  return Text;
}

export async function mailLink(
  request: APIRequestContext,
  address: string,
  subject: string,
  path: string,
) {
  const body = await mailBody(request, address, subject);
  const url = body
    .split(/\s+/)
    .find((value) => value.startsWith(`http://127.0.0.1:3100${path}#token=`));
  if (!url) throw new Error("Expected email link was missing");
  return url;
}

export async function signIn(page: Page, email: string, password: string) {
  await page.getByLabel("Email address").fill(email);
  await page.getByLabel("Password", { exact: true }).fill(password);
  for (let attempt = 0; attempt < 3; attempt++) {
    const [response] = await Promise.all([
      page.waitForResponse((res) => res.url().includes("/api/v1/auth/login")),
      page.getByRole("button", { name: "Sign in", exact: true }).click(),
    ]);
    if (response.status() === 429 && attempt < 2) {
      const waitSec = Number(response.headers()["retry-after"] ?? "5");
      await page.waitForTimeout((waitSec + 1) * 1000);
      continue;
    }
    return;
  }
}
