import { DebitNoteForm } from "@/components/debit-notes";

export default async function EditDebitNotePage({
  params,
}: {
  params: Promise<{ id: string }>;
}) {
  const { id } = await params;
  return <DebitNoteForm id={id} />;
}
