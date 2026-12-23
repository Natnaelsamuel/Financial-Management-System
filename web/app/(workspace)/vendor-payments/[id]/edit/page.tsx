import { VendorPaymentForm } from "@/components/vendor-payments";

export default async function EditVendorPaymentPage({
  params,
}: {
  params: Promise<{ id: string }>;
}) {
  const { id } = await params;
  return <VendorPaymentForm id={id} />;
}
