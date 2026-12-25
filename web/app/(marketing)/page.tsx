import type { Metadata } from "next";
import { AccountabilitySection } from "@/components/marketing/accountability-section";
import { CapabilityStrip } from "@/components/marketing/capability-strip";
import { FeatureBentoSection } from "@/components/marketing/feature-bento-section";
import { HeroSection } from "@/components/marketing/hero-section";
import { HowItWorksSection } from "@/components/marketing/how-it-works-section";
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
      <CapabilityStrip />
      <AccountabilitySection />
      <FeatureBentoSection />
      <HowItWorksSection />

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
