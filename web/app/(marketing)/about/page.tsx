import type { Metadata } from "next";
import { CtaBand } from "@/components/marketing/cta-band";
import {
  Container,
  EditorialPageHeader,
  Section,
} from "@/components/marketing/primitives";
import { Reveal } from "@/components/marketing/reveal";
import { marketingPages } from "@/content/marketing";

export const metadata: Metadata = {
  title: marketingPages.about.meta.title,
  description: marketingPages.about.meta.description,
  alternates: { canonical: "/about" },
  openGraph: {
    title: marketingPages.about.meta.title,
    description: marketingPages.about.meta.description,
    url: "/about",
  },
};

export default function AboutPage() {
  const page = marketingPages.about;

  return (
    <>
      <EditorialPageHeader
        eyebrow={page.eyebrow}
        title={page.title}
        description={page.description}
      />

      <Section tone="light">
        <Container className="max-w-3xl">
          <Reveal>
            <div className="space-y-6 text-base leading-[1.75] text-[var(--mk-text-muted)] sm:text-lg">
              {page.mission.map((paragraph) => (
                <p key={paragraph}>{paragraph}</p>
              ))}
            </div>
          </Reveal>
        </Container>
      </Section>

      <Section tone="card">
        <Container>
          <Reveal>
            <p className="mk-eyebrow mb-3 text-[var(--mk-emerald)]">
              How we build
            </p>
            <h2 className="mk-h2 text-[var(--mk-ink)]">
              {page.principlesTitle}
            </h2>
          </Reveal>
          <div className="mt-10 grid divide-y divide-[var(--mk-border)] border-y border-[var(--mk-border)] md:grid-cols-3 md:divide-x md:divide-y-0">
            {page.principles.map((principle, index) => (
              <article
                key={principle.title}
                className="py-7 md:px-7 md:first:pl-0 md:last:pr-0"
              >
                <Reveal delay={index * 0.06} y={14}>
                  <span className="mk-mono text-xs font-semibold text-[var(--mk-emerald)]">
                    {String(index + 1).padStart(2, "0")}
                  </span>
                  <h3 className="mk-heading mt-3 text-xl font-bold tracking-[-0.02em] text-[var(--mk-ink)]">
                    {principle.title}
                  </h3>
                  <p className="mt-2.5 text-sm leading-relaxed text-[var(--mk-text-muted)]">
                    {principle.description}
                  </p>
                </Reveal>
              </article>
            ))}
          </div>
        </Container>
      </Section>

      <CtaBand />
    </>
  );
}
