"use client";

import { ArrowRight, RotateCcw } from "lucide-react";
import { marketingHome } from "@/content/marketing";
import { cn } from "@/lib/utils";
import { Container, MkBadge, Section, SectionHeading } from "./primitives";
import { Reveal } from "./reveal";

const kindStyles = {
  create: "border-[var(--mk-border)] bg-[var(--mk-card)]",
  edit: "border-[var(--mk-border)] bg-[var(--mk-card)]",
  post: "border-[var(--mk-emerald)]/30 bg-[var(--mk-card)]",
  reverse: "border-[var(--mk-warning)]/50 bg-[#fffbeb]",
  close: "border-[var(--mk-indigo)]/30 bg-[var(--mk-card)]",
} as const;

const dotStyles = {
  create: "bg-[#64748b]",
  edit: "bg-[var(--mk-indigo)]",
  post: "bg-[var(--mk-emerald)]",
  reverse: "bg-[var(--mk-warning)]",
  close: "bg-[var(--mk-ink)]",
} as const;

export function AccountabilitySection() {
  const section = marketingHome.accountability;

  return (
    <Section id="accountability" tone="light">
      <Container>
        <div className="grid gap-12 lg:grid-cols-[0.85fr_1.15fr] lg:items-start lg:gap-16">
          <Reveal>
            <SectionHeading
              eyebrow={section.eyebrow}
              title={section.title}
              description={section.body}
            />
            <div className="mt-6">
              <MkBadge variant="muted">{section.sampleLabel}</MkBadge>
            </div>
          </Reveal>

          <div className="relative">
            {/* Vertical connecting spine */}
            <div
              aria-hidden="true"
              className="absolute top-4 bottom-4 left-[15px] w-px bg-[var(--mk-border)]"
            />

            <ol aria-label="Sample audit timeline" className="space-y-4">
              {section.events.map((event, index) => {
                const isReverse = event.kind === "reverse";
                return (
                  <li key={event.id} className="relative pl-11">
                    <Reveal delay={index * 0.07} y={18} duration={0.48}>
                      {/* Timeline node */}
                      <span
                        aria-hidden="true"
                        className={cn(
                          "absolute top-5 left-[9px] size-3 rounded-full ring-4 ring-[var(--mk-bg)]",
                          dotStyles[event.kind],
                        )}
                      />

                      <article
                        className={cn(
                          "rounded-[var(--mk-radius-card)] border p-4 shadow-[var(--mk-shadow-sm)] sm:p-5",
                          kindStyles[event.kind],
                        )}
                      >
                        <div className="flex flex-wrap items-center justify-between gap-2">
                          <div className="flex items-center gap-2.5">
                            <span className="inline-flex size-7 items-center justify-center rounded-full bg-[var(--mk-ink)] text-[11px] font-bold text-white">
                              {event.initials}
                            </span>
                            <span className="text-sm font-semibold text-[var(--mk-text)]">
                              {event.actor}
                            </span>
                            <MkBadge
                              variant={isReverse ? "amber" : "muted"}
                              className="px-2 py-0.5 text-[11px]"
                            >
                              {event.role}
                            </MkBadge>
                          </div>
                          <span className="mk-mono text-xs text-[var(--mk-text-muted)]">
                            {event.time}
                          </span>
                        </div>

                        <div className="mt-3 flex flex-wrap items-center gap-2">
                          {isReverse && (
                            <RotateCcw
                              className="size-4 text-[var(--mk-warning-ink)]"
                              aria-hidden="true"
                            />
                          )}
                          <p className="text-sm font-semibold text-[var(--mk-text)]">
                            {event.action}
                          </p>
                          <span className="mk-mono rounded-md bg-black/[0.04] px-2 py-0.5 text-xs font-medium text-[var(--mk-text-muted)]">
                            {event.target}
                          </span>
                        </div>

                        <div className="mt-3 flex flex-wrap items-center gap-2 text-xs">
                          <span className="rounded-lg border border-red-200/80 bg-red-50 px-2.5 py-1 text-red-900">
                            <span className="font-medium text-red-700">
                              {event.beforeLabel}:{" "}
                            </span>
                            <span className="mk-mono font-semibold">
                              {event.beforeValue}
                            </span>
                          </span>
                          <ArrowRight
                            className="size-3.5 text-[var(--mk-text-muted)]"
                            aria-hidden="true"
                          />
                          <span className="rounded-lg border border-[var(--mk-emerald)]/25 bg-[var(--mk-emerald)]/10 px-2.5 py-1 text-[#064e3b]">
                            <span className="font-medium text-[var(--mk-emerald)]">
                              {event.afterLabel}:{" "}
                            </span>
                            <span className="mk-mono font-semibold">
                              {event.afterValue}
                            </span>
                          </span>
                        </div>
                      </article>
                    </Reveal>
                  </li>
                );
              })}
            </ol>
          </div>
        </div>
      </Container>
    </Section>
  );
}
