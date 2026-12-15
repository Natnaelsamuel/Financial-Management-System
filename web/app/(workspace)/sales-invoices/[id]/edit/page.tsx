import { SalesInvoiceEditor } from "@/components/sales-invoice-editor";

export default async function EditSalesInvoicePage({
  params,
}: {
  params: Promise<{ id: string }>;
}) {
  return <SalesInvoiceEditor id={(await params).id} />;
}
