import { LoginForm } from "@/components/auth-forms";
import { returnPath } from "@/lib/routes";

export default async function LoginPage({ searchParams }: PageProps<"/login">) {
  const { next, notice } = await searchParams;
  return (
    <LoginForm
      next={returnPath(typeof next === "string" ? next : null)}
      connectionNotice={notice === "connection"}
    />
  );
}
