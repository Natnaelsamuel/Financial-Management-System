"use client";

import type { PointerEvent, ReactNode } from "react";
import {
  ArrowDownLeft,
  ArrowRight,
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

function BentoVisual({ id }: { id: string }): ReactNode {
  switch (id) {
    case "audit-trail":
      return (
        <div className="mk-mono flex flex-wrap items-center gap-2 rounded-lg border border-[var(--mk-border)] bg-[var(--mk-bg)] px-3 py-2 text-[11px]">
          <span className="text-[var(--mk-text-muted)]">Debit 5100</span>
          <span className="rounded bg-red-50 px-1.5 py-0.5 text-red-800 line-through">
            12,500.00
          </span>
          <ArrowRight
            className="size-3 text-[var(--mk-text-muted)]"
            aria-hidden="true"
          />
          <span className="rounded bg-[var(--mk-emerald)]/12 px-1.5 py-0.5 font-semibold text-[var(--mk-emerald)]">
            14,200.00
          </span>
          <span className="ml-auto text-[10px] text-[var(--mk-text-muted)]">
            Sample data
          </span>
        </div>
      );
    case "isolation":
      return (
        <div className="mk-mono grid grid-cols-[1fr_auto_1fr] items-center gap-2 rounded-lg border border-[var(--mk-border)] bg-[var(--mk-bg)] px-3 py-2 text-[11px]">
          <span className="rounded border border-[var(--mk-border)] bg-white px-2 py-1 text-center font-medium text-[var(--mk-ink)]">
            Company A
          </span>
          <span className="text-[10px] font-bold tracking-wider text-[var(--mk-emerald)] uppercase">
            RLS
          </span>
          <span className="rounded border border-[var(--mk-border)] bg-white px-2 py-1 text-center font-medium text-[var(--mk-ink)]">
            Company B
          </span>
        </div>
      );
    case "posting-modes":
      return (
        <div className="mk-mono flex items-center gap-1.5 text-[11px]">
          {["JE-000041", "JE-000042", "JE-000043"].map((seq) => (
            <span
              key={seq}
              className="rounded border border-[var(--mk-border)] bg-[var(--mk-bg)] px-2 py-1 text-[var(--mk-ink)]"
            >
              {seq}
            </span>
          ))}
        </div>
      );
    case "period-locking":
      return (
        <div className="mk-mono flex flex-wrap items-center gap-2 text-[11px]">
          <span className="inline-flex items-center gap-1 rounded border border-[var(--mk-ink)]/20 bg-[var(--mk-ink)] px-2 py-1 text-white">
            <Lock className="size-3" aria-hidden="true" />
            Jan · Closed
          </span>
          <span className="inline-flex items-center gap-1 rounded border border-[var(--mk-emerald)]/30 bg-[var(--mk-emerald)]/10 px-2 py-1 font-medium text-[var(--mk-emerald)]">
            Feb · Open
          </span>
          <span className="inline-flex items-center gap-1 rounded border border-[var(--mk-border)] bg-[var(--mk-bg)] px-2 py-1 text-[var(--mk-text-muted)]">
            Mar · Open
          </span>
        </div>
      );
    default:
      return null;
  }
}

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
            eyebrow={`02 / ${bento.eyebrow}`}
            title={bento.title}
            description={bento.description}
          />
        </Reveal>

        {/* Crisp architectural hairline grid — no uniform floating cards */}
        <div className="mt-12 overflow-hidden rounded-[var(--mk-radius-card)] border border-[var(--mk-border)] bg-[var(--mk-border)]">
          <div className="grid gap-px sm:grid-cols-2 lg:grid-cols-12">
            {bento.cards.map((card, index) => {
              const Icon = iconMap[card.icon];
              const customVisual = BentoVisual({ id: card.id });
              return (
                <article
                  key={card.id}
                  onPointerMove={
                    card.comingSoon ? undefined : handlePointerMove
                  }
                  className={cn(
                    "mk-bento-cell flex flex-col justify-between p-6 sm:p-7",
                    spanClasses[card.size],
                    card.comingSoon && "mk-bento-cell-muted",
                  )}
                >
                  <Reveal
                    delay={Math.min(index * 0.04, 0.28)}
                    y={14}
                    duration={0.45}
                    className="flex h-full flex-col justify-between"
                  >
                    <div>
                      <div className="flex items-center justify-between gap-3">
                        <Icon
                          className={cn(
                            "size-5",
                            card.comingSoon
                              ? "text-[var(--mk-text-muted)]"
                              : "text-[var(--mk-emerald)]",
                          )}
                          aria-hidden="true"
                        />
                        {card.comingSoon ? (
                          <MkBadge variant="comingSoon">
                            {bento.comingSoonLabel}
                          </MkBadge>
                        ) : "badge" in card && card.badge ? (
                          <span className="mk-eyebrow text-[var(--mk-text-muted)]">
                            {card.badge}
                          </span>
                        ) : null}
                      </div>

                      <h3
                        className={cn(
                          "mk-heading mt-4 text-lg font-bold tracking-[-0.02em]",
                          card.comingSoon
                            ? "text-[var(--mk-text-muted)]"
                            : "text-[var(--mk-ink)]",
                        )}
                      >
                        {card.title}
                      </h3>
                      <p className="mt-2 max-w-md text-sm leading-relaxed text-[var(--mk-text-muted)]">
                        {card.description}
                      </p>
                    </div>

                    {customVisual ? (
                      <div className="mt-6">{customVisual}</div>
                    ) : "detail" in card && card.detail ? (
                      <div className="mt-6 pt-2">
                        <span className="mk-mono text-[11px] font-medium tracking-wider text-[var(--mk-text-muted)] uppercase">
                          {card.detail}
                        </span>
                      </div>
                    ) : null}
                  </Reveal>
                </article>
              );
            })}
          </div>
        </div>
      </Container>
    </Section>
  );
}
