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
      className="border-b border-[var(--mk-border)] bg-[var(--mk-card)]"
    >
      <Container>
        <ul className="grid divide-y divide-[var(--mk-border)] sm:grid-cols-2 sm:divide-y-0 lg:grid-cols-4 lg:divide-x">
          {marketingHome.capabilityStrip.map((item, index) => {
            const Icon = iconMap[item.icon];
            return (
              <li
                key={item.id}
                className="py-6 sm:px-5 sm:first:pl-0 sm:last:pr-0 lg:py-8 lg:px-6"
              >
                <Reveal delay={index * 0.05} y={10} duration={0.42}>
                  <div className="flex items-start gap-3">
                    <Icon
                      className="mt-0.5 size-4 shrink-0 text-[var(--mk-emerald)]"
                      aria-hidden="true"
                    />
                    <p className="text-sm leading-snug font-medium text-[var(--mk-ink)]">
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
