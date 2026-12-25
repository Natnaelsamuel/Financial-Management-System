import type { Metadata } from "next";
import {
  Container,
  MkBadge,
  Section,
  SectionHeading,
} from "@/components/marketing/primitives";
import { marketingPages } from "@/content/marketing";

export const metadata: Metadata = {
  title: marketingPages.privacy.meta.title,
  description: marketingPages.privacy.meta.description,
  openGraph: {
    title: marketingPages.privacy.meta.title,
    description: marketingPages.privacy.meta.description,
    url: "/privacy",
  },
};

export default function PrivacyPage() {
  const page = marketingPages.privacy;

  return (
    <>
      <Section tone="dark" className="py-16 sm:py-20">
        <Container>
          <SectionHeading
            eyebrow={page.eyebrow}
            title={page.title}
            tone="dark"
            as="h1"
          />
        </Container>
      </Section>
      <Section tone="light">
        <Container className="max-w-3xl">
          <div
            role="status"
            className="mb-8 rounded-2xl border border-[var(--mk-warning)]/40 bg-[var(--mk-warning-soft)] px-5 py-4 text-sm font-medium text-[var(--mk-warning-ink)]"
          >
            <MkBadge variant="amber" className="mr-2">
              Draft
            </MkBadge>
            {page.banner}
          </div>
          <div className="space-y-8">
            {page.sections.map((section) => (
              <section key={section.heading}>
                <h2 className="mk-heading text-xl font-bold text-[var(--mk-text)]">
                  {section.heading}
                </h2>
                <p className="mt-2.5 text-base leading-relaxed text-[var(--mk-text-muted)]">
                  {section.body}
                </p>
              </section>
            ))}
          </div>
        </Container>
      </Section>
    </>
  );
}
