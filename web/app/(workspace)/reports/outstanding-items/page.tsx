import { OutstandingItemsPage } from "@/components/banking-reports";

export default async function OutstandingItemsRoute({
  searchParams,
}: {
  searchParams: Promise<{ bank_account_id?: string; as_of?: string }>;
}) {
  const sp = await searchParams;
  return (
    <OutstandingItemsPage
      initialBankAccountId={sp.bank_account_id ?? ""}
      initialAsOf={sp.as_of ?? ""}
    />
  );
}
