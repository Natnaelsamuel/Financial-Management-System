export type PostingSettings = {
  posting_mode: "realtime" | "batch";
  batch_requires_second_poster: boolean;
};

export type PeriodInput = {
  name: string;
  start_date: string;
  end_date: string;
};
export type NewFiscalYear = PeriodInput & {
  mode: "monthly" | "custom";
  periods?: PeriodInput[];
};
export type FiscalYear = PeriodInput & {
  id: string;
  status: "open" | "closed";
};
export type FiscalPeriod = FiscalYear & { number: number };
export type FiscalYearDetail = FiscalYear & { periods: FiscalPeriod[] };
export type FiscalTransition = "close" | "reopen";

export type JournalLineInput = {
  account_id: string;
  debit: string;
  credit: string;
  memo: string;
};
export type JournalDraftInput = {
  entry_date: string;
  description: string;
  lines: JournalLineInput[];
};
export type JournalEntry = Omit<JournalDraftInput, "lines"> & {
  id: string;
  entry_number: string | null;
  batch_id: string | null;
  source_type: "manual" | "opening_balance" | "reversal";
  status: "draft" | "posted";
  version: number;
  reverses_entry_id: string | null;
  reversed_by_entry_id: string | null;
  total_debit: string;
  total_credit: string;
  is_balanced: boolean;
};
export type JournalEntryDetail = JournalEntry & {
  lines: (JournalLineInput & { id: string; line_number: number })[];
};
export type JournalFilters = Partial<
  Record<"status" | "from" | "to" | "account_id" | "q", string>
>;

export type JournalIssue = { code: string; message: string; field?: string };
export type NewJournalBatch = {
  name: string;
  description: string;
  control_total: string | null;
};
export type JournalBatch = NewJournalBatch & {
  id: string;
  batch_number: string;
  status: "open" | "posted";
  version: number;
  created_by: string;
};
export type BatchItemPreviewLine = {
  account_id: string;
  account_code: string;
  account_name: string;
  debit: string;
  credit: string;
  description: string;
  partner_id?: string;
};
export type BatchItemSummary = {
  item_type:
    | "journal_entry"
    | "sales_invoice"
    | "receipt"
    | "credit_note"
    | "purchase_bill"
    | "vendor_payment"
    | "debit_note"
    | "refund"
    | "bank_transaction";
  item_id: string;
  document_number: string | null;
  date: string;
  reference: string;
  status: string;
  created_at: string;
  debit_total: string;
  credit_total: string;
  journal_entry_id?: string | null;
  validation_issues: JournalIssue[];
};
export type JournalBatchDetail = JournalBatch & {
  entry_count: number;
  total_debit: string;
  total_credit: string;
  entries: (JournalEntryDetail & { validation_issues: JournalIssue[] })[];
  items: BatchItemSummary[];
};

export type ReportDates = { from: string; to: string };
export type ReportWarnings = {
  unposted_draft_count: number;
  open_batch_count: number;
};
export type LedgerLine = {
  entry_id: string;
  entry_number: string;
  entry_date: string;
  line_number: number;
  description: string;
  memo: string;
  debit: string;
  credit: string;
  running_balance: string;
};
export type LedgerBalances = ReportWarnings & {
  opening_balance: string;
  closing_balance: string;
};
export type TrialBalanceAmounts = {
  opening_debit: string;
  opening_credit: string;
  period_debit: string;
  period_credit: string;
  closing_debit: string;
  closing_credit: string;
};
export type TrialBalance = ReportWarnings & {
  items: (TrialBalanceAmounts & {
    account_id: string;
    code: string;
    name: string;
    is_postable: boolean;
  })[];
  totals: TrialBalanceAmounts;
  balanced: boolean;
};
export type OpeningBalancePreview = {
  opening_date: string;
  rows: {
    line: number;
    account_code: string;
    debit: string;
    credit: string;
    errors: JournalIssue[];
  }[];
  total_debit: string;
  total_credit: string;
  difference: string;
  can_import: boolean;
  warnings: string[];
};

const hundred = BigInt(100);
const amountPattern = /^[0-9]{1,16}(\.[0-9]{1,2})?$/;

export function decimalCents(value: string) {
  const [whole, fraction = ""] = value.split(".");
  return BigInt(whole) * hundred + BigInt(fraction.padEnd(2, "0"));
}

export function parseAmount(value: string) {
  const amount = value.trim();
  if (!amount) return BigInt(0);
  return amountPattern.test(amount) ? decimalCents(amount) : null;
}

export function formatCents(cents: bigint) {
  const negative = cents < BigInt(0);
  const absolute = negative ? -cents : cents;
  return `${negative ? "-" : ""}${absolute / hundred}.${String(absolute % hundred).padStart(2, "0")}`;
}

export const amountInputHint =
  "Use up to 16 whole digits and 2 decimal places.";
export const maxJournalLines = 200;

export function journalReference(entry: JournalEntry) {
  return entry.entry_number || entry.description || "Untitled draft";
}
