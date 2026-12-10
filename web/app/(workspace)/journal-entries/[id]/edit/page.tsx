import { JournalEntryEditor } from "@/components/journal-editor";

export default async function EditJournalEntryPage({
  params,
}: {
  params: Promise<{ id: string }>;
}) {
  return <JournalEntryEditor id={(await params).id} />;
}
