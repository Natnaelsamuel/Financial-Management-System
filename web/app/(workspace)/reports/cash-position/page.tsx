import { CashPositionPage } from "@/components/banking-reports";

export default async function CashPositionRoute({
  searchParams,
}: {
  searchParams: Promise<{ as_of?: string }>;
}) {
  const sp = await searchParams;
  return <CashPositionPage initialAsOf={sp.as_of ?? ""} />;
}
