"use client";

import { useState } from "react";
import { ChevronDown } from "lucide-react";
import { marketingHome } from "@/content/marketing";
import { cn } from "@/lib/utils";
import { Container, Section, SectionHeading } from "./primitives";
import { Reveal } from "./reveal";

export function FaqSection() {
  const faq = marketingHome.faq;
  const [openId, setOpenId] = useState<string | null>(faq.items[0]?.id ?? null);

  return (
    <Section id="faq" tone="card">
      <Container className="max-w-3xl">
        <Reveal>
          <SectionHeading
            eyebrow={faq.eyebrow}
            title={faq.title}
            description={faq.description}
            align="center"
          />
        </Reveal>

        <div className="mt-12 divide-y divide-[var(--mk-border)] rounded-[var(--mk-radius-card)] border border-[var(--mk-border)] bg-[var(--mk-card)] shadow-[var(--mk-shadow-sm)]">
          {faq.items.map((item) => {
            const isOpen = openId === item.id;
            const buttonId = `mk-faq-btn-${item.id}`;
            const panelId = `mk-faq-panel-${item.id}`;
            return (
              <div key={item.id}>
                <h3>
                  <button
                    id={buttonId}
                    type="button"
                    aria-expanded={isOpen}
                    aria-controls={panelId}
                    onClick={() => setOpenId(isOpen ? null : item.id)}
                    className="mk-focus-light flex min-h-[60px] w-full items-center justify-between gap-4 px-5 py-4 text-left text-base font-semibold text-[var(--mk-text)] transition-colors hover:bg-[var(--mk-bg)]/70 sm:px-6"
                  >
                    <span>{item.question}</span>
                    <ChevronDown
                      aria-hidden="true"
                      className={cn(
                        "size-5 shrink-0 text-[var(--mk-text-muted)] transition-transform duration-200",
                        isOpen && "rotate-180 text-[var(--mk-emerald)]",
                      )}
                    />
                  </button>
                </h3>
                {isOpen && (
                  <div
                    id={panelId}
                    role="region"
                    aria-labelledby={buttonId}
                    className="px-5 pb-5 text-sm leading-relaxed text-[var(--mk-text-muted)] sm:px-6 sm:text-base"
                  >
                    {item.answer}
                  </div>
                )}
              </div>
            );
          })}
        </div>
      </Container>
    </Section>
  );
}
