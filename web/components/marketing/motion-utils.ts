"use client";

import { useSyncExternalStore } from "react";
import { useReducedMotion } from "motion/react";

export const mkEase = [0.22, 1, 0.36, 1] as const;

export const mkDuration = {
  fast: 0.4,
  base: 0.55,
  slow: 0.7,
} as const;

export const mkStagger = 0.07;

const emptySubscribe = () => () => {};

export function useMotionOk(): boolean {
  const prefersReduced = useReducedMotion();
  const hydrated = useSyncExternalStore(
    emptySubscribe,
    () => true,
    () => false,
  );
  if (!hydrated) return true;
  return prefersReduced !== true;
}
