import type { Metadata } from "next";
import { CheckCircle2, Clock } from "lucide-react";
import {
  Container,
  EditorialPageHeader,
  MkBadge,
  MkButton,
  Section,
} from "@/components/marketing/primitives";
import { Reveal } from "@/components/marketing/reveal";
import { brand } from "@/config/brand";
import { marketingPages } from "@/content/marketing";

export const metadata: Metadata = {
  title: marketingPages.pricing.meta.title,
  description: marketingPages.pricing.meta.description,
  alternates: { canonical: "/pricing" },
  openGraph: {
    title: marketingPages.pricing.meta.title,
    description: marketingPages.pricing.meta.description,
    url: "/pricing",
  },
};

export default function PricingPage() {
  const page = marketingPages.pricing;

  return (
    <>
      <EditorialPageHeader
        eyebrow={page.eyebrow}
        title={page.title}
        description={page.description}
      />

      <Section tone="light">
        <Container className="max-w-4xl">
          <Reveal>
            <div className="rounded-[var(--mk-radius-card)] border border-[var(--mk-ink)]/15 bg-[var(--mk-card)] p-8 shadow-[var(--mk-shadow-sm)] sm:p-10">
              <MkBadge variant="emerald">{page.card.badge}</MkBadge>
              <h2 className="mk-heading mt-4 text-2xl font-bold tracking-[-0.02em] text-[var(--mk-ink)] sm:text-3xl">
                {page.card.title}
              </h2>
              <p className="mt-3 max-w-2xl text-base leading-relaxed text-[var(--mk-text-muted)]">
                {page.card.description}
              </p>
              <div className="mt-7 flex flex-wrap gap-3">
                <MkButton href={brand.links.contact} variant="ink" size="lg">
                  {page.card.cta}
                </MkButton>
                <MkButton
                  href={brand.links.signup}
                  variant="secondary"
                  size="lg"
                >
                  Get started
                </MkButton>
              </div>
            </div>
          </Reveal>

          <div className="mt-10 overflow-hidden rounded-[var(--mk-radius-card)] border border-[var(--mk-border)] bg-[var(--mk-border)]">
            <div className="grid gap-px md:grid-cols-2">
              <div className="bg-[var(--mk-card)] p-6 sm:p-8">
                <h2 className="mk-heading text-lg font-bold text-[var(--mk-ink)]">
                  {page.includedTitle}
                </h2>
                <ul className="mt-4 space-y-2.5">
                  {page.included.map((item) => (
                    <li
                      key={item}
                      className="flex items-start gap-2.5 text-sm leading-relaxed text-[var(--mk-text-muted)]"
                    >
                      <CheckCircle2
                        className="mt-0.5 size-4 shrink-0 text-[var(--mk-emerald)]"
                        aria-hidden="true"
                      />
                      <span>{item}</span>
                    </li>
                  ))}
                </ul>
              </div>

              <div className="bg-[#f3f4f1] p-6 sm:p-8">
                <div className="flex items-center justify-between gap-2">
                  <h2 className="mk-heading text-lg font-bold text-[var(--mk-ink)]">
                    {page.comingSoonTitle}
                  </h2>
                  <MkBadge variant="comingSoon">Coming soon</MkBadge>
                </div>
                <ul className="mt-4 space-y-2.5">
                  {page.comingSoon.map((item) => (
                    <li
                      key={item}
                      className="flex items-start gap-2.5 text-sm leading-relaxed text-[var(--mk-text-muted)]"
                    >
                      <Clock
                        className="mt-0.5 size-4 shrink-0 text-[var(--mk-text-muted)]"
                        aria-hidden="true"
                      />
                      <span>{item}</span>
                    </li>
                  ))}
                </ul>
              </div>
            </div>
          </div>

          <Reveal delay={0.08}>
            <div className="mt-14">
              <h2 className="mk-heading text-xl font-bold text-[var(--mk-ink)]">
                {page.faqTitle}
              </h2>
              <dl className="mt-5 divide-y divide-[var(--mk-border)] border-y border-[var(--mk-border)]">
                {page.faq.map((item) => (
                  <div key={item.q} className="py-5">
                    <dt className="text-sm font-semibold text-[var(--mk-ink)] sm:text-base">
                      {item.q}
                    </dt>
                    <dd className="mt-1.5 text-sm leading-relaxed text-[var(--mk-text-muted)]">
                      {item.a}
                    </dd>
                  </div>
                ))}
              </dl>
            </div>
          </Reveal>
        </Container>
      </Section>
    </>
  );
}
