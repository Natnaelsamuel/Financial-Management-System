"use client";

import Link from "next/link";
import { usePathname } from "next/navigation";
import { useEffect, useState } from "react";
import { Menu, X } from "lucide-react";
import { brand } from "@/config/brand";
import { marketingNav } from "@/content/marketing";
import { cn } from "@/lib/utils";
import { BrandMark, Container, MkButton } from "./primitives";

export function MarketingNavbar({ signedIn }: { signedIn: boolean }) {
  const pathname = usePathname();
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
        "sticky top-0 z-50 transition-colors duration-200",
        scrolled || menuOpen ? "mk-nav-solid" : "mk-nav-top",
      )}
    >
      <a href="#marketing-main" className="mk-skip-link">
        {marketingNav.skipToContent}
      </a>
      <Container>
        <div className="flex h-[68px] items-center justify-between gap-6">
          <Link
            href={brand.links.home}
            className="mk-heading mk-focus-light inline-flex min-h-[44px] items-center gap-2.5 rounded-md text-[19px] font-bold tracking-[-0.025em] text-[var(--mk-ink)]"
          >
            <BrandMark tone="dark" />
            <span>{brand.name}</span>
          </Link>

          <nav
            aria-label="Primary"
            className="hidden items-center gap-1 md:flex"
          >
            {marketingNav.items.map((item) => {
              const isActive =
                !item.href.startsWith("/#") && pathname.startsWith(item.href);
              return (
                <Link
                  key={item.href}
                  href={item.href}
                  className={cn(
                    "mk-focus-light inline-flex min-h-[44px] items-center rounded-md px-3.5 text-sm font-medium transition-colors",
                    isActive
                      ? "text-[var(--mk-emerald)]"
                      : "text-[var(--mk-text-muted)] hover:text-[var(--mk-ink)]",
                  )}
                >
                  {item.label}
                </Link>
              );
            })}
          </nav>

          <div className="hidden items-center gap-2 md:flex">
            {signedIn ? (
              <MkButton href={brand.links.app} variant="ink" size="sm">
                {marketingNav.openApp}
              </MkButton>
            ) : (
              <>
                <Link
                  href={brand.links.login}
                  className="mk-focus-light inline-flex min-h-[44px] items-center rounded-md px-3 text-sm font-medium text-[var(--mk-text)] transition-colors hover:text-[var(--mk-emerald)]"
                >
                  {marketingNav.signIn}
                </Link>
                <MkButton href={brand.links.signup} variant="ink" size="sm">
                  {marketingNav.getStarted}
                </MkButton>
              </>
            )}
          </div>

          <button
            type="button"
            className="mk-focus-light inline-flex min-h-[44px] min-w-[44px] items-center justify-center rounded-lg border border-[var(--mk-border-strong)] bg-white text-[var(--mk-ink)] md:hidden"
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
          className="border-t border-[var(--mk-border)] bg-white px-5 pt-3 pb-6 md:hidden"
        >
          <nav aria-label="Mobile" className="flex flex-col gap-0.5">
            {marketingNav.items.map((item) => (
              <Link
                key={item.href}
                href={item.href}
                onClick={() => setMenuOpen(false)}
                className="mk-focus-light inline-flex min-h-[44px] items-center rounded-lg px-2 text-base font-medium text-[var(--mk-ink)] hover:bg-[var(--mk-bg)]"
              >
                {item.label}
              </Link>
            ))}
          </nav>
          <div className="mt-4 flex flex-col gap-2.5 border-t border-[var(--mk-border)] pt-4">
            {signedIn ? (
              <MkButton
                href={brand.links.app}
                variant="ink"
                onClick={() => setMenuOpen(false)}
              >
                {marketingNav.openApp}
              </MkButton>
            ) : (
              <>
                <MkButton
                  href={brand.links.login}
                  variant="secondary"
                  onClick={() => setMenuOpen(false)}
                >
                  {marketingNav.signIn}
                </MkButton>
                <MkButton
                  href={brand.links.signup}
                  variant="ink"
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
