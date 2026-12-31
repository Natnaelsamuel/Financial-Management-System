import { ReconciliationsListPage } from "@/components/reconciliations";

export default async function BankAccountReconciliationsRoute({
  params,
}: {
  params: Promise<{ id: string }>;
}) {
  const { id } = await params;
  return <ReconciliationsListPage id={id} />;
}
