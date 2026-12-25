import { brand } from "@/config/brand";
import { marketingHome } from "@/content/marketing";
import { Container, MkButton, Section, SectionHeading } from "./primitives";
import { Reveal } from "./reveal";

export function CtaBand() {
  const cta = marketingHome.ctaBand;

  return (
    <Section tone="dark" className="relative overflow-hidden py-20 sm:py-24">
      <div
        aria-hidden="true"
        className="mk-hero-grid pointer-events-none absolute inset-0 opacity-60"
      />
      <div
        aria-hidden="true"
        className="mk-hero-glow pointer-events-none absolute top-[-180px] left-1/2 size-[520px] -translate-x-1/2 rounded-full"
      />
      <Container className="relative">
        <Reveal>
          <SectionHeading
            eyebrow={cta.eyebrow}
            title={cta.title}
            description={cta.description}
            tone="dark"
            align="center"
          />
          <div className="mt-9 flex flex-wrap justify-center gap-3">
            <MkButton href={brand.links.signup} variant="darkPrimary" size="lg">
              {cta.primaryCta}
            </MkButton>
            <MkButton
              href={brand.links.contact}
              variant="darkSecondary"
              size="lg"
            >
              {cta.secondaryCta}
            </MkButton>
          </div>
        </Reveal>
      </Container>
    </Section>
  );
}
