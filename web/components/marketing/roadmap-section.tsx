import { CheckCircle2, Clock } from "lucide-react";
import { marketingHome } from "@/content/marketing";
import { Container, MkBadge, Section, SectionHeading } from "./primitives";
import { Reveal } from "./reveal";

export function RoadmapSection() {
  const roadmap = marketingHome.roadmap;

  return (
    <Section id="roadmap" tone="card">
      <Container>
        <Reveal>
          <SectionHeading
            eyebrow={roadmap.eyebrow}
            title={roadmap.title}
            description={roadmap.description}
          />
        </Reveal>

        <div className="mt-12 overflow-hidden rounded-[var(--mk-radius-card)] border border-[var(--mk-border)] bg-[var(--mk-border)]">
          <div className="grid gap-px lg:grid-cols-3">
            {roadmap.columns.map((column, index) => {
              const isNow = column.id === "now";
              return (
                <article
                  key={column.id}
                  className={
                    isNow
                      ? "flex h-full flex-col bg-white p-6 sm:p-7"
                      : "flex h-full flex-col bg-[#f6f7f5] p-6 sm:p-7"
                  }
                >
                  <Reveal delay={index * 0.06} y={14}>
                    <div className="flex items-center justify-between gap-3 border-b border-[var(--mk-border)] pb-4">
                      <h3 className="mk-heading text-xl font-bold text-[var(--mk-ink)]">
                        {column.label}
                      </h3>
                      <MkBadge variant={column.badgeVariant}>
                        {column.badge}
                      </MkBadge>
                    </div>

                    <ul className="mt-5 space-y-3">
                      {column.items.map((item) => (
                        <li
                          key={item}
                          className="flex items-start gap-2.5 text-sm leading-relaxed text-[var(--mk-text-muted)]"
                        >
                          {isNow ? (
                            <CheckCircle2
                              className="mt-0.5 size-4 shrink-0 text-[var(--mk-emerald)]"
                              aria-hidden="true"
                            />
                          ) : (
                            <Clock
                              className="mt-0.5 size-4 shrink-0 text-[var(--mk-text-muted)]"
                              aria-hidden="true"
                            />
                          )}
                          <span>{item}</span>
                        </li>
                      ))}
                    </ul>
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
