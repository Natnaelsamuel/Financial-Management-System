import { JournalEntry } from "@/components/journal-entries";

export default async function JournalEntryPage({
  params,
}: {
  params: Promise<{ id: string }>;
}) {
  return <JournalEntry id={(await params).id} />;
}
