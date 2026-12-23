import { PurchaseBillEditor } from "@/components/purchase-bill-editor";

export default async function EditPurchaseBillPage({
  params,
}: {
  params: Promise<{ id: string }>;
}) {
  const { id } = await params;
  return <PurchaseBillEditor id={id} />;
}
