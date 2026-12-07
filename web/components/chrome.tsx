"use client";

import Link from "next/link";
import { LoaderCircle, Moon, Sun, WalletCards } from "lucide-react";
import { useTheme } from "next-themes";
import { Button } from "@/components/ui/button";
import { text } from "@/lib/i18n";

export function Brand() {
  return (
    <Link
      href="/"
      className="flex min-w-0 items-center gap-2.5 font-semibold tracking-tight"
    >
      <span className="inline-flex size-9 shrink-0 items-center justify-center rounded-lg bg-primary text-primary-foreground shadow-xs">
        <WalletCards className="size-[19px]" aria-hidden="true" />
      </span>
      <span className="text-[13px] leading-tight sm:text-sm">{text.brand}</span>
    </Link>
  );
}

export function ThemeToggle() {
  const { resolvedTheme, setTheme } = useTheme();
  return (
    <Button
      type="button"
      variant="outline"
      size="icon"
      aria-label={text.theme}
      title={text.theme}
      onClick={() => setTheme(resolvedTheme === "dark" ? "light" : "dark")}
    >
      <Moon aria-hidden="true" className="dark:hidden" />
      <Sun aria-hidden="true" className="hidden dark:block" />
    </Button>
  );
}

export function Loading({ label = text.loading }: { label?: string }) {
  return (
    <div
      role="status"
      className="flex items-center justify-center gap-2.5 py-12 text-sm text-muted-foreground"
    >
      <LoaderCircle aria-hidden="true" className="size-4 animate-spin" />
      {label}
    </div>
  );
}
