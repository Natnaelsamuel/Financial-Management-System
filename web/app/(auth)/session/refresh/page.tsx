import { SessionRefresh } from "@/components/auth-forms";
import { returnPath } from "@/lib/routes";

export default async function RefreshPage({
  searchParams,
}: PageProps<"/session/refresh">) {
  const { next } = await searchParams;
  return (
    <SessionRefresh next={returnPath(typeof next === "string" ? next : null)} />
  );
}
