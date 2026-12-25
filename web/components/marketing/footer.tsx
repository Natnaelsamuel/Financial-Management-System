import Link from "next/link";
import { Scale } from "lucide-react";
import { brand } from "@/config/brand";
import { marketingFooter } from "@/content/marketing";
import { Container } from "./primitives";

export function MarketingFooter() {
  const year = new Date().getFullYear();

  return (
    <footer className="border-t border-white/10 bg-[var(--mk-ink)] py-14 text-[var(--mk-dark-text)]">
      <Container>
        <div className="grid gap-10 md:grid-cols-[1.5fr_repeat(3,1fr)]">
          <div className="max-w-xs">
            <Link
              href={brand.links.home}
              className="mk-heading mk-focus inline-flex items-center gap-2.5 rounded-lg text-lg font-bold text-[var(--mk-dark-text)]"
            >
              <span className="inline-flex size-8 items-center justify-center rounded-lg bg-[var(--mk-emerald-bright)]/15 text-[var(--mk-emerald-bright)] ring-1 ring-[var(--mk-emerald-bright)]/30">
                <Scale className="size-4" aria-hidden="true" />
              </span>
              <span>{brand.name}</span>
            </Link>
            <p className="mt-4 text-sm leading-relaxed text-[var(--mk-dark-muted)]">
              {brand.tagline}
            </p>
            <a
              href={`mailto:${brand.contactEmail}`}
              className="mk-focus mt-4 inline-flex min-h-[44px] items-center rounded-md text-sm font-medium text-[var(--mk-emerald-bright)] hover:underline"
            >
              {brand.contactEmail}
            </a>
          </div>

          {marketingFooter.columns.map((column) => (
            <div key={column.heading}>
              <h2 className="mk-heading text-xs font-semibold tracking-wider text-[var(--mk-dark-text)] uppercase">
                {column.heading}
              </h2>
              <ul className="mt-3 space-y-1">
                {column.links.map((link) => (
                  <li key={link.href}>
                    <Link
                      href={link.href}
                      className="mk-focus inline-flex min-h-[44px] items-center rounded-md text-sm text-[var(--mk-dark-muted)] transition-colors hover:text-[var(--mk-dark-text)]"
                    >
                      {link.label}
                    </Link>
                  </li>
                ))}
              </ul>
            </div>
          ))}
        </div>

        <div className="mt-12 flex flex-col gap-2 border-t border-white/10 pt-6 text-xs text-[var(--mk-dark-muted)] sm:flex-row sm:items-center sm:justify-between">
          <p>{marketingFooter.copyright(year)}</p>
          <p>{brand.legalNote}</p>
        </div>
      </Container>
    </footer>
  );
}
