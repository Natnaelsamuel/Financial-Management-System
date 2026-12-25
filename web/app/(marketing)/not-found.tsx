import {
  Container,
  MkButton,
  Section,
  SectionHeading,
} from "@/components/marketing/primitives";
import { brand } from "@/config/brand";
import { marketingPages } from "@/content/marketing";

export default function MarketingNotFound() {
  return (
    <Section tone="dark" className="py-28 sm:py-36">
      <Container>
        <SectionHeading
          eyebrow={marketingPages.notFound.eyebrow}
          title={marketingPages.notFound.title}
          description={marketingPages.notFound.description}
          tone="dark"
          as="h1"
        />
        <div className="mt-8">
          <MkButton href={brand.links.home} variant="darkPrimary" size="lg">
            {marketingPages.notFound.cta}
          </MkButton>
        </div>
      </Container>
    </Section>
  );
}
