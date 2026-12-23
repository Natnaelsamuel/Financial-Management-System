import { RefundDetail } from "@/components/refunds";

export default async function RefundDetailPage({
  params,
}: {
  params: Promise<{ id: string }>;
}) {
  const { id } = await params;
  return <RefundDetail id={id} />;
}
