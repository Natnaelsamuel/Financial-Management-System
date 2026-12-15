import { CreditNoteDetailView } from "@/components/credit-notes";

export default async function CreditNoteDetailPage({
  params,
}: {
  params: Promise<{ id: string }>;
}) {
  const { id } = await params;
  return <CreditNoteDetailView id={id} />;
}
