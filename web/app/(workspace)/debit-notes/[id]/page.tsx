import { DebitNoteDetail } from "@/components/debit-notes";

export default async function DebitNoteDetailPage({
  params,
}: {
  params: Promise<{ id: string }>;
}) {
  const { id } = await params;
  return <DebitNoteDetail id={id} />;
}
