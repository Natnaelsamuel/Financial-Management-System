import Link from "next/link";
import { brand } from "@/config/brand";
import { marketingFooter } from "@/content/marketing";
import { BrandMark, Container } from "./primitives";

export function MarketingFooter() {
  const year = new Date().getFullYear();

  return (
    <footer className="border-t border-[var(--mk-border)] bg-white py-14 text-[var(--mk-text)]">
      <Container>
        <div className="grid gap-10 md:grid-cols-[1.6fr_repeat(3,1fr)]">
          <div className="max-w-xs">
            <Link
              href={brand.links.home}
              className="mk-heading mk-focus-light inline-flex min-h-[44px] items-center gap-2.5 rounded-md text-[19px] font-bold tracking-[-0.025em] text-[var(--mk-ink)]"
            >
              <BrandMark tone="dark" />
              <span>{brand.name}</span>
            </Link>
            <p className="mt-4 text-sm leading-relaxed text-[var(--mk-text-muted)]">
              {brand.tagline}
            </p>
            <a
              href={`mailto:${brand.contactEmail}`}
              className="mk-focus-light mt-3 inline-flex min-h-[44px] items-center rounded-md text-sm font-semibold text-[var(--mk-emerald)] hover:underline"
            >
              {brand.contactEmail}
            </a>
          </div>

          {marketingFooter.columns.map((column) => (
            <div key={column.heading}>
              <h2 className="mk-eyebrow text-[var(--mk-text)]">
                {column.heading}
              </h2>
              <ul className="mt-3 space-y-0.5">
                {column.links.map((link) => (
                  <li key={link.href}>
                    <Link
                      href={link.href}
                      className="mk-focus-light inline-flex min-h-[44px] items-center rounded-md text-sm text-[var(--mk-text-muted)] transition-colors hover:text-[var(--mk-ink)]"
                    >
                      {link.label}
                    </Link>
                  </li>
                ))}
              </ul>
            </div>
          ))}
        </div>

        <div className="mt-12 flex flex-col gap-2 border-t border-[var(--mk-border)] pt-6 text-xs text-[var(--mk-text-muted)] sm:flex-row sm:items-center sm:justify-between">
          <p>{marketingFooter.copyright(year)}</p>
          <p>{brand.legalNote}</p>
        </div>
      </Container>
    </footer>
  );
}
