"use client";

import { useReducedMotion } from "motion/react";

export const mkEase = [0.22, 1, 0.36, 1] as const;

export const mkDuration = {
  fast: 0.4,
  base: 0.55,
  slow: 0.7,
} as const;

export const mkStagger = 0.07;

export function useMotionOk(): boolean {
  const prefersReduced = useReducedMotion();
  return prefersReduced !== true;
}
