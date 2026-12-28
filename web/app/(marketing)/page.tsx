import type { Metadata } from "next";
import dynamic from "next/dynamic";
import { CapabilityStrip } from "@/components/marketing/capability-strip";
import { HeroSection } from "@/components/marketing/hero-section";
import { marketingHome } from "@/content/marketing";

const AccountabilitySection = dynamic(() =>
  import("@/components/marketing/accountability-section").then(
    (mod) => mod.AccountabilitySection,
  ),
);
const FeatureBentoSection = dynamic(() =>
  import("@/components/marketing/feature-bento-section").then(
    (mod) => mod.FeatureBentoSection,
  ),
);
const HowItWorksSection = dynamic(() =>
  import("@/components/marketing/how-it-works-section").then(
    (mod) => mod.HowItWorksSection,
  ),
);
const ProductShowcaseSection = dynamic(() =>
  import("@/components/marketing/product-showcase-section").then(
    (mod) => mod.ProductShowcaseSection,
  ),
);
const AccountingTrustSection = dynamic(() =>
  import("@/components/marketing/accounting-trust-section").then(
    (mod) => mod.AccountingTrustSection,
  ),
);
const SecuritySection = dynamic(() =>
  import("@/components/marketing/security-section").then(
    (mod) => mod.SecuritySection,
  ),
);
const PeachtreeSection = dynamic(() =>
  import("@/components/marketing/peachtree-section").then(
    (mod) => mod.PeachtreeSection,
  ),
);
const AboutStripSection = dynamic(() =>
  import("@/components/marketing/about-strip-section").then(
    (mod) => mod.AboutStripSection,
  ),
);
const RoadmapSection = dynamic(() =>
  import("@/components/marketing/roadmap-section").then(
    (mod) => mod.RoadmapSection,
  ),
);
const FaqSection = dynamic(() =>
  import("@/components/marketing/faq-section").then((mod) => mod.FaqSection),
);
const CtaBand = dynamic(() =>
  import("@/components/marketing/cta-band").then((mod) => mod.CtaBand),
);

export const metadata: Metadata = {
  title: { absolute: marketingHome.meta.title },
  description: marketingHome.meta.description,
  alternates: { canonical: "/" },
  openGraph: {
    title: marketingHome.meta.title,
    description: marketingHome.meta.description,
    url: "/",
  },
  twitter: {
    card: "summary_large_image",
    title: marketingHome.meta.title,
    description: marketingHome.meta.description,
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
