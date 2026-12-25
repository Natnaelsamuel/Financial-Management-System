"use client";

import { useRef } from "react";
import { motion, useScroll, useTransform } from "motion/react";
import { marketingHome } from "@/content/marketing";
import { useMotionOk } from "./motion-utils";
import { Container, Section, SectionHeading } from "./primitives";
import { Reveal } from "./reveal";

export function HowItWorksSection() {
  const containerRef = useRef<HTMLDivElement | null>(null);
  const motionOk = useMotionOk();
  const { scrollYProgress } = useScroll({
    target: containerRef,
    offset: ["start 80%", "end 55%"],
  });

  const scaleX = useTransform(scrollYProgress, [0, 1], [0, 1]);
  const scaleY = useTransform(scrollYProgress, [0, 1], [0, 1]);
  const how = marketingHome.howItWorks;

  return (
    <Section id="how-it-works" tone="light">
      <Container>
        <Reveal>
          <SectionHeading
            eyebrow={how.eyebrow}
            title={how.title}
            description={how.description}
          />
        </Reveal>

        <div ref={containerRef} className="relative mt-14">
          {/* Desktop horizontal connecting line */}
          <div
            aria-hidden="true"
            className="pointer-events-none absolute top-6 right-[12.5%] left-[12.5%] hidden h-0.5 overflow-hidden rounded-full bg-[var(--mk-border)] lg:block"
          >
            <motion.div
              className="mk-scroll-line h-full w-full origin-left bg-[var(--mk-emerald)]"
              style={{ scaleX: motionOk ? scaleX : 1 }}
            />
          </div>

          {/* Mobile vertical connecting line */}
          <div
            aria-hidden="true"
            className="pointer-events-none absolute top-6 bottom-6 left-6 w-0.5 overflow-hidden rounded-full bg-[var(--mk-border)] lg:hidden"
          >
            <motion.div
              className="mk-scroll-line h-full w-full origin-top bg-[var(--mk-emerald)]"
              style={{ scaleY: motionOk ? scaleY : 1 }}
            />
          </div>

          <ol className="relative grid gap-8 lg:grid-cols-4 lg:gap-6">
            {how.steps.map((step, index) => (
              <li key={step.number} className="relative pl-16 lg:pl-0">
                <Reveal delay={index * 0.08} y={20} duration={0.5}>
                  <div className="lg:flex lg:flex-col lg:items-center lg:text-center">
                    <span className="mk-mono absolute top-0 left-0 inline-flex size-12 items-center justify-center rounded-2xl border border-[var(--mk-emerald)]/30 bg-[var(--mk-card)] text-sm font-bold text-[var(--mk-emerald)] shadow-[var(--mk-shadow-sm)] lg:static">
                      {step.number}
                    </span>
                    <h3 className="mk-heading mt-0 text-lg font-bold text-[var(--mk-text)] lg:mt-5">
                      {step.title}
                    </h3>
                    <p className="mt-2 max-w-xs text-sm leading-relaxed text-[var(--mk-text-muted)]">
                      {step.description}
                    </p>
                  </div>
                </Reveal>
              </li>
            ))}
          </ol>
        </div>
      </Container>
    </Section>
  );
}
