"use client";

import Link from "next/link";
import { useEffect, useState } from "react";
import { Menu, Scale, X } from "lucide-react";
import { brand } from "@/config/brand";
import { marketingNav } from "@/content/marketing";
import { cn } from "@/lib/utils";
import { Container, MkButton } from "./primitives";

export function MarketingNavbar({ signedIn }: { signedIn: boolean }) {
  const [scrolled, setScrolled] = useState(false);
  const [menuOpen, setMenuOpen] = useState(false);

  useEffect(() => {
    const onScroll = () => setScrolled(window.scrollY > 40);
    onScroll();
    window.addEventListener("scroll", onScroll, { passive: true });
    return () => window.removeEventListener("scroll", onScroll);
  }, []);

  useEffect(() => {
    if (!menuOpen) return;
    const onKeyDown = (event: KeyboardEvent) => {
      if (event.key === "Escape") setMenuOpen(false);
    };
    window.addEventListener("keydown", onKeyDown);
    return () => window.removeEventListener("keydown", onKeyDown);
  }, [menuOpen]);

  return (
    <header
      className={cn(
        "sticky top-0 z-50 transition-colors duration-300",
        scrolled || menuOpen ? "mk-nav-solid" : "mk-nav-transparent",
      )}
    >
      <a href="#marketing-main" className="mk-skip-link">
        {marketingNav.skipToContent}
      </a>
      <Container>
        <div className="flex h-[72px] items-center justify-between gap-4">
          <Link
            href={brand.links.home}
            className="mk-heading mk-focus inline-flex min-h-[44px] items-center gap-2.5 rounded-lg text-lg font-bold text-[var(--mk-dark-text)]"
          >
            <span className="inline-flex size-9 items-center justify-center rounded-xl bg-[var(--mk-emerald-bright)]/15 text-[var(--mk-emerald-bright)] ring-1 ring-[var(--mk-emerald-bright)]/30">
              <Scale className="size-4" aria-hidden="true" />
            </span>
            <span>{brand.name}</span>
          </Link>

          <nav
            aria-label="Primary"
            className="hidden items-center gap-1 md:flex"
          >
            {marketingNav.items.map((item) => (
              <Link
                key={item.href}
                href={item.href}
                className="mk-focus inline-flex min-h-[44px] items-center rounded-lg px-3.5 text-sm font-medium text-[var(--mk-dark-muted)] transition-colors hover:bg-white/5 hover:text-[var(--mk-dark-text)]"
              >
                {item.label}
              </Link>
            ))}
          </nav>

          <div className="hidden items-center gap-2.5 md:flex">
            {signedIn ? (
              <MkButton href={brand.links.app} variant="darkPrimary" size="sm">
                {marketingNav.openApp}
              </MkButton>
            ) : (
              <>
                <MkButton
                  href={brand.links.login}
                  variant="darkSecondary"
                  size="sm"
                >
                  {marketingNav.signIn}
                </MkButton>
                <MkButton
                  href={brand.links.signup}
                  variant="darkPrimary"
                  size="sm"
                >
                  {marketingNav.getStarted}
                </MkButton>
              </>
            )}
          </div>

          <button
            type="button"
            className="mk-focus inline-flex min-h-[44px] min-w-[44px] items-center justify-center rounded-xl border border-white/15 bg-white/5 text-[var(--mk-dark-text)] md:hidden"
            aria-expanded={menuOpen}
            aria-controls="marketing-mobile-menu"
            aria-label={
              menuOpen ? marketingNav.closeMenuLabel : marketingNav.menuLabel
            }
            onClick={() => setMenuOpen((open) => !open)}
          >
            {menuOpen ? (
              <X className="size-5" aria-hidden="true" />
            ) : (
              <Menu className="size-5" aria-hidden="true" />
            )}
          </button>
        </div>
      </Container>

      {menuOpen && (
        <div
          id="marketing-mobile-menu"
          className="border-t border-white/10 bg-[var(--mk-ink)] px-5 pt-3 pb-6 md:hidden"
        >
          <nav aria-label="Mobile" className="flex flex-col gap-1">
            {marketingNav.items.map((item) => (
              <Link
                key={item.href}
                href={item.href}
                onClick={() => setMenuOpen(false)}
                className="mk-focus inline-flex min-h-[44px] items-center rounded-xl px-3 text-base font-medium text-[var(--mk-dark-text)] hover:bg-white/5"
              >
                {item.label}
              </Link>
            ))}
          </nav>
          <div className="mt-4 flex flex-col gap-2.5 border-t border-white/10 pt-4">
            {signedIn ? (
              <MkButton
                href={brand.links.app}
                variant="darkPrimary"
                onClick={() => setMenuOpen(false)}
              >
                {marketingNav.openApp}
              </MkButton>
            ) : (
              <>
                <MkButton
                  href={brand.links.login}
                  variant="darkSecondary"
                  onClick={() => setMenuOpen(false)}
                >
                  {marketingNav.signIn}
                </MkButton>
                <MkButton
                  href={brand.links.signup}
                  variant="darkPrimary"
                  onClick={() => setMenuOpen(false)}
                >
                  {marketingNav.getStarted}
                </MkButton>
              </>
            )}
          </div>
        </div>
      )}
    </header>
  );
}
