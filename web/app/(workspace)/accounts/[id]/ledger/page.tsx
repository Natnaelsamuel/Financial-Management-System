import { AccountLedger } from "@/components/accounting-reports";

export default async function LedgerPage({
  params,
}: {
  params: Promise<{ id: string }>;
}) {
  return <AccountLedger id={(await params).id} />;
}
