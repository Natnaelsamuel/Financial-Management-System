export const routes = {
  login: "/login",
  signup: "/signup",
  verify: "/verify-email",
  forgot: "/forgot-password",
  reset: "/reset-password",
  refresh: "/session/refresh",
  dashboard: "/dashboard",
  register: "/companies/new",
  approval: "/awaiting-approval",
  setup: "/company-setup",
  accounts: "/accounts",
  fiscalYears: "/fiscal-years",
  journalEntries: "/journal-entries",
  newJournalEntry: "/journal-entries/new",
  journalBatches: "/journal-batches",
  trialBalance: "/trial-balance",
  customers: "/customers",
  newCustomer: "/customers/new",
  customerOpeningBalances: "/customers/opening-balances",
  vendors: "/vendors",
  newVendor: "/vendors/new",
  vendorOpeningBalances: "/vendors/opening-balances",
  purchaseBills: "/purchase-bills",
  newPurchaseBill: "/purchase-bills/new",
  vendorPayments: "/vendor-payments",
  newVendorPayment: "/vendor-payments/new",
  debitNotes: "/debit-notes",
  newDebitNote: "/debit-notes/new",
  refunds: "/refunds",
  newRefund: "/refunds/new",
  payablesAging: "/reports/payables-aging",
  payablesReconciliation: "/reports/payables-reconciliation",
  bankAccounts: "/bank-accounts",
  bankTransactions: "/bank-transactions",
  newBankTransaction: "/bank-transactions/new",
  outstandingItems: "/reports/outstanding-items",
  cashPosition: "/reports/cash-position",
  salesInvoices: "/sales-invoices",
  newSalesInvoice: "/sales-invoices/new",
  receipts: "/receipts",
  newReceipt: "/receipts/new",
  creditNotes: "/credit-notes",
  newCreditNote: "/credit-notes/new",
  receivablesAging: "/reports/receivables-aging",
  receivablesReconciliation: "/reports/receivables-reconciliation",
  taxRates: "/settings/tax-rates",
  accountMappings: "/settings/account-mappings",
  openingBalances: "/opening-balances",
  team: "/team",
  settings: "/company-settings",
  audit: "/audit-log",
  platformCompanies: "/platform/companies",
  platformAudit: "/platform/audit-log",
} as const;

export function journalEntryPath(id: string) {
  return `${routes.journalEntries}/${encodeURIComponent(id)}`;
}

export function journalBatchPath(id: string) {
  return `${routes.journalBatches}/${encodeURIComponent(id)}`;
}

export function customerPath(id: string) {
  return `${routes.customers}/${encodeURIComponent(id)}`;
}

export function vendorPath(id: string) {
  return `${routes.vendors}/${encodeURIComponent(id)}`;
}

export function purchaseBillPath(id: string) {
  return `${routes.purchaseBills}/${encodeURIComponent(id)}`;
}

export function vendorPaymentPath(id: string) {
  return `${routes.vendorPayments}/${encodeURIComponent(id)}`;
}

export function debitNotePath(id: string) {
  return `${routes.debitNotes}/${encodeURIComponent(id)}`;
}

export function refundPath(id: string) {
  return `${routes.refunds}/${encodeURIComponent(id)}`;
}

export function bankTransactionPath(id: string) {
  return `${routes.bankTransactions}/${encodeURIComponent(id)}`;
}

export function reconciliationPath(id: string) {
  return `/reconciliations/${encodeURIComponent(id)}`;
}

export function bankAccountStatementsPath(id: string) {
  return `${routes.bankAccounts}/${encodeURIComponent(id)}/statements`;
}

export function bankAccountReconciliationSetupPath(id: string) {
  return `${routes.bankAccounts}/${encodeURIComponent(id)}/reconciliation-setup`;
}

export function bankAccountReconciliationsPath(id: string) {
  return `${routes.bankAccounts}/${encodeURIComponent(id)}/reconciliations`;
}

export function bankAccountRegisterPath(id: string) {
  return `${routes.bankAccounts}/${encodeURIComponent(id)}/register`;
}

export function salesInvoicePath(id: string) {
  return `${routes.salesInvoices}/${encodeURIComponent(id)}`;
}

export function receiptPath(id: string) {
  return `${routes.receipts}/${encodeURIComponent(id)}`;
}

export function creditNotePath(id: string) {
  return `${routes.creditNotes}/${encodeURIComponent(id)}`;
}

export function accountLedgerPath(id: string) {
  return `${routes.accounts}/${encodeURIComponent(id)}/ledger`;
}

const idPattern = "[0-9a-f]{8}(?:-[0-9a-f]{4}){3}-[0-9a-f]{12}";
const accountingDetailPath = new RegExp(
  `^(?:${routes.journalEntries}/${idPattern}(?:/edit)?|${routes.journalBatches}/${idPattern}|${routes.accounts}/${idPattern}/ledger|${routes.customers}/${idPattern}(?:/edit)?|${routes.vendors}/${idPattern}(?:/edit)?|${routes.purchaseBills}/${idPattern}(?:/edit)?|${routes.vendorPayments}/${idPattern}(?:/edit)?|${routes.debitNotes}/${idPattern}(?:/edit)?|${routes.refunds}/${idPattern}(?:/edit)?|${routes.bankAccounts}/${idPattern}/(?:statements|reconciliation-setup|reconciliations|register)|${routes.bankTransactions}/${idPattern}(?:/edit)?|/reconciliations/${idPattern}|${routes.salesInvoices}/${idPattern}(?:/edit)?|${routes.receipts}/${idPattern}(?:/edit)?|${routes.creditNotes}/${idPattern}(?:/edit)?)$`,
  "i",
);

export function returnPath(value: string | null) {
  if (value) {
    const path = value.split("?", 1)[0];
    if (
      !value.includes("\\") &&
      ([
        routes.dashboard,
        routes.register,
        routes.approval,
        routes.setup,
        routes.accounts,
        routes.fiscalYears,
        routes.journalEntries,
        routes.newJournalEntry,
        routes.journalBatches,
        routes.trialBalance,
        routes.customers,
        routes.newCustomer,
        routes.customerOpeningBalances,
        routes.vendors,
        routes.newVendor,
        routes.vendorOpeningBalances,
        routes.purchaseBills,
        routes.newPurchaseBill,
        routes.vendorPayments,
        routes.newVendorPayment,
        routes.debitNotes,
        routes.newDebitNote,
        routes.refunds,
        routes.newRefund,
        routes.payablesAging,
        routes.payablesReconciliation,
        routes.bankAccounts,
        routes.bankTransactions,
        routes.newBankTransaction,
        routes.outstandingItems,
        routes.cashPosition,
        routes.salesInvoices,
        routes.newSalesInvoice,
        routes.receipts,
        routes.newReceipt,
        routes.creditNotes,
        routes.newCreditNote,
        routes.receivablesAging,
        routes.receivablesReconciliation,
        routes.taxRates,
        routes.accountMappings,
        routes.openingBalances,
        routes.team,
        routes.settings,
        routes.audit,
        routes.platformCompanies,
        routes.platformAudit,
      ].some((allowed) => allowed === path) ||
        accountingDetailPath.test(path))
    ) {
      return value;
    }
  }
  return routes.dashboard;
}
