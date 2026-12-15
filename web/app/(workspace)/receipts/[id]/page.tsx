import { ReceiptDetailView } from "@/components/receipts";

export default async function ReceiptDetailPage({
  params,
}: {
  params: Promise<{ id: string }>;
}) {
  const { id } = await params;
  return <ReceiptDetailView id={id} />;
}
