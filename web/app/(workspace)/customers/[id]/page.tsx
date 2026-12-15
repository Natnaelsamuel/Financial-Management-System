import { CustomerDetail } from "@/components/customers";

export default async function CustomerDetailPage({
  params,
}: {
  params: Promise<{ id: string }>;
}) {
  return <CustomerDetail id={(await params).id} />;
}
