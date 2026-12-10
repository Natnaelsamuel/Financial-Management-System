import { JournalBatchPage } from "@/components/journal-batches";

export default async function BatchPage({
  params,
}: {
  params: Promise<{ id: string }>;
}) {
  return <JournalBatchPage id={(await params).id} />;
}
