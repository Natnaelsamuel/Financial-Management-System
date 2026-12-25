"use client";

import { useEffect, useRef, useState } from "react";
import { ShieldCheck } from "lucide-react";
import { brand } from "@/config/brand";
import { marketingHome } from "@/content/marketing";
import { HeroProductDemo } from "./hero-product-demo";
import { Container, MkBadge, MkButton } from "./primitives";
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
      className="mk-section-dark relative overflow-hidden py-16 sm:py-24 lg:py-28"
    >
      {/* Subtle grid background */}
      <div
        aria-hidden="true"
        className="mk-hero-grid pointer-events-none absolute inset-0"
      />
      {/* Slow drifting emerald glow (CSS only) */}
      <div
        aria-hidden="true"
        className="mk-hero-glow mk-hero-glow-drift pointer-events-none absolute top-[-180px] right-[-120px] size-[600px] rounded-full"
      />
      <div
        aria-hidden="true"
        className="mk-hero-glow-drift-secondary pointer-events-none absolute bottom-[-200px] left-[-140px] size-[460px] rounded-full"
      />

      <Container className="relative">
        <div className="grid items-center gap-12 lg:grid-cols-[1fr_1.08fr] lg:gap-14">
          {/* Left column */}
          <div>
            <Reveal duration={0.5} y={18}>
              <MkBadge variant="darkEmerald" className="mb-5">
                {hero.eyebrow}
              </MkBadge>
              <h1 className="mk-h1 text-[var(--mk-dark-text)]">
                {hero.headline}
              </h1>
              <p className="mt-6 max-w-xl text-base leading-relaxed text-[var(--mk-dark-muted)] sm:text-lg">
                {hero.subhead}
              </p>
              <div className="mt-8 flex flex-wrap gap-3">
                <MkButton
                  href={brand.links.signup}
                  variant="darkPrimary"
                  size="lg"
                >
                  {hero.primaryCta}
                </MkButton>
                <MkButton
                  href={brand.links.howItWorks}
                  variant="darkSecondary"
                  size="lg"
                >
                  {hero.secondaryCta}
                </MkButton>
              </div>
              <ul
                aria-label="Key capabilities"
                className="mt-8 flex flex-wrap gap-2.5"
              >
                {hero.badges.map((badge) => (
                  <li
                    key={badge}
                    className="inline-flex items-center gap-1.5 rounded-full border border-white/12 bg-white/[0.04] px-3 py-1.5 text-xs font-medium text-[var(--mk-dark-muted)]"
                  >
                    <ShieldCheck
                      className="size-3.5 text-[var(--mk-emerald-bright)]"
                      aria-hidden="true"
                    />
                    {badge}
                  </li>
                ))}
              </ul>
            </Reveal>
          </div>

          {/* Right column: animated product demo */}
          <div>
            <p className="sr-only">{hero.demo.srDescription}</p>
            <HeroProductDemo paused={paused} />
          </div>
        </div>
      </Container>
    </section>
  );
}
