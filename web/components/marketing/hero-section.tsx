"use client";

import { useEffect, useRef, useState } from "react";
import { ArrowRight } from "lucide-react";
import { brand } from "@/config/brand";
import { marketingHome } from "@/content/marketing";
import { HeroProductDemo } from "./hero-product-demo";
import { Container, MkButton } from "./primitives";
import { Reveal } from "./reveal";

export function HeroSection() {
  const sectionRef = useRef<HTMLElement | null>(null);
  const [inView, setInView] = useState(true);
  const [tabHidden, setTabHidden] = useState(false);

  useEffect(() => {
    const node = sectionRef.current;
    if (!node || typeof IntersectionObserver === "undefined") return;
    const observer = new IntersectionObserver(
      (entries) => {
        setInView(entries[0]?.isIntersecting ?? true);
      },
      { threshold: 0.05 },
    );
    observer.observe(node);
    return () => observer.disconnect();
  }, []);

  useEffect(() => {
    const onVisibility = () => {
      setTabHidden(document.visibilityState === "hidden");
    };
    onVisibility();
    document.addEventListener("visibilitychange", onVisibility);
    return () => document.removeEventListener("visibilitychange", onVisibility);
  }, []);

  const paused = !inView || tabHidden;
  const hero = marketingHome.hero;

  return (
    <section
      ref={sectionRef}
      data-mk-paused={paused ? "true" : "false"}
      className="mk-hero-canvas border-b border-[var(--mk-border)] pt-14 pb-16 sm:pt-20 sm:pb-24"
    >
      <Container>
        {/* Editorial typographic header — calm, authoritative, zero blobs */}
        <Reveal duration={0.5} y={16} className="mx-auto max-w-4xl text-center">
          <p className="mk-eyebrow mb-5 text-[var(--mk-emerald)]">
            {hero.eyebrow} — Double-entry cloud accounting
          </p>
          <h1 className="mk-h1 text-[var(--mk-ink)]">{hero.headline}</h1>
          <p className="mx-auto mt-6 max-w-2xl text-base leading-relaxed text-[var(--mk-text-muted)] sm:text-lg">
            {hero.subhead}
          </p>
          <div className="mt-8 flex flex-wrap items-center justify-center gap-3">
            <MkButton href={brand.links.signup} variant="ink" size="lg">
              {hero.primaryCta}
              <ArrowRight className="size-4" aria-hidden="true" />
            </MkButton>
            <MkButton
              href={brand.links.howItWorks}
              variant="secondary"
              size="lg"
            >
              {hero.secondaryCta}
            </MkButton>
          </div>
          <p
            aria-label="Key capabilities"
            className="mk-mono mt-7 text-[11px] font-medium tracking-wider text-[var(--mk-text-muted)] uppercase"
          >
            {hero.badges.join("  ·  ")}
          </p>
        </Reveal>

        {/* High-contrast ink desk stage framing the crisp white ledger demo */}
        <div className="mk-demo-stage mx-auto mt-12 max-w-[960px] rounded-[20px] border border-[var(--mk-ink)]/15 p-4 sm:mt-16 sm:p-8 lg:p-10">
          <p className="sr-only">{hero.demo.srDescription}</p>
          <HeroProductDemo paused={paused} />
        </div>
      </Container>
    </section>
  );
}
