import Link from "next/link";
import type { ReactNode } from "react";
import {
  ArrowLeft,
  CheckCircle2,
  History,
  Scale,
  ShieldCheck,
} from "lucide-react";
import { ThemeToggle } from "@/components/chrome";
import { brand } from "@/config/brand";

function MizanMark({
  tone = "auto",
  className = "size-5 shrink-0",
}: {
  tone?: "auto" | "light";
  className?: string;
}) {
  const barClass = tone === "light" ? "fill-white" : "fill-foreground";
  const accentClass =
    tone === "light" ? "fill-[#34d399]" : "fill-[#0e7c66] dark:fill-[#34d399]";
  return (
    <svg
      aria-hidden="true"
      viewBox="0 0 24 24"
      className={className}
      fill="none"
    >
      <rect x="2" y="5" width="13" height="3.2" rx="1" className={barClass} />
      <rect
        x="9"
        y="10.4"
        width="13"
        height="3.2"
        rx="1"
        className={accentClass}
      />
      <rect
        x="2"
        y="15.8"
        width="20"
        height="3.2"
        rx="1"
        className={barClass}
      />
    </svg>
  );
}

const sampleLines = [
  { account: "Bank", debit: "115,000.00", credit: "—" },
  { account: "Sales", debit: "—", credit: "100,000.00" },
  { account: "VAT payable", debit: "—", credit: "15,000.00" },
] as const;

const highlights = [
  {
    icon: ShieldCheck,
    label: "Forced PostgreSQL tenant isolation",
  },
  {
    icon: History,
    label: "Append-only audit trail on every change",
  },
  {
    icon: Scale,
    label: "Exact decimal double-entry balance",
  },
] as const;

export default function AuthLayout({ children }: { children: ReactNode }) {
  return (
    <div className="auth-canvas grid min-h-svh lg:grid-cols-[minmax(0,1fr)_minmax(0,1.04fr)]">
      <section className="flex min-w-0 flex-col px-5 pb-6 sm:px-10 lg:px-12">
        <header className="flex min-h-[76px] items-center justify-between gap-4 sm:min-h-[84px]">
          <Link
            href={brand.links.home}
            className="inline-flex min-h-[44px] items-center gap-2.5 rounded-md text-[19px] font-bold tracking-[-0.03em] text-foreground transition-opacity hover:opacity-80 focus-visible:ring-2 focus-visible:ring-ring/50 focus-visible:outline-none"
          >
            <MizanMark />
            <span>{brand.name}</span>
          </Link>

          <div className="flex items-center gap-2.5">
            <Link
              href={brand.links.home}
              className="hidden min-h-[40px] items-center gap-1.5 rounded-md px-3 text-xs font-medium text-muted-foreground transition-colors hover:bg-muted/70 hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring/50 focus-visible:outline-none sm:inline-flex"
            >
              <ArrowLeft className="size-3.5" aria-hidden="true" />
              Back to site
            </Link>
            <ThemeToggle />
          </div>
        </header>

        <main className="mx-auto flex w-full max-w-[436px] flex-1 flex-col justify-center py-6 sm:py-10">
          <div className="rounded-2xl border border-border/90 bg-card p-6 shadow-[0_24px_56px_-32px_rgba(11,18,32,0.18),0_4px_12px_-6px_rgba(11,18,32,0.06)] sm:p-9 dark:border-border dark:shadow-[0_24px_60px_-30px_rgba(0,0,0,0.72)]">
            {children}
          </div>
        </main>

        <footer className="mx-auto flex w-full max-w-[436px] flex-wrap items-center justify-between gap-3 pt-2 text-xs text-muted-foreground">
          <p>
            © {new Date().getFullYear()} {brand.name}
          </p>
          <div className="flex items-center gap-4">
            <Link
              href={brand.links.privacy}
              className="transition-colors hover:text-foreground"
            >
              Privacy
            </Link>
            <Link
              href={brand.links.terms}
              className="transition-colors hover:text-foreground"
            >
              Terms
            </Link>
          </div>
        </footer>
      </section>

      <aside className="hidden p-3.5 pl-0 lg:flex" aria-hidden="true">
        <div className="auth-art relative flex w-full flex-col justify-between overflow-hidden rounded-[22px] border border-white/10 p-10 text-white shadow-[0_28px_70px_-30px_rgba(11,18,32,0.55)] xl:p-12">
          {/* Top label */}
          <div className="flex items-center justify-between gap-4">
            <span className="inline-flex items-center gap-2 rounded-full border border-white/12 bg-white/[0.05] px-3 py-1 font-mono text-[10.5px] font-semibold tracking-[0.14em] text-[#cbd5e1] uppercase">
              <span className="size-1.5 rounded-full bg-[#34d399]" />
              Double-entry cloud accounting
            </span>
            <span className="inline-flex items-center gap-2 text-xs font-medium text-white/55">
              <MizanMark tone="light" className="size-4 opacity-80" />
              {brand.name}
            </span>
          </div>

          {/* Center editorial showcase: honest Sample data ledger & audit preview */}
          <div className="my-auto py-8">
            <div className="mx-auto max-w-[470px]">
              {/* Crisp paper ledger card */}
              <div className="overflow-hidden rounded-xl border border-white/15 bg-white text-[#0b1220] shadow-[0_30px_60px_-24px_rgba(0,0,0,0.65)]">
                <div className="flex items-center justify-between gap-3 border-b border-[#e2e5e0] bg-[#f8f9f7] px-4 py-2.5">
                  <div className="flex items-center gap-1.5">
                    <span className="size-2 rounded-full bg-[#d4d8d1]" />
                    <span className="size-2 rounded-full bg-[#d4d8d1]" />
                    <span className="size-2 rounded-full bg-[#d4d8d1]" />
                  </div>
                  <span className="font-mono text-[10px] font-semibold tracking-wider text-[#4b5563] uppercase">
                    Sample data
                  </span>
                </div>

                <div className="p-5">
                  <div className="flex items-center justify-between gap-3">
                    <div>
                      <p className="font-mono text-[10px] font-semibold tracking-[0.14em] text-[#0e7c66] uppercase">
                        Posted · JE-000042
                      </p>
                      <p className="mt-0.5 text-[15px] font-semibold tracking-[-0.02em] text-[#0b1220]">
                        Sales entry & VAT
                      </p>
                    </div>
                    <span className="inline-flex items-center gap-1 rounded-md border border-[#0e7c66]/30 bg-[#0e7c66]/10 px-2 py-0.5 font-mono text-[10.5px] font-semibold text-[#0e7c66]">
                      <CheckCircle2 className="size-3" />
                      Balanced
                    </span>
                  </div>

                  <div className="mt-4 border-y border-[#0b1220]/12">
                    <div className="grid grid-cols-[1.2fr_1fr_1fr] border-b border-[#e2e5e0] bg-[#f8f9f7] px-3 py-1.5 font-mono text-[9.5px] font-semibold tracking-wider text-[#64748b] uppercase">
                      <span>Account</span>
                      <span className="text-right">Debit</span>
                      <span className="text-right">Credit</span>
                    </div>
                    <div className="divide-y divide-[#e2e5e0]">
                      {sampleLines.map((line) => (
                        <div
                          key={line.account}
                          className="grid grid-cols-[1.2fr_1fr_1fr] items-center px-3 py-2 text-[12.5px]"
                        >
                          <span className="font-medium text-[#0b1220]">
                            {line.account}
                          </span>
                          <span className="text-right font-mono text-[12px] text-[#0b1220] tabular-nums">
                            {line.debit}
                          </span>
                          <span className="text-right font-mono text-[12px] text-[#0b1220] tabular-nums">
                            {line.credit}
                          </span>
                        </div>
                      ))}
                    </div>
                    <div className="grid grid-cols-[1.2fr_1fr_1fr] items-center border-t-2 border-double border-[#0b1220]/20 bg-[#f8f9f7] px-3 py-2 font-mono text-[11.5px] font-bold text-[#0b1220] tabular-nums">
                      <span className="text-[9.5px] font-semibold tracking-wider text-[#64748b] uppercase">
                        Totals
                      </span>
                      <span className="text-right">115,000.00</span>
                      <span className="text-right">115,000.00</span>
                    </div>
                  </div>
                </div>
              </div>

              {/* Offset audit trail toast card */}
              <div className="mt-3 ml-6 flex items-center gap-3 rounded-xl border border-white/14 bg-[#121c2e]/95 px-4 py-3 shadow-[0_22px_44px_-22px_rgba(0,0,0,0.7)] backdrop-blur-md">
                <span className="inline-flex size-8 shrink-0 items-center justify-center rounded-lg bg-[#34d399]/15 font-mono text-[11px] font-bold text-[#34d399] ring-1 ring-[#34d399]/25">
                  SK
                </span>
                <div className="min-w-0 flex-1">
                  <p className="font-mono text-[9.5px] font-semibold tracking-[0.14em] text-[#34d399] uppercase">
                    Audit log
                  </p>
                  <p className="truncate text-[12.5px] font-medium text-white">
                    Selam K. posted JE-000042
                  </p>
                </div>
                <span className="hidden shrink-0 rounded border border-white/12 bg-white/[0.06] px-2 py-0.5 font-mono text-[10px] text-[#cbd5e1] xl:inline">
                  draft → locked
                </span>
              </div>

              {/* Headline copy */}
              <div className="mt-9">
                <p className="text-[clamp(1.75rem,2.5vw,2.35rem)] leading-[1.08] font-semibold tracking-[-0.035em] text-white">
                  {brand.tagline}
                </p>
                <p className="mt-3 text-[14.5px] leading-relaxed text-[#b7c4d6]">
                  {brand.description}
                </p>
              </div>
            </div>
          </div>

          {/* Bottom built capabilities strip */}
          <div className="grid gap-3 border-t border-white/10 pt-5 sm:grid-cols-3">
            {highlights.map(({ icon: Icon, label }) => (
              <div key={label} className="flex items-start gap-2.5">
                <Icon
                  className="mt-0.5 size-4 shrink-0 text-[#34d399]"
                  aria-hidden="true"
                />
                <span className="text-[12px] leading-snug text-[#cbd5e1]">
                  {label}
                </span>
              </div>
            ))}
          </div>
        </div>
      </aside>
    </div>
  );
}
