import Link from "next/link";
import type { ReactNode } from "react";
import { cn } from "@/lib/utils";

export function Container({
  children,
  className,
}: {
  children: ReactNode;
  className?: string;
}) {
  return (
    <div
      className={cn("mx-auto w-full max-w-[1200px] px-5 sm:px-8", className)}
    >
      {children}
    </div>
  );
}

export function Section({
  children,
  id,
  tone = "light",
  className,
}: {
  children: ReactNode;
  id?: string;
  tone?: "dark" | "light" | "card";
  className?: string;
}) {
  return (
    <section
      id={id}
      className={cn(
        tone === "dark" && "mk-section-dark",
        tone === "light" && "mk-section-light",
        tone === "card" && "mk-section-card",
        "py-20 sm:py-28",
        className,
      )}
    >
      {children}
    </section>
  );
}

type ButtonVariant =
  "primary" | "secondary" | "ghost" | "darkPrimary" | "darkSecondary";

const buttonStyles: Record<ButtonVariant, string> = {
  primary:
    "bg-[var(--mk-emerald)] text-white hover:bg-[var(--mk-emerald-hover)] shadow-[var(--mk-shadow-sm)] mk-focus-light",
  secondary:
    "border border-[var(--mk-border)] bg-[var(--mk-card)] text-[var(--mk-text)] hover:bg-[var(--mk-bg)] mk-focus-light",
  ghost: "text-[var(--mk-text)] hover:bg-black/5 mk-focus-light",
  darkPrimary:
    "bg-[var(--mk-emerald-bright)] text-[var(--mk-ink)] hover:bg-[#4ae0a8] shadow-[var(--mk-shadow-sm)] mk-focus",
  darkSecondary:
    "border border-white/20 bg-white/5 text-[var(--mk-dark-text)] hover:bg-white/10 mk-focus",
};

export function MkButton({
  children,
  href,
  variant = "primary",
  size = "md",
  className,
  onClick,
  type = "button",
  ariaLabel,
}: {
  children: ReactNode;
  href?: string;
  variant?: ButtonVariant;
  size?: "sm" | "md" | "lg";
  className?: string;
  onClick?: () => void;
  type?: "button" | "submit" | "reset";
  ariaLabel?: string;
}) {
  const classes = cn(
    "inline-flex min-h-[44px] items-center justify-center gap-2 rounded-[var(--mk-radius-control)] font-medium whitespace-nowrap transition-colors duration-200",
    size === "sm" && "px-4 text-sm",
    size === "md" && "px-5 text-sm",
    size === "lg" && "px-6 text-base",
    buttonStyles[variant],
    className,
  );

  if (href) {
    return (
      <Link
        href={href}
        className={classes}
        aria-label={ariaLabel}
        onClick={onClick}
      >
        {children}
      </Link>
    );
  }

  return (
    <button
      type={type}
      className={classes}
      onClick={onClick}
      aria-label={ariaLabel}
    >
      {children}
    </button>
  );
}

type BadgeVariant =
  "emerald" | "darkEmerald" | "amber" | "indigo" | "muted" | "comingSoon";

const badgeStyles: Record<BadgeVariant, string> = {
  emerald:
    "border border-[var(--mk-emerald)]/20 bg-[var(--mk-emerald)]/10 text-[var(--mk-emerald)]",
  darkEmerald:
    "border border-[var(--mk-emerald-bright)]/30 bg-[var(--mk-emerald-bright)]/10 text-[var(--mk-emerald-bright)]",
  amber:
    "border border-[var(--mk-warning)]/35 bg-[var(--mk-warning-soft)] text-[var(--mk-warning-ink)]",
  indigo:
    "border border-[var(--mk-indigo)]/25 bg-[var(--mk-indigo)]/10 text-[#4338ca]",
  muted:
    "border border-[var(--mk-border)] bg-[var(--mk-bg)] text-[var(--mk-text-muted)]",
  comingSoon:
    "border border-[var(--mk-border)] bg-[var(--mk-bg)] text-[var(--mk-text-muted)]",
};

export function MkBadge({
  children,
  variant = "emerald",
  className,
}: {
  children: ReactNode;
  variant?: BadgeVariant;
  className?: string;
}) {
  return (
    <span
      className={cn(
        "inline-flex items-center gap-1.5 rounded-full px-3 py-1 text-xs font-semibold tracking-wide",
        badgeStyles[variant],
        className,
      )}
    >
      {children}
    </span>
  );
}

export function SectionHeading({
  eyebrow,
  title,
  description,
  tone = "light",
  align = "left",
  as = "h2",
  className,
}: {
  eyebrow?: string;
  title: string;
  description?: string;
  tone?: "light" | "dark";
  align?: "left" | "center";
  as?: "h1" | "h2";
  className?: string;
}) {
  const Heading = as;
  const centered = align === "center";
  return (
    <div
      className={cn(
        centered ? "mx-auto max-w-2xl text-center" : "max-w-2xl",
        className,
      )}
    >
      {eyebrow && (
        <MkBadge
          variant={tone === "dark" ? "darkEmerald" : "emerald"}
          className="mb-4"
        >
          {eyebrow}
        </MkBadge>
      )}
      <Heading
        className={cn(
          as === "h1" ? "mk-h1" : "mk-h2",
          tone === "dark"
            ? "text-[var(--mk-dark-text)]"
            : "text-[var(--mk-text)]",
        )}
      >
        {title}
      </Heading>
      {description && (
        <p
          className={cn(
            "mt-5 text-base leading-relaxed sm:text-lg",
            tone === "dark"
              ? "text-[var(--mk-dark-muted)]"
              : "text-[var(--mk-text-muted)]",
          )}
        >
          {description}
        </p>
      )}
    </div>
  );
}
