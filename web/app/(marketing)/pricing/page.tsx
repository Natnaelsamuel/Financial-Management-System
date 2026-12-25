import type { Metadata } from "next";
import {
  Container,
  MkButton,
  Section,
  SectionHeading,
} from "@/components/marketing/primitives";
import { brand } from "@/config/brand";
import { marketingPages } from "@/content/marketing";

export const metadata: Metadata = {
  title: marketingPages.pricing.meta.title,
  description: marketingPages.pricing.meta.description,
  openGraph: {
    title: marketingPages.pricing.meta.title,
    description: marketingPages.pricing.meta.description,
    url: "/pricing",
  },
};

export default function PricingPage() {
  return (
    <Section tone="dark">
      <Container>
        <SectionHeading
          eyebrow={marketingPages.pricing.eyebrow}
          title={marketingPages.pricing.title}
          description={marketingPages.pricing.description}
          tone="dark"
          as="h1"
        />
        <div className="mt-8">
          <MkButton href={brand.links.contact} variant="darkPrimary" size="lg">
            Contact us
          </MkButton>
        </div>
      </Container>
    </Section>
  );
}
