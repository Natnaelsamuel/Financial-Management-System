"use client";

import { motion } from "motion/react";
import { CheckCircle2 } from "lucide-react";
import { marketingHome } from "@/content/marketing";
import { mkEase, useMotionOk } from "./motion-utils";
import { Container, MkBadge, Section, SectionHeading } from "./primitives";
import { Reveal } from "./reveal";

export function AccountingTrustSection() {
  const trust = marketingHome.accountingTrust;
  const motionOk = useMotionOk();

  return (
    <Section id="accounting-trust" tone="light">
      <Container>
        <div className="grid items-center gap-12 lg:grid-cols-[1fr_1fr] lg:gap-16">
          <Reveal>
            <SectionHeading
              eyebrow={trust.eyebrow}
              title={trust.title}
              description={trust.body}
            />
            <ul className="mt-7 space-y-3">
              {trust.checklist.map((item) => (
                <li
                  key={item}
                  className="flex items-center gap-3 text-sm font-medium text-[var(--mk-text)] sm:text-base"
                >
                  <CheckCircle2
                    className="size-5 shrink-0 text-[var(--mk-emerald)]"
                    aria-hidden="true"
                  />
                  {item}
                </li>
              ))}
            </ul>
          </Reveal>

          <Reveal delay={0.1}>
            <div className="rounded-[var(--mk-radius-card)] border border-[var(--mk-border)] bg-[var(--mk-card)] p-6 shadow-[var(--mk-shadow-lg)] sm:p-8">
              <div className="flex items-center justify-between gap-3">
                <MkBadge variant="emerald">
                  <CheckCircle2 className="size-3.5" aria-hidden="true" />
                  {trust.balancedLabel}
                </MkBadge>
                <span className="rounded-full border border-[var(--mk-border)] bg-[var(--mk-bg)] px-2.5 py-0.5 text-[10px] font-semibold tracking-wider text-[var(--mk-text-muted)] uppercase">
                  {trust.sampleLabel}
                </span>
              </div>

              <div
                aria-hidden="true"
                className="mt-8 grid grid-cols-2 items-end gap-8 border-b-2 border-[var(--mk-ink)]/15 px-4 pb-0"
              >
                <div className="flex flex-col items-center">
                  <span className="mk-mono mb-3 text-sm font-bold text-[var(--mk-text)] sm:text-base">
                    {trust.sampleTotal}
                  </span>
                  <div className="h-44 w-full max-w-[120px] overflow-hidden rounded-t-xl bg-[var(--mk-bg)]">
                    <motion.div
                      className="h-full w-full origin-bottom rounded-t-xl bg-[var(--mk-emerald)]"
                      initial={motionOk ? { scaleY: 0.25 } : false}
                      whileInView={{ scaleY: 1 }}
                      viewport={{ once: true, amount: "some" }}
                      transition={{ duration: 0.7, ease: mkEase }}
                    />
                  </div>
                </div>

                <div className="flex flex-col items-center">
                  <span className="mk-mono mb-3 text-sm font-bold text-[var(--mk-text)] sm:text-base">
                    {trust.sampleTotal}
                  </span>
                  <div className="h-44 w-full max-w-[120px] overflow-hidden rounded-t-xl bg-[var(--mk-bg)]">
                    <motion.div
                      className="h-full w-full origin-bottom rounded-t-xl bg-[var(--mk-indigo)]"
                      initial={motionOk ? { scaleY: 0.55 } : false}
                      whileInView={{ scaleY: 1 }}
                      viewport={{ once: true, amount: "some" }}
                      transition={{ duration: 0.7, delay: 0.1, ease: mkEase }}
                    />
                  </div>
                </div>
              </div>

              <div className="mt-3 grid grid-cols-2 gap-8 px-4 text-center text-xs font-semibold tracking-wider text-[var(--mk-text-muted)] uppercase">
                <span>{trust.debitLabel}</span>
                <span>{trust.creditLabel}</span>
              </div>
            </div>
          </Reveal>
        </div>
      </Container>
    </Section>
  );
}
