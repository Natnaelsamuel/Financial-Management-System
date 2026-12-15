import { CustomerEditPage } from "@/components/customers";

export default async function EditCustomerPage({
  params,
}: {
  params: Promise<{ id: string }>;
}) {
  return <CustomerEditPage id={(await params).id} />;
}
