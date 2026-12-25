"use client";

import { useRef, useState, type KeyboardEvent } from "react";
import { AnimatePresence, motion } from "motion/react";
import { marketingHome } from "@/content/marketing";
import { cn } from "@/lib/utils";
import {
  MockAgingTable,
  MockAuditFeed,
  MockBillsList,
  MockJournalList,
} from "./mocks";
import { mkEase, useMotionOk } from "./motion-utils";
import { Container, Section, SectionHeading } from "./primitives";
import { Reveal } from "./reveal";

const panelMap = {
  journals: MockJournalList,
  receivables: MockAgingTable,
  payables: MockBillsList,
  audit: MockAuditFeed,
} as const;

export function ProductShowcaseSection() {
  const showcase = marketingHome.showcase;
  const motionOk = useMotionOk();
  const [activeIndex, setActiveIndex] = useState(0);
  const tabRefs = useRef<Array<HTMLButtonElement | null>>([]);

  const activeTab = showcase.tabs[activeIndex];
  const ActivePanel = panelMap[activeTab.id];

  const handleKeyDown = (event: KeyboardEvent<HTMLDivElement>) => {
    const count = showcase.tabs.length;
    let nextIndex = activeIndex;
    if (event.key === "ArrowRight") {
      nextIndex = (activeIndex + 1) % count;
    } else if (event.key === "ArrowLeft") {
      nextIndex = (activeIndex - 1 + count) % count;
    } else if (event.key === "Home") {
      nextIndex = 0;
    } else if (event.key === "End") {
      nextIndex = count - 1;
    } else {
      return;
    }
    event.preventDefault();
    setActiveIndex(nextIndex);
    tabRefs.current[nextIndex]?.focus();
  };

  return (
    <Section id="showcase" tone="card">
      <Container>
        <Reveal>
          <SectionHeading
            eyebrow={showcase.eyebrow}
            title={showcase.title}
            description={showcase.description}
            align="center"
          />
        </Reveal>

        <div className="mt-10 flex justify-center">
          <div
            role="tablist"
            aria-label="Product areas"
            onKeyDown={handleKeyDown}
            className="inline-flex max-w-full flex-wrap justify-center gap-1 rounded-2xl border border-[var(--mk-border)] bg-[var(--mk-bg)] p-1.5"
          >
            {showcase.tabs.map((tab, index) => {
              const selected = index === activeIndex;
              return (
                <button
                  key={tab.id}
                  ref={(el) => {
                    tabRefs.current[index] = el;
                  }}
                  id={`mk-tab-${tab.id}`}
                  type="button"
                  role="tab"
                  aria-selected={selected}
                  aria-controls={`mk-panel-${tab.id}`}
                  tabIndex={selected ? 0 : -1}
                  onClick={() => setActiveIndex(index)}
                  className={cn(
                    "mk-focus-light min-h-[44px] rounded-xl px-4 text-sm font-medium whitespace-nowrap transition-colors duration-200",
                    selected
                      ? "bg-[var(--mk-card)] text-[var(--mk-emerald)] shadow-[var(--mk-shadow-sm)] ring-1 ring-[var(--mk-border)]"
                      : "text-[var(--mk-text-muted)] hover:text-[var(--mk-text)]",
                  )}
                >
                  {tab.label}
                </button>
              );
            })}
          </div>
        </div>

        <div className="mx-auto mt-8 max-w-4xl">
          <p className="mb-5 text-center text-sm text-[var(--mk-text-muted)]">
            {activeTab.caption}
          </p>

          <AnimatePresence mode="wait">
            <motion.div
              key={activeTab.id}
              id={`mk-panel-${activeTab.id}`}
              role="tabpanel"
              aria-labelledby={`mk-tab-${activeTab.id}`}
              initial={motionOk ? { opacity: 0, y: 10 } : false}
              animate={{ opacity: 1, y: 0 }}
              exit={motionOk ? { opacity: 0, y: -8 } : undefined}
              transition={{ duration: motionOk ? 0.28 : 0, ease: mkEase }}
            >
              <ActivePanel />
            </motion.div>
          </AnimatePresence>
        </div>
      </Container>
    </Section>
  );
}
