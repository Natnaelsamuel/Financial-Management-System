import { EditBankTransaction } from "@/components/bank-transactions";

export default async function EditBankTransactionPage({
  params,
}: {
  params: Promise<{ id: string }>;
}) {
  const { id } = await params;
  return <EditBankTransaction id={id} />;
}
