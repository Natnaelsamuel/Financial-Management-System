import Image from "next/image";
import type { ReactNode } from "react";
import { Brand, ThemeToggle } from "@/components/chrome";
import { text } from "@/lib/i18n";

export default function AuthLayout({ children }: { children: ReactNode }) {
  return (
    <div className="grid min-h-svh lg:grid-cols-[minmax(0,0.94fr)_minmax(0,1.06fr)]">
      <section className="flex min-w-0 flex-col px-6 pb-8 sm:px-10 lg:px-12">
        <header className="flex min-h-[88px] items-center justify-between gap-4">
          <Brand />
          <ThemeToggle />
        </header>
        <main className="mx-auto flex w-full max-w-[408px] flex-1 flex-col justify-center pt-8 pb-14 sm:pb-[88px]">
          {children}
        </main>
      </section>
      <aside className="hidden p-3.5 pl-0 lg:flex" aria-hidden="true">
        <div className="auth-art relative flex w-full items-end overflow-hidden rounded-2xl shadow-sm">
          <Image
            src="/architecture.jpg"
            alt=""
            fill
            sizes="53vw"
            preload
            className="-z-10 object-cover object-[62%_center] opacity-80 grayscale"
          />
          <div className="relative max-w-[585px] px-10 pb-12 text-white xl:px-[60px] xl:pb-[58px]">
            <p className="max-w-[440px] text-[clamp(2.6rem,4.6vw,4.65rem)] leading-[1.02] font-semibold tracking-[-0.065em]">
              {text.heroTitle}
            </p>
            <p className="mt-5 max-w-sm text-[15px] leading-6 text-[#e4eee7] sm:text-base">
              {text.heroDescription}
            </p>
          </div>
        </div>
      </aside>
    </div>
  );
}
