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
  title: marketingPages.contact.meta.title,
  description: marketingPages.contact.meta.description,
  openGraph: {
    title: marketingPages.contact.meta.title,
    description: marketingPages.contact.meta.description,
    url: "/contact",
  },
};

export default function ContactPage() {
  return (
    <Section tone="dark">
      <Container>
        <SectionHeading
          eyebrow={marketingPages.contact.eyebrow}
          title={marketingPages.contact.title}
          description={marketingPages.contact.description}
          tone="dark"
          as="h1"
        />
        <div className="mt-8">
          <MkButton
            href={`mailto:${brand.contactEmail}`}
            variant="darkPrimary"
            size="lg"
          >
            {brand.contactEmail}
          </MkButton>
        </div>
      </Container>
    </Section>
  );
}
