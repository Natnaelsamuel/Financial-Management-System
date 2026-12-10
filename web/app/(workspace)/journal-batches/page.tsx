import { JournalBatches } from "@/components/journal-batches";

export default async function JournalBatchesPage({
  searchParams,
}: {
  searchParams: Promise<{ status?: string | string[] }>;
}) {
  const { status } = await searchParams;
  return (
    <JournalBatches initialStatus={status === "open" ? status : undefined} />
  );
}
