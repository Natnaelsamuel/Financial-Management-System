import { BankRegisterPage } from "@/components/banking-reports";

export default async function BankAccountRegisterRoute({
  params,
}: {
  params: Promise<{ id: string }>;
}) {
  const { id } = await params;
  return <BankRegisterPage id={id} />;
}
