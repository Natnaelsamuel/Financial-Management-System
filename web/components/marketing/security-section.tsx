"use client";

import { motion } from "motion/react";
import { Database, KeyRound, Lock, ShieldCheck } from "lucide-react";
import { marketingHome } from "@/content/marketing";
import { mkEase, useMotionOk } from "./motion-utils";
import { Container, Section, SectionHeading } from "./primitives";
import { Reveal } from "./reveal";

const iconMap = {
  database: Database,
  key: KeyRound,
  shieldCheck: ShieldCheck,
  lock: Lock,
} as const;

export function SecuritySection() {
  const security = marketingHome.security;
  const motionOk = useMotionOk();

  return (
    <Section id="security" tone="dark">
      <Container>
        <div className="grid gap-12 lg:grid-cols-[0.82fr_1.18fr] lg:items-center lg:gap-16">
          <Reveal>
            <SectionHeading
              eyebrow={security.eyebrow}
              title={security.title}
              description={security.description}
              tone="dark"
            />

            <div className="mt-10 flex items-center justify-start">
              <svg
                aria-hidden="true"
                viewBox="0 0 180 180"
                className="size-36 text-[var(--mk-emerald-bright)] sm:size-40"
                fill="none"
              >
                <motion.path
                  d="M90 16L150 40V88C150 126 123 156 90 168C57 156 30 126 30 88V40L90 16Z"
                  stroke="currentColor"
                  strokeWidth="2.2"
                  strokeLinecap="round"
                  strokeLinejoin="round"
                  initial={motionOk ? { pathLength: 0, opacity: 0.4 } : false}
                  whileInView={{ pathLength: 1, opacity: 1 }}
                  viewport={{ once: true, amount: "some" }}
                  transition={{ duration: 0.9, ease: mkEase }}
                />
                <motion.rect
                  x="66"
                  y="84"
                  width="48"
                  height="38"
                  rx="8"
                  stroke="currentColor"
                  strokeWidth="2.2"
                  initial={motionOk ? { pathLength: 0, opacity: 0.4 } : false}
                  whileInView={{ pathLength: 1, opacity: 1 }}
                  viewport={{ once: true, amount: "some" }}
                  transition={{ duration: 0.7, delay: 0.25, ease: mkEase }}
                />
                <motion.path
                  d="M76 84V70C76 62.268 82.268 56 90 56C97.732 56 104 62.268 104 70V84"
                  stroke="currentColor"
                  strokeWidth="2.2"
                  strokeLinecap="round"
                  initial={motionOk ? { pathLength: 0, opacity: 0.4 } : false}
                  whileInView={{ pathLength: 1, opacity: 1 }}
                  viewport={{ once: true, amount: "some" }}
                  transition={{ duration: 0.65, delay: 0.45, ease: mkEase }}
                />
                <motion.circle
                  cx="90"
                  cy="103"
                  r="4"
                  fill="currentColor"
                  initial={motionOk ? { scale: 0, opacity: 0 } : false}
                  whileInView={{ scale: 1, opacity: 1 }}
                  viewport={{ once: true, amount: "some" }}
                  transition={{ duration: 0.4, delay: 0.75, ease: mkEase }}
                />
              </svg>
            </div>
          </Reveal>

          {/* Hairline grid on deep ink — no generic glass card boxes */}
          <div className="overflow-hidden rounded-[var(--mk-radius-card)] border border-white/12 bg-white/12">
            <div className="grid gap-px sm:grid-cols-2">
              {security.points.map((point, index) => {
                const Icon = iconMap[point.icon];
                return (
                  <article
                    key={point.id}
                    className="bg-[var(--mk-ink)] p-6 sm:p-7"
                  >
                    <Reveal delay={index * 0.06} y={14}>
                      <Icon
                        className="size-5 text-[var(--mk-emerald-bright)]"
                        aria-hidden="true"
                      />
                      <h3 className="mk-heading mt-4 text-base font-bold text-[var(--mk-dark-text)]">
                        {point.title}
                      </h3>
                      <p className="mt-2 text-sm leading-relaxed text-[var(--mk-dark-muted)]">
                        {point.description}
                      </p>
                    </Reveal>
                  </article>
                );
              })}
            </div>
          </div>
        </div>
      </Container>
    </Section>
  );
}
