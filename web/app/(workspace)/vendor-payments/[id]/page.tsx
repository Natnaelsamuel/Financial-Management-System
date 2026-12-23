import { VendorPaymentDetail } from "@/components/vendor-payments";

export default async function VendorPaymentDetailPage({
  params,
}: {
  params: Promise<{ id: string }>;
}) {
  const { id } = await params;
  return <VendorPaymentDetail id={id} />;
}
