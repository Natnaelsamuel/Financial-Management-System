import { ArrowRight, CheckCircle2, FileSpreadsheet, Scale } from "lucide-react";
import { brand } from "@/config/brand";
import { marketingHome } from "@/content/marketing";
import { Container, Section, SectionHeading } from "./primitives";
import { Reveal } from "./reveal";

export function PeachtreeSection() {
  const section = marketingHome.peachtree;

  return (
    <Section id="migration" tone="card">
      <Container>
        <div className="grid items-center gap-12 lg:grid-cols-[1.05fr_0.95fr] lg:gap-16">
          <Reveal>
            <SectionHeading
              eyebrow={section.eyebrow}
              title={section.title}
              description={section.body}
            />
            <ul className="mt-7 space-y-3">
              {section.bullets.map((bullet) => (
                <li
                  key={bullet}
                  className="flex items-start gap-3 text-sm leading-relaxed text-[var(--mk-text-muted)] sm:text-base"
                >
                  <CheckCircle2
                    className="mt-0.5 size-5 shrink-0 text-[var(--mk-emerald)]"
                    aria-hidden="true"
                  />
                  <span>{bullet}</span>
                </li>
              ))}
            </ul>
          </Reveal>

          <Reveal delay={0.1}>
            <div className="rounded-[var(--mk-radius-card)] border border-[var(--mk-border)] bg-[var(--mk-bg)] p-6 shadow-[var(--mk-shadow-sm)] sm:p-8">
              <div className="grid items-center gap-5 sm:grid-cols-[1fr_auto_1fr]">
                {/* CSV files column */}
                <ul className="space-y-2.5" aria-label="Supported CSV imports">
                  {section.files.map((file) => (
                    <li
                      key={file.name}
                      className="flex items-center gap-2.5 rounded-xl border border-[var(--mk-border)] bg-[var(--mk-card)] px-3.5 py-2.5 shadow-[var(--mk-shadow-sm)]"
                    >
                      <FileSpreadsheet
                        className="size-4 shrink-0 text-[var(--mk-emerald)]"
                        aria-hidden="true"
                      />
                      <span className="mk-mono truncate text-xs font-medium text-[var(--mk-text)]">
                        {file.name}
                      </span>
                    </li>
                  ))}
                </ul>

                {/* Flow arrow */}
                <div
                  aria-hidden="true"
                  className="flex items-center justify-center"
                >
                  <span className="inline-flex size-10 items-center justify-center rounded-full border border-[var(--mk-emerald)]/25 bg-[var(--mk-emerald)]/10 text-[var(--mk-emerald)]">
                    <ArrowRight className="size-5 rotate-90 sm:rotate-0" />
                  </span>
                </div>

                {/* App destination card */}
                <div className="rounded-2xl border border-[var(--mk-ink)]/10 bg-[var(--mk-ink)] p-5 text-center text-[var(--mk-dark-text)] shadow-[var(--mk-shadow-lg)]">
                  <span className="mx-auto inline-flex size-11 items-center justify-center rounded-xl bg-[var(--mk-emerald-bright)]/15 text-[var(--mk-emerald-bright)] ring-1 ring-[var(--mk-emerald-bright)]/30">
                    <Scale className="size-5" aria-hidden="true" />
                  </span>
                  <p className="mk-heading mt-3 text-lg font-bold">
                    {brand.name}
                  </p>
                  <p className="mt-1 text-xs leading-relaxed text-[var(--mk-dark-muted)]">
                    {section.destinationLabel}
                  </p>
                </div>
              </div>
            </div>
          </Reveal>
        </div>
      </Container>
    </Section>
  );
}
