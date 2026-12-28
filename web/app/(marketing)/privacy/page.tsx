import type { Metadata } from "next";
import {
  Container,
  EditorialPageHeader,
  MkBadge,
  Section,
} from "@/components/marketing/primitives";
import { marketingPages } from "@/content/marketing";

export const metadata: Metadata = {
  title: marketingPages.privacy.meta.title,
  description: marketingPages.privacy.meta.description,
  alternates: { canonical: "/privacy" },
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
      <EditorialPageHeader eyebrow={page.eyebrow} title={page.title} />
      <Section tone="light">
        <Container className="max-w-3xl">
          <div
            role="status"
            className="mb-8 rounded-xl border border-[var(--mk-warning)]/40 bg-[var(--mk-warning-soft)] px-5 py-4 text-sm font-medium text-[var(--mk-warning-ink)]"
          >
            <MkBadge variant="amber" className="mr-2">
              Draft
            </MkBadge>
            {page.banner}
          </div>
          <div className="space-y-8 divide-y divide-[var(--mk-border)]">
            {page.sections.map((section) => (
              <section key={section.heading} className="pt-8 first:pt-0">
                <h2 className="mk-heading text-xl font-bold text-[var(--mk-ink)]">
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
