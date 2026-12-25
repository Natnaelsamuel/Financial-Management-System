import type { Metadata } from "next";
import { CtaBand } from "@/components/marketing/cta-band";
import {
  Container,
  Section,
  SectionHeading,
} from "@/components/marketing/primitives";
import { Reveal } from "@/components/marketing/reveal";
import { marketingPages } from "@/content/marketing";

export const metadata: Metadata = {
  title: marketingPages.about.meta.title,
  description: marketingPages.about.meta.description,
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
        <Container className="max-w-3xl">
          <Reveal>
            <div className="space-y-5 text-base leading-relaxed text-[var(--mk-text-muted)] sm:text-lg">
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
            <h2 className="mk-h2 text-[var(--mk-text)]">
              {page.principlesTitle}
            </h2>
          </Reveal>
          <div className="mt-10 grid gap-5 md:grid-cols-3">
            {page.principles.map((principle, index) => (
              <Reveal key={principle.title} delay={index * 0.08}>
                <article className="h-full rounded-[var(--mk-radius-card)] border border-[var(--mk-border)] bg-[var(--mk-bg)] p-6">
                  <h3 className="mk-heading text-lg font-bold text-[var(--mk-text)]">
                    {principle.title}
                  </h3>
                  <p className="mt-2.5 text-sm leading-relaxed text-[var(--mk-text-muted)]">
                    {principle.description}
                  </p>
                </article>
              </Reveal>
            ))}
          </div>
        </Container>
      </Section>

      <CtaBand />
    </>
  );
}
