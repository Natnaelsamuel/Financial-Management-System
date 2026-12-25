import { History, Layers, Percent, ShieldCheck } from "lucide-react";
import { marketingHome } from "@/content/marketing";
import { Container } from "./primitives";
import { Reveal } from "./reveal";

const iconMap = {
  history: History,
  shield: ShieldCheck,
  percent: Percent,
  layers: Layers,
} as const;

export function CapabilityStrip() {
  return (
    <section
      aria-label="Core capabilities"
      className="border-b border-[var(--mk-border)] bg-[var(--mk-card)] py-8 sm:py-10"
    >
      <Container>
        <ul className="grid gap-5 sm:grid-cols-2 lg:grid-cols-4 lg:gap-6">
          {marketingHome.capabilityStrip.map((item, index) => {
            const Icon = iconMap[item.icon];
            return (
              <li key={item.id}>
                <Reveal delay={index * 0.06} y={14} duration={0.45}>
                  <div className="flex items-center gap-3.5">
                    <span className="inline-flex size-10 shrink-0 items-center justify-center rounded-xl border border-[var(--mk-emerald)]/15 bg-[var(--mk-emerald)]/10 text-[var(--mk-emerald)]">
                      <Icon className="size-5" aria-hidden="true" />
                    </span>
                    <p className="text-sm leading-snug font-semibold text-[var(--mk-text)]">
                      {item.label}
                    </p>
                  </div>
                </Reveal>
              </li>
            );
          })}
        </ul>
      </Container>
    </section>
  );
}
