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
