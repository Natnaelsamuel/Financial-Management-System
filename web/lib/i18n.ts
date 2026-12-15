import { ApiError, type CompanyStatus } from "./api";

export const locale = "en";

export const text = {
  brand: "Financial Management System",
  heroTitle: "Company accounting",
  heroDescription:
    "Manage your chart of accounts, invite your team, and trace changes in the audit log.",
  auth: {
    login: "Sign in",
    loginDescription: "Access your company’s accounting workspace.",
    signup: "Create an account",
    signupDescription: "Set up your account to register or join a company.",
    verify: "Verify your email",
    verifyDescription:
      "Use the link or enter the verification code from your email.",
    verifyButton: "Verify email",
    verified: "Email verified",
    verifiedDescription: "Your email address is verified. You can sign in now.",
    checkEmail: "Check your email",
    signupSent:
      "We sent you a verification link and code. Open the email to verify your address.",
    forgot: "Forgot password?",
    forgotTitle: "Forgot your password?",
    forgotDescription: "Enter the email address you use to sign in.",
    sendReset: "Send reset link",
    resetSent:
      "If an account uses that address, you’ll receive a password reset email.",
    reset: "Reset your password",
    resetDescription:
      "Enter the code from your email and choose a new password.",
    resetButton: "Reset password",
    resetComplete: "Password updated",
    resetCompleteDescription: "Sign in with your new password.",
    logout: "Sign out",
    back: "Back to sign in",
    newAccount: "New here?",
    existingAccount: "Already have an account?",
    haveCode: "Enter verification code",
    enterResetCode: "Enter reset code",
    email: "Email address",
    emailExample: "name@example.com",
    name: "Full name",
    password: "Password",
    newPassword: "New password",
    passwordHint: "Use 10 to 128 characters.",
    showPassword: "Show password",
    hidePassword: "Hide password",
    verifyCode: "Verification code",
    resetCode: "Reset code",
    restoring: "Restoring your session…",
  },
  nav: {
    overview: "Overview",
    groups: {
      books: "Books",
      sales: "Customers & sales",
      reports: "Reports",
      administration: "Administration",
    },
    accounts: "Chart of accounts",
    fiscalYears: "Fiscal years",
    journalEntries: "Journal entries",
    journalBatches: "Journal batches",
    trialBalance: "Trial balance",
    customers: "Customers",
    salesInvoices: "Sales invoices",
    taxRates: "Tax rates",
    accountMappings: "Account mappings",
    openingBalances: "Opening balances",
    audit: "Audit log",
    team: "Team",
    settings: "Company settings",
    platformCompanies: "Companies",
    section: "Workspace",
    company: "Company",
    selectCompany: "Select a company",
    chooseCompany: "Choose a company",
    chooseCompanyDescription:
      "Select a company to open its accounting workspace.",
    register: "Register a company",
    status: "Company status",
    menu: "Workspace navigation",
    openMenu: "Open navigation",
    closeMenu: "Close navigation",
    skip: "Skip to content",
    account: "Account",
  },
  theme: "Toggle color theme",
  loading: "Loading…",
  previous: "Previous",
  next: "Next",
  retry: "Try again",
  none: "—",
  emptyWorkspace: "Set up your workspace",
  emptyWorkspaceDescription:
    "Register a company to get started. If you’ve been invited to one, use the invitation from your administrator.",
  overviewDescription:
    "Your company profile and accounting preferences at a glance.",
  companyAccess: "Your access",
  currency: "Base currency",
  accountingMethod: "Accounting method",
  fiscalYear: "Fiscal year starts",
  calendar: "Calendar",
  companyProfile: "Company profile",
  companyName: "Company name",
  tin: "Tax identification number (TIN)",
  address: "Address",
  contactPhone: "Contact phone",
  notes: "Registration notes",
  registerDescription: "Provide your company’s details for platform review.",
  submitRegistration: "Submit registration",
  application: "Application status",
  submitted: "Submitted on",
  approval: {
    pending_approval: {
      title: "Your company is awaiting approval",
      description:
        "Your registration has been submitted. We’ll email you when the platform team has reviewed it.",
    },
    rejected: {
      title: "Your registration was rejected",
      description:
        "Review the feedback below before submitting a new registration.",
    },
    suspended: {
      title: "Your company is suspended",
      description:
        "Access to the company’s accounting tools is paused. Contact your platform administrator for help.",
    },
    reason: "Rejection reason",
    registerAgain: "Submit a new registration",
    refresh: "Check status",
  },
  status: {
    pending_approval: "Pending approval",
    rejected: "Rejected",
    suspended: "Suspended",
    trial: "Trial",
    active: "Active",
    disabled: "Disabled",
    inactive: "Inactive",
  },
  roles: {
    admin: "Company admin",
    finance: "Finance",
    platform_admin: "Platform admin",
  },
  accountTypes: {
    asset: "Asset",
    liability: "Liability",
    equity: "Equity",
    expense: "Expense",
    revenue: "Revenue",
  },
  calendars: { gregorian: "Gregorian", ethiopian: "Ethiopian" },
  methods: { accrual: "Accrual", cash: "Cash" },
  balances: { debit: "Debit", credit: "Credit" },
  directory: {
    code: "Code",
    name: "Name",
    type: "Type",
    normalBalance: "Normal balance",
    status: "Status",
    role: "Role",
    action: "Action",
    actor: "Actor",
    entity: "Entity",
    occurred: "Date and time",
    accountsDescription:
      "Review the ledger accounts available to your company.",
    accountsEmpty: "Your company has no accounts yet.",
    teamDescription: "Review membership and access to this company.",
    teamEmpty: "There are no members to display.",
    settingsDescription:
      "Review the accounting preferences and company details on file.",
    auditDescription:
      "Review the changes you’re allowed to see in this company.",
    auditEmpty: "There are no audit entries to display.",
    platformCompaniesDescription:
      "Review registered companies and their current status.",
    platformCompaniesEmpty: "There are no company registrations yet.",
    platformAuditDescription:
      "Review platform and company activity across registrations.",
  },
  errors: {
    title: "Something went wrong",
    unexpected: "We couldn’t complete that request. Try again.",
    connection_unavailable: "We couldn’t reach the server. Try again shortly.",
    invalid_credentials: "Your email or password is incorrect.",
    session_expired: "Your session has expired. Sign in again.",
    email_not_verified: "Verify your email address before signing in.",
    signup_disabled:
      "Public sign-up is unavailable. Use an invitation or contact your administrator.",
    conflict:
      "This information already exists. Check your details and try again.",
    account_locked:
      "Your account is temporarily locked. Try again in 15 minutes.",
    rate_limited: "You’ve made too many requests. Wait a moment and try again.",
    invalid_token: "This code is invalid or has expired.",
    email_unavailable: "Email delivery is unavailable. Try again shortly.",
    validation_failed: "Check your details and try again.",
    forbidden: "You don’t have permission to do this.",
    active_company_required: "Select a company to continue.",
    membership_inactive:
      "Your membership is no longer active. Select another company or sign in again.",
    company_pending_approval: "Your company is awaiting approval.",
    company_rejected: "Your company registration was rejected.",
    company_suspended: "Your company is suspended.",
  },
  validation: {
    email: "Enter a valid email address.",
    name: "Enter your full name (up to 120 characters).",
    password: "Enter your password.",
    passwordLength: "Use a password of 10 to 128 characters.",
    token: "Enter the 43-character code from your email.",
    companyName: "Enter a company name (up to 200 characters).",
    fieldLength: "This value is too long.",
  },
  features: {
    close: "Close",
    cancel: "Cancel",
    confirm: "Confirm",
    save: "Save changes",
    saveAndContinue: "Save and continue",
    saved: "Changes saved.",
    actions: "Actions",
    details: "Details",
    setup: "Company setup",
    setupDescription:
      "Confirm your company details and prepare your chart of accounts.",
    setupProfile: "Profile",
    setupPreferences: "Accounting preferences",
    setupChart: "Chart of accounts",
    setupChartDescription:
      "Start with an account template or import your existing chart.",
    setupComplete: "Your chart is ready.",
    finishSetup: "Finish setup",
    continueSetup: "Continue setup",
    requiredTin: "Enter the tax identification number.",
    requiredAddress: "Enter the company address.",
    currencyValidation: "Enter a three-letter currency code.",
    financeAuditAccess: "Allow finance members to view all activity",
    financeAuditDescription:
      "Finance members can view their own audit entries by default.",
    accountAdd: "Add account",
    accountEdit: "Edit account",
    accountCode: "Account code",
    accountName: "Account name",
    accountType: "Account type",
    accountSubtype: "Subtype",
    accountParent: "Parent account",
    accountNoParent: "No parent",
    accountPostable: "Allow posting to this account",
    accountHeader: "Header",
    accountPostableLabel: "Postable",
    accountCodeValidation: "Use 1 to 20 ASCII letters or digits.",
    accountNameValidation: "Enter an account name of up to 200 characters.",
    accountSubtypeValidation:
      "Use lowercase letters, digits, and underscores, starting with a letter.",
    accountDelete: "Delete account",
    accountDeactivate: "Deactivate account",
    accountReactivate: "Reactivate account",
    accountDeleteDescription:
      "Unused accounts without children are deleted. Accounts with postings are deactivated.",
    accountDeactivateDescription:
      "The account stays in the chart and can be reactivated later.",
    accountReactivateDescription: "The account will be marked active again.",
    templates: "Account templates",
    applyTemplate: "Apply template",
    chooseTemplate: "Choose a template",
    templateDraft: "Draft for finance review",
    templateSelected: "Chart template applied.",
    import: "Import CSV",
    export: "Export CSV",
    importFile: "CSV file",
    importDescription:
      "Upload a UTF-8 CSV up to 2 MiB with code, name, and type columns. You can also include subtype, parent_code, and is_postable.",
    csvTooLarge: "Choose a CSV file no larger than 2 MiB.",
    importEmpty: "This file has no accounts to import.",
    preview: "Preview import",
    previewDescription:
      "Review any errors and warnings before importing the file.",
    confirmImport: "Confirm import",
    importDone: "Accounts imported.",
    rejectedRows: "Correct the rows with errors and preview the file again.",
    line: "Row",
    errors: "Errors",
    warnings: "Warnings",
    noIssues: "Ready",
    invite: "Invite user",
    sendInvite: "Send invitation",
    inviteDescription: "The recipient will receive an invitation email.",
    members: "Members",
    invitations: "Open invitations",
    invitationsEmpty: "There are no open invitations.",
    invited: "Invitation sent.",
    expires: "Expires on",
    expired: "Expired",
    revoke: "Revoke invitation",
    revokeDescription: "The recipient will lose access to this invitation.",
    roleChange: "Change role",
    disable: "Disable member",
    disableDescription:
      "This member will no longer have access to the selected company.",
    filters: "Filters",
    applyFilters: "Apply filters",
    clearFilters: "Clear filters",
    userId: "Actor user ID",
    entityId: "Entity ID",
    companyId: "Company ID",
    fromDate: "From date",
    toDate: "Through date",
    viewChanges: "View changes",
    auditDetails: "Audit entry",
    field: "Field",
    before: "Before",
    after: "After",
    noChanges: "This event has no field changes.",
    approvalQueue: "Approval queue",
    approvalQueueEmpty: "There are no registrations with this status.",
    allStatuses: "All statuses",
    review: "Review registration",
    memberCount: "Total members",
    activeMemberCount: "Active members",
    reviewedAt: "Reviewed on",
    approve: "Approve company",
    approveAs: "Approve as",
    reject: "Reject company",
    reason: "Reason",
    reasonValidation: "Enter a reason of 1 to 2,000 characters.",
    suspend: "Suspend company",
    suspendDescription:
      "Company members will lose access to their workspace while it is suspended.",
    reactivate: "Reactivate company",
    reactivateDescription:
      "The company’s previous status and workspace access will be restored.",
  },
} as const;

export function statusLabel(status: CompanyStatus | "disabled" | "inactive") {
  return text.status[status];
}

export function errorMessage(error: Error) {
  if (!(error instanceof ApiError)) return text.errors.unexpected;
  const { status, code, apiMessage } = error;
  if (status >= 400 && status < 500 && status !== 401 && apiMessage) {
    return apiMessage;
  }
  return Object.hasOwn(text.errors, code)
    ? text.errors[code as keyof typeof text.errors]
    : text.errors.unexpected;
}

export const numberedPage = (page: number) => `Page ${page}`;
export const accountsCount = (count: number) =>
  `${count} ${count === 1 ? "account" : "accounts"}`;
export const expandAccount = (name: string, open: boolean) =>
  `${open ? "Collapse" : "Expand"} ${name}`;
