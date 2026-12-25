import {
  EditorialPageHeader,
  MkButton,
} from "@/components/marketing/primitives";
import { brand } from "@/config/brand";
import { marketingPages } from "@/content/marketing";

export default function MarketingNotFound() {
  return (
    <EditorialPageHeader
      eyebrow={marketingPages.notFound.eyebrow}
      title={marketingPages.notFound.title}
      description={marketingPages.notFound.description}
    >
      <MkButton href={brand.links.home} variant="ink" size="lg">
        {marketingPages.notFound.cta}
      </MkButton>
    </EditorialPageHeader>
  );
}
