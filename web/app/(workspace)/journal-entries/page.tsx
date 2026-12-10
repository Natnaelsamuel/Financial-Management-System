import { JournalEntries } from "@/components/journal-entries";

export default async function JournalEntriesPage({
  searchParams,
}: {
  searchParams: Promise<{ status?: string | string[] }>;
}) {
  const { status } = await searchParams;
  return (
    <JournalEntries
      initialStatus={
        status === "draft" || status === "posted" ? status : undefined
      }
    />
  );
}
