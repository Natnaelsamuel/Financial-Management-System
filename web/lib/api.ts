import type {
  AcceptSuggestionPair,
  BankAccount,
  BankAccountBalance,
  BankAccountFilters,
  BankRegisterReport,
  BankRegisterStatus,
  BankStatement,
  BankStatementDetail,
  BankStatementLine,
  BankTransaction,
  BankTxnFilters,
  CashPositionReport,
  CreateTransactionFromLineInput,
  CreateTransactionFromLineResult,
  ManualMatchInput,
  MatchSuggestionsResponse,
  NewBankAccount,
  NewBankTransaction,
  NewOpeningItem,
  NewReconciliationInput,
  OpeningItem,
  OutstandingItemsReport,
  Reconciliation,
  ReconciliationDetail,
  ReconciliationReport,
  ReconciliationSetup,
  ReconciliationSetupInput,
  StatementImportResult,
  StatementMapping,
  UpdateBankAccountInput,
  UpdateBankTransactionInput,
  UpdateReconciliationInput,
  UpdateReconciliationItemsInput,
} from "./banking";
import type {
  FiscalPeriod,
  FiscalTransition,
  FiscalYear,
  FiscalYearDetail,
  JournalBatch,
  JournalBatchDetail,
  JournalDraftInput,
  JournalEntry,
  JournalEntryDetail,
  JournalFilters,
  JournalIssue,
  LedgerBalances,
  LedgerLine,
  NewFiscalYear,
  NewJournalBatch,
  OpeningBalancePreview,
  PostingSettings,
  ReportDates,
  TrialBalance,
} from "./accounting";
import type {
  AccountMapping,
  AccountMappingsList,
  Allocation,
  BillFilters,
  CreditNote,
  CreditNoteDetail,
  Customer,
  CustomerBalance,
  CustomerInput,
  CustomerOpeningCheck,
  CustomerOpeningImportResult,
  CustomerOpeningPreview,
  CustomerPatch,
  CustomerStatement,
  CustomerFilters,
  DebitNote,
  DebitNoteDetail,
  DocumentListFilters,
  InvoiceFilters,
  NewCreditNote,
  NewDebitNote,
  NewPurchaseBill,
  NewReceipt,
  NewRefund,
  NewSalesInvoice,
  NewTaxRate,
  NewVendorPayment,
  PayableAllocation,
  PayableListFilters,
  PayablesAgingReport,
  PayablesReconciliationReport,
  ProposedAllocation,
  ProposedBillAllocation,
  PurchaseBill,
  PurchaseBillDetail,
  Receipt,
  ReceiptDetail,
  ReceivablesAgingReport,
  ReceivablesReconciliationReport,
  Refund,
  RefundFilters,
  SalesInvoice,
  SalesInvoiceDetail,
  TaxRate,
  TaxRatePatch,
  Vendor,
  VendorBalance,
  VendorFilters,
  VendorInput,
  VendorOpeningCheck,
  VendorOpeningImportResult,
  VendorOpeningPreview,
  VendorPatch,
  VendorPayment,
  VendorPaymentDetail,
  VendorStatement,
} from "./partners";

export type {
  AcceptSuggestionPair,
  BankAccount,
  BankAccountBalance,
  BankAccountFilters,
  BankAccountKind,
  BankRegisterItem,
  BankRegisterReport,
  BankRegisterStatus,
  BankStatement,
  BankStatementDetail,
  BankStatementLine,
  BankStatementLineStatus,
  BankTransaction,
  BankTransactionKind,
  BankTransactionStatus,
  BankTxnFilters,
  CashPositionAccount,
  CashPositionReport,
  CreateTransactionFromLineInput,
  CreateTransactionFromLineResult,
  ManualMatchInput,
  MatchSuggestion,
  MatchSuggestionScore,
  MatchSuggestionsResponse,
  NewBankAccount,
  NewBankTransaction,
  NewOpeningItem,
  NewReconciliationInput,
  OpeningItem,
  OpeningItemKind,
  OutstandingItem,
  OutstandingItemsReport,
  Reconciliation,
  ReconciliationCandidate,
  ReconciliationDetail,
  ReconciliationItemRef,
  ReconciliationItemType,
  ReconciliationReport,
  ReconciliationSetup,
  ReconciliationSetupInput,
  StatementImportResult,
  StatementMapping,
  StatementRowError,
  UpdateBankAccountInput,
  UpdateBankTransactionInput,
  UpdateReconciliationInput,
  UpdateReconciliationItemsInput,
} from "./banking";
export type {
  AccountMapping,
  AccountMappingsList,
  Allocation,
  BillFilters,
  CreditNote,
  CreditNoteDetail,
  Customer,
  CustomerBalance,
  CustomerInput,
  CustomerOpeningCheck,
  CustomerOpeningImportResult,
  CustomerOpeningPreview,
  CustomerPatch,
  CustomerStatement,
  CustomerFilters,
  DebitNote,
  DebitNoteDetail,
  DocumentListFilters,
  InvoiceFilters,
  NewCreditNote,
  NewDebitNote,
  NewPurchaseBill,
  NewReceipt,
  NewRefund,
  NewSalesInvoice,
  NewTaxRate,
  NewVendorPayment,
  PayableAllocation,
  PayableListFilters,
  PayablesAgingReport,
  PayablesReconciliationReport,
  ProposedAllocation,
  ProposedBillAllocation,
  PurchaseBill,
  PurchaseBillDetail,
  Receipt,
  ReceiptDetail,
  ReceivablesAgingReport,
  ReceivablesReconciliationReport,
  Refund,
  RefundFilters,
  SalesInvoice,
  SalesInvoiceDetail,
  TaxRate,
  TaxRatePatch,
  Vendor,
  VendorBalance,
  VendorFilters,
  VendorInput,
  VendorOpeningCheck,
  VendorOpeningImportResult,
  VendorOpeningPreview,
  VendorPatch,
  VendorPayment,
  VendorPaymentDetail,
  VendorStatement,
} from "./partners";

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
  reviewed_at: string | null;
  created_at: string;
} & PostingSettings;

export type Registration = Pick<
  Company,
  "name" | "tin" | "address" | "contact_phone" | "registration_notes"
>;
export type AccountInput = {
  code: string;
  name: string;
  type: "asset" | "liability" | "equity" | "revenue" | "expense";
  subtype: string | null;
  parent_id: string | null;
  is_postable: boolean;
};
export type Account = AccountInput & {
  id: string;
  normal_balance: "debit" | "credit";
  is_active: boolean;
  is_system: boolean;
};
export type AccountNode = Account & { children: AccountNode[] };
export type Template = {
  id: string;
  key: string;
  name: string;
  description: string;
  is_draft: boolean;
  account_count: number;
};
export type ImportRow = {
  line: number;
  code: string;
  name: string;
  errors: string[];
  warnings: string[];
};
export type ImportReport = {
  rows: ImportRow[];
  warnings: string[];
  can_import: boolean;
  imported: number;
};
export type Settings = Registration &
  Pick<
    Company,
    | "base_currency"
    | "fiscal_year_start_month"
    | "calendar_type"
    | "accounting_method"
    | "finance_can_view_all_activity"
  >;
export type SetupStatus = {
  complete: boolean;
  steps: { company_details: boolean; accounting_settings: boolean };
};

export type TeamMember = {
  id: string;
  email: string;
  name: string;
  role: Role;
  status: "active" | "disabled";
};
export type Invitation = {
  id: string;
  email: string;
  role: Role;
  expires_at: string;
};
export type CompanyReview = Company & {
  member_count: number;
  active_member_count: number;
};
export type ReviewChange =
  | { action: "approve"; status: "trial" | "active" }
  | { action: "reject"; reason: string }
  | { action: "suspend" | "reactivate" };
export type AuditEntry = {
  id: string;
  company_id: string | null;
  action: string;
  entity_type: string;
  actor_email: string;
  occurred_at: string;
  entity_id: string | null;
  before: Record<string, unknown> | null;
  after: Record<string, unknown> | null;
};
export type AuditFilters = Partial<
  Record<
    | "user_id"
    | "action"
    | "entity_type"
    | "entity_id"
    | "from"
    | "to"
    | "company_id",
    string
  >
>;

export type Page<T> = { items: T[]; page: number; page_size: number };

type ApiErrorDetail = {
  field?: string;
  message?: string;
  entry_id?: string;
  item_type?: string;
  item_id?: string;
  issues?: JournalIssue[];
  expected?: string;
  actual?: string;
  difference?: string;
  draft_ids?: string[];
  batch_ids?: string[];
  line?: number;
  account_code?: string;
  errors?: JournalIssue[];
  reconciliation_numbers?: string[];
};

export class ApiError extends Error {
  constructor(
    public status: number,
    public code: string,
    public requestId?: string,
    public apiMessage?: string,
    public details: ApiErrorDetail[] = [],
  ) {
    super(code);
  }
}

type RequestOptions = {
  method?: "GET" | "POST" | "PUT" | "PATCH" | "DELETE";
  body?: object;
  signal?: AbortSignal;
  accept?: string;
};

async function send<T>(
  path: string,
  {
    method = "GET",
    body,
    signal,
    accept = "application/json",
  }: RequestOptions = {},
  decode = (response: Response) => response.json() as Promise<T>,
): Promise<T> {
  const headers = new Headers({ Accept: accept });
  const form = body instanceof FormData ? body : undefined;
  if (method !== "GET") headers.set("X-CSRF-Protection", "1");
  if (body && !form) headers.set("Content-Type", "application/json");
  let response: Response;
  try {
    response = await fetch(`/api/v1${path}`, {
      method,
      headers,
      body: form ?? (body ? JSON.stringify(body) : undefined),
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
      error?: {
        code?: string;
        request_id?: string;
        message?: string;
        details?: ApiErrorDetail[];
      };
    } | null;
    let code =
      payload?.error?.code ??
      (response.status >= 500 ? "connection_unavailable" : "unexpected");
    if (response.status === 401) {
      code = path === "/auth/login" ? "invalid_credentials" : "session_expired";
    }
    throw new ApiError(
      response.status,
      code,
      payload?.error?.request_id ??
        response.headers.get("X-Request-ID") ??
        undefined,
      payload?.error?.message,
      Array.isArray(payload?.error?.details) ? payload.error.details : [],
    );
  }
  return response.status === 204 ? (undefined as T) : decode(response);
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

async function authenticated<T>(
  path: string,
  options: RequestOptions = {},
  decode?: (response: Response) => Promise<T>,
) {
  try {
    return await send<T>(path, options, decode);
  } catch (error) {
    if (
      !(error instanceof ApiError) ||
      error.status !== 401 ||
      options.signal?.aborted
    )
      throw error;
    await restoreSession();
    return send<T>(path, options, decode);
  }
}

function paginated<T>(
  path: string,
  page: number,
  signal?: AbortSignal,
  filters: Record<string, string | undefined> = {},
  size = 25,
) {
  const params = new URLSearchParams({
    page: String(page),
    page_size: String(size),
  });
  for (const [name, value] of Object.entries(filters))
    if (value) params.set(name, value);
  return authenticated<Page<T>>(`${path}?${params}`, { signal });
}

async function allPaginated<T>(
  path: string,
  signal?: AbortSignal,
  filters?: Record<string, string | undefined>,
) {
  const items: T[] = [];
  for (let page = 1; ; page++) {
    const result = await paginated<T>(path, page, signal, filters, 100);
    items.push(...result.items);
    if (result.items.length < result.page_size) return items;
  }
}

function uploadAccounts(file: File, dryRun: boolean) {
  const body = new FormData();
  body.append("file", file);
  return authenticated<ImportReport>(
    dryRun ? "/accounts/import?dry_run=true" : "/accounts/import",
    { method: "POST", body },
  );
}

function openingBalanceUpload(file: File, date: string) {
  const body = new FormData();
  body.append("file", file);
  body.append("opening_date", date);
  return body;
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
  settings: (body: Partial<Settings & PostingSettings>) =>
    authenticated<Company>("/company", { method: "PATCH", body }),
  setupStatus: (signal?: AbortSignal) =>
    authenticated<SetupStatus>("/company/setup-status", { signal }),
  accounts: (page: number, signal?: AbortSignal) =>
    paginated<Account>("/accounts", page, signal),
  account: (id: string, signal?: AbortSignal) =>
    authenticated<Account>(`/accounts/${encodeURIComponent(id)}`, { signal }),
  accountTree: (page: number, signal?: AbortSignal) =>
    paginated<AccountNode>("/accounts", page, signal, { tree: "true" }),
  allAccounts: (signal?: AbortSignal) =>
    allPaginated<Account>("/accounts", signal),
  createAccount: (body: AccountInput) =>
    authenticated<Account>("/accounts", { method: "POST", body }),
  updateAccount: (id: string, body: AccountInput) =>
    authenticated<Account>(`/accounts/${id}`, { method: "PATCH", body }),
  changeAccountActivity: (id: string, active: boolean) =>
    authenticated<Account>(
      `/accounts/${id}/${active ? "reactivate" : "deactivate"}`,
      { method: "POST" },
    ),
  deleteAccount: (id: string) =>
    authenticated<void>(`/accounts/${id}`, { method: "DELETE" }),
  templates: (signal?: AbortSignal) =>
    authenticated<Template[]>("/account-templates", { signal }),
  applyTemplate: (key: string) =>
    authenticated<ImportReport>("/accounts/apply-template", {
      method: "POST",
      body: { template_key: key },
    }),
  importPreview: (file: File) => uploadAccounts(file, true),
  importAccounts: (file: File) => uploadAccounts(file, false),
  exportAccounts: () =>
    authenticated("/accounts/export", { accept: "text/csv" }, (response) =>
      response.blob(),
    ),
  fiscalYears: (page: number, signal?: AbortSignal) =>
    paginated<FiscalYear>("/fiscal-years", page, signal),
  fiscalYear: (id: string, signal?: AbortSignal) =>
    authenticated<FiscalYearDetail>(`/fiscal-years/${id}`, { signal }),
  createFiscalYear: (body: NewFiscalYear) =>
    authenticated<FiscalYearDetail>("/fiscal-years", { method: "POST", body }),
  changeFiscalYear: (
    id: string,
    action: FiscalTransition,
    body?: { reason: string },
  ) =>
    authenticated<FiscalYearDetail>(`/fiscal-years/${id}/${action}`, {
      method: "POST",
      body,
    }),
  changeFiscalPeriod: (
    id: string,
    action: FiscalTransition,
    body?: { reason: string },
  ) =>
    authenticated<FiscalPeriod>(`/fiscal-periods/${id}/${action}`, {
      method: "POST",
      body,
    }),
  accountLedger: (
    id: string,
    page: number,
    dates: ReportDates,
    signal?: AbortSignal,
  ) =>
    authenticated<Page<LedgerLine> & LedgerBalances>(
      `/accounts/${encodeURIComponent(id)}/ledger?${new URLSearchParams({ ...dates, page: String(page) })}`,
      { signal },
    ),
  trialBalance: (dates: ReportDates, rollup: boolean, signal?: AbortSignal) =>
    authenticated<TrialBalance>(
      `/reports/trial-balance?${new URLSearchParams({ ...dates, rollup: String(rollup) })}`,
      { signal },
    ),
  async openingBalance(signal?: AbortSignal) {
    try {
      return await authenticated<JournalEntryDetail>("/opening-balances", {
        signal,
      });
    } catch (error) {
      if (
        error instanceof ApiError &&
        error.status === 404 &&
        error.code === "not_found"
      )
        return null;
      throw error;
    }
  },
  previewOpeningBalance: (file: File, date: string) =>
    authenticated<OpeningBalancePreview>(
      "/opening-balances/import?dry_run=true",
      { method: "POST", body: openingBalanceUpload(file, date) },
    ),
  importOpeningBalance: (file: File, date: string) =>
    authenticated<JournalEntryDetail>("/opening-balances/import", {
      method: "POST",
      body: openingBalanceUpload(file, date),
    }),
  createOpeningBalance: (body: {
    opening_date: string;
    description?: string;
    lines: {
      account_id: string;
      debit: string | null;
      credit: string | null;
      memo?: string;
    }[];
  }) =>
    authenticated<JournalEntryDetail>("/opening-balances", {
      method: "POST",
      body,
    }),
  journalEntries: (
    page: number,
    signal?: AbortSignal,
    filters?: JournalFilters,
  ) => paginated<JournalEntry>("/journal-entries", page, signal, filters),
  journalEntry: (id: string, signal?: AbortSignal) =>
    authenticated<JournalEntryDetail>(`/journal-entries/${id}`, { signal }),
  createJournalEntry: (
    body: JournalDraftInput & { save_as_draft: boolean; batch_id?: string },
  ) =>
    authenticated<JournalEntryDetail>("/journal-entries", {
      method: "POST",
      body,
    }),
  replaceJournalDraft: (
    id: string,
    body: JournalDraftInput & { version: number },
  ) =>
    authenticated<JournalEntryDetail>(`/journal-entries/${id}`, {
      method: "PUT",
      body,
    }),
  deleteJournalDraft: (id: string) =>
    authenticated<void>(`/journal-entries/${id}`, { method: "DELETE" }),
  postJournalEntry: (id: string) =>
    authenticated<JournalEntryDetail>(`/journal-entries/${id}/post`, {
      method: "POST",
    }),
  copyJournalEntry: (id: string) =>
    authenticated<JournalEntryDetail>(`/journal-entries/${id}/copy`, {
      method: "POST",
    }),
  reverseJournalEntry: (
    id: string,
    body: { reason: string; reversal_date?: string },
  ) =>
    authenticated<JournalEntryDetail>(`/journal-entries/${id}/reverse`, {
      method: "POST",
      body,
    }),
  journalBatches: (
    page: number,
    signal?: AbortSignal,
    status?: JournalBatch["status"],
  ) => paginated<JournalBatch>("/journal-batches", page, signal, { status }),
  openJournalBatches: (signal?: AbortSignal) =>
    allPaginated<JournalBatch>("/journal-batches", signal, { status: "open" }),
  journalBatch: (id: string, signal?: AbortSignal) =>
    authenticated<JournalBatchDetail>(`/journal-batches/${id}`, { signal }),
  createJournalBatch: (body: NewJournalBatch) =>
    authenticated<JournalBatch>("/journal-batches", { method: "POST", body }),
  setJournalBatchControl: (
    id: string,
    body: { version: number; control_total: string | null },
  ) =>
    authenticated<JournalBatch>(`/journal-batches/${id}`, {
      method: "PATCH",
      body,
    }),
  deleteJournalBatch: (id: string) =>
    authenticated<void>(`/journal-batches/${id}`, { method: "DELETE" }),
  async unassignedJournalDrafts(signal?: AbortSignal) {
    const drafts = await allPaginated<JournalEntry>(
      "/journal-entries",
      signal,
      { status: "draft" },
    );
    return drafts.filter((entry) => !entry.batch_id);
  },
  async unassignedBatchDrafts(signal?: AbortSignal) {
    const [
      entries,
      invoices,
      receipts,
      creditNotes,
      bills,
      vendorPayments,
      debitNotes,
      refunds,
      bankTransactions,
      openBatches,
    ] = await Promise.all([
      allPaginated<JournalEntry>("/journal-entries", signal, {
        status: "draft",
      }),
      allPaginated<SalesInvoice>("/sales-invoices", signal, {
        status: "draft",
      }),
      allPaginated<Receipt>("/receipts", signal, { status: "draft" }),
      allPaginated<CreditNote>("/credit-notes", signal, { status: "draft" }),
      allPaginated<PurchaseBill>("/purchase-bills", signal, {
        status: "draft",
      }),
      allPaginated<VendorPayment>("/vendor-payments", signal, {
        status: "draft",
      }),
      allPaginated<DebitNote>("/debit-notes", signal, { status: "draft" }),
      allPaginated<Refund>("/refunds", signal, { status: "draft" }),
      allPaginated<BankTransaction>("/bank-transactions", signal, {
        status: "draft",
      }),
      allPaginated<JournalBatch>("/journal-batches", signal, {
        status: "open",
      }),
    ]);

    const assignedIds = new Set<string>();
    if (
      openBatches.length > 0 &&
      (invoices.length > 0 ||
        receipts.length > 0 ||
        creditNotes.length > 0 ||
        bills.length > 0 ||
        vendorPayments.length > 0 ||
        debitNotes.length > 0 ||
        refunds.length > 0 ||
        bankTransactions.length > 0)
    ) {
      const details = await Promise.all(
        openBatches.map((batch) => api.journalBatch(batch.id, signal)),
      );
      for (const detail of details) {
        for (const item of detail.items ?? []) {
          assignedIds.add(item.item_id);
        }
      }
    }

    return [
      ...entries
        .filter((entry) => !entry.batch_id)
        .map((entry) => ({
          key: `journal_entry:${entry.id}`,
          item_type: "journal_entry" as const,
          id: entry.id,
          kind: "Journal entry",
          summary: entry.description || "Draft",
          date: entry.entry_date,
          amount: entry.total_debit,
        })),
      ...invoices
        .filter((inv) => !assignedIds.has(inv.id))
        .map((inv) => ({
          key: `sales_invoice:${inv.id}`,
          item_type: "sales_invoice" as const,
          id: inv.id,
          kind: "Sales invoice",
          summary: inv.reference || "Draft",
          date: inv.invoice_date,
          amount: inv.total,
        })),
      ...receipts
        .filter((r) => !assignedIds.has(r.id))
        .map((r) => ({
          key: `receipt:${r.id}`,
          item_type: "receipt" as const,
          id: r.id,
          kind: "Receipt",
          summary: r.reference || "Draft",
          date: r.receipt_date,
          amount: r.amount_received,
        })),
      ...creditNotes
        .filter((cn) => !assignedIds.has(cn.id))
        .map((cn) => ({
          key: `credit_note:${cn.id}`,
          item_type: "credit_note" as const,
          id: cn.id,
          kind: "Credit note",
          summary: cn.reason || "Draft",
          date: cn.credit_note_date,
          amount: cn.total,
        })),
      ...bills
        .filter((b) => !assignedIds.has(b.id))
        .map((b) => ({
          key: `purchase_bill:${b.id}`,
          item_type: "purchase_bill" as const,
          id: b.id,
          kind: "Purchase bill",
          summary: b.vendor_invoice_number || "Draft",
          date: b.bill_date,
          amount: b.total,
        })),
      ...vendorPayments
        .filter((p) => !assignedIds.has(p.id))
        .map((p) => ({
          key: `vendor_payment:${p.id}`,
          item_type: "vendor_payment" as const,
          id: p.id,
          kind: "Vendor payment",
          summary: p.reference || "Draft",
          date: p.payment_date,
          amount: p.total_settled,
        })),
      ...debitNotes
        .filter((dn) => !assignedIds.has(dn.id))
        .map((dn) => ({
          key: `debit_note:${dn.id}`,
          item_type: "debit_note" as const,
          id: dn.id,
          kind: "Debit note",
          summary: dn.reason || "Draft",
          date: dn.debit_note_date,
          amount: dn.total,
        })),
      ...refunds
        .filter((rf) => !assignedIds.has(rf.id))
        .map((rf) => ({
          key: `refund:${rf.id}`,
          item_type: "refund" as const,
          id: rf.id,
          kind: "Refund",
          summary: rf.reference || `${rf.direction} refund`,
          date: rf.refund_date,
          amount: rf.amount,
        })),
      ...bankTransactions
        .filter((bt) => !bt.batch_id && !assignedIds.has(bt.id))
        .map((bt) => ({
          key: `bank_transaction:${bt.id}`,
          item_type: "bank_transaction" as const,
          id: bt.id,
          kind: "Bank transaction",
          summary: bt.description || bt.reference || bt.kind,
          date: bt.txn_date,
          amount: bt.amount,
        })),
    ];
  },
  addJournalBatchEntry: (id: string, entryId: string) =>
    authenticated<void>(`/journal-batches/${id}/entries`, {
      method: "POST",
      body: { entry_ids: [entryId] },
    }),
  removeJournalBatchEntry: (id: string, entryId: string) =>
    authenticated<void>(`/journal-batches/${id}/entries/${entryId}`, {
      method: "DELETE",
    }),
  postJournalBatch: (id: string) =>
    authenticated<JournalBatchDetail>(`/journal-batches/${id}/post`, {
      method: "POST",
    }),
  addJournalBatchItem: (
    id: string,
    itemType:
      | "sales_invoice"
      | "receipt"
      | "credit_note"
      | "purchase_bill"
      | "vendor_payment"
      | "debit_note"
      | "refund"
      | "bank_transaction",
    itemId: string,
  ) =>
    authenticated<void>(`/journal-batches/${id}/items`, {
      method: "POST",
      body: { item_type: itemType, item_id: itemId },
    }),
  removeJournalBatchItem: (
    id: string,
    itemType:
      | "sales_invoice"
      | "receipt"
      | "credit_note"
      | "purchase_bill"
      | "vendor_payment"
      | "debit_note"
      | "refund"
      | "bank_transaction",
    itemId: string,
  ) =>
    authenticated<void>(
      `/journal-batches/${id}/items/${itemType}/${encodeURIComponent(itemId)}`,
      { method: "DELETE" },
    ),
  taxRates: (page: number, signal?: AbortSignal) =>
    paginated<TaxRate>("/tax-rates", page, signal),
  allTaxRates: (signal?: AbortSignal) =>
    allPaginated<TaxRate>("/tax-rates", signal),
  createTaxRate: (body: NewTaxRate) =>
    authenticated<TaxRate>("/tax-rates", { method: "POST", body }),
  createDefaultTaxRates: () =>
    authenticated<TaxRate[]>("/tax-rates/defaults", { method: "POST" }),
  updateTaxRate: (id: string, body: TaxRatePatch) =>
    authenticated<TaxRate>(`/tax-rates/${id}`, { method: "PATCH", body }),
  deactivateTaxRate: (id: string) =>
    authenticated<TaxRate>(`/tax-rates/${id}/deactivate`, { method: "POST" }),
  accountMappings: (signal?: AbortSignal) =>
    authenticated<AccountMappingsList>("/account-mappings", { signal }),
  putAccountMapping: (key: string, accountId: string) =>
    authenticated<AccountMapping>(
      `/account-mappings/${encodeURIComponent(key)}`,
      {
        method: "PUT",
        body: { account_id: accountId },
      },
    ),
  customers: (page: number, signal?: AbortSignal, filters?: CustomerFilters) =>
    paginated<Customer>("/customers", page, signal, filters),
  allCustomers: (signal?: AbortSignal) =>
    allPaginated<Customer>("/customers", signal),
  customer: (id: string, signal?: AbortSignal) =>
    authenticated<Customer>(`/customers/${encodeURIComponent(id)}`, { signal }),
  customerBalance: (id: string, signal?: AbortSignal) =>
    authenticated<CustomerBalance>(
      `/customers/${encodeURIComponent(id)}/balance`,
      { signal },
    ),
  customerStatement: (id: string, dates: ReportDates, signal?: AbortSignal) =>
    authenticated<CustomerStatement>(
      `/customers/${encodeURIComponent(id)}/statement?${new URLSearchParams(dates)}`,
      { signal },
    ),
  createCustomer: (body: CustomerInput) =>
    authenticated<Customer>("/customers", { method: "POST", body }),
  updateCustomer: (id: string, body: CustomerPatch) =>
    authenticated<Customer>(`/customers/${encodeURIComponent(id)}`, {
      method: "PATCH",
      body,
    }),
  changeCustomerActivity: (id: string, active: boolean) =>
    authenticated<Customer>(
      `/customers/${encodeURIComponent(id)}/${active ? "reactivate" : "deactivate"}`,
      { method: "POST" },
    ),
  vendors: (page: number, signal?: AbortSignal, filters?: VendorFilters) =>
    paginated<Vendor>("/vendors", page, signal, filters),
  allVendors: (signal?: AbortSignal) =>
    allPaginated<Vendor>("/vendors", signal),
  vendor: (id: string, signal?: AbortSignal) =>
    authenticated<Vendor>(`/vendors/${encodeURIComponent(id)}`, { signal }),
  vendorBalance: (id: string, signal?: AbortSignal) =>
    authenticated<VendorBalance>(`/vendors/${encodeURIComponent(id)}/balance`, {
      signal,
    }),
  vendorStatement: (id: string, dates: ReportDates, signal?: AbortSignal) =>
    authenticated<VendorStatement>(
      `/vendors/${encodeURIComponent(id)}/statement?${new URLSearchParams(dates)}`,
      { signal },
    ),
  vendorStatementPDF: (id: string, dates: { from?: string; to?: string }) => {
    const query = new URLSearchParams();
    if (dates.from) query.set("from", dates.from);
    if (dates.to) query.set("to", dates.to);
    const qs = query.toString();
    return authenticated(
      `/vendors/${encodeURIComponent(id)}/statement/pdf${qs ? `?${qs}` : ""}`,
      { accept: "application/pdf" },
      (response) => response.blob(),
    );
  },
  createVendor: (body: VendorInput) =>
    authenticated<Vendor>("/vendors", { method: "POST", body }),
  updateVendor: (id: string, body: VendorPatch) =>
    authenticated<Vendor>(`/vendors/${encodeURIComponent(id)}`, {
      method: "PATCH",
      body,
    }),
  changeVendorActivity: (id: string, active: boolean) =>
    authenticated<Vendor>(
      `/vendors/${encodeURIComponent(id)}/${active ? "reactivate" : "deactivate"}`,
      { method: "POST" },
    ),
  purchaseBills: (page: number, signal?: AbortSignal, filters?: BillFilters) =>
    paginated<PurchaseBill>("/purchase-bills", page, signal, filters),
  allPurchaseBills: (signal?: AbortSignal, filters?: BillFilters) =>
    allPaginated<PurchaseBill>("/purchase-bills", signal, filters),
  purchaseBill: (id: string, signal?: AbortSignal) =>
    authenticated<PurchaseBillDetail>(
      `/purchase-bills/${encodeURIComponent(id)}`,
      { signal },
    ),
  createPurchaseBill: (body: NewPurchaseBill) =>
    authenticated<PurchaseBillDetail>("/purchase-bills", {
      method: "POST",
      body,
    }),
  replacePurchaseBill: (
    id: string,
    body: NewPurchaseBill & { version: number },
  ) =>
    authenticated<PurchaseBillDetail>(
      `/purchase-bills/${encodeURIComponent(id)}`,
      { method: "PUT", body },
    ),
  deletePurchaseBill: (id: string) =>
    authenticated<void>(`/purchase-bills/${encodeURIComponent(id)}`, {
      method: "DELETE",
    }),
  postPurchaseBill: (id: string) =>
    authenticated<PurchaseBillDetail>(
      `/purchase-bills/${encodeURIComponent(id)}/post`,
      { method: "POST" },
    ),
  voidPurchaseBill: (
    id: string,
    body: { reason: string; void_date?: string },
  ) =>
    authenticated<PurchaseBillDetail>(
      `/purchase-bills/${encodeURIComponent(id)}/void`,
      { method: "POST", body },
    ),
  vendorPayments: (
    page: number,
    signal?: AbortSignal,
    filters?: PayableListFilters,
  ) => paginated<VendorPayment>("/vendor-payments", page, signal, filters),
  allVendorPayments: (signal?: AbortSignal, filters?: PayableListFilters) =>
    allPaginated<VendorPayment>("/vendor-payments", signal, filters),
  vendorPayment: (id: string, signal?: AbortSignal) =>
    authenticated<VendorPaymentDetail>(
      `/vendor-payments/${encodeURIComponent(id)}`,
      { signal },
    ),
  createVendorPayment: (body: NewVendorPayment) =>
    authenticated<VendorPaymentDetail>("/vendor-payments", {
      method: "POST",
      body,
    }),
  updateVendorPayment: (
    id: string,
    body: NewVendorPayment & { version: number },
  ) =>
    authenticated<VendorPaymentDetail>(
      `/vendor-payments/${encodeURIComponent(id)}`,
      { method: "PUT", body },
    ),
  deleteVendorPayment: (id: string) =>
    authenticated<void>(`/vendor-payments/${encodeURIComponent(id)}`, {
      method: "DELETE",
    }),
  postVendorPayment: (id: string) =>
    authenticated<VendorPaymentDetail>(
      `/vendor-payments/${encodeURIComponent(id)}/post`,
      { method: "POST" },
    ),
  voidVendorPayment: (
    id: string,
    body: { reason: string; void_date?: string },
  ) =>
    authenticated<VendorPaymentDetail>(
      `/vendor-payments/${encodeURIComponent(id)}/void`,
      { method: "POST", body },
    ),
  allocateVendorPayment: (id: string, allocation: ProposedBillAllocation) =>
    authenticated<VendorPaymentDetail>(
      `/vendor-payments/${encodeURIComponent(id)}/allocations`,
      { method: "POST", body: allocation },
    ),
  reversePayableAllocation: (id: string) =>
    authenticated<PayableAllocation>(
      `/payable-allocations/${encodeURIComponent(id)}`,
      { method: "DELETE" },
    ),
  vendorPaymentPDF: (id: string) =>
    authenticated(
      `/vendor-payments/${encodeURIComponent(id)}/pdf`,
      { accept: "application/pdf" },
      (response) => response.blob(),
    ),
  debitNotes: (
    page: number,
    signal?: AbortSignal,
    filters?: PayableListFilters,
  ) => paginated<DebitNote>("/debit-notes", page, signal, filters),
  allDebitNotes: (signal?: AbortSignal, filters?: PayableListFilters) =>
    allPaginated<DebitNote>("/debit-notes", signal, filters),
  debitNote: (id: string, signal?: AbortSignal) =>
    authenticated<DebitNoteDetail>(`/debit-notes/${encodeURIComponent(id)}`, {
      signal,
    }),
  createDebitNote: (body: NewDebitNote) =>
    authenticated<DebitNoteDetail>("/debit-notes", {
      method: "POST",
      body,
    }),
  updateDebitNote: (id: string, body: NewDebitNote & { version: number }) =>
    authenticated<DebitNoteDetail>(`/debit-notes/${encodeURIComponent(id)}`, {
      method: "PUT",
      body,
    }),
  deleteDebitNote: (id: string) =>
    authenticated<void>(`/debit-notes/${encodeURIComponent(id)}`, {
      method: "DELETE",
    }),
  postDebitNote: (id: string) =>
    authenticated<DebitNoteDetail>(
      `/debit-notes/${encodeURIComponent(id)}/post`,
      { method: "POST" },
    ),
  voidDebitNote: (id: string, body: { reason: string; void_date?: string }) =>
    authenticated<DebitNoteDetail>(
      `/debit-notes/${encodeURIComponent(id)}/void`,
      { method: "POST", body },
    ),
  allocateDebitNote: (id: string, allocation: ProposedBillAllocation) =>
    authenticated<DebitNoteDetail>(
      `/debit-notes/${encodeURIComponent(id)}/allocations`,
      { method: "POST", body: allocation },
    ),
  debitNotePDF: (id: string) =>
    authenticated(
      `/debit-notes/${encodeURIComponent(id)}/pdf`,
      { accept: "application/pdf" },
      (response) => response.blob(),
    ),
  refunds: (page: number, signal?: AbortSignal, filters?: RefundFilters) =>
    paginated<Refund>("/refunds", page, signal, filters),
  refund: (id: string, signal?: AbortSignal) =>
    authenticated<Refund>(`/refunds/${encodeURIComponent(id)}`, { signal }),
  createRefund: (body: NewRefund) =>
    authenticated<Refund>("/refunds", { method: "POST", body }),
  updateRefund: (id: string, body: NewRefund & { version: number }) =>
    authenticated<Refund>(`/refunds/${encodeURIComponent(id)}`, {
      method: "PUT",
      body,
    }),
  deleteRefund: (id: string) =>
    authenticated<void>(`/refunds/${encodeURIComponent(id)}`, {
      method: "DELETE",
    }),
  postRefund: (id: string) =>
    authenticated<Refund>(`/refunds/${encodeURIComponent(id)}/post`, {
      method: "POST",
    }),
  voidRefund: (id: string, body: { reason: string; void_date?: string }) =>
    authenticated<Refund>(`/refunds/${encodeURIComponent(id)}/void`, {
      method: "POST",
      body,
    }),
  allReceipts: (signal?: AbortSignal, filters?: DocumentListFilters) =>
    allPaginated<Receipt>("/receipts", signal, filters),
  allCreditNotes: (signal?: AbortSignal, filters?: DocumentListFilters) =>
    allPaginated<CreditNote>("/credit-notes", signal, filters),
  previewVendorOpeningBalances: (openingDate: string, file: File) => {
    const body = new FormData();
    body.set("opening_date", openingDate);
    body.set("file", file);
    return authenticated<VendorOpeningPreview>(
      "/vendors/opening-balances/import?dry_run=true",
      { method: "POST", body },
    );
  },
  importVendorOpeningBalances: (openingDate: string, file: File) => {
    const body = new FormData();
    body.set("opening_date", openingDate);
    body.set("file", file);
    return authenticated<VendorOpeningImportResult>(
      "/vendors/opening-balances/import",
      { method: "POST", body },
    );
  },
  vendorOpeningBalancesCheck: (signal?: AbortSignal) =>
    authenticated<VendorOpeningCheck>("/vendors/opening-balances/check", {
      signal,
    }),
  payablesAging: (
    params: { as_of?: string; vendor_id?: string; basis?: string },
    signal?: AbortSignal,
  ) => {
    const query = new URLSearchParams();
    if (params.as_of) query.set("as_of", params.as_of);
    if (params.vendor_id) query.set("vendor_id", params.vendor_id);
    if (params.basis) query.set("basis", params.basis);
    const qs = query.toString();
    return authenticated<PayablesAgingReport>(
      `/reports/payables-aging${qs ? `?${qs}` : ""}`,
      { signal },
    );
  },
  payablesReconciliation: (asOf?: string, signal?: AbortSignal) => {
    const qs = asOf ? `?as_of=${encodeURIComponent(asOf)}` : "";
    return authenticated<PayablesReconciliationReport>(
      `/reports/payables-reconciliation${qs}`,
      { signal },
    );
  },
  salesInvoices: (
    page: number,
    signal?: AbortSignal,
    filters?: InvoiceFilters,
  ) => paginated<SalesInvoice>("/sales-invoices", page, signal, filters),
  salesInvoice: (id: string, signal?: AbortSignal) =>
    authenticated<SalesInvoiceDetail>(
      `/sales-invoices/${encodeURIComponent(id)}`,
      { signal },
    ),
  createSalesInvoice: (body: NewSalesInvoice) =>
    authenticated<SalesInvoiceDetail>("/sales-invoices", {
      method: "POST",
      body,
    }),
  replaceSalesInvoice: (
    id: string,
    body: NewSalesInvoice & { version: number },
  ) =>
    authenticated<SalesInvoiceDetail>(
      `/sales-invoices/${encodeURIComponent(id)}`,
      { method: "PUT", body },
    ),
  deleteSalesInvoice: (id: string) =>
    authenticated<void>(`/sales-invoices/${encodeURIComponent(id)}`, {
      method: "DELETE",
    }),
  postSalesInvoice: (id: string) =>
    authenticated<SalesInvoiceDetail>(
      `/sales-invoices/${encodeURIComponent(id)}/post`,
      { method: "POST" },
    ),
  voidSalesInvoice: (
    id: string,
    body: { reason: string; void_date?: string },
  ) =>
    authenticated<SalesInvoiceDetail>(
      `/sales-invoices/${encodeURIComponent(id)}/void`,
      { method: "POST", body },
    ),
  salesInvoicePDF: (id: string) =>
    authenticated(
      `/sales-invoices/${encodeURIComponent(id)}/pdf`,
      { accept: "application/pdf" },
      (response) => response.blob(),
    ),
  receipts: (
    page: number,
    signal?: AbortSignal,
    filters?: DocumentListFilters,
  ) => paginated<Receipt>("/receipts", page, signal, filters),
  receipt: (id: string, signal?: AbortSignal) =>
    authenticated<ReceiptDetail>(`/receipts/${encodeURIComponent(id)}`, {
      signal,
    }),
  createReceipt: (body: NewReceipt) =>
    authenticated<ReceiptDetail>("/receipts", { method: "POST", body }),
  updateReceipt: (id: string, body: NewReceipt & { version: number }) =>
    authenticated<ReceiptDetail>(`/receipts/${encodeURIComponent(id)}`, {
      method: "PUT",
      body,
    }),
  deleteReceipt: (id: string) =>
    authenticated<void>(`/receipts/${encodeURIComponent(id)}`, {
      method: "DELETE",
    }),
  postReceipt: (id: string) =>
    authenticated<ReceiptDetail>(`/receipts/${encodeURIComponent(id)}/post`, {
      method: "POST",
    }),
  voidReceipt: (id: string, body: { reason: string; void_date?: string }) =>
    authenticated<ReceiptDetail>(`/receipts/${encodeURIComponent(id)}/void`, {
      method: "POST",
      body,
    }),
  allocateReceipt: (id: string, allocation: ProposedAllocation) =>
    authenticated<ReceiptDetail>(
      `/receipts/${encodeURIComponent(id)}/allocations`,
      { method: "POST", body: allocation },
    ),
  reverseAllocation: (id: string) =>
    authenticated<Allocation>(`/allocations/${encodeURIComponent(id)}`, {
      method: "DELETE",
    }),
  receiptPDF: (id: string) =>
    authenticated(
      `/receipts/${encodeURIComponent(id)}/pdf`,
      { accept: "application/pdf" },
      (response) => response.blob(),
    ),
  creditNotes: (
    page: number,
    signal?: AbortSignal,
    filters?: DocumentListFilters,
  ) => paginated<CreditNote>("/credit-notes", page, signal, filters),
  creditNote: (id: string, signal?: AbortSignal) =>
    authenticated<CreditNoteDetail>(`/credit-notes/${encodeURIComponent(id)}`, {
      signal,
    }),
  createCreditNote: (body: NewCreditNote) =>
    authenticated<CreditNoteDetail>("/credit-notes", {
      method: "POST",
      body,
    }),
  updateCreditNote: (id: string, body: NewCreditNote & { version: number }) =>
    authenticated<CreditNoteDetail>(`/credit-notes/${encodeURIComponent(id)}`, {
      method: "PUT",
      body,
    }),
  deleteCreditNote: (id: string) =>
    authenticated<void>(`/credit-notes/${encodeURIComponent(id)}`, {
      method: "DELETE",
    }),
  postCreditNote: (id: string) =>
    authenticated<CreditNoteDetail>(
      `/credit-notes/${encodeURIComponent(id)}/post`,
      { method: "POST" },
    ),
  voidCreditNote: (id: string, body: { reason: string; void_date?: string }) =>
    authenticated<CreditNoteDetail>(
      `/credit-notes/${encodeURIComponent(id)}/void`,
      { method: "POST", body },
    ),
  allocateCreditNote: (id: string, allocation: ProposedAllocation) =>
    authenticated<CreditNoteDetail>(
      `/credit-notes/${encodeURIComponent(id)}/allocations`,
      { method: "POST", body: allocation },
    ),
  creditNotePDF: (id: string) =>
    authenticated(
      `/credit-notes/${encodeURIComponent(id)}/pdf`,
      { accept: "application/pdf" },
      (response) => response.blob(),
    ),
  customerStatementPDF: (id: string, dates: { from?: string; to?: string }) => {
    const query = new URLSearchParams();
    if (dates.from) query.set("from", dates.from);
    if (dates.to) query.set("to", dates.to);
    const qs = query.toString();
    return authenticated(
      `/customers/${encodeURIComponent(id)}/statement/pdf${qs ? `?${qs}` : ""}`,
      { accept: "application/pdf" },
      (response) => response.blob(),
    );
  },
  previewCustomerOpeningBalances: (openingDate: string, file: File) => {
    const body = new FormData();
    body.set("opening_date", openingDate);
    body.set("file", file);
    return authenticated<CustomerOpeningPreview>(
      "/customers/opening-balances/import?dry_run=true",
      { method: "POST", body },
    );
  },
  importCustomerOpeningBalances: (openingDate: string, file: File) => {
    const body = new FormData();
    body.set("opening_date", openingDate);
    body.set("file", file);
    return authenticated<CustomerOpeningImportResult>(
      "/customers/opening-balances/import",
      { method: "POST", body },
    );
  },
  customerOpeningBalancesCheck: (signal?: AbortSignal) =>
    authenticated<CustomerOpeningCheck>("/customers/opening-balances/check", {
      signal,
    }),
  receivablesAging: (
    params: { as_of?: string; customer_id?: string; basis?: string },
    signal?: AbortSignal,
  ) => {
    const query = new URLSearchParams();
    if (params.as_of) query.set("as_of", params.as_of);
    if (params.customer_id) query.set("customer_id", params.customer_id);
    if (params.basis) query.set("basis", params.basis);
    const qs = query.toString();
    return authenticated<ReceivablesAgingReport>(
      `/reports/receivables-aging${qs ? `?${qs}` : ""}`,
      { signal },
    );
  },
  receivablesReconciliation: (asOf?: string, signal?: AbortSignal) => {
    const qs = asOf ? `?as_of=${encodeURIComponent(asOf)}` : "";
    return authenticated<ReceivablesReconciliationReport>(
      `/reports/receivables-reconciliation${qs}`,
      { signal },
    );
  },
  bankAccounts: (
    page: number,
    signal?: AbortSignal,
    filters?: BankAccountFilters,
  ) => paginated<BankAccount>("/bank-accounts", page, signal, filters),
  allBankAccounts: (signal?: AbortSignal) =>
    allPaginated<BankAccount>("/bank-accounts", signal),
  bankAccount: (id: string, signal?: AbortSignal) =>
    authenticated<BankAccount>(`/bank-accounts/${encodeURIComponent(id)}`, {
      signal,
    }),
  bankAccountBalance: (id: string, asOf?: string, signal?: AbortSignal) => {
    const qs = asOf ? `?as_of=${encodeURIComponent(asOf)}` : "";
    return authenticated<BankAccountBalance>(
      `/bank-accounts/${encodeURIComponent(id)}/balance${qs}`,
      { signal },
    );
  },
  createBankAccount: (body: NewBankAccount) =>
    authenticated<BankAccount>("/bank-accounts", { method: "POST", body }),
  updateBankAccount: (id: string, body: UpdateBankAccountInput) =>
    authenticated<BankAccount>(`/bank-accounts/${encodeURIComponent(id)}`, {
      method: "PATCH",
      body,
    }),
  changeBankAccountActive: (id: string, active: boolean) =>
    authenticated<BankAccount>(
      `/bank-accounts/${encodeURIComponent(id)}/${active ? "reactivate" : "deactivate"}`,
      { method: "POST" },
    ),
  bankTransactions: (
    page: number,
    signal?: AbortSignal,
    filters?: BankTxnFilters,
  ) => paginated<BankTransaction>("/bank-transactions", page, signal, filters),
  bankTransaction: (id: string, signal?: AbortSignal) =>
    authenticated<BankTransaction>(
      `/bank-transactions/${encodeURIComponent(id)}`,
      { signal },
    ),
  createBankTransaction: (body: NewBankTransaction) =>
    authenticated<BankTransaction>("/bank-transactions", {
      method: "POST",
      body,
    }),
  updateBankTransaction: (id: string, body: UpdateBankTransactionInput) =>
    authenticated<BankTransaction>(
      `/bank-transactions/${encodeURIComponent(id)}`,
      { method: "PUT", body },
    ),
  deleteBankTransaction: (id: string) =>
    authenticated<void>(`/bank-transactions/${encodeURIComponent(id)}`, {
      method: "DELETE",
    }),
  postBankTransaction: (id: string) =>
    authenticated<BankTransaction>(
      `/bank-transactions/${encodeURIComponent(id)}/post`,
      { method: "POST" },
    ),
  voidBankTransaction: (
    id: string,
    body: { reason: string; void_date?: string },
  ) =>
    authenticated<BankTransaction>(
      `/bank-transactions/${encodeURIComponent(id)}/void`,
      { method: "POST", body },
    ),
  bankTransactionPdf: (id: string) =>
    authenticated(
      `/bank-transactions/${encodeURIComponent(id)}/pdf`,
      { accept: "application/pdf" },
      (response) => response.blob(),
    ),
  bankAccountReconciliations: (bankAccountId: string, signal?: AbortSignal) =>
    allPaginated<Reconciliation>(
      `/bank-accounts/${encodeURIComponent(bankAccountId)}/reconciliations`,
      signal,
    ),
  bankAccountReconciliationsPage: (
    bankAccountId: string,
    page: number,
    signal?: AbortSignal,
  ) =>
    paginated<Reconciliation>(
      `/bank-accounts/${encodeURIComponent(bankAccountId)}/reconciliations`,
      page,
      signal,
    ),
  saveImportProfile: (bankAccountId: string, mapping: StatementMapping) =>
    authenticated<StatementMapping>(
      `/bank-accounts/${encodeURIComponent(bankAccountId)}/import-profile`,
      { method: "PUT", body: mapping },
    ),
  importBankStatement: (
    bankAccountId: string,
    file: File,
    mapping: StatementMapping,
    options: {
      dryRun: boolean;
      openingBalance?: string;
      closingBalance?: string;
    },
  ) => {
    const body = new FormData();
    body.set("file", file);
    body.set("mapping", JSON.stringify(mapping));
    body.set("dry_run", String(options.dryRun));
    if (options.openingBalance?.trim()) {
      body.set("opening_balance", options.openingBalance.trim());
    }
    if (options.closingBalance?.trim()) {
      body.set("closing_balance", options.closingBalance.trim());
    }
    return authenticated<StatementImportResult>(
      `/bank-accounts/${encodeURIComponent(bankAccountId)}/statements/import`,
      { method: "POST", body },
    );
  },
  bankStatements: (bankAccountId: string, page: number, signal?: AbortSignal) =>
    paginated<BankStatement>(
      `/bank-accounts/${encodeURIComponent(bankAccountId)}/statements`,
      page,
      signal,
    ),
  allBankStatements: (bankAccountId: string, signal?: AbortSignal) =>
    allPaginated<BankStatement>(
      `/bank-accounts/${encodeURIComponent(bankAccountId)}/statements`,
      signal,
    ),
  bankStatement: (
    statementId: string,
    page: number,
    signal?: AbortSignal,
    pageSize = 100,
  ) =>
    authenticated<BankStatementDetail>(
      `/bank-statements/${encodeURIComponent(statementId)}?page=${page}&page_size=${pageSize}`,
      { signal },
    ),
  updateStatementLineStatus: (
    lineId: string,
    status: "ignored" | "unmatched",
  ) =>
    authenticated<BankStatementLine>(
      `/bank-statement-lines/${encodeURIComponent(lineId)}`,
      { method: "PATCH", body: { status } },
    ),
  deleteBankStatement: (statementId: string) =>
    authenticated<void>(`/bank-statements/${encodeURIComponent(statementId)}`, {
      method: "DELETE",
    }),
  reconciliationSetup: (bankAccountId: string, signal?: AbortSignal) =>
    authenticated<ReconciliationSetup>(
      `/bank-accounts/${encodeURIComponent(bankAccountId)}/reconciliation-setup`,
      { signal },
    ),
  setReconciliationSetup: (
    bankAccountId: string,
    body: ReconciliationSetupInput,
  ) =>
    authenticated<ReconciliationSetup>(
      `/bank-accounts/${encodeURIComponent(bankAccountId)}/reconciliation-setup`,
      { method: "PUT", body },
    ),
  createOpeningItem: (bankAccountId: string, body: NewOpeningItem) =>
    authenticated<OpeningItem>(
      `/bank-accounts/${encodeURIComponent(bankAccountId)}/opening-items`,
      { method: "POST", body },
    ),
  deleteOpeningItem: (itemId: string) =>
    authenticated<void>(`/opening-items/${encodeURIComponent(itemId)}`, {
      method: "DELETE",
    }),
  activateReconciliationSetup: (bankAccountId: string) =>
    authenticated<ReconciliationSetup>(
      `/bank-accounts/${encodeURIComponent(bankAccountId)}/reconciliation-setup/activate`,
      { method: "POST" },
    ),
  createReconciliation: (bankAccountId: string, body: NewReconciliationInput) =>
    authenticated<ReconciliationDetail>(
      `/bank-accounts/${encodeURIComponent(bankAccountId)}/reconciliations`,
      { method: "POST", body },
    ),
  reconciliation: (id: string, signal?: AbortSignal) =>
    authenticated<ReconciliationDetail>(
      `/reconciliations/${encodeURIComponent(id)}`,
      { signal },
    ),
  updateReconciliation: (id: string, body: UpdateReconciliationInput) =>
    authenticated<ReconciliationDetail>(
      `/reconciliations/${encodeURIComponent(id)}`,
      { method: "PUT", body },
    ),
  updateReconciliationItems: (
    id: string,
    body: UpdateReconciliationItemsInput,
  ) =>
    authenticated<ReconciliationDetail>(
      `/reconciliations/${encodeURIComponent(id)}/items`,
      { method: "POST", body },
    ),
  completeReconciliation: (id: string) =>
    authenticated<ReconciliationDetail>(
      `/reconciliations/${encodeURIComponent(id)}/complete`,
      { method: "POST" },
    ),
  deleteReconciliation: (id: string) =>
    authenticated<void>(`/reconciliations/${encodeURIComponent(id)}`, {
      method: "DELETE",
    }),
  undoReconciliation: (id: string, reason: string) =>
    authenticated<ReconciliationDetail>(
      `/reconciliations/${encodeURIComponent(id)}/undo`,
      { method: "POST", body: { reason } },
    ),
  matchSuggestions: (id: string, signal?: AbortSignal) =>
    authenticated<MatchSuggestionsResponse>(
      `/reconciliations/${encodeURIComponent(id)}/suggestions`,
      { signal },
    ),
  acceptMatchSuggestions: (id: string, pairs: AcceptSuggestionPair[]) =>
    authenticated<ReconciliationDetail>(
      `/reconciliations/${encodeURIComponent(id)}/suggestions/accept`,
      { method: "POST", body: { pairs } },
    ),
  manualMatchStatementLine: (id: string, body: ManualMatchInput) =>
    authenticated<ReconciliationDetail>(
      `/reconciliations/${encodeURIComponent(id)}/match`,
      { method: "POST", body },
    ),
  createTransactionFromStatementLine: (
    lineId: string,
    body: CreateTransactionFromLineInput,
  ) =>
    authenticated<CreateTransactionFromLineResult>(
      `/bank-statement-lines/${encodeURIComponent(lineId)}/create-transaction`,
      { method: "POST", body },
    ),
  bankRegister: (
    bankAccountId: string,
    page: number,
    params: { from?: string; to?: string; status?: BankRegisterStatus },
    signal?: AbortSignal,
  ) => {
    const query = new URLSearchParams({
      page: String(page),
      page_size: "25",
    });
    if (params.from) query.set("from", params.from);
    if (params.to) query.set("to", params.to);
    if (params.status) query.set("status", params.status);
    return authenticated<BankRegisterReport>(
      `/bank-accounts/${encodeURIComponent(bankAccountId)}/register?${query}`,
      { signal },
    );
  },
  bankRegisterPdf: (
    bankAccountId: string,
    params: { from?: string; to?: string },
  ) => {
    const query = new URLSearchParams();
    if (params.from) query.set("from", params.from);
    if (params.to) query.set("to", params.to);
    const qs = query.toString();
    return authenticated(
      `/bank-accounts/${encodeURIComponent(bankAccountId)}/register/pdf${qs ? `?${qs}` : ""}`,
      { accept: "application/pdf" },
      (response) => response.blob(),
    );
  },
  outstandingItemsReport: (
    bankAccountId: string,
    asOf?: string,
    signal?: AbortSignal,
  ) => {
    const query = new URLSearchParams({ bank_account_id: bankAccountId });
    if (asOf) query.set("as_of", asOf);
    return authenticated<OutstandingItemsReport>(
      `/reports/outstanding-items?${query}`,
      { signal },
    );
  },
  reconciliationReport: (id: string, signal?: AbortSignal) =>
    authenticated<ReconciliationReport>(
      `/reconciliations/${encodeURIComponent(id)}/report`,
      { signal },
    ),
  reconciliationPdf: (id: string) =>
    authenticated(
      `/reconciliations/${encodeURIComponent(id)}/pdf`,
      { accept: "application/pdf" },
      (response) => response.blob(),
    ),
  cashPositionReport: (asOf?: string, signal?: AbortSignal) => {
    const qs = asOf ? `?as_of=${encodeURIComponent(asOf)}` : "";
    return authenticated<CashPositionReport>(`/reports/cash-position${qs}`, {
      signal,
    });
  },
  team: (page: number, signal?: AbortSignal) =>
    paginated<TeamMember>("/company/users", page, signal),
  invitations: (page: number, signal?: AbortSignal) =>
    paginated<Invitation>("/company/invitations", page, signal),
  invite: (body: { email: string; role: Role }) =>
    authenticated<Invitation>("/company/invitations", { method: "POST", body }),
  updateMember: (id: string, body: { role?: Role; status?: "disabled" }) =>
    authenticated<TeamMember>(`/company/users/${id}`, {
      method: "PATCH",
      body,
    }),
  revokeInvitation: (id: string) =>
    authenticated<void>(`/company/invitations/${id}`, { method: "DELETE" }),
  audit: (page: number, signal?: AbortSignal, filters?: AuditFilters) =>
    paginated<AuditEntry>("/audit-logs", page, signal, filters),
  platformCompanies: (
    page: number,
    signal?: AbortSignal,
    status?: CompanyStatus,
  ) => paginated<Company>("/platform/companies", page, signal, { status }),
  platformCompany: (id: string, signal?: AbortSignal) =>
    authenticated<CompanyReview>(`/platform/companies/${id}`, { signal }),
  reviewCompany: (id: string, { action, ...body }: ReviewChange) =>
    authenticated<Company>(`/platform/companies/${id}/${action}`, {
      method: "POST",
      body,
    }),
  platformAudit: (page: number, signal?: AbortSignal, filters?: AuditFilters) =>
    paginated<AuditEntry>("/platform/audit-logs", page, signal, filters),
};
