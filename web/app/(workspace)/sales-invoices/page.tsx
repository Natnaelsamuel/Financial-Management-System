import { SalesInvoices } from "@/components/sales-invoices";

export default async function SalesInvoicesPage({
  searchParams,
}: {
  searchParams: Promise<{ status?: string | string[] }>;
}) {
  const { status } = await searchParams;
  return (
    <SalesInvoices
      initialStatus={
        status === "draft" || status === "posted" || status === "void"
          ? status
          : undefined
      }
    />
  );
}
