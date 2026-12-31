import type { Account } from "./api";

export type BankAccountKind = "bank" | "cash";
export type BankTransactionKind = "deposit" | "withdrawal" | "transfer";
export type BankTransactionStatus = "draft" | "posted" | "void";

export type BankAccount = {
  id: string;
  company_id: string;
  name: string;
  kind: BankAccountKind;
  account_id: string;
  bank_name: string;
  account_number: string;
  default_fee_account_id: string | null;
  default_interest_account_id: string | null;
  reconcile_start_date: string | null;
  reconcile_start_balance: string | null;
  reconcile_activated_by: string | null;
  reconcile_activated_at: string | null;
  import_profile?: StatementMapping | null;
  is_active: boolean;
  notes: string;
  version: number;
  created_by: string;
  created_at: string;
  updated_at: string;
};

export type BankAccountBalance = {
  bank_account_id: string;
  as_of: string;
  balance: string;
};

export type BankAccountFilters = {
  kind?: "" | BankAccountKind;
  is_active?: "" | "true" | "false";
  q?: string;
};

export type NewBankAccount = {
  name: string;
  kind: BankAccountKind;
  account_id: string;
  bank_name?: string;
  account_number?: string;
  default_fee_account_id?: string | null;
  default_interest_account_id?: string | null;
  notes?: string;
};

export type UpdateBankAccountInput = {
  version: number;
  name?: string;
  bank_name?: string;
  account_number?: string;
  default_fee_account_id?: string | null;
  default_interest_account_id?: string | null;
  notes?: string;
};

export type BankTransaction = {
  id: string;
  company_id: string;
  kind: BankTransactionKind;
  bank_account_id: string;
  counter_account_id: string | null;
  to_bank_account_id: string | null;
  txn_date: string;
  amount: string;
  reference: string;
  description: string;
  number: string | null;
  number_seq: number | null;
  status: BankTransactionStatus;
  journal_entry_id: string | null;
  batch_id: string | null;
  version: number;
  created_by: string;
  created_at: string;
  updated_at: string;
  posted_by: string | null;
  posted_at: string | null;
  voided_by: string | null;
  voided_at: string | null;
  void_reason: string | null;
  void_entry_id: string | null;
};

export type BankTxnFilters = {
  kind?: "" | BankTransactionKind;
  status?: "" | BankTransactionStatus;
  bank_account_id?: string;
  from?: string;
  to?: string;
  q?: string;
};

export type NewBankTransaction = {
  kind: BankTransactionKind;
  bank_account_id: string;
  counter_account_id?: string | null;
  to_bank_account_id?: string | null;
  txn_date: string;
  amount: string;
  reference?: string;
  description?: string;
  batch_id?: string | null;
};

export type UpdateBankTransactionInput = {
  version: number;
  kind: BankTransactionKind;
  bank_account_id: string;
  counter_account_id?: string | null;
  to_bank_account_id?: string | null;
  txn_date: string;
  amount: string;
  reference?: string;
  description?: string;
};

export type ReconciliationSummary = {
  id: string;
  bank_account_id: string;
  reconciliation_number: string | null;
  statement_date: string;
  statement_ending_balance: string;
  beginning_balance: string;
  status: "draft" | "completed" | "undone";
};

export type StatementMapping = {
  date_column: string;
  date_format: "YYYY-MM-DD" | "DD/MM/YYYY" | "MM/DD/YYYY";
  description_column: string;
  reference_column: string;
  amount_column: string;
  debit_column: string;
  credit_column: string;
  balance_column: string;
  decimal_separator: "." | ",";
  thousands_separator: "" | "," | "." | " ";
};

export type BankStatement = {
  id: string;
  company_id: string;
  bank_account_id: string;
  period_from: string;
  period_to: string;
  opening_balance: string | null;
  closing_balance: string | null;
  file_name: string;
  file_hash: string;
  line_count: number;
  imported_by: string;
  imported_at: string;
};

export type BankStatementLineStatus = "unmatched" | "matched" | "ignored";

export type BankStatementLine = {
  id: string;
  company_id: string;
  statement_id: string;
  bank_account_id: string;
  line_number: number;
  txn_date: string;
  description: string;
  reference: string;
  amount: string;
  balance_after: string | null;
  status: BankStatementLineStatus;
};

export type BankStatementDetail = {
  statement: BankStatement;
  items: BankStatementLine[];
  page: number;
  page_size: number;
};

export type StatementRowError = {
  row: number;
  message: string;
};

export type StatementImportResult = {
  dry_run: boolean;
  statement: BankStatement | null;
  preview_lines: BankStatementLine[];
  imported_count: number;
  skipped_duplicates: number;
  row_errors: StatementRowError[];
  warnings: string[];
};

export type OpeningItemKind = "deposit_in_transit" | "outstanding_payment";

export type OpeningItem = {
  id: string;
  company_id: string;
  bank_account_id: string;
  kind: OpeningItemKind;
  item_date: string;
  reference: string;
  description: string;
  amount: string;
  cleared_in_reconciliation_id: string | null;
  created_by: string;
  created_at: string;
};

export type ReconciliationSetup = {
  bank_account_id: string;
  is_activated: boolean;
  reconcile_start_date: string | null;
  reconcile_start_balance: string | null;
  reconcile_activated_by: string | null;
  reconcile_activated_at: string | null;
  ledger_balance: string;
  opening_items_total: string;
  difference: string;
  items: OpeningItem[];
};

export type ReconciliationSetupInput = {
  start_date: string;
  start_balance: string;
};

export type NewOpeningItem = {
  kind: OpeningItemKind;
  item_date: string;
  reference?: string;
  description?: string;
  amount: string;
};

export type Reconciliation = {
  id: string;
  company_id: string;
  bank_account_id: string;
  reconciliation_number: string | null;
  number_seq: number | null;
  statement_id: string | null;
  statement_date: string;
  statement_ending_balance: string;
  beginning_balance: string;
  status: "draft" | "completed" | "undone";
  version: number;
  created_by: string;
  created_at: string;
  updated_at: string;
  completed_by: string | null;
  completed_at: string | null;
  undone_by: string | null;
  undone_at: string | null;
  undo_reason: string;
};

export type ReconciliationItemType = "journal_line" | "opening_item";

export type ReconciliationCandidate = {
  type: ReconciliationItemType;
  id: string;
  date: string;
  number: string;
  description: string;
  source: string;
  signed_amount: string;
  ticked: boolean;
  statement_line_id: string | null;
};

export type ReconciliationDetail = Reconciliation & {
  cleared_total: string;
  cleared_balance: string;
  difference: string;
  ticked_count: number;
  unticked_count: number;
  candidates: ReconciliationCandidate[];
};

export type NewReconciliationInput = {
  statement_date: string;
  statement_ending_balance: string;
  statement_id?: string | null;
};

export type UpdateReconciliationInput = {
  version: number;
  statement_date: string;
  statement_ending_balance: string;
};

export type ReconciliationItemRef = {
  type: ReconciliationItemType;
  id: string;
};

export type UpdateReconciliationItemsInput = {
  tick: ReconciliationItemRef[];
  untick: ReconciliationItemRef[];
};

export type MatchSuggestionScore = "high" | "medium" | "low";

export type MatchSuggestion = {
  score: MatchSuggestionScore;
  date_diff_days: number;
  statement_line: BankStatementLine;
  item: ReconciliationCandidate;
};

export type MatchSuggestionsResponse = {
  items: MatchSuggestion[];
};

export type AcceptSuggestionPair = {
  statement_line_id: string;
  item: ReconciliationItemRef;
};

export type ManualMatchInput = {
  statement_line_id: string;
  items: ReconciliationItemRef[];
};

export type CreateTransactionFromLineInput = {
  counter_account_id?: string | null;
  description?: string | null;
};

export type CreateTransactionFromLineResult = {
  transaction: BankTransaction;
  suggested_counter_account_id: string | null;
};

export type BankRegisterStatus = "all" | "cleared" | "uncleared";

export type BankRegisterItem = {
  journal_line_id: string;
  entry_id: string;
  date: string;
  number: string;
  description: string;
  source: string;
  signed_amount: string;
  running_balance: string;
  cleared: boolean;
  reconciliation_id: string | null;
  reconciliation_number: string | null;
};

export type BankRegisterReport = {
  bank_account_id: string;
  from: string | null;
  to: string | null;
  status: BankRegisterStatus;
  opening_balance: string;
  closing_balance: string;
  page: number;
  page_size: number;
  items: BankRegisterItem[];
};

export type OutstandingItem = {
  type: ReconciliationItemType;
  id: string;
  date: string;
  number: string;
  description: string;
  source: string;
  signed_amount: string;
};

export type OutstandingItemsReport = {
  bank_account_id: string;
  as_of: string;
  deposits: OutstandingItem[];
  payments: OutstandingItem[];
  deposits_count: number;
  deposits_total: string;
  payments_count: number;
  payments_total: string;
  total_count: number;
  net_total: string;
};

export type ReconciliationReport = {
  reconciliation_id: string;
  reconciliation_number: string | null;
  status: "draft" | "completed" | "undone";
  bank_account_id: string;
  bank_account_name: string;
  statement_date: string;
  beginning_balance: string;
  statement_ending_balance: string;
  cleared_deposits_count: number;
  cleared_deposits_total: string;
  cleared_payments_count: number;
  cleared_payments_total: string;
  cleared_total: string;
  cleared_balance: string;
  outstanding_deposits: OutstandingItem[];
  outstanding_payments: OutstandingItem[];
  outstanding_deposits_count: number;
  outstanding_deposits_total: string;
  outstanding_payments_count: number;
  outstanding_payments_total: string;
  outstanding_total: string;
  adjusted_ledger_balance: string;
  ledger_balance: string;
  proof_difference: string;
};

export type CashPositionAccount = {
  bank_account_id: string;
  name: string;
  kind: BankAccountKind;
  account_id: string;
  is_active: boolean;
  ledger_balance: string;
  last_reconciled_date: string | null;
  last_statement_balance: string | null;
  outstanding_count: number;
  outstanding_total: string;
};

export type CashPositionReport = {
  as_of: string;
  accounts: CashPositionAccount[];
  total_bank_balance: string;
  total_cash_balance: string;
  total_ledger_balance: string;
  total_outstanding_count: number;
  total_outstanding_amount: string;
};

const FEE_KEYWORDS = [
  "fee",
  "charge",
  "commission",
  "service charge",
  "sms",
  "maintenance",
  "stamp duty",
];
const INTEREST_KEYWORDS = ["interest", "dividend", "yield"];

export function suggestLineCounterAccount(
  account: Pick<
    BankAccount,
    "default_fee_account_id" | "default_interest_account_id"
  >,
  description: string,
): string | null {
  const lower = description.toLowerCase();
  if (
    account.default_fee_account_id &&
    FEE_KEYWORDS.some((kw) => lower.includes(kw))
  ) {
    return account.default_fee_account_id;
  }
  if (
    account.default_interest_account_id &&
    INTEREST_KEYWORDS.some((kw) => lower.includes(kw))
  ) {
    return account.default_interest_account_id;
  }
  return null;
}

export type CashAccountOption = {
  id: string;
  label: string;
};

/**
 * Orders cash/bank account options so registered bank/cash accounts come first,
 * followed by remaining cash/bank-subtype asset accounts (or all asset accounts
 * when none are tagged).
 */
export function orderCashAccounts(
  accounts: Account[],
  bankAccounts: BankAccount[],
  { requirePostable = false }: { requirePostable?: boolean } = {},
): CashAccountOption[] {
  const eligible = accounts.filter(
    (a) =>
      a.is_active && a.type === "asset" && (!requirePostable || a.is_postable),
  );
  const byAccountId = new Map<string, Account>(eligible.map((a) => [a.id, a]));
  const seen = new Set<string>();
  const ordered: CashAccountOption[] = [];

  const registered = [...bankAccounts]
    .filter((b) => b.is_active && byAccountId.has(b.account_id))
    .sort((a, b) => a.name.localeCompare(b.name));

  for (const b of registered) {
    const gl = byAccountId.get(b.account_id)!;
    seen.add(gl.id);
    ordered.push({ id: gl.id, label: `${b.name} (${gl.code} · ${gl.name})` });
  }

  const tagged = eligible.filter(
    (a) => !seen.has(a.id) && (a.subtype === "cash" || a.subtype === "bank"),
  );
  const rest =
    tagged.length > 0 ? tagged : eligible.filter((a) => !seen.has(a.id));

  for (const a of rest) {
    ordered.push({ id: a.id, label: `${a.code} · ${a.name}` });
  }
  return ordered;
}
