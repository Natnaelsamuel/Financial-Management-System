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

export function accountLedgerPath(id: string) {
  return `${routes.accounts}/${encodeURIComponent(id)}/ledger`;
}

const idPattern = "[0-9a-f]{8}(?:-[0-9a-f]{4}){3}-[0-9a-f]{12}";
const accountingDetailPath = new RegExp(
  `^(?:${routes.journalEntries}/${idPattern}(?:/edit)?|${routes.journalBatches}/${idPattern}|${routes.accounts}/${idPattern}/ledger)$`,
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
