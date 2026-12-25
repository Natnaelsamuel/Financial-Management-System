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

  // Desktop-only pointer parallax (≥ 1024px)
  const pointerX = useMotionValue(0);
  const pointerY = useMotionValue(0);
  const springX = useSpring(pointerX, { stiffness: 120, damping: 20 });
  const springY = useSpring(pointerY, { stiffness: 120, damping: 20 });
  const toastParallaxX = useTransform(springX, (v) => v * 12);
  const toastParallaxY = useTransform(springY, (v) => v * 10);
  const cardParallaxX = useTransform(springX, (v) => v * -9);
  const cardParallaxY = useTransform(springY, (v) => v * -8);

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
      className="relative mx-auto w-full max-w-[580px] lg:max-w-none"
      onPointerMove={handlePointerMove}
      onPointerLeave={handlePointerLeave}
      data-testid="hero-product-demo"
    >
      {/* Main browser-style mock window */}
      <motion.div
        className="mk-demo-window mk-demo-el relative overflow-hidden rounded-[20px]"
        initial={showMotion ? { opacity: 0, scale: 0.96, y: 20 } : false}
        animate={{ opacity: 1, scale: 1, y: 0 }}
        transition={
          showMotion ? { duration: 0.65, ease: mkEase } : { duration: 0 }
        }
      >
        {/* Window chrome */}
        <div className="flex items-center justify-between gap-3 border-b border-white/10 bg-white/[0.03] px-4 py-3">
          <div className="flex items-center gap-1.5">
            <span className="size-2.5 rounded-full bg-white/20" />
            <span className="size-2.5 rounded-full bg-white/20" />
            <span className="size-2.5 rounded-full bg-white/20" />
          </div>
          <div className="mk-mono hidden items-center gap-1.5 rounded-md bg-white/[0.05] px-2.5 py-1 text-[11px] text-[var(--mk-dark-muted)] sm:flex">
            <Lock className="size-3 text-[var(--mk-emerald-bright)]" />
            {demo.windowTitle}
          </div>
          <span className="rounded-full border border-white/15 bg-white/5 px-2.5 py-0.5 text-[10px] font-semibold tracking-wider text-[var(--mk-dark-muted)] uppercase">
            {demo.sampleLabel}
          </span>
        </div>

        {/* Window body */}
        <div className="relative p-5 sm:p-6">
          {/* Entry header */}
          <div className="flex items-start justify-between gap-3">
            <motion.div
              className="mk-demo-el"
              initial={motionOk ? { opacity: 0, y: 8 } : false}
              animate={
                activeStage.title ? { opacity: 1, y: 0 } : { opacity: 0, y: 8 }
              }
              transition={{ duration: 0.4, ease: mkEase }}
            >
              <p className="text-[11px] font-semibold tracking-wider text-[var(--mk-emerald-bright)] uppercase">
                Journal entry
              </p>
              <h3 className="mk-heading mt-0.5 text-lg font-bold text-[var(--mk-dark-text)] sm:text-xl">
                {demo.entryTitle}
              </h3>
            </motion.div>

            {/* Fixed-size status slot to avoid any layout shift */}
            <div className="relative h-7 w-[112px] shrink-0">
              <span
                className={cn(
                  "mk-demo-unbalanced absolute inset-0 inline-flex items-center justify-center rounded-full border border-[var(--mk-warning)]/40 bg-[var(--mk-warning)]/15 text-[11px] font-semibold text-[#fbbf24] transition-opacity duration-200",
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
                  "mk-demo-balanced absolute inset-0 inline-flex items-center justify-center gap-1 rounded-full border border-[var(--mk-emerald-bright)]/40 bg-[var(--mk-emerald-bright)]/15 text-[11px] font-semibold text-[var(--mk-emerald-bright)] transition-opacity duration-200",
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

          {/* Lines table (fixed rows reserve full height) */}
          <div className="mt-5 overflow-hidden rounded-xl border border-white/10 bg-white/[0.02]">
            <div className="grid grid-cols-[1.2fr_1fr_1fr] border-b border-white/10 px-3.5 py-2 text-[10px] font-semibold tracking-wider text-[var(--mk-dark-muted)] uppercase sm:px-4">
              <span>Account</span>
              <span className="text-right">Debit</span>
              <span className="text-right">Credit</span>
            </div>

            <div className="divide-y divide-white/[0.07]">
              {demo.lines.map((line, index) => {
                const isActive = lineActive[index];
                return (
                  <motion.div
                    key={`${line.account}-${cycle}`}
                    className="mk-demo-el grid min-h-[46px] grid-cols-[1.2fr_1fr_1fr] items-center px-3.5 py-2.5 text-sm sm:px-4"
                    initial={motionOk ? { opacity: 0, y: 10 } : false}
                    animate={
                      isActive ? { opacity: 1, y: 0 } : { opacity: 0, y: 10 }
                    }
                    transition={{ duration: 0.4, ease: mkEase }}
                  >
                    <span className="font-medium text-[var(--mk-dark-text)]">
                      {line.account}
                    </span>
                    <span className="mk-mono text-right text-[13px] text-[var(--mk-dark-text)] sm:text-sm">
                      {line.side === "debit" ? (
                        <CountUpAmount
                          target={line.amount}
                          active={isActive}
                          instant={instant}
                          paused={paused}
                          durationMs={900}
                        />
                      ) : (
                        <span className="text-white/25">—</span>
                      )}
                    </span>
                    <span className="mk-mono text-right text-[13px] text-[var(--mk-dark-text)] sm:text-sm">
                      {line.side === "credit" ? (
                        <CountUpAmount
                          target={line.amount}
                          active={isActive}
                          instant={instant}
                          paused={paused}
                          durationMs={900}
                        />
                      ) : (
                        <span className="text-white/25">—</span>
                      )}
                    </span>
                  </motion.div>
                );
              })}
            </div>

            {/* Totals row */}
            <motion.div
              className="mk-demo-el grid min-h-[48px] grid-cols-[1.2fr_1fr_1fr] items-center border-t border-white/15 bg-white/[0.04] px-3.5 py-2.5 sm:px-4"
              initial={motionOk ? { opacity: 0, y: 8 } : false}
              animate={
                activeStage.totals ? { opacity: 1, y: 0 } : { opacity: 0, y: 8 }
              }
              transition={{ duration: 0.4, ease: mkEase }}
            >
              <span className="text-xs font-semibold tracking-wider text-[var(--mk-dark-muted)] uppercase">
                {demo.debitLabel} / {demo.creditLabel}
              </span>
              <span className="mk-mono text-right text-[13px] font-semibold text-[var(--mk-emerald-bright)] sm:text-sm">
                <CountUpAmount
                  key={`tot-d-${cycle}`}
                  target={115000}
                  active={activeStage.totals}
                  instant={instant}
                  paused={paused}
                  durationMs={450}
                />
              </span>
              <span className="mk-mono text-right text-[13px] font-semibold text-[var(--mk-emerald-bright)] sm:text-sm">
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

          {/* Action bar with Post button and Posted JE-000042 stamp */}
          <div className="mt-5 flex min-h-[44px] items-center justify-between gap-3">
            <motion.div
              className="mk-demo-el inline-flex items-center gap-1.5 rounded-lg border-2 border-[var(--mk-emerald-bright)]/60 bg-[var(--mk-emerald-bright)]/15 px-3 py-1.5 text-xs font-bold tracking-wider text-[var(--mk-emerald-bright)] uppercase"
              initial={motionOk ? { opacity: 0, scale: 1.25 } : false}
              animate={
                activeStage.stamp
                  ? { opacity: 1, scale: 1 }
                  : { opacity: 0, scale: 1.25 }
              }
              transition={{ duration: 0.4, ease: mkEase }}
            >
              <CheckCircle2 className="size-3.5" />
              <span className="mk-mono">{demo.postedStamp}</span>
            </motion.div>

            <motion.div
              className={cn(
                "inline-flex min-h-[38px] items-center justify-center rounded-xl px-5 text-sm font-semibold transition-colors duration-200",
                activeStage.stamp
                  ? "bg-white/10 text-[var(--mk-dark-muted)]"
                  : "bg-[var(--mk-emerald-bright)] text-[var(--mk-ink)]",
              )}
              animate={activeStage.pressing ? { scale: 0.94 } : { scale: 1 }}
              transition={{ duration: 0.16, ease: mkEase }}
            >
              {demo.postLabel}
            </motion.div>
          </div>
        </div>
      </motion.div>

      {/* Floating cards row — reserved height, zero CLS across all viewports */}
      <div className="mt-4 grid gap-3 sm:grid-cols-[1fr_1.35fr]">
        {/* Floating Trial balance card */}
        <motion.div
          style={{ x: cardParallaxX, y: cardParallaxY }}
          className="min-h-[82px]"
        >
          <motion.div
            className="mk-demo-float mk-demo-el flex h-full items-center justify-between gap-3 rounded-2xl px-4 py-3.5"
            initial={motionOk ? { opacity: 0, y: 16 } : false}
            animate={
              activeStage.toast ? { opacity: 1, y: 0 } : { opacity: 0, y: 16 }
            }
            transition={{ duration: 0.45, delay: 0.08, ease: mkEase }}
          >
            <div>
              <p className="text-[11px] font-medium text-[var(--mk-dark-muted)]">
                {demo.trialBalanceTitle}
              </p>
              <p className="mk-mono mt-0.5 text-base font-bold text-[var(--mk-dark-text)]">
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
            <span className="inline-flex items-center gap-1 rounded-full bg-[var(--mk-emerald-bright)]/15 px-2.5 py-1 text-[11px] font-semibold text-[var(--mk-emerald-bright)]">
              <CheckCircle2 className="size-3.5" />
              {demo.balancedLabel}
            </span>
          </motion.div>
        </motion.div>

        {/* Floating Audit toast */}
        <motion.div
          style={{ x: toastParallaxX, y: toastParallaxY }}
          className="min-h-[82px]"
        >
          <motion.div
            className="mk-demo-float mk-demo-el flex h-full items-center gap-3 rounded-2xl px-4 py-3.5"
            initial={motionOk ? { opacity: 0, x: 28 } : false}
            animate={
              activeStage.toast ? { opacity: 1, x: 0 } : { opacity: 0, x: 28 }
            }
            transition={{ duration: 0.48, ease: mkEase }}
          >
            <span className="inline-flex size-9 shrink-0 items-center justify-center rounded-full bg-[var(--mk-indigo)]/25 text-xs font-bold text-[#c7d2fe] ring-1 ring-[var(--mk-indigo)]/40">
              {demo.toastInitials}
            </span>
            <div className="min-w-0">
              <p className="text-[10px] font-semibold tracking-wider text-[var(--mk-emerald-bright)] uppercase">
                Audit log
              </p>
              <p className="mt-0.5 text-xs leading-snug font-medium text-[var(--mk-dark-text)] sm:text-[13px]">
                {demo.toastText}
              </p>
            </div>
          </motion.div>
        </motion.div>
      </div>
    </div>
  );
}
