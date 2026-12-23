import { VendorEditPage } from "@/components/vendors";

export default async function EditVendorPage({
  params,
}: {
  params: Promise<{ id: string }>;
}) {
  const { id } = await params;
  return <VendorEditPage id={id} />;
}
