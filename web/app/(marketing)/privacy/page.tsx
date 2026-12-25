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
  return (
    <>
      <Section tone="dark" className="py-16 sm:py-20">
        <Container>
          <SectionHeading
            eyebrow={marketingPages.privacy.eyebrow}
            title={marketingPages.privacy.title}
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
            {marketingPages.privacy.banner}
          </div>
          <p className="text-base leading-relaxed text-[var(--mk-text-muted)]">
            {marketingPages.privacy.body}
          </p>
        </Container>
      </Section>
    </>
  );
}
