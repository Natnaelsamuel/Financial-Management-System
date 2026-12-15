import { SalesInvoiceEditor } from "@/components/sales-invoice-editor";

export default async function NewSalesInvoicePage({
  searchParams,
}: {
  searchParams: Promise<{ copy?: string | string[] }>;
}) {
  const { copy } = await searchParams;
  const copyFrom = Array.isArray(copy) ? copy[0] : copy;
  return <SalesInvoiceEditor copyFrom={copyFrom} />;
}
