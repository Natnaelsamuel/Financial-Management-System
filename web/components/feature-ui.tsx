"use client";

import {
  useEffect,
  useId,
  useRef,
  type ComponentProps,
  type ReactNode,
} from "react";
import { ChevronLeft, ChevronRight, X } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Label, fieldClass } from "@/components/ui/input";
import { errorMessage, numberedPage, text } from "@/lib/i18n";
import { cn } from "@/lib/utils";

export function Panel({
  children,
  className,
}: {
  children: ReactNode;
  className?: string;
}) {
  return (
    <section
      className={cn(
        "rounded-xl border border-border bg-card p-5 shadow-xs sm:p-6",
        className,
      )}
    >
      {children}
    </section>
  );
}

export function Field({
  id,
  label,
  labelClassName,
  error,
  children,
}: {
  id: string;
  label: string;
  labelClassName?: string;
  error?: string;
  children: ReactNode;
}) {
  return (
    <div className="min-w-0 space-y-2">
      <Label htmlFor={id} className={labelClassName}>
        {label}
      </Label>
      {children}
      {error && (
        <p id={`${id}-error`} className="text-xs text-destructive" role="alert">
          {error}
        </p>
      )}
    </div>
  );
}

export function Select({ className, ...props }: ComponentProps<"select">) {
  return (
    <select className={cn(fieldClass, "h-11 pr-8", className)} {...props} />
  );
}

export function Textarea({ className, ...props }: ComponentProps<"textarea">) {
  return (
    <textarea
      className={cn(fieldClass, "min-h-24 py-3", className)}
      {...props}
    />
  );
}

export function ErrorNotice({ error }: { error: Error | null }) {
  if (!error) return null;
  return (
    <p
      className="rounded-md bg-danger px-3 py-2.5 text-sm text-destructive"
      role="alert"
    >
      {errorMessage(error)}
    </p>
  );
}

export function Modal({
  title,
  children,
  close,
  busy = false,
  wide = false,
}: {
  title: string;
  children: ReactNode;
  close: () => void;
  busy?: boolean;
  wide?: boolean;
}) {
  const dialog = useRef<HTMLDialogElement>(null);
  const titleId = useId();
  useEffect(() => {
    const element = dialog.current;
    element?.showModal();
    return () => element?.close();
  }, []);
  return (
    <dialog
      ref={dialog}
      aria-labelledby={titleId}
      onCancel={(event) => {
        event.preventDefault();
        if (!busy) close();
      }}
      className={cn(
        "m-auto max-h-[calc(100dvh-2rem)] w-[calc(100%-1.5rem)] overflow-y-auto rounded-2xl border border-border bg-card text-foreground shadow-xl backdrop:bg-black/50",
        wide ? "max-w-4xl" : "max-w-xl",
      )}
    >
      <div className="flex items-center justify-between gap-4 border-b border-border px-5 py-3.5 sm:px-6">
        <h2 id={titleId} className="text-lg font-semibold tracking-tight">
          {title}
        </h2>
        <Button
          variant="ghost"
          size="icon"
          aria-label={text.features.close}
          disabled={busy}
          onClick={close}
        >
          <X aria-hidden="true" />
        </Button>
      </div>
      <div className="space-y-5 p-5 sm:p-6">{children}</div>
    </dialog>
  );
}

export function Confirm({
  title,
  description,
  close,
  confirm,
  error,
  busy,
}: {
  title: string;
  description: string;
  close: () => void;
  confirm: () => void;
  error: Error | null;
  busy: boolean;
}) {
  return (
    <Modal title={title} close={close} busy={busy}>
      <p className="text-sm leading-relaxed text-muted-foreground">
        {description}
      </p>
      <ErrorNotice error={error} />
      <div className="flex justify-end gap-2">
        <Button variant="outline" disabled={busy} onClick={close}>
          {text.features.cancel}
        </Button>
        <Button disabled={busy} onClick={confirm}>
          {title}
        </Button>
      </div>
    </Modal>
  );
}

export function Pagination({
  page,
  size,
  length,
  hasNext = length >= size,
  change,
}: {
  page: number;
  size: number;
  length: number;
  hasNext?: boolean;
  change: (page: number) => void;
}) {
  if (page === 1 && !hasNext) return null;
  return (
    <div className="flex items-center justify-between gap-3 border-t border-border px-4 py-3 text-xs text-muted-foreground">
      <span>{numberedPage(page)}</span>
      <div className="flex gap-2">
        <Button
          variant="outline"
          size="sm"
          disabled={page <= 1}
          onClick={() => change(page - 1)}
        >
          <ChevronLeft aria-hidden="true" />
          {text.previous}
        </Button>
        <Button
          variant="outline"
          size="sm"
          disabled={!hasNext}
          onClick={() => change(page + 1)}
        >
          {text.next}
          <ChevronRight aria-hidden="true" />
        </Button>
      </div>
    </div>
  );
}

export type TableColumn = string | { label: string; align?: "left" | "right" };

export function Table({
  columns,
  children,
  footer,
}: {
  columns: TableColumn[];
  children: ReactNode;
  footer?: ReactNode;
}) {
  return (
    <div className="overflow-x-auto">
      <table className="w-full border-collapse text-left text-sm">
        <thead className="bg-muted/65 text-xs text-muted-foreground">
          <tr>
            {columns.map((column) => {
              const { label, align } =
                typeof column === "string" ? { label: column } : column;
              return (
                <th
                  key={label}
                  scope="col"
                  className={cn(
                    "px-4 py-3 font-semibold",
                    align === "right" && "text-right",
                  )}
                >
                  {label}
                </th>
              );
            })}
          </tr>
        </thead>
        <tbody className="divide-y divide-border [&_td]:px-4 [&_td]:py-3 [&_td]:align-middle">
          {children}
        </tbody>
        {footer && (
          <tfoot className="border-t border-border bg-muted/65 [&_td]:px-4 [&_td]:py-3 [&_th]:px-4 [&_th]:py-3">
            {footer}
          </tfoot>
        )}
      </table>
    </div>
  );
}
