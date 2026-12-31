import { ReconciliationPage } from "@/components/reconciliations";

export default async function ReconciliationRoute({
  params,
}: {
  params: Promise<{ id: string }>;
}) {
  const { id } = await params;
  return <ReconciliationPage id={id} />;
}
