import { CreditNoteEditor } from "@/components/credit-notes";

export default async function EditCreditNotePage({
  params,
}: {
  params: Promise<{ id: string }>;
}) {
  const { id } = await params;
  return <CreditNoteEditor id={id} />;
}
