import type { Metadata } from "next";
import { AboutStripSection } from "@/components/marketing/about-strip-section";
import { AccountabilitySection } from "@/components/marketing/accountability-section";
import { AccountingTrustSection } from "@/components/marketing/accounting-trust-section";
import { CapabilityStrip } from "@/components/marketing/capability-strip";
import { CtaBand } from "@/components/marketing/cta-band";
import { FaqSection } from "@/components/marketing/faq-section";
import { FeatureBentoSection } from "@/components/marketing/feature-bento-section";
import { HeroSection } from "@/components/marketing/hero-section";
import { HowItWorksSection } from "@/components/marketing/how-it-works-section";
import { PeachtreeSection } from "@/components/marketing/peachtree-section";
import { ProductShowcaseSection } from "@/components/marketing/product-showcase-section";
import { RoadmapSection } from "@/components/marketing/roadmap-section";
import { SecuritySection } from "@/components/marketing/security-section";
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
      <ProductShowcaseSection />
      <AccountingTrustSection />
      <SecuritySection />
      <PeachtreeSection />
      <AboutStripSection />
      <RoadmapSection />
      <FaqSection />
      <CtaBand />
    </>
  );
}
