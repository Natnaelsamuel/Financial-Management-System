import type { Metadata } from "next";
import {
  Container,
  Section,
  SectionHeading,
} from "@/components/marketing/primitives";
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

export default function FeaturesPage() {
  return (
    <Section tone="dark">
      <Container>
        <SectionHeading
          eyebrow={marketingPages.features.eyebrow}
          title={marketingPages.features.title}
          description={marketingPages.features.description}
          tone="dark"
          as="h1"
        />
      </Container>
    </Section>
  );
}
