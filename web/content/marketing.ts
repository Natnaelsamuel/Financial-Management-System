import { brand } from "@/config/brand";

export const marketingNav = {
  items: [
    { label: "Features", href: brand.links.features },
    { label: "How it works", href: brand.links.howItWorks },
    { label: "Pricing", href: brand.links.pricing },
    { label: "About", href: brand.links.about },
  ],
  signIn: "Sign in",
  openApp: "Open app",
  getStarted: "Get started",
  menuLabel: "Open menu",
  closeMenuLabel: "Close menu",
  skipToContent: "Skip to content",
} as const;

export const marketingFooter = {
  columns: [
    {
      heading: "Product",
      links: [
        { label: "Features", href: brand.links.features },
        { label: "How it works", href: brand.links.howItWorks },
        { label: "Security", href: brand.links.security },
        { label: "Pricing", href: brand.links.pricing },
      ],
    },
    {
      heading: "Company",
      links: [
        { label: "About", href: brand.links.about },
        { label: "Contact", href: brand.links.contact },
      ],
    },
    {
      heading: "Legal",
      links: [
        { label: "Privacy", href: brand.links.privacy },
        { label: "Terms", href: brand.links.terms },
      ],
    },
  ],
  copyright: (year: number) => `© ${year} ${brand.name}.`,
  legalDraftBanner: "Draft, pending legal review.",
} as const;

export const marketingHome = {
  meta: {
    title: `${brand.name} — ${brand.tagline}`,
    description: brand.description,
  },
  hero: {
    eyebrow: "Early access",
    headline: "Books you can trust. Every change on the record.",
    subhead:
      "Cloud accounting for growing companies. A double-entry ledger, receivables, payables, and an audit trail that shows who did what, and when.",
    primaryCta: "Get started",
    secondaryCta: "See how it works",
    badges: [
      "Double-entry ledger",
      "Append-only audit trail",
      "Multi-company isolation",
    ],
    demo: {
      sampleLabel: "Sample data",
      srDescription:
        "Animated preview of a new journal entry recording 115,000.00 debited to Bank, 100,000.00 credited to Sales, and 15,000.00 credited to VAT payable. The entry switches from Unbalanced to Balanced, posts as JE-000042, logs an audit event for Selam K., and updates a balanced Trial balance card.",
      windowTitle: "mizan.app/journal-entries/new",
      entryTitle: "New journal entry",
      lines: [
        { account: "Bank", side: "debit", amount: 115000 },
        { account: "Sales", side: "credit", amount: 100000 },
        { account: "VAT payable", side: "credit", amount: 15000 },
      ],
      debitLabel: "Debits",
      creditLabel: "Credits",
      unbalancedLabel: "Unbalanced",
      balancedLabel: "Balanced",
      postLabel: "Post",
      postedStamp: "Posted JE-000042",
      toastInitials: "SK",
      toastText: "Selam K. posted JE-000042, just now",
      trialBalanceTitle: "Trial balance",
      trialBalanceAmount: 115000,
    },
  },
  capabilityStrip: [
    {
      id: "audit",
      label: "Audit trail on every change.",
      icon: "history",
    },
    {
      id: "isolation",
      label: "Each company's data kept apart.",
      icon: "shield",
    },
    {
      id: "tax",
      label: "VAT and withholding built in.",
      icon: "percent",
    },
    {
      id: "posting",
      label: "Post as you go, or in batches.",
      icon: "layers",
    },
  ],
  accountability: {
    eyebrow: "Accountability",
    title: "Who changed this number?",
    body: "In most small-company software, nobody can say. Here every create, edit, post, and void is written to an append-only log: who, when, and the old and new values.",
    sampleLabel: "Sample data",
    events: [
      {
        id: "ev-1",
        time: "09:12 UTC",
        actor: "Dawit M.",
        initials: "DM",
        role: "Finance",
        action: "Created draft journal entry",
        target: "Draft #14",
        beforeLabel: "Status",
        beforeValue: "None",
        afterLabel: "Draft total",
        afterValue: "12,500.00",
        kind: "create",
      },
      {
        id: "ev-2",
        time: "09:28 UTC",
        actor: "Dawit M.",
        initials: "DM",
        role: "Finance",
        action: "Updated line amount",
        target: "Draft #14",
        beforeLabel: "Debit 5100",
        beforeValue: "12,500.00",
        afterLabel: "Debit 5100",
        afterValue: "14,200.00",
        kind: "edit",
      },
      {
        id: "ev-3",
        time: "10:04 UTC",
        actor: "Selam K.",
        initials: "SK",
        role: "Admin",
        action: "Posted journal entry",
        target: "JE-000041",
        beforeLabel: "Status",
        beforeValue: "draft",
        afterLabel: "Status",
        afterValue: "posted (locked)",
        kind: "post",
      },
      {
        id: "ev-4",
        time: "11:15 UTC",
        actor: "Selam K.",
        initials: "SK",
        role: "Admin",
        action: "Reversed posted entry",
        target: "JE-000041 → JE-000042",
        beforeLabel: "JE-000041",
        beforeValue: "posted",
        afterLabel: "Reversal reason",
        afterValue: "Booked to wrong month",
        kind: "reverse",
      },
      {
        id: "ev-5",
        time: "16:40 UTC",
        actor: "Selam K.",
        initials: "SK",
        role: "Admin",
        action: "Closed fiscal period",
        target: "January 2027",
        beforeLabel: "Period",
        beforeValue: "open",
        afterLabel: "Period",
        afterValue: "closed",
        kind: "close",
      },
    ],
  },
  featureBento: {
    eyebrow: "Capabilities",
    title: "Built for clear books and strict controls.",
    description:
      "Every core accounting workflow works together in one ledger—with no hidden edits and clear labels for what is coming next.",
    comingSoonLabel: "Coming soon",
    cards: [
      {
        id: "audit-trail",
        title: "Audit trail",
        description:
          "Every create, edit, post, void, role change, and close writes actor, timestamp, and before/after values to an append-only log.",
        icon: "history",
        size: "wide7",
        badge: "Core differentiator",
        detail: "Before / After JSON diff",
        comingSoon: false,
      },
      {
        id: "isolation",
        title: "Multi-company isolation",
        description:
          "Each company's records stay strictly separated at the database level with forced row-level security.",
        icon: "shield",
        size: "wide5",
        detail: "PostgreSQL forced RLS",
        comingSoon: false,
      },
      {
        id: "posting-modes",
        title: "Real-time or batch posting",
        description:
          "Post balanced entries right away, or group drafts into controlled batches with optional second-poster rules.",
        icon: "layers",
        size: "third",
        detail: "Gap-free JE- numbering",
        comingSoon: false,
      },
      {
        id: "receivables",
        title: "Receivables",
        description:
          "Track customers, sales invoices, receipts, credit notes, refunds, aging, and reconciliation.",
        icon: "arrowDownLeft",
        size: "third",
        detail: "INV · RCT · CN · RF",
        comingSoon: false,
      },
      {
        id: "payables",
        title: "Payables",
        description:
          "Manage vendors, purchase bills, payments, debit notes, duplicate checks, and payables aging.",
        icon: "arrowUpRight",
        size: "third",
        detail: "BILL · PAY · DN · RF",
        comingSoon: false,
      },
      {
        id: "tax",
        title: "VAT and withholding",
        description:
          "Configure VAT rates, input/output accounts, and payment-time withholding suggestions per vendor.",
        icon: "percent",
        size: "wide5",
        detail: "Sales & purchase VAT + WHT",
        comingSoon: false,
      },
      {
        id: "period-locking",
        title: "Period locking",
        description:
          "Manage fiscal years and periods with closing blockers for drafts and open batches, and audited reopening.",
        icon: "lock",
        size: "wide7",
        detail: "Closed months stay closed",
        comingSoon: false,
      },
      {
        id: "imports",
        title: "Imports",
        description:
          "Preview and import charts of accounts, GL opening balances, and open customer or vendor balances via CSV.",
        icon: "fileSpreadsheet",
        size: "third",
        detail: "Dry-run validation preview",
        comingSoon: false,
      },
      {
        id: "bank-recon",
        title: "Bank reconciliation",
        description:
          "Match bank accounts against ledger lines and complete reconciliations at zero difference.",
        icon: "landmark",
        size: "third",
        comingSoon: true,
      },
      {
        id: "financial-statements",
        title: "Financial statements",
        description:
          "Income statement, balance sheet, and cash flow reports built straight from the posted ledger.",
        icon: "barChart3",
        size: "third",
        comingSoon: true,
      },
    ],
  },
  howItWorks: {
    eyebrow: "How it works",
    title: "From registration to closed books in four steps.",
    description:
      "Get started cleanly with approved company access, role-based setup, and balanced entries from day one.",
    steps: [
      {
        number: "01",
        title: "Register your company",
        description:
          "Create an account, verify your email, and submit your company details.",
      },
      {
        number: "02",
        title: "We review and approve it",
        description:
          "A platform admin reviews your registration before workspace access opens.",
      },
      {
        number: "03",
        title: "Set up and invite your team",
        description:
          "Pick a chart template or import CSVs, configure fiscal years, and invite Admin or Finance users.",
      },
      {
        number: "04",
        title: "Start recording",
        description:
          "Post balanced journals, invoices, bills, and payments with every change on the audit log.",
      },
    ],
  },
  showcase: {
    eyebrow: "Product showcase",
    title: "Every workflow in one clean workspace.",
    description:
      "Switch between journals, receivables aging, vendor bills, and the append-only audit log.",
    sampleLabel: "Sample data",
    tabs: [
      {
        id: "journals",
        label: "Journal entries",
        caption:
          "Balanced double-entry journals with gap-free entry numbers, drafts, reversals, and posting status.",
      },
      {
        id: "receivables",
        label: "Receivables",
        caption:
          "Customer aging buckets with unapplied credits shown separately and drill-downs to open invoices.",
      },
      {
        id: "payables",
        label: "Payables",
        caption:
          "Vendor bills with due dates, duplicate invoice warnings, payment statuses, and VAT totals.",
      },
      {
        id: "audit",
        label: "Audit log",
        caption:
          "Append-only history recording actor, role, timestamp, action, and before/after snapshots.",
      },
    ],
  },
  accountingTrust: {
    eyebrow: "Accounting first",
    title: "Debits equal credits. Always.",
    body: "Entries must balance before they post. Posted entries can never be edited, only reversed. Closed months stay closed.",
    sampleLabel: "Sample data",
    debitLabel: "Debits",
    creditLabel: "Credits",
    balancedLabel: "Balanced",
    sampleTotal: "245,000.00",
    checklist: [
      "Entries must balance before they post",
      "Posted entries are locked",
      "Closed months stay closed",
    ],
  },
  security: {
    eyebrow: "Security and isolation",
    title: "Your data stays yours.",
    description:
      "Tenant boundaries, role checks, audit immutability, and password hashing are enforced directly on the backend and database.",
    points: [
      {
        id: "rls",
        title: "Companies are isolated at the database level.",
        description:
          "Forced PostgreSQL row-level security scopes every company-owned table to the verified session.",
        icon: "database",
      },
      {
        id: "roles",
        title: "Roles enforced on the server.",
        description:
          "Admin and Finance permissions are checked on every API route—never hidden only in the UI.",
        icon: "key",
      },
      {
        id: "audit-immutable",
        title: "An audit log nobody can edit.",
        description:
          "Database triggers enforce append-only history across creates, edits, posts, reversals, voids, and closes.",
        icon: "shieldCheck",
      },
      {
        id: "argon2",
        title: "Passwords stored with Argon2id hashing.",
        description:
          "Passwords use Argon2id and session tokens are stored only as SHA-256 hashes.",
        icon: "lock",
      },
    ],
  },
  peachtree: {
    eyebrow: "Migration",
    title: "Moving from Peachtree?",
    body: "Bring your chart of accounts, customers, vendors, and opening balances with CSV import, then run side by side before you switch. Works in birr, with VAT and withholding tax.",
    files: [
      { name: "chart_of_accounts.csv", label: "Chart" },
      { name: "customers.csv", label: "Customers" },
      { name: "vendors.csv", label: "Vendors" },
      { name: "opening_balances.csv", label: "Openings" },
    ],
    destinationLabel: "Validated preview → Posted ledger",
    bullets: [
      "Dry-run CSV validation previews catch missing codes and imbalances before anything posts.",
      "Reconcile customer and vendor opening imports directly against your GL opening entry.",
      "Built for birr workflows with sales/purchase VAT and payment-time withholding tax.",
    ],
  },
  roadmap: {
    eyebrow: "Roadmap",
    title: "What is ready now, and what comes next.",
    description:
      "We label what is already built today separately from upcoming capabilities.",
    columns: [
      {
        id: "now",
        label: "Now",
        badge: "Built",
        badgeVariant: "emerald" as const,
        items: [
          "Double-entry ledger & locked posted entries",
          "Fiscal years, periods, and closing blockers",
          "Real-time and controlled batch posting",
          "Customers, invoices, receipts & credit notes",
          "Vendors, bills, payments with withholding & debit notes",
          "Refunds, VAT, aging, statements & reconciliation",
          "CSV imports, server-side PDFs & append-only audit trail",
        ],
      },
      {
        id: "next",
        label: "Next",
        badge: "Coming soon",
        badgeVariant: "amber" as const,
        items: [
          "Bank reconciliation at zero difference",
          "Financial statements (income statement, balance sheet, cash flow)",
        ],
      },
      {
        id: "later",
        label: "Later",
        badge: "Coming soon",
        badgeVariant: "muted" as const,
        items: [
          "Subscription billing and payments",
          "Ethiopian calendar display",
        ],
      },
    ],
  },
  faq: {
    eyebrow: "FAQ",
    title: "Common questions.",
    description:
      "Straight answers about who Mizan is built for, how access works, and what is coming next.",
    items: [
      {
        id: "who",
        question: "Who is it for?",
        answer:
          "Small and growing companies—especially teams moving off desktop bookkeeping like Peachtree (Sage 50)—that want balanced double-entry books with a clear audit trail.",
      },
      {
        id: "access",
        question: "How do I get access?",
        answer:
          "Create an account, verify your email, and register your company. A platform admin reviews and approves registrations before workspace access opens.",
      },
      {
        id: "peachtree",
        question: "Can I import from Peachtree?",
        answer:
          "Yes. Export your chart of accounts, opening trial balance, open customer invoices, and open vendor bills to CSV, preview errors in dry-run mode, and import cleanly.",
      },
      {
        id: "protection",
        question: "How are my records protected?",
        answer:
          "Every company table uses forced PostgreSQL row-level security, roles are enforced server-side, passwords use Argon2id hashing, and tokens are stored only as SHA-256 hashes.",
      },
      {
        id: "mistake",
        question: "What happens when I make a mistake in a posted entry?",
        answer:
          "Posted journal entries are locked at the database level and can never be edited or deleted. Admins correct mistakes with an audited reversal entry or document void.",
      },
      {
        id: "tax",
        question: "Does it support VAT and withholding tax?",
        answer:
          "Yes. You can configure VAT rates with output and input VAT accounts for invoices and bills, plus vendor default withholding rates suggested at payment time.",
      },
      {
        id: "next",
        question: "What is coming next?",
        answer:
          "Bank reconciliation and financial statements (income statement, balance sheet, cash flow) are marked Coming soon, followed later by subscription billing and Ethiopian calendar display.",
      },
      {
        id: "pricing",
        question: "How will pricing work?",
        answer:
          "We are finalizing monthly and yearly plans. No prices are published yet—reach out through early access and we will follow up when plans are ready.",
      },
    ],
  },
  ctaBand: {
    eyebrow: "Early access",
    title: "Ready to see your books clearly?",
    description:
      "Register your company today or reach out with questions about moving your books.",
    primaryCta: "Get started",
    secondaryCta: "Contact us",
  },
  aboutStrip: {
    eyebrow: "About Mizan",
    quote:
      "Every financial change belongs on the record. Debits equal credits, posted entries stay locked, and corrections happen in the open.",
    cta: "Read our story",
    principles: [
      {
        number: "01",
        title: "Accountability",
        description:
          "Append-only history recording actor, timestamp, and before/after values.",
      },
      {
        number: "02",
        title: "Accuracy",
        description:
          "Exact decimals enforced in both application code and PostgreSQL triggers.",
      },
      {
        number: "03",
        title: "Simplicity",
        description:
          "Calm double-entry workflows with honest labels for what is built today.",
      },
    ],
  },
} as const;

export const marketingPages = {
  features: {
    meta: {
      title: "Features",
      description:
        "Double-entry ledger, receivables, payables, VAT and withholding, audit trail, roles, CSV imports, and PDF documents.",
    },
    eyebrow: "Features",
    title: "Everything built for clear, accountable books.",
    description:
      "Explore the accounting core, receivables, payables, tax controls, audit trail, and team permissions available today.",
    sections: [
      {
        id: "accounting-core",
        eyebrow: "Accounting core",
        title: "Double-entry ledger built to stay balanced.",
        description:
          "Record entries in real time or in controlled batches. Posted entries are locked at the database level and corrected only through audited reversals.",
        bullets: [
          "Chart of accounts with headers, postable accounts, and starter templates",
          "Fiscal years and periods with closing blockers for drafts and open batches",
          "Gap-free JE- entry numbers assigned at posting inside a single transaction",
          "Account ledger and trial balance reports from repeatable-read snapshots",
        ],
        mock: "journals" as const,
      },
      {
        id: "receivables",
        eyebrow: "Receivables",
        title: "Track customers, invoices, and collections.",
        description:
          "Manage customer balances against the accounts receivable control account with receipts, credit notes, refunds, and aging.",
        bullets: [
          "Sales invoices, receipts, credit notes, and customer refunds",
          "Partial or full allocations guarded against over-allocation",
          "Customer statements, receivables aging, and GL reconciliation",
          "Control account protection blocks manual journal lines on AR",
        ],
        mock: "receivables" as const,
      },
      {
        id: "payables",
        eyebrow: "Payables",
        title: "Stay on top of vendor bills and payments.",
        description:
          "Track what you owe with duplicate supplier invoice checks, payment-time withholding suggestions, debit notes, and payables aging.",
        bullets: [
          "Purchase bills, vendor payments, debit notes, and vendor refunds",
          "Duplicate supplier invoice numbers refused per vendor",
          "Due-this-week bill filters, aging buckets, and vendor statements",
          "Sub-ledger reconciliation against the accounts payable control account",
        ],
        mock: "payables" as const,
      },
      {
        id: "tax",
        eyebrow: "Tax",
        title: "VAT and withholding built into the workflow.",
        description:
          "Configure tax rates and account mappings once, then let invoices, bills, and payments calculate VAT and suggest withholding automatically.",
        bullets: [
          "Sales and purchase VAT rates with dedicated output and input accounts",
          "Vendor default withholding rates suggested at payment time",
          "Manual settlement entries supported against withholding payable",
          "Per-line rounding to two decimals with string-serialized amounts",
        ],
        mock: "tax" as const,
      },
      {
        id: "controls-audit",
        eyebrow: "Controls and audit",
        title: "Every change on an append-only record.",
        description:
          "Accountability is built into the database. Every create, edit, post, reverse, void, role change, and close records who, when, and before/after values.",
        bullets: [
          "Append-only audit log enforced with database triggers",
          "Optional second-poster requirement for batch posting",
          "Closed fiscal periods reject postings with clear blockers",
          "Forced PostgreSQL row-level security per company",
        ],
        mock: "audit" as const,
      },
      {
        id: "team-roles",
        eyebrow: "Team and roles",
        title: "Server-enforced access for every member.",
        description:
          "Invite teammates by email and assign Admin or Finance roles. Permissions are checked on every API route.",
        bullets: [
          "Multiple company memberships per user with clean switching",
          "Admin role manages settings, fiscal closing, reversals, and voids",
          "Finance role records drafts, posts entries, and reads reports",
          "7-day expiring invitations with audit history",
        ],
        mock: "roles" as const,
      },
      {
        id: "imports-pdfs",
        eyebrow: "Imports and PDFs",
        title: "Move cleanly from CSV and export ready PDFs.",
        description:
          "Preview CSV imports before writing anything to your books, and download clean PDFs for documents and partner statements.",
        bullets: [
          "Dry-run CSV imports for chart of accounts and opening balances",
          "Opening balance reconciliation checks for AR and AP",
          "PDF downloads for invoices, receipts, payment vouchers, credit and debit notes, and statements",
          "CSV export for aging reports and trial balance",
        ],
        mock: "imports" as const,
      },
    ],
  },
  pricing: {
    meta: {
      title: "Pricing",
      description:
        "Early access to Mizan. Monthly and yearly plans are being finalized with no prices published yet.",
    },
    eyebrow: "Pricing",
    title: "Early access",
    description:
      "We are finalizing monthly and yearly plans. Tell us about your company and we will get in touch.",
    card: {
      badge: "No prices published yet",
      title: "Early access to Mizan",
      description:
        "Request access for your company while we finalize monthly and yearly subscription plans.",
      cta: "Contact us",
    },
    includedTitle: "What is included today",
    included: [
      "Double-entry ledger with locked posted entries",
      "Fiscal years, periods, and closing blockers",
      "Real-time and batch posting modes",
      "Customers, sales invoices, receipts, credit notes, and refunds",
      "Vendors, purchase bills, payments with withholding, and debit notes",
      "VAT rates, account mappings, aging, statements, and reconciliation",
      "CSV imports with dry-run preview and PDF document downloads",
      "Multi-company isolation, roles, and append-only audit trail",
    ],
    comingSoonTitle: "Coming soon",
    comingSoon: [
      "Bank reconciliation",
      "Financial statements (income statement, balance sheet, cash flow)",
      "Subscription billing and payments",
      "Ethiopian calendar display",
    ],
    faqTitle: "Pricing FAQ",
    faq: [
      {
        q: "Are there published prices yet?",
        a: "No. We are still finalizing monthly and yearly plans during early access.",
      },
      {
        q: "How do billing options work once launched?",
        a: "Plans will be offered monthly or yearly. No prices or tiers are finalized yet.",
      },
      {
        q: "How do I join early access?",
        a: "Register your company or reach out through our contact page and we will follow up.",
      },
    ],
  },
  about: {
    meta: {
      title: "About",
      description:
        "Our mission is straightforward, accountable bookkeeping for growing companies.",
    },
    eyebrow: "About",
    title: "Built for accountability from the first entry.",
    description:
      "Small and growing companies deserve books where every figure traces back to a balanced entry and an uneditable record of who posted it.",
    mission: [
      "Growing companies often outgrow desktop spreadsheets and legacy accounting tools long before they can afford heavy enterprise software. When multiple people touch the books, the first question is always the same: who changed this number, and why?",
      "Mizan is built around one clear idea: every financial change belongs on the record. Debits must equal credits before anything posts, posted entries are locked forever, and corrections happen in the open through reversals and voids.",
      "Our goal is to give business owners, accountants, and auditors clean double-entry books with modern role controls, multi-company isolation, and straightforward CSV migration from desktop tools.",
    ],
    principlesTitle: "Principles",
    principles: [
      {
        title: "Accountability",
        description:
          "Every create, edit, post, void, role change, and period close writes an append-only audit entry with actor, time, and before/after values.",
      },
      {
        title: "Accuracy",
        description:
          "Balances are stored with exact decimals, checked in both service and database triggers, and reconciled against sub-ledgers.",
      },
      {
        title: "Simplicity",
        description:
          "Clear workflows, honest labels for what is built today versus coming soon, and zero unnecessary bloat.",
      },
    ],
  },
  contact: {
    meta: {
      title: "Contact",
      description: `Get in touch with the ${brand.name} team for early access or questions.`,
    },
    eyebrow: "Contact",
    title: "Get in touch.",
    description: `Reach out at ${brand.contactEmail} for early access, migration questions, or product feedback.`,
    formTitle: "Send a message",
    formDescription:
      "Submitting this form opens your email app with a prefilled message to our team.",
  },
  privacy: {
    meta: {
      title: "Privacy",
      description: `Draft privacy notice for ${brand.name}.`,
    },
    eyebrow: "Legal",
    title: "Privacy policy",
    banner: "Draft, pending legal review.",
    sections: [
      {
        heading: "Information we store",
        body: "When you create an account or register a company, we store your account profile, company metadata, and the accounting records you enter inside your isolated company workspace.",
      },
      {
        heading: "Company isolation and access",
        body: "Company accounting data is scoped per company using database row-level security. Platform staff review company metadata and status without accessing tenant ledgers.",
      },
      {
        heading: "Contact",
        body: `Questions about this draft notice can be sent to ${brand.contactEmail}.`,
      },
    ],
  },
  terms: {
    meta: {
      title: "Terms",
      description: `Draft terms of service for ${brand.name}.`,
    },
    eyebrow: "Legal",
    title: "Terms of service",
    banner: "Draft, pending legal review.",
    sections: [
      {
        heading: "Early access",
        body: "This service is currently offered in early access. Features marked Coming soon are not yet available, and subscription plans will be finalized before general availability.",
      },
      {
        heading: "Account responsibility",
        body: "Company administrators are responsible for managing team memberships, roles, and fiscal period controls within their workspace.",
      },
      {
        heading: "Contact",
        body: `Questions about these draft terms can be sent to ${brand.contactEmail}.`,
      },
    ],
  },
  notFound: {
    eyebrow: "404",
    title: "Page not found.",
    description:
      "The page you requested does not exist or may have moved. Head back to the home page to continue exploring.",
    cta: "Back to home",
  },
} as const;
