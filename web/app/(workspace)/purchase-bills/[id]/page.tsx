import { PurchaseBillPage } from "@/components/purchase-bills";

export default async function PurchaseBillDetailPage({
  params,
}: {
  params: Promise<{ id: string }>;
}) {
  const { id } = await params;
  return <PurchaseBillPage id={id} />;
}
