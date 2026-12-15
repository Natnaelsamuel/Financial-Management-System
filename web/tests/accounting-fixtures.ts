import { randomUUID } from "node:crypto";
import { expect, type APIRequestContext, type Page } from "@playwright/test";
import { mailBody, mailLink, staffCredentials } from "./fixtures";

const password = "Disposable accounting test password";
const accountingAdmin = { email: "accounting-admin@example.test", password };
export const csrf = { "X-CSRF-Protection": "1" };

export async function post(
  request: APIRequestContext,
  path: string,
  data: object,
  status: number,
) {
  for (let attempt = 0; attempt < 3; attempt++) {
    const response = await request.post(`/api/v1${path}`, {
      headers: csrf,
      data,
    });
    if (response.status() === 429 && status !== 429 && attempt < 2) {
      const waitSec = Number(response.headers()["retry-after"] ?? "5");
      await new Promise((r) => setTimeout(r, (waitSec + 1) * 1000));
      continue;
    }
    expect(response.status(), await response.text()).toBe(status);
    return response;
  }
  throw new Error(`POST ${path} exceeded retry attempts`);
}

export async function prepareAccountingAdmin(request: APIRequestContext) {
  await post(
    request,
    "/auth/signup",
    { ...accountingAdmin, name: "Accounting Admin" },
    201,
  );
  const link = await mailLink(
    request,
    accountingAdmin.email,
    "Verify your email",
    "/verify-email",
  );
  const token = new URLSearchParams(new URL(link).hash.slice(1)).get("token");
  await post(request, "/auth/verify-email", { token }, 204);
}

export async function prepareCompany(
  admin: Page,
  finance: Page,
  staff: APIRequestContext,
) {
  const suffix = randomUUID();
  const financeEmail = `accounting-finance-${suffix}@example.test`;
  await post(admin.request, "/auth/login", accountingAdmin, 200);
  const created = await post(
    admin.request,
    "/companies",
    {
      name: "Company " + suffix,
      tin: "1234567890",
      address: "Addis Ababa",
    },
    201,
  );
  const { id } = (await created.json()) as { id: string };
  await post(staff, "/auth/login", staffCredentials, 200);
  await post(
    staff,
    `/platform/companies/${id}/approve`,
    { status: "trial" },
    200,
  );
  await post(admin.request, "/me/active-company", { company_id: id }, 200);

  await post(
    admin.request,
    "/accounts",
    { code: "1000", name: "Cash on hand", type: "asset" },
    201,
  );
  await post(
    admin.request,
    "/accounts",
    { code: "3000", name: "Owner capital", type: "equity" },
    201,
  );
  await post(
    admin.request,
    "/accounts",
    {
      code: "1010",
      name: "Cash header",
      type: "asset",
      is_postable: false,
    },
    201,
  );
  const inactive = await post(
    admin.request,
    "/accounts",
    {
      code: "1020",
      name: "Cash unavailable",
      type: "asset",
    },
    201,
  );
  await post(
    admin.request,
    `/accounts/${(await inactive.json()).id}/deactivate`,
    {},
    200,
  );
  await post(
    admin.request,
    "/company/invitations",
    { email: financeEmail, role: "finance" },
    201,
  );
  const invite = (await mailBody(staff, financeEmail, "Company invitation"))
    .trim()
    .split(/\s+/)
    .at(-1);
  await post(
    finance.request,
    `/invitations/${invite}/accept`,
    {
      name: "Accounting Finance",
      password,
    },
    200,
  );
  await post(
    finance.request,
    "/auth/login",
    { email: financeEmail, password },
    200,
  );
  await post(finance.request, "/me/active-company", { company_id: id }, 200);
}
