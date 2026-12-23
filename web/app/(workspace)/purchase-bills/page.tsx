import { PurchaseBills } from "@/components/purchase-bills";
import type { PurchaseBill } from "@/lib/partners";

function firstParam(val?: string | string[]) {
  return Array.isArray(val) ? val[0] : val;
}

export default async function PurchaseBillsPage({
  searchParams,
}: {
  searchParams: Promise<{
    status?: string | string[];
    vendor_id?: string | string[];
    due_from?: string | string[];
    due_to?: string | string[];
  }>;
}) {
  const params = await searchParams;
  const rawStatus = firstParam(params.status);
  const initialStatus =
    rawStatus === "draft" || rawStatus === "posted" || rawStatus === "void"
      ? (rawStatus as PurchaseBill["status"])
      : undefined;
  return (
    <PurchaseBills
      initialStatus={initialStatus}
      initialVendorId={firstParam(params.vendor_id)}
      initialDueFrom={firstParam(params.due_from)}
      initialDueTo={firstParam(params.due_to)}
    />
  );
}
