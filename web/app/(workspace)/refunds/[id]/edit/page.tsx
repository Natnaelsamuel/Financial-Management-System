import { RefundForm } from "@/components/refunds";

export default async function EditRefundPage({
  params,
}: {
  params: Promise<{ id: string }>;
}) {
  const { id } = await params;
  return <RefundForm id={id} />;
}
