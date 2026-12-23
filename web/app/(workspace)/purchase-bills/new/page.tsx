import { PurchaseBillEditor } from "@/components/purchase-bill-editor";

export default async function NewPurchaseBillPage({
  searchParams,
}: {
  searchParams: Promise<{ copy?: string | string[] }>;
}) {
  const { copy } = await searchParams;
  const copyFrom = Array.isArray(copy) ? copy[0] : copy;
  return <PurchaseBillEditor copyFrom={copyFrom} />;
}
