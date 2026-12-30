import { BankTransactionDetail } from "@/components/bank-transactions";

export default async function BankTransactionDetailPage({
  params,
}: {
  params: Promise<{ id: string }>;
}) {
  const { id } = await params;
  return <BankTransactionDetail id={id} />;
}
