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
  howItWorksStub: {
    eyebrow: "How it works",
    title: "From registration to closed books in four steps.",
    description:
      "Register your company, wait for approval, configure your chart and team, and start recording balanced entries.",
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
