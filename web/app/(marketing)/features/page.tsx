import type { Metadata } from "next";
import { CheckCircle2 } from "lucide-react";
import { CtaBand } from "@/components/marketing/cta-band";
import {
  MockAgingTable,
  MockAuditFeed,
  MockBillsList,
  MockJournalList,
} from "@/components/marketing/mocks";
import {
  Container,
  Section,
  SectionHeading,
} from "@/components/marketing/primitives";
import { Reveal } from "@/components/marketing/reveal";
import { marketingPages } from "@/content/marketing";

export const metadata: Metadata = {
  title: marketingPages.features.meta.title,
  description: marketingPages.features.meta.description,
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
  audit: MockAuditFeed,
} as const;

export default function FeaturesPage() {
  const page = marketingPages.features;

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

      {page.sections.map((area, index) => {
        const MockVisual = mockMap[area.mock];
        const tone = index % 2 === 0 ? "light" : "card";
        const reversed = index % 2 === 1;
        return (
          <Section key={area.id} id={area.id} tone={tone}>
            <Container>
              <div className="grid items-center gap-10 lg:grid-cols-2 lg:gap-14">
                <Reveal className={reversed ? "lg:order-2" : undefined}>
                  <SectionHeading
                    eyebrow={area.eyebrow}
                    title={area.title}
                    description={area.description}
                  />
                  <ul className="mt-6 space-y-2.5">
                    {area.bullets.map((bullet) => (
                      <li
                        key={bullet}
                        className="flex items-start gap-2.5 text-sm leading-relaxed text-[var(--mk-text-muted)] sm:text-base"
                      >
                        <CheckCircle2
                          className="mt-0.5 size-4 shrink-0 text-[var(--mk-emerald)]"
                          aria-hidden="true"
                        />
                        <span>{bullet}</span>
                      </li>
                    ))}
                  </ul>
                </Reveal>
                <Reveal
                  delay={0.08}
                  className={reversed ? "lg:order-1" : undefined}
                >
                  <MockVisual />
                </Reveal>
              </div>
            </Container>
          </Section>
        );
      })}

      <CtaBand />
    </>
  );
}
