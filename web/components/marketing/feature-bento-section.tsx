"use client";

import type { PointerEvent } from "react";
import {
  ArrowDownLeft,
  ArrowUpRight,
  BarChart3,
  FileSpreadsheet,
  History,
  Landmark,
  Layers,
  Lock,
  Percent,
  ShieldCheck,
} from "lucide-react";
import { marketingHome } from "@/content/marketing";
import { cn } from "@/lib/utils";
import { useMotionOk } from "./motion-utils";
import { Container, MkBadge, Section, SectionHeading } from "./primitives";
import { Reveal } from "./reveal";

const iconMap = {
  history: History,
  shield: ShieldCheck,
  layers: Layers,
  arrowDownLeft: ArrowDownLeft,
  arrowUpRight: ArrowUpRight,
  percent: Percent,
  lock: Lock,
  fileSpreadsheet: FileSpreadsheet,
  landmark: Landmark,
  barChart3: BarChart3,
} as const;

const spanClasses = {
  wide7: "lg:col-span-7",
  wide5: "lg:col-span-5",
  third: "lg:col-span-4",
} as const;

export function FeatureBentoSection() {
  const motionOk = useMotionOk();
  const bento = marketingHome.featureBento;

  const handlePointerMove = (event: PointerEvent<HTMLElement>) => {
    if (!motionOk || typeof window === "undefined") return;
    if (!window.matchMedia("(min-width: 1024px)").matches) return;
    const rect = event.currentTarget.getBoundingClientRect();
    event.currentTarget.style.setProperty(
      "--mk-mx",
      `${event.clientX - rect.left}px`,
    );
    event.currentTarget.style.setProperty(
      "--mk-my",
      `${event.clientY - rect.top}px`,
    );
  };

  return (
    <Section id="capabilities" tone="card">
      <Container>
        <Reveal>
          <SectionHeading
            eyebrow={bento.eyebrow}
            title={bento.title}
            description={bento.description}
            align="center"
          />
        </Reveal>

        <div className="mt-14 grid gap-4 sm:grid-cols-2 lg:grid-cols-12">
          {bento.cards.map((card, index) => {
            const Icon = iconMap[card.icon];
            return (
              <Reveal
                key={card.id}
                delay={Math.min(index * 0.06, 0.36)}
                y={20}
                duration={0.5}
                className={cn(spanClasses[card.size])}
              >
                <article
                  onPointerMove={
                    card.comingSoon ? undefined : handlePointerMove
                  }
                  className={cn(
                    "mk-bento-card flex h-full flex-col justify-between p-6",
                    card.comingSoon && "mk-bento-card-muted",
                  )}
                >
                  <div>
                    <div className="flex items-start justify-between gap-3">
                      <span
                        className={cn(
                          "inline-flex size-11 items-center justify-center rounded-xl border",
                          card.comingSoon
                            ? "border-[var(--mk-border)] bg-white/80 text-[var(--mk-text-muted)]"
                            : "border-[var(--mk-emerald)]/20 bg-[var(--mk-emerald)]/10 text-[var(--mk-emerald)]",
                        )}
                      >
                        <Icon className="size-5" aria-hidden="true" />
                      </span>
                      {card.comingSoon ? (
                        <MkBadge variant="comingSoon">
                          {bento.comingSoonLabel}
                        </MkBadge>
                      ) : "badge" in card && card.badge ? (
                        <MkBadge variant="indigo">{card.badge}</MkBadge>
                      ) : null}
                    </div>

                    <h3
                      className={cn(
                        "mk-heading mt-5 text-lg font-bold",
                        card.comingSoon
                          ? "text-[var(--mk-text-muted)]"
                          : "text-[var(--mk-text)]",
                      )}
                    >
                      {card.title}
                    </h3>
                    <p className="mt-2 text-sm leading-relaxed text-[var(--mk-text-muted)]">
                      {card.description}
                    </p>
                  </div>

                  {"detail" in card && card.detail && (
                    <div className="mt-6 border-t border-[var(--mk-border)]/70 pt-3.5">
                      <span className="mk-mono inline-flex items-center rounded-md bg-[var(--mk-bg)] px-2.5 py-1 text-xs font-medium text-[var(--mk-text-muted)]">
                        {card.detail}
                      </span>
                    </div>
                  )}
                </article>
              </Reveal>
            );
          })}
        </div>
      </Container>
    </Section>
  );
}
