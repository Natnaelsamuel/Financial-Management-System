import { SalesInvoicePage } from "@/components/sales-invoices";

export default async function SalesInvoiceDetailPage({
  params,
}: {
  params: Promise<{ id: string }>;
}) {
  return <SalesInvoicePage id={(await params).id} />;
}
