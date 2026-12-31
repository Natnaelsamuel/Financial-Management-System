import { ReconciliationSetupPage } from "@/components/reconciliation-setup";

export default async function BankAccountReconciliationSetupRoute({
  params,
}: {
  params: Promise<{ id: string }>;
}) {
  const { id } = await params;
  return <ReconciliationSetupPage id={id} />;
}
