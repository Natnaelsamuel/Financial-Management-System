import type { Metadata } from "next";
import {
  Container,
  Section,
  SectionHeading,
} from "@/components/marketing/primitives";
import { marketingPages } from "@/content/marketing";

export const metadata: Metadata = {
  title: marketingPages.about.meta.title,
  description: marketingPages.about.meta.description,
  openGraph: {
    title: marketingPages.about.meta.title,
    description: marketingPages.about.meta.description,
    url: "/about",
  },
};

export default function AboutPage() {
  return (
    <Section tone="dark">
      <Container>
        <SectionHeading
          eyebrow={marketingPages.about.eyebrow}
          title={marketingPages.about.title}
          description={marketingPages.about.description}
          tone="dark"
          as="h1"
        />
      </Container>
    </Section>
  );
}
