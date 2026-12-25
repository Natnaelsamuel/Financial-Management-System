"use client";

import { ArrowRight, RotateCcw } from "lucide-react";
import { marketingHome } from "@/content/marketing";
import { cn } from "@/lib/utils";
import { Container, MkBadge, Section, SectionHeading } from "./primitives";
import { Reveal } from "./reveal";

const kindStyles = {
  create: "border-[var(--mk-border)] bg-[var(--mk-card)]",
  edit: "border-[var(--mk-border)] bg-[var(--mk-card)]",
  post: "border-[var(--mk-emerald)]/35 bg-[var(--mk-card)]",
  reverse: "border-[var(--mk-warning)]/50 bg-[#fffcf0]",
  close: "border-[var(--mk-border-strong)] bg-[var(--mk-card)]",
} as const;

const dotStyles = {
  create: "bg-[#94a3b8]",
  edit: "bg-[var(--mk-ink)]",
  post: "bg-[var(--mk-emerald)]",
  reverse: "bg-[var(--mk-warning)]",
  close: "bg-[var(--mk-ink)]",
} as const;

export function AccountabilitySection() {
  const section = marketingHome.accountability;

  return (
    <Section id="accountability" tone="light">
      <Container>
        <div className="grid gap-12 lg:grid-cols-[0.82fr_1.18fr] lg:items-start lg:gap-16">
          <Reveal className="lg:sticky lg:top-24">
            <SectionHeading
              eyebrow={`01 / ${section.eyebrow}`}
              title={section.title}
              description={section.body}
            />
            <div className="mt-6">
              <MkBadge variant="muted">{section.sampleLabel}</MkBadge>
            </div>
          </Reveal>

          <div className="relative">
            <div
              aria-hidden="true"
              className="absolute top-5 bottom-5 left-[11px] w-px bg-[var(--mk-border-strong)]"
            />

            <ol aria-label="Sample audit timeline" className="space-y-3">
              {section.events.map((event, index) => {
                const isReverse = event.kind === "reverse";
                return (
                  <li key={event.id} className="relative pl-9">
                    <Reveal delay={index * 0.06} y={14} duration={0.44}>
                      <span
                        aria-hidden="true"
                        className={cn(
                          "absolute top-5 left-[6px] size-[11px] rounded-full ring-4 ring-[var(--mk-bg)]",
                          dotStyles[event.kind],
                        )}
                      />

                      <article
                        className={cn(
                          "rounded-[12px] border p-4 sm:p-5",
                          kindStyles[event.kind],
                        )}
                      >
                        <div className="flex flex-wrap items-center justify-between gap-2">
                          <div className="flex items-center gap-2">
                            <span className="mk-mono inline-flex size-6 items-center justify-center rounded-md bg-[var(--mk-ink)] text-[10px] font-bold text-white">
                              {event.initials}
                            </span>
                            <span className="text-sm font-semibold text-[var(--mk-ink)]">
                              {event.actor}
                            </span>
                            <span className="mk-mono text-[11px] font-medium text-[var(--mk-text-muted)]">
                              {event.role}
                            </span>
                          </div>
                          <span className="mk-mono text-[11px] text-[var(--mk-text-muted)]">
                            {event.time}
                          </span>
                        </div>

                        <div className="mt-2.5 flex flex-wrap items-center gap-2">
                          {isReverse && (
                            <RotateCcw
                              className="size-3.5 text-[var(--mk-warning-ink)]"
                              aria-hidden="true"
                            />
                          )}
                          <p className="text-sm font-semibold text-[var(--mk-ink)]">
                            {event.action}
                          </p>
                          <span className="mk-mono rounded bg-[var(--mk-bg)] px-1.5 py-0.5 text-[11px] font-medium text-[var(--mk-text-muted)]">
                            {event.target}
                          </span>
                        </div>

                        <div className="mt-3 flex flex-wrap items-center gap-2 text-xs">
                          <span className="rounded border border-red-200 bg-red-50/80 px-2 py-0.5 text-red-900">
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
                          <span className="rounded border border-[var(--mk-emerald)]/25 bg-[var(--mk-emerald)]/10 px-2 py-0.5 text-[#064e3b]">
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
