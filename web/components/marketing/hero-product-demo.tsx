"use client";

import { useEffect, useRef, useState, useSyncExternalStore } from "react";
import { motion, useMotionValue, useSpring, useTransform } from "motion/react";
import { Check, CheckCircle2, Lock } from "lucide-react";
import { marketingHome } from "@/content/marketing";
import { cn } from "@/lib/utils";
import { mkEase, useMotionOk } from "./motion-utils";

const TOTAL_LOOPS = 3;
const LOOP_DURATION_MS = 7600;

const T = {
  title: 800,
  line1: 850,
  line2: 1200,
  line3: 1550,
  totals: 2600,
  balanced: 2950,
  postPress: 3400,
  postRelease: 3580,
  stamp: 3520,
  toast: 4000,
} as const;

type DemoStage = {
  title: boolean;
  line1: boolean;
  line2: boolean;
  line3: boolean;
  totals: boolean;
  balanced: boolean;
  pressing: boolean;
  stamp: boolean;
  toast: boolean;
};

const FINAL_STAGE: DemoStage = {
  title: true,
  line1: true,
  line2: true,
  line3: true,
  totals: true,
  balanced: true,
  pressing: false,
  stamp: true,
  toast: true,
};

function stageForTime(ms: number): DemoStage {
  return {
    title: ms >= T.title,
    line1: ms >= T.line1,
    line2: ms >= T.line2,
    line3: ms >= T.line3,
    totals: ms >= T.totals,
    balanced: ms >= T.balanced,
    pressing: ms >= T.postPress && ms < T.postRelease,
    stamp: ms >= T.stamp,
    toast: ms >= T.toast,
  };
}

function stagesEqual(a: DemoStage, b: DemoStage): boolean {
  return (
    a.title === b.title &&
    a.line1 === b.line1 &&
    a.line2 === b.line2 &&
    a.line3 === b.line3 &&
    a.totals === b.totals &&
    a.balanced === b.balanced &&
    a.pressing === b.pressing &&
    a.stamp === b.stamp &&
    a.toast === b.toast
  );
}

const emptySubscribe = () => () => {};
const formatMoney = (value: number) =>
  value.toLocaleString("en-US", {
    minimumFractionDigits: 2,
    maximumFractionDigits: 2,
  });

function CountUpAmount({
  target,
  active,
  instant,
  paused,
  durationMs = 950,
}: {
  target: number;
  active: boolean;
  instant: boolean;
  paused: boolean;
  durationMs?: number;
}) {
  const [display, setDisplay] = useState(instant ? target : 0);
  const elapsedRef = useRef(0);
  const lastRef = useRef<number | null>(null);
  const pausedRef = useRef(paused);

  useEffect(() => {
    pausedRef.current = paused;
  }, [paused]);

  useEffect(() => {
    if (instant) {
      elapsedRef.current = durationMs;
      lastRef.current = null;
      return;
    }
    if (!active) {
      elapsedRef.current = 0;
      lastRef.current = null;
      return;
    }

    let frame = 0;
    const tick = (now: number) => {
      if (pausedRef.current) {
        lastRef.current = null;
        frame = window.requestAnimationFrame(tick);
        return;
      }
      if (lastRef.current === null) {
        lastRef.current = now;
      }
      const delta = now - lastRef.current;
      lastRef.current = now;
      elapsedRef.current = Math.min(durationMs, elapsedRef.current + delta);
      const progress = elapsedRef.current / durationMs;
      const eased = 1 - Math.pow(1 - progress, 3);
      setDisplay(target * eased);
      if (progress < 1) {
        frame = window.requestAnimationFrame(tick);
      }
    };

    frame = window.requestAnimationFrame(tick);
    return () => window.cancelAnimationFrame(frame);
  }, [active, durationMs, instant, target]);

  const shown = instant ? target : active ? display : 0;
  return <>{formatMoney(shown)}</>;
}

export function HeroProductDemo({ paused }: { paused: boolean }) {
  const motionOk = useMotionOk();
  const hydrated = useSyncExternalStore(
    emptySubscribe,
    () => true,
    () => false,
  );
  const [stage, setStage] = useState<DemoStage>(() => stageForTime(0));
  const [cycle, setCycle] = useState(0);
  const [done, setDone] = useState(false);

  const elapsedRef = useRef(0);
  const loopRef = useRef(1);
  const lastTickRef = useRef<number | null>(null);
  const pausedRef = useRef(paused);

  useEffect(() => {
    pausedRef.current = paused;
  }, [paused]);

  useEffect(() => {
    if (!motionOk || done) return;

    let frame = 0;
    const tick = (now: number) => {
      if (pausedRef.current) {
        lastTickRef.current = null;
        frame = window.requestAnimationFrame(tick);
        return;
      }
      if (lastTickRef.current === null) {
        lastTickRef.current = now;
      }
      const delta = Math.min(now - lastTickRef.current, 100);
      lastTickRef.current = now;
      elapsedRef.current += delta;

      if (loopRef.current >= TOTAL_LOOPS && elapsedRef.current >= T.toast) {
        setStage(FINAL_STAGE);
        setDone(true);
        return;
      }

      if (elapsedRef.current >= LOOP_DURATION_MS) {
        loopRef.current += 1;
        elapsedRef.current = 0;
        setCycle((c) => c + 1);
        setStage(stageForTime(0));
      } else {
        const next = stageForTime(elapsedRef.current);
        setStage((prev) => (stagesEqual(prev, next) ? prev : next));
      }

      frame = window.requestAnimationFrame(tick);
    };

    frame = window.requestAnimationFrame(tick);
    return () => window.cancelAnimationFrame(frame);
  }, [done, motionOk]);

  const activeStage = (hydrated && !motionOk) || done ? FINAL_STAGE : stage;
  const instant = (hydrated && !motionOk) || done;
  const demo = marketingHome.hero.demo;

  const pointerX = useMotionValue(0);
  const pointerY = useMotionValue(0);
  const springX = useSpring(pointerX, { stiffness: 120, damping: 20 });
  const springY = useSpring(pointerY, { stiffness: 120, damping: 20 });
  const toastParallaxX = useTransform(springX, (v) => v * 10);
  const toastParallaxY = useTransform(springY, (v) => v * 8);
  const cardParallaxX = useTransform(springX, (v) => v * -8);
  const cardParallaxY = useTransform(springY, (v) => v * -7);

  const handlePointerMove = (event: React.PointerEvent<HTMLDivElement>) => {
    if (!motionOk || typeof window === "undefined") return;
    if (!window.matchMedia("(min-width: 1024px)").matches) return;
    const rect = event.currentTarget.getBoundingClientRect();
    const nx = ((event.clientX - rect.left) / rect.width - 0.5) * 2;
    const ny = ((event.clientY - rect.top) / rect.height - 0.5) * 2;
    pointerX.set(nx);
    pointerY.set(ny);
  };

  const handlePointerLeave = () => {
    pointerX.set(0);
    pointerY.set(0);
  };

  const lineActive = [activeStage.line1, activeStage.line2, activeStage.line3];
  const showMotion = !hydrated || motionOk;

  return (
    <div
      aria-hidden="true"
      className="relative mx-auto w-full lg:pb-4"
      onPointerMove={handlePointerMove}
      onPointerLeave={handlePointerLeave}
      data-testid="hero-product-demo"
    >
      {/* Space Black MacBook Pro assembly */}
      <motion.div
        className="mk-demo-el relative"
        initial={showMotion ? { opacity: 0, scale: 0.985, y: 18 } : false}
        animate={{ opacity: 1, scale: 1, y: 0 }}
        transition={
          showMotion ? { duration: 0.65, ease: mkEase } : { duration: 0 }
        }
      >
        {/* Display lid */}
        <div className="mk-mac-lid mx-auto w-full sm:w-[91.5%]">
          <div className="mk-mac-bezel">
            {/* Inner glass display */}
            <div className="mk-mac-screen">
              {/* Centered camera notch (tablet & desktop) */}
              <div className="mk-mac-notch hidden sm:flex">
                <span className="mk-mac-sensor" />
                <span className="mk-mac-lens" />
              </div>
              {/* Subtle specular glass reflection */}
              <div className="mk-mac-glare" />

              {/* Row 1: macOS window dots + Sample data (flanks camera notch on sm+) */}
              <div className="flex h-[32px] items-center justify-between border-b border-[var(--mk-border)]/70 bg-[#f1f3f0] px-3.5 sm:h-[28px] sm:px-4">
                <div className="flex items-center gap-1.5">
                  <span className="size-2.5 rounded-full bg-[#ff5f57] ring-1 ring-[#e0443e]/40 ring-inset" />
                  <span className="size-2.5 rounded-full bg-[#febc2e] ring-1 ring-[#d89e24]/40 ring-inset" />
                  <span className="size-2.5 rounded-full bg-[#28c840] ring-1 ring-[#1aab29]/40 ring-inset" />
                </div>
                <span className="mk-mono rounded bg-white px-1.5 py-[1px] text-[9.5px] font-semibold tracking-wider text-[var(--mk-text-muted)] uppercase ring-1 ring-[var(--mk-border)]">
                  {demo.sampleLabel}
                </span>
              </div>

              {/* Row 2 (sm+): centered Safari address bar */}
              <div className="hidden items-center justify-center border-b border-[var(--mk-border)] bg-[#f9faf8] px-5 py-2 sm:flex">
                <div className="mk-mono flex items-center gap-1.5 rounded-md border border-[var(--mk-border)] bg-white px-3 py-0.5 text-[11px] text-[var(--mk-text-muted)] shadow-[0_1px_1px_rgba(11,18,32,0.03)]">
                  <Lock className="size-3 text-[var(--mk-emerald)]" />
                  {demo.windowTitle}
                </div>
              </div>

              {/* Ledger sheet body */}
              <div className="relative p-3.5 sm:px-8 sm:pt-6 sm:pb-7 lg:px-10 lg:pb-8">
                <div className="flex items-start justify-between gap-3">
                  <motion.div
                    className="mk-demo-el"
                    initial={motionOk ? { opacity: 0, y: 8 } : false}
                    animate={
                      activeStage.title
                        ? { opacity: 1, y: 0 }
                        : { opacity: 0, y: 8 }
                    }
                    transition={{ duration: 0.4, ease: mkEase }}
                  >
                    <p className="mk-eyebrow text-[var(--mk-emerald)]">
                      General ledger · Manual entry
                    </p>
                    <h3 className="mk-heading mt-1 text-lg font-bold tracking-[-0.02em] text-[var(--mk-ink)] sm:text-[21px]">
                      {demo.entryTitle}
                    </h3>
                  </motion.div>

                  {/* Fixed-size status slot to avoid any layout shift */}
                  <div className="relative h-7 w-[114px] shrink-0">
                    <span
                      className={cn(
                        "mk-demo-unbalanced mk-mono absolute inset-0 inline-flex items-center justify-center rounded-md border border-[var(--mk-warning)]/40 bg-[var(--mk-warning-soft)] text-[11px] font-semibold text-[var(--mk-warning-ink)] transition-opacity duration-200",
                        activeStage.totals && !activeStage.balanced
                          ? "opacity-100"
                          : "opacity-0",
                      )}
                    >
                      {demo.unbalancedLabel}
                    </span>
                    <span
                      key={`bal-${cycle}`}
                      className={cn(
                        "mk-demo-balanced mk-mono absolute inset-0 inline-flex items-center justify-center gap-1 rounded-md border border-[var(--mk-emerald)]/35 bg-[var(--mk-emerald)]/10 text-[11px] font-semibold text-[var(--mk-emerald)] transition-opacity duration-200",
                        activeStage.balanced
                          ? "mk-balanced-pulse opacity-100"
                          : "opacity-0",
                      )}
                    >
                      <Check className="size-3" />
                      {demo.balancedLabel}
                    </span>
                  </div>
                </div>

                {/* Crisp ruled ledger table */}
                <div className="mt-5 overflow-hidden border-y border-[var(--mk-ink)]/15 sm:mt-6">
                  <div className="mk-mono grid grid-cols-[1.02fr_1fr_1fr] gap-x-1.5 border-b border-[var(--mk-border)] bg-[#f8f9f7] px-2.5 py-2.5 text-[9.5px] font-semibold tracking-wider text-[var(--mk-text-muted)] uppercase sm:grid-cols-[1.35fr_1fr_1fr] sm:gap-x-0 sm:px-4 sm:text-[10px]">
                    <span>Account</span>
                    <span className="text-right">Debit (ETB)</span>
                    <span className="text-right">Credit (ETB)</span>
                  </div>

                  <div className="divide-y divide-[var(--mk-border)]">
                    {demo.lines.map((line, index) => {
                      const isActive = lineActive[index];
                      return (
                        <motion.div
                          key={`${line.account}-${cycle}`}
                          className="mk-demo-el grid min-h-[46px] grid-cols-[1.02fr_1fr_1fr] items-center gap-x-1.5 px-2.5 py-2.5 text-[12.5px] sm:min-h-[48px] sm:grid-cols-[1.35fr_1fr_1fr] sm:gap-x-0 sm:px-4 sm:text-sm"
                          initial={motionOk ? { opacity: 0, y: 10 } : false}
                          animate={
                            isActive
                              ? { opacity: 1, y: 0 }
                              : { opacity: 0, y: 10 }
                          }
                          transition={{ duration: 0.4, ease: mkEase }}
                        >
                          <span className="font-medium text-[var(--mk-ink)]">
                            {line.account}
                          </span>
                          <span className="mk-mono text-right text-[12px] text-[var(--mk-ink)] sm:text-sm">
                            {line.side === "debit" ? (
                              <CountUpAmount
                                target={line.amount}
                                active={isActive}
                                instant={instant}
                                paused={paused}
                                durationMs={900}
                              />
                            ) : (
                              <span className="text-[var(--mk-border-strong)]">
                                —
                              </span>
                            )}
                          </span>
                          <span className="mk-mono text-right text-[12px] text-[var(--mk-ink)] sm:text-sm">
                            {line.side === "credit" ? (
                              <CountUpAmount
                                target={line.amount}
                                active={isActive}
                                instant={instant}
                                paused={paused}
                                durationMs={900}
                              />
                            ) : (
                              <span className="text-[var(--mk-border-strong)]">
                                —
                              </span>
                            )}
                          </span>
                        </motion.div>
                      );
                    })}
                  </div>

                  {/* Double-ruled accounting totals row */}
                  <motion.div
                    className="mk-demo-el grid min-h-[48px] grid-cols-[1.02fr_1fr_1fr] items-center gap-x-1.5 border-t-2 border-double border-[var(--mk-ink)]/25 bg-[#f8f9f7] px-2.5 py-2.5 sm:min-h-[50px] sm:grid-cols-[1.35fr_1fr_1fr] sm:gap-x-0 sm:px-4"
                    initial={motionOk ? { opacity: 0, y: 8 } : false}
                    animate={
                      activeStage.totals
                        ? { opacity: 1, y: 0 }
                        : { opacity: 0, y: 8 }
                    }
                    transition={{ duration: 0.4, ease: mkEase }}
                  >
                    <span className="mk-mono text-[10px] font-semibold tracking-wider text-[var(--mk-text-muted)] uppercase sm:text-[11px]">
                      {demo.debitLabel} / {demo.creditLabel}
                    </span>
                    <span className="mk-mono text-right text-[12px] font-bold text-[var(--mk-ink)] sm:text-sm">
                      <CountUpAmount
                        key={`tot-d-${cycle}`}
                        target={115000}
                        active={activeStage.totals}
                        instant={instant}
                        paused={paused}
                        durationMs={450}
                      />
                    </span>
                    <span className="mk-mono text-right text-[12px] font-bold text-[var(--mk-ink)] sm:text-sm">
                      <CountUpAmount
                        key={`tot-c-${cycle}`}
                        target={115000}
                        active={activeStage.totals}
                        instant={instant}
                        paused={paused}
                        durationMs={450}
                      />
                    </span>
                  </motion.div>
                </div>

                {/* Action bar with Post button and stamped Posted JE-000042 */}
                <div className="mt-5 flex min-h-[44px] items-center justify-between gap-2 sm:gap-3">
                  <motion.div
                    className="mk-demo-el inline-flex items-center gap-1.5 rounded-md border-2 border-[var(--mk-emerald)] bg-[var(--mk-emerald)]/10 px-2.5 py-1.5 text-[11px] font-bold tracking-wider text-[var(--mk-emerald)] uppercase sm:px-3 sm:text-xs"
                    initial={motionOk ? { opacity: 0, scale: 1.22 } : false}
                    animate={
                      activeStage.stamp
                        ? { opacity: 1, scale: 1 }
                        : { opacity: 0, scale: 1.22 }
                    }
                    transition={{ duration: 0.38, ease: mkEase }}
                  >
                    <CheckCircle2 className="size-3.5" />
                    <span className="mk-mono">{demo.postedStamp}</span>
                  </motion.div>

                  <motion.div
                    className={cn(
                      "inline-flex min-h-[38px] items-center justify-center rounded-lg px-4 text-sm font-semibold transition-colors duration-200 sm:px-5",
                      activeStage.stamp
                        ? "border border-[var(--mk-border)] bg-[#f3f4f1] text-[var(--mk-text-muted)]"
                        : "bg-[var(--mk-ink)] text-white",
                    )}
                    animate={
                      activeStage.pressing ? { scale: 0.94 } : { scale: 1 }
                    }
                    transition={{ duration: 0.16, ease: mkEase }}
                  >
                    {demo.postLabel}
                  </motion.div>
                </div>
              </div>
            </div>

            {/* Subtle dark glass lower bezel chin */}
            <div className="hidden h-[24px] items-center justify-center sm:flex">
              <span className="mk-mono text-[8.5px] font-medium tracking-[0.26em] text-white/25 uppercase select-none">
                Mizan Ledger
              </span>
            </div>
          </div>
        </div>

        {/* Recessed hinge seam */}
        <div className="mk-mac-hinge hidden sm:block sm:w-[88.5%]" />

        {/* Machined anodized aluminum base deck */}
        <div className="mk-mac-base w-full">
          <div className="mk-mac-thumb" />
        </div>

        {/* Subtle rubber feet peeking under the chassis */}
        <div className="mx-auto hidden w-[88%] justify-between sm:flex">
          <span className="mk-mac-foot" />
          <span className="mk-mac-foot" />
        </div>

        {/* Grounded two-layer studio contact + ambient shadow */}
        <div className="mk-mac-shadow" />
      </motion.div>

      {/* Crisp floating ledger cards anchored off the lower corners on desktop */}
      <div className="mt-4 grid gap-3 sm:mt-5 sm:grid-cols-2 lg:pointer-events-none lg:static lg:mt-0 lg:block">
        <motion.div
          style={{ x: cardParallaxX, y: cardParallaxY }}
          className="min-h-[76px] lg:pointer-events-auto lg:absolute lg:bottom-0 lg:-left-3 lg:z-30 lg:w-[272px] xl:-left-8"
        >
          <motion.div
            className="mk-demo-float-paper mk-demo-el flex h-full items-center justify-between gap-3 rounded-xl px-4 py-3.5"
            initial={motionOk ? { opacity: 0, y: 14 } : false}
            animate={
              activeStage.toast ? { opacity: 1, y: 0 } : { opacity: 0, y: 14 }
            }
            transition={{ duration: 0.45, delay: 0.08, ease: mkEase }}
          >
            <div>
              <p className="mk-eyebrow text-[var(--mk-text-muted)]">
                {demo.trialBalanceTitle}
              </p>
              <p className="mk-mono mt-1 text-base font-bold text-[var(--mk-ink)]">
                <CountUpAmount
                  key={`tb-${cycle}`}
                  target={demo.trialBalanceAmount}
                  active={activeStage.toast}
                  instant={instant}
                  paused={paused}
                  durationMs={1200}
                />
              </p>
            </div>
            <span className="mk-mono inline-flex items-center gap-1 rounded-md border border-[var(--mk-emerald)]/25 bg-[var(--mk-emerald)]/10 px-2.5 py-1 text-[11px] font-semibold text-[var(--mk-emerald)]">
              <CheckCircle2 className="size-3.5" />
              {demo.balancedLabel}
            </span>
          </motion.div>
        </motion.div>

        <motion.div
          style={{ x: toastParallaxX, y: toastParallaxY }}
          className="min-h-[76px] lg:pointer-events-auto lg:absolute lg:-right-3 lg:bottom-1.5 lg:z-30 lg:w-[360px] xl:-right-8"
        >
          <motion.div
            className="mk-demo-float-paper mk-demo-el flex h-full items-center gap-3.5 rounded-xl px-4 py-3.5"
            initial={motionOk ? { opacity: 0, x: 24 } : false}
            animate={
              activeStage.toast ? { opacity: 1, x: 0 } : { opacity: 0, x: 24 }
            }
            transition={{ duration: 0.48, ease: mkEase }}
          >
            <span className="mk-mono inline-flex size-9 shrink-0 items-center justify-center rounded-lg bg-[var(--mk-ink)] text-xs font-bold text-white">
              {demo.toastInitials}
            </span>
            <div className="min-w-0">
              <p className="mk-eyebrow text-[var(--mk-emerald)]">Audit log</p>
              <p className="mt-0.5 text-xs leading-snug font-medium text-[var(--mk-ink)] sm:text-[13px]">
                {demo.toastText}
              </p>
            </div>
          </motion.div>
        </motion.div>
      </div>
    </div>
  );
}
