import type { Metadata } from "next";
import Link from "next/link";
import { CheckCircle2 } from "lucide-react";
import { CtaBand } from "@/components/marketing/cta-band";
import {
  MockAgingTable,
  MockAuditFeed,
  MockBillsList,
  MockImportPdfCard,
  MockJournalList,
  MockRoleMatrix,
  MockTaxBreakdown,
} from "@/components/marketing/mocks";
import {
  Container,
  EditorialPageHeader,
  Section,
} from "@/components/marketing/primitives";
import { Reveal } from "@/components/marketing/reveal";
import { marketingPages } from "@/content/marketing";

export const metadata: Metadata = {
  title: marketingPages.features.meta.title,
  description: marketingPages.features.meta.description,
  alternates: { canonical: "/features" },
  openGraph: {
    title: marketingPages.features.meta.title,
    description: marketingPages.features.meta.description,
    url: "/features",
  },
};

const mockMap = {
  journals: MockJournalList,
  receivables: MockAgingTable,
  payables: MockBillsList,
  tax: MockTaxBreakdown,
  audit: MockAuditFeed,
  roles: MockRoleMatrix,
  imports: MockImportPdfCard,
} as const;

export default function FeaturesPage() {
  const page = marketingPages.features;

  return (
    <>
      <EditorialPageHeader
        eyebrow={page.eyebrow}
        title={page.title}
        description={page.description}
      />

      <Section tone="light" className="py-14 sm:py-20">
        <Container>
          <div className="grid gap-12 lg:grid-cols-[210px_1fr] lg:items-start lg:gap-14">
            {/* Sticky documentation-style section index */}
            <aside className="hidden lg:sticky lg:top-24 lg:block">
              <p className="mk-eyebrow mb-3 text-[var(--mk-text-muted)]">
                On this page
              </p>
              <nav
                aria-label="Feature sections"
                className="border-l border-[var(--mk-border)]"
              >
                {page.sections.map((area, index) => (
                  <Link
                    key={area.id}
                    href={`#${area.id}`}
                    className="mk-focus-light flex min-h-[38px] items-center gap-2 border-l-2 border-transparent pl-3.5 text-sm font-medium text-[var(--mk-text-muted)] transition-colors hover:border-[var(--mk-emerald)] hover:text-[var(--mk-ink)]"
                  >
                    <span className="mk-mono text-[11px] text-[var(--mk-emerald)]">
                      {String(index + 1).padStart(2, "0")}
                    </span>
                    <span>{area.eyebrow}</span>
                  </Link>
                ))}
              </nav>
            </aside>

            <div className="divide-y divide-[var(--mk-border)]">
              {page.sections.map((area, index) => {
                const MockVisual = mockMap[area.mock];
                return (
                  <article
                    key={area.id}
                    id={area.id}
                    className="scroll-mt-24 py-12 first:pt-0 last:pb-0 sm:py-16"
                  >
                    <Reveal>
                      <div className="max-w-2xl">
                        <p className="mk-eyebrow text-[var(--mk-emerald)]">
                          {String(index + 1).padStart(2, "0")} / {area.eyebrow}
                        </p>
                        <h2 className="mk-h2 mt-3 text-[var(--mk-ink)]">
                          {area.title}
                        </h2>
                        <p className="mt-3 text-base leading-relaxed text-[var(--mk-text-muted)]">
                          {area.description}
                        </p>
                      </div>

                      <ul className="mt-6 grid gap-2.5 sm:grid-cols-2">
                        {area.bullets.map((bullet) => (
                          <li
                            key={bullet}
                            className="flex items-start gap-2.5 text-sm leading-relaxed text-[var(--mk-text-muted)]"
                          >
                            <CheckCircle2
                              className="mt-0.5 size-4 shrink-0 text-[var(--mk-emerald)]"
                              aria-hidden="true"
                            />
                            <span>{bullet}</span>
                          </li>
                        ))}
                      </ul>

                      <div className="mt-8">
                        <MockVisual />
                      </div>
                    </Reveal>
                  </article>
                );
              })}
            </div>
          </div>
        </Container>
      </Section>

      <CtaBand />
    </>
  );
}
