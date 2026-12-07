export type User = {
  id: string;
  email: string;
  name: string;
  is_platform_admin: boolean;
};

export type CompanyStatus =
  "pending_approval" | "trial" | "active" | "suspended" | "rejected";
export type Role = "admin" | "finance";
export type Membership = {
  id: string;
  name: string;
  status: CompanyStatus;
  role: Role;
};
export type Company = {
  id: string;
  name: string;
  tin: string;
  address: string;
  contact_phone: string;
  registration_notes: string;
  base_currency: string;
  fiscal_year_start_month: number;
  calendar_type: "gregorian" | "ethiopian";
  accounting_method: "accrual" | "cash";
  finance_can_view_all_activity: boolean;
  status: CompanyStatus;
  rejection_reason: string | null;
  created_at: string;
};

export type Registration = Pick<
  Company,
  "name" | "tin" | "address" | "contact_phone" | "registration_notes"
>;
export type Account = {
  id: string;
  code: string;
  name: string;
  type: "asset" | "liability" | "equity" | "revenue" | "expense";
  normal_balance: "debit" | "credit";
  is_postable: boolean;
  is_active: boolean;
};

export type TeamMember = {
  id: string;
  email: string;
  name: string;
  role: Role;
  status: "active" | "disabled";
};
export type AuditEntry = {
  id: string;
  company_id: string | null;
  action: string;
  entity_type: string;
  actor_email: string;
  occurred_at: string;
};

export type Page<T> = { items: T[]; page: number; page_size: number };

export class ApiError extends Error {
  constructor(
    public status: number,
    public code: string,
    public requestId?: string,
  ) {
    super(code);
  }
}

type RequestOptions = {
  method?: "GET" | "POST";
  body?: object;
  signal?: AbortSignal;
};

async function send<T>(
  path: string,
  { method = "GET", body, signal }: RequestOptions = {},
): Promise<T> {
  const headers = new Headers({ Accept: "application/json" });
  if (method === "POST") headers.set("X-CSRF-Protection", "1");
  if (body) headers.set("Content-Type", "application/json");
  let response: Response;
  try {
    response = await fetch(`/api/v1${path}`, {
      method,
      headers,
      body: body ? JSON.stringify(body) : undefined,
      signal,
      cache: "no-store",
      credentials: "same-origin",
    });
  } catch (error) {
    if (signal?.aborted) throw error;
    throw new ApiError(0, "connection_unavailable");
  }
  if (!response.ok) {
    const payload = (await response.json().catch(() => null)) as {
      error?: { code?: string; request_id?: string };
    } | null;
    throw new ApiError(
      response.status,
      payload?.error?.code ??
        (response.status >= 500 ? "connection_unavailable" : "unexpected"),
      payload?.error?.request_id ??
        response.headers.get("X-Request-ID") ??
        undefined,
    );
  }
  return response.status === 204
    ? (undefined as T)
    : (response.json() as Promise<T>);
}

async function sessionLock<T>(run: () => Promise<T>): Promise<T> {
  return navigator.locks
    ? await navigator.locks.request("financial-management-session", run)
    : run();
}

async function ensureSession() {
  try {
    return await send<User>("/auth/me");
  } catch (error) {
    if (!(error instanceof ApiError) || error.status !== 401) throw error;
    return send<User>("/auth/refresh", { method: "POST" });
  }
}

let restoring: Promise<User> | undefined;

export function restoreSession(): Promise<User> {
  return (restoring ??= sessionLock(ensureSession).finally(() => {
    restoring = undefined;
  }));
}

async function authenticated<T>(path: string, options: RequestOptions = {}) {
  try {
    return await send<T>(path, options);
  } catch (error) {
    if (
      !(error instanceof ApiError) ||
      error.status !== 401 ||
      options.signal?.aborted
    )
      throw error;
    await restoreSession();
    return send<T>(path, options);
  }
}

function paginated<T>(path: string, page: number, signal?: AbortSignal) {
  return authenticated<Page<T>>(`${path}?page=${page}&page_size=25`, {
    signal,
  });
}

export const api = {
  signup: (body: { email: string; name: string; password: string }) =>
    send<User>("/auth/signup", { method: "POST", body }),
  login: (body: { email: string; password: string }) =>
    sessionLock(() => send<User>("/auth/login", { method: "POST", body })),
  logout: () =>
    sessionLock(() => send<void>("/auth/logout", { method: "POST" })),
  verify: (token: string) =>
    send<void>("/auth/verify-email", { method: "POST", body: { token } }),
  forgot: (email: string) =>
    send<{ message: string }>("/auth/forgot-password", {
      method: "POST",
      body: { email },
    }),
  reset: (body: { token: string; password: string }) =>
    sessionLock(() =>
      send<void>("/auth/reset-password", { method: "POST", body }),
    ),
  me: (signal?: AbortSignal) => authenticated<User>("/auth/me", { signal }),
  async memberships(signal?: AbortSignal) {
    const items: Membership[] = [];
    for (let page = 1; ; page++) {
      const result = await authenticated<Page<Membership>>(
        `/me/companies?page=${page}&page_size=100`,
        { signal },
      );
      items.push(...result.items);
      if (result.items.length < result.page_size) return items;
    }
  },
  async currentCompany(signal?: AbortSignal) {
    try {
      return await authenticated<Company>("/company", { signal });
    } catch (error) {
      if (
        error instanceof ApiError &&
        ["active_company_required", "membership_inactive"].includes(error.code)
      )
        return null;
      throw error;
    }
  },
  selectCompany: (companyId: string) =>
    sessionLock(async () => {
      await ensureSession();
      return send<{ company_id: string; role: Role }>("/me/active-company", {
        method: "POST",
        body: { company_id: companyId },
      });
    }),
  register: (body: Registration) =>
    authenticated<Company>("/companies", { method: "POST", body }),
  accounts: (page: number, signal?: AbortSignal) =>
    paginated<Account>("/accounts", page, signal),
  team: (page: number, signal?: AbortSignal) =>
    paginated<TeamMember>("/company/users", page, signal),
  audit: (page: number, signal?: AbortSignal) =>
    paginated<AuditEntry>("/audit-logs", page, signal),
  platformCompanies: (page: number, signal?: AbortSignal) =>
    paginated<Company>("/platform/companies", page, signal),
  platformAudit: (page: number, signal?: AbortSignal) =>
    paginated<AuditEntry>("/platform/audit-logs", page, signal),
};
