import type { Metadata } from "next";
import { HeroSection } from "@/components/marketing/hero-section";
import {
  Container,
  Section,
  SectionHeading,
} from "@/components/marketing/primitives";
import { Reveal } from "@/components/marketing/reveal";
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
      <HeroSection />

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
