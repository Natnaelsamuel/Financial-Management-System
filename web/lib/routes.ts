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
  team: "/team",
  settings: "/company-settings",
  audit: "/audit-log",
  platformCompanies: "/platform/companies",
  platformAudit: "/platform/audit-log",
} as const;

export function returnPath(value: string | null) {
  if (value) {
    const path = value.split("?", 1)[0];
    if (
      !value.includes("\\") &&
      [
        routes.dashboard,
        routes.register,
        routes.approval,
        routes.setup,
        routes.accounts,
        routes.team,
        routes.settings,
        routes.audit,
        routes.platformCompanies,
        routes.platformAudit,
      ].some((allowed) => allowed === path)
    ) {
      return value;
    }
  }
  return routes.dashboard;
}
