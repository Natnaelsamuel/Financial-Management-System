import type { Metadata } from "next";
import { Mail } from "lucide-react";
import { ContactForm } from "@/components/marketing/contact-form";
import {
  Container,
  MkButton,
  Section,
  SectionHeading,
} from "@/components/marketing/primitives";
import { Reveal } from "@/components/marketing/reveal";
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
  const page = marketingPages.contact;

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
          <div className="mt-8">
            <MkButton
              href={`mailto:${brand.contactEmail}`}
              variant="darkPrimary"
              size="lg"
            >
              <Mail className="size-4" aria-hidden="true" />
              {brand.contactEmail}
            </MkButton>
          </div>
        </Container>
      </Section>

      <Section tone="light">
        <Container className="max-w-2xl">
          <Reveal>
            <div className="rounded-[var(--mk-radius-card)] border border-[var(--mk-border)] bg-[var(--mk-card)] p-6 shadow-[var(--mk-shadow-sm)] sm:p-8">
              <h2 className="mk-heading text-xl font-bold text-[var(--mk-text)]">
                {page.formTitle}
              </h2>
              <p className="mt-2 text-sm text-[var(--mk-text-muted)]">
                {page.formDescription}
              </p>
              <div className="mt-6">
                <ContactForm />
              </div>
            </div>
          </Reveal>
        </Container>
      </Section>
    </>
  );
}
