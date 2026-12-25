import type { Metadata } from "next";
import {
  Container,
  MkButton,
  Section,
  SectionHeading,
} from "@/components/marketing/primitives";
import { Reveal } from "@/components/marketing/reveal";
import { brand } from "@/config/brand";
import { marketingHome } from "@/content/marketing";

export const metadata: Metadata = {
  title: { absolute: marketingHome.meta.title },
  description: marketingHome.meta.description,
  openGraph: {
    title: marketingHome.meta.title,
    description: marketingHome.meta.description,
    url: "/",
  },
};

export default function HomePage() {
  return (
    <>
      <Section tone="dark" className="relative overflow-hidden py-24 sm:py-32">
        <div
          aria-hidden="true"
          className="mk-hero-grid pointer-events-none absolute inset-0"
        />
        <div
          aria-hidden="true"
          className="mk-hero-glow pointer-events-none absolute top-[-180px] right-[-120px] size-[560px] rounded-full"
        />
        <Container className="relative">
          <Reveal>
            <SectionHeading
              eyebrow={marketingHome.hero.eyebrow}
              title={marketingHome.hero.headline}
              description={marketingHome.hero.subhead}
              tone="dark"
              as="h1"
            />
            <div className="mt-9 flex flex-wrap gap-3">
              <MkButton
                href={brand.links.signup}
                variant="darkPrimary"
                size="lg"
              >
                {marketingHome.hero.primaryCta}
              </MkButton>
              <MkButton
                href={brand.links.howItWorks}
                variant="darkSecondary"
                size="lg"
              >
                {marketingHome.hero.secondaryCta}
              </MkButton>
            </div>
          </Reveal>
        </Container>
      </Section>

      <Section id="how-it-works" tone="light">
        <Container>
          <Reveal>
            <SectionHeading
              eyebrow={marketingHome.howItWorksStub.eyebrow}
              title={marketingHome.howItWorksStub.title}
              description={marketingHome.howItWorksStub.description}
            />
          </Reveal>
        </Container>
      </Section>

      <Section id="security" tone="dark">
        <Container>
          <Reveal>
            <SectionHeading
              eyebrow={marketingHome.securityStub.eyebrow}
              title={marketingHome.securityStub.title}
              description={marketingHome.securityStub.description}
              tone="dark"
            />
          </Reveal>
        </Container>
      </Section>
    </>
  );
}
