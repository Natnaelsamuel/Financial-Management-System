import { CheckCircle2, Clock } from "lucide-react";
import { marketingHome } from "@/content/marketing";
import { Container, MkBadge, Section, SectionHeading } from "./primitives";
import { Reveal } from "./reveal";

export function RoadmapSection() {
  const roadmap = marketingHome.roadmap;

  return (
    <Section id="roadmap" tone="light">
      <Container>
        <Reveal>
          <SectionHeading
            eyebrow={roadmap.eyebrow}
            title={roadmap.title}
            description={roadmap.description}
            align="center"
          />
        </Reveal>

        <div className="mt-12 grid gap-5 lg:grid-cols-3">
          {roadmap.columns.map((column, index) => {
            const isNow = column.id === "now";
            return (
              <Reveal key={column.id} delay={index * 0.08} y={18}>
                <article className="flex h-full flex-col rounded-[var(--mk-radius-card)] border border-[var(--mk-border)] bg-[var(--mk-card)] p-6 shadow-[var(--mk-shadow-sm)]">
                  <div className="flex items-center justify-between gap-3">
                    <h3 className="mk-heading text-xl font-bold text-[var(--mk-text)]">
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
                </article>
              </Reveal>
            );
          })}
        </div>
      </Container>
    </Section>
  );
}
