"use client";

import type { ReactNode } from "react";
import { motion } from "motion/react";
import { cn } from "@/lib/utils";
import { mkDuration, mkEase, useMotionOk } from "./motion-utils";

export function Reveal({
  children,
  className,
  delay = 0,
  duration = mkDuration.base,
  y = 24,
}: {
  children: ReactNode;
  className?: string;
  delay?: number;
  duration?: number;
  y?: number;
}) {
  const motionOk = useMotionOk();

  return (
    <motion.div
      className={cn("mk-reveal", className)}
      initial={motionOk ? { opacity: 0, y } : false}
      whileInView={{ opacity: 1, y: 0 }}
      viewport={{ once: true, amount: "some" }}
      transition={
        motionOk ? { duration, delay, ease: mkEase } : { duration: 0 }
      }
    >
      {children}
    </motion.div>
  );
}
