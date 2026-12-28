import Link from "next/link";
import { brand } from "@/config/brand";

export default function GlobalNotFound() {
  return (
    <div className="flex min-h-svh flex-col items-center justify-center bg-[#f6f7f5] px-6 py-20 text-center text-[#0f172a]">
      <div className="max-w-lg rounded-2xl border border-[#e2e5e0] bg-white p-8 shadow-[0_20px_50px_-28px_rgba(11,18,32,0.16)] sm:p-12">
        <p className="font-mono text-[11px] font-semibold tracking-[0.14em] text-[#0e7c66] uppercase">
          404
        </p>
        <h1 className="mt-3 text-3xl font-bold tracking-[-0.03em] text-[#0b1220] sm:text-4xl">
          Page not found
        </h1>
        <p className="mt-4 text-base leading-relaxed text-[#4b5563]">
          The page you are looking for does not exist or may have moved.
        </p>
        <div className="mt-8 flex flex-wrap items-center justify-center gap-3">
          <Link
            href={brand.links.home}
            className="inline-flex min-h-[44px] items-center justify-center rounded-lg bg-[#0b1220] px-6 text-sm font-semibold text-white transition-colors hover:bg-[#1a2538] focus-visible:ring-2 focus-visible:ring-[#0e7c66] focus-visible:ring-offset-2 focus-visible:outline-none"
          >
            Back to home
          </Link>
          <Link
            href={brand.links.login}
            className="inline-flex min-h-[44px] items-center justify-center rounded-lg border border-[#c8cec5] bg-white px-6 text-sm font-semibold text-[#0b1220] transition-colors hover:bg-[#f6f7f5] focus-visible:ring-2 focus-visible:ring-[#0e7c66] focus-visible:ring-offset-2 focus-visible:outline-none"
          >
            Sign in
          </Link>
        </div>
      </div>
    </div>
  );
}
