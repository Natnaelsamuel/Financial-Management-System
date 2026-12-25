import Link from "next/link";
import { ArrowRight } from "lucide-react";
import { brand } from "@/config/brand";
import { marketingHome } from "@/content/marketing";
import { Container, Section } from "./primitives";
import { Reveal } from "./reveal";

export function AboutStripSection() {
  const about = marketingHome.aboutStrip;

  return (
    <Section id="about-preview" tone="light">
      <Container>
        <Reveal>
          <div className="grid gap-10 lg:grid-cols-[1.1fr_0.9fr] lg:items-end">
            <div>
              <p className="mk-eyebrow mb-4 text-[var(--mk-emerald)]">
                {about.eyebrow}
              </p>
              <blockquote className="mk-heading text-2xl leading-snug font-bold tracking-[-0.03em] text-[var(--mk-ink)] sm:text-3xl lg:text-[2.15rem]">
                “{about.quote}”
              </blockquote>
            </div>
            <div className="lg:text-right">
              <Link
                href={brand.links.about}
                className="mk-focus-light inline-flex min-h-[44px] items-center gap-2 rounded-md text-sm font-semibold text-[var(--mk-emerald)] hover:underline"
              >
                {about.cta}
                <ArrowRight className="size-4" aria-hidden="true" />
              </Link>
            </div>
          </div>

          <div className="mt-12 grid divide-y divide-[var(--mk-border)] border-y border-[var(--mk-border)] md:grid-cols-3 md:divide-x md:divide-y-0">
            {about.principles.map((item) => (
              <div
                key={item.title}
                className="py-6 md:px-6 md:first:pl-0 md:last:pr-0"
              >
                <span className="mk-mono text-xs font-semibold text-[var(--mk-emerald)]">
                  {item.number}
                </span>
                <h3 className="mk-heading mt-2 text-lg font-bold tracking-[-0.02em] text-[var(--mk-ink)]">
                  {item.title}
                </h3>
                <p className="mt-2 text-sm leading-relaxed text-[var(--mk-text-muted)]">
                  {item.description}
                </p>
              </div>
            ))}
          </div>
        </Reveal>
      </Container>
    </Section>
  );
}
