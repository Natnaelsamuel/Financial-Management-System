export const brand = {
  name: "Mizan",
  tagline: "Books you can trust. Every change on the record.",
  description:
    "Cloud accounting for growing companies. A double-entry ledger, receivables, payables, and an append-only audit trail that shows who did what, and when.",
  contactEmail: "hello@example.test",
  siteUrl: process.env.NEXT_PUBLIC_SITE_URL ?? "http://localhost:3000",
  legalNote: "Draft legal pages pending legal review.",
  links: {
    home: "/",
    features: "/features",
    howItWorks: "/#how-it-works",
    security: "/#security",
    pricing: "/pricing",
    about: "/about",
    contact: "/contact",
    privacy: "/privacy",
    terms: "/terms",
    login: "/login",
    signup: "/signup",
    app: "/dashboard",
  },
} as const;
