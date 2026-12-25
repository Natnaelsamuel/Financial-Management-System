import Link from "next/link";
import type { ReactNode } from "react";
import { cn } from "@/lib/utils";

export function BrandMark({
  tone = "dark",
  className,
}: {
  tone?: "dark" | "light";
  className?: string;
}) {
  return (
    <svg
      aria-hidden="true"
      viewBox="0 0 24 24"
      className={cn("size-5 shrink-0", className)}
      fill="none"
    >
      <rect
        x="2"
        y="5"
        width="13"
        height="3.2"
        rx="1"
        fill={tone === "dark" ? "#0B1220" : "#FFFFFF"}
      />
      <rect x="9" y="10.4" width="13" height="3.2" rx="1" fill="#0E7C66" />
      <rect
        x="2"
        y="15.8"
        width="20"
        height="3.2"
        rx="1"
        fill={tone === "dark" ? "#0B1220" : "#FFFFFF"}
      />
    </svg>
  );
}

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
        tone !== "dark" && "border-b border-[var(--mk-border)]",
        "py-20 sm:py-24",
        className,
      )}
    >
      {children}
    </section>
  );
}

type ButtonVariant =
  "primary" | "secondary" | "ghost" | "darkPrimary" | "darkSecondary" | "ink";

const buttonStyles: Record<ButtonVariant, string> = {
  primary:
    "bg-[var(--mk-emerald)] text-white hover:bg-[var(--mk-emerald-hover)] mk-focus-light",
  ink: "bg-[var(--mk-ink)] text-white hover:bg-[#1a2538] mk-focus-light",
  secondary:
    "border border-[var(--mk-border-strong)] bg-[var(--mk-card)] text-[var(--mk-text)] hover:border-[var(--mk-ink)]/40 hover:bg-[#fafbfa] mk-focus-light",
  ghost:
    "text-[var(--mk-text-muted)] hover:text-[var(--mk-text)] mk-focus-light",
  darkPrimary:
    "bg-[var(--mk-emerald-bright)] text-[var(--mk-ink)] hover:bg-[#4ae0a8] mk-focus",
  darkSecondary:
    "border border-white/25 bg-transparent text-[var(--mk-dark-text)] hover:bg-white/10 mk-focus",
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
    "inline-flex min-h-[44px] items-center justify-center gap-2 rounded-[var(--mk-radius-control)] font-semibold whitespace-nowrap transition-colors duration-150",
    size === "sm" && "px-4 text-sm",
    size === "md" && "px-5 text-sm",
    size === "lg" && "px-6 text-[15px]",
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
    "border border-[var(--mk-emerald)]/25 bg-[var(--mk-emerald)]/10 text-[var(--mk-emerald)]",
  darkEmerald:
    "border border-[var(--mk-emerald-bright)]/35 bg-[var(--mk-emerald-bright)]/10 text-[var(--mk-emerald-bright)]",
  amber:
    "border border-[var(--mk-warning)]/35 bg-[var(--mk-warning-soft)] text-[var(--mk-warning-ink)]",
  indigo:
    "border border-[var(--mk-border-strong)] bg-[var(--mk-bg)] text-[var(--mk-text)]",
  muted:
    "border border-[var(--mk-border)] bg-[var(--mk-bg)] text-[var(--mk-text-muted)]",
  comingSoon:
    "border border-[var(--mk-border-strong)] bg-white text-[var(--mk-text-muted)]",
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
        "mk-mono inline-flex items-center gap-1.5 rounded-full px-2.5 py-0.5 text-[11px] font-semibold tracking-wide",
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
        <p
          className={cn(
            "mk-eyebrow mb-3.5",
            tone === "dark"
              ? "text-[var(--mk-emerald-bright)]"
              : "text-[var(--mk-emerald)]",
          )}
        >
          {eyebrow}
        </p>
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
            "mt-4 text-base leading-relaxed sm:text-[17px]",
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

export function EditorialPageHeader({
  eyebrow,
  title,
  description,
  children,
}: {
  eyebrow: string;
  title: string;
  description?: string;
  children?: ReactNode;
}) {
  return (
    <section className="mk-page-header py-16 sm:py-20">
      <Container>
        <SectionHeading
          eyebrow={eyebrow}
          title={title}
          description={description}
          as="h1"
          className="max-w-3xl"
        />
        {children && <div className="mt-8">{children}</div>}
      </Container>
    </section>
  );
}
