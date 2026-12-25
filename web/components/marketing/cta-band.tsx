import { ArrowRight } from "lucide-react";
import { brand } from "@/config/brand";
import { marketingHome } from "@/content/marketing";
import { Container, MkButton, Section, SectionHeading } from "./primitives";
import { Reveal } from "./reveal";

export function CtaBand() {
  const cta = marketingHome.ctaBand;

  return (
    <Section tone="dark" className="py-20 sm:py-24">
      <Container>
        <Reveal>
          <div className="flex flex-col gap-8 lg:flex-row lg:items-end lg:justify-between">
            <SectionHeading
              eyebrow={cta.eyebrow}
              title={cta.title}
              description={cta.description}
              tone="dark"
            />
            <div className="flex shrink-0 flex-wrap gap-3">
              <MkButton
                href={brand.links.signup}
                variant="darkPrimary"
                size="lg"
              >
                {cta.primaryCta}
                <ArrowRight className="size-4" aria-hidden="true" />
              </MkButton>
              <MkButton
                href={brand.links.contact}
                variant="darkSecondary"
                size="lg"
              >
                {cta.secondaryCta}
              </MkButton>
            </div>
          </div>
        </Reveal>
      </Container>
    </Section>
  );
}
