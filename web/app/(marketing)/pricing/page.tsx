import type { Metadata } from "next";
import { CheckCircle2, Clock } from "lucide-react";
import {
  Container,
  MkBadge,
  MkButton,
  Section,
  SectionHeading,
} from "@/components/marketing/primitives";
import { Reveal } from "@/components/marketing/reveal";
import { brand } from "@/config/brand";
import { marketingPages } from "@/content/marketing";

export const metadata: Metadata = {
  title: marketingPages.pricing.meta.title,
  description: marketingPages.pricing.meta.description,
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
      <Section tone="dark" className="py-16 sm:py-24">
        <Container>
          <SectionHeading
            eyebrow={page.eyebrow}
            title={page.title}
            description={page.description}
            tone="dark"
            as="h1"
          />
        </Container>
      </Section>

      <Section tone="light">
        <Container className="max-w-4xl">
          <Reveal>
            <div className="rounded-[var(--mk-radius-card)] border border-[var(--mk-border)] bg-[var(--mk-card)] p-8 shadow-[var(--mk-shadow-lg)]">
              <MkBadge variant="emerald">{page.card.badge}</MkBadge>
              <h2 className="mk-heading mt-4 text-2xl font-bold text-[var(--mk-text)] sm:text-3xl">
                {page.card.title}
              </h2>
              <p className="mt-3 max-w-2xl text-base leading-relaxed text-[var(--mk-text-muted)]">
                {page.card.description}
              </p>
              <div className="mt-6 flex flex-wrap gap-3">
                <MkButton
                  href={brand.links.contact}
                  variant="primary"
                  size="lg"
                >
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

          <div className="mt-10 grid gap-6 md:grid-cols-2">
            <Reveal delay={0.05}>
              <div className="h-full rounded-[var(--mk-radius-card)] border border-[var(--mk-border)] bg-[var(--mk-card)] p-6 shadow-[var(--mk-shadow-sm)]">
                <h2 className="mk-heading text-lg font-bold text-[var(--mk-text)]">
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
            </Reveal>

            <Reveal delay={0.1}>
              <div className="h-full rounded-[var(--mk-radius-card)] border border-dashed border-[#d1d5db] bg-[#f3f5f8] p-6">
                <div className="flex items-center justify-between gap-2">
                  <h2 className="mk-heading text-lg font-bold text-[var(--mk-text)]">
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
            </Reveal>
          </div>

          <Reveal delay={0.12}>
            <div className="mt-12">
              <h2 className="mk-heading text-xl font-bold text-[var(--mk-text)]">
                {page.faqTitle}
              </h2>
              <dl className="mt-5 divide-y divide-[var(--mk-border)] rounded-[var(--mk-radius-card)] border border-[var(--mk-border)] bg-[var(--mk-card)]">
                {page.faq.map((item) => (
                  <div key={item.q} className="p-5">
                    <dt className="text-sm font-semibold text-[var(--mk-text)] sm:text-base">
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
