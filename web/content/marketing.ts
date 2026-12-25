import { brand } from "@/config/brand";

export const marketingNav = {
  items: [
    { label: "Features", href: brand.links.features },
    { label: "How it works", href: brand.links.howItWorks },
    { label: "Security", href: brand.links.security },
    { label: "Pricing", href: brand.links.pricing },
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
  securityStub: {
    eyebrow: "Security and isolation",
    title: "Your data stays yours.",
    description:
      "Companies are isolated at the database level. Roles are enforced on the server, the audit log is append-only, and passwords use Argon2id hashing.",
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
  },
  contact: {
    meta: {
      title: "Contact",
      description: `Get in touch with the ${brand.name} team for early access or questions.`,
    },
    eyebrow: "Contact",
    title: "Get in touch.",
    description: `Reach out at ${brand.contactEmail} for early access, migration questions, or product feedback.`,
  },
  privacy: {
    meta: {
      title: "Privacy",
      description: `Draft privacy notice for ${brand.name}.`,
    },
    eyebrow: "Legal",
    title: "Privacy policy",
    banner: "Draft, pending legal review.",
    body: "This placeholder outlines where our finalized privacy notice will appear before public launch. It describes how account, company, and accounting records are handled and kept isolated per company.",
  },
  terms: {
    meta: {
      title: "Terms",
      description: `Draft terms of service for ${brand.name}.`,
    },
    eyebrow: "Legal",
    title: "Terms of service",
    banner: "Draft, pending legal review.",
    body: "This placeholder outlines where our finalized terms of service will appear before public launch. Subscription terms, monthly and yearly billing details, and acceptable use policies will be finalized prior to general availability.",
  },
  notFound: {
    eyebrow: "404",
    title: "Page not found.",
    description:
      "The page you requested does not exist or may have moved. Head back to the home page to continue exploring.",
    cta: "Back to home",
  },
} as const;
