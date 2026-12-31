import { BankStatementsPage } from "@/components/bank-statements";

export default async function BankAccountStatementsRoute({
  params,
}: {
  params: Promise<{ id: string }>;
}) {
  const { id } = await params;
  return <BankStatementsPage id={id} />;
}
