import type { MetadataRoute } from "next";
import { brand } from "@/config/brand";

export default function robots(): MetadataRoute.Robots {
  const base = brand.siteUrl.replace(/\/+$/, "");
  return {
    rules: {
      userAgent: "*",
      allow: [
        "/",
        "/features",
        "/pricing",
        "/about",
        "/contact",
        "/privacy",
        "/terms",
      ],
      disallow: [
        "/api/",
        "/dashboard",
        "/accounts",
        "/fiscal-years",
        "/journal-entries",
        "/journal-batches",
        "/trial-balance",
        "/opening-balances",
        "/customers",
        "/vendors",
        "/sales-invoices",
        "/purchase-bills",
        "/receipts",
        "/vendor-payments",
        "/credit-notes",
        "/debit-notes",
        "/refunds",
        "/reports",
        "/settings",
        "/team",
        "/company-settings",
        "/company-setup",
        "/audit-log",
        "/companies",
        "/awaiting-approval",
        "/platform",
      ],
    },
    sitemap: `${base}/sitemap.xml`,
  };
}
