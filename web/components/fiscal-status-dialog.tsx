"use client";

import Link from "next/link";
import { useId } from "react";
import { zodResolver } from "@hookform/resolvers/zod";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useForm } from "react-hook-form";
import { z } from "zod";
import { accountingLink, fiscalYearKey } from "@/components/accounting-ui";
import { ErrorNotice, Field, Modal, Textarea } from "@/components/feature-ui";
import { Button } from "@/components/ui/button";
import type { FiscalYear, FiscalYearDetail } from "@/lib/accounting";
import { api, ApiError } from "@/lib/api";
import { journalBatchPath, journalEntryPath } from "@/lib/routes";

export type FiscalStatusTarget = {
  kind: "year" | "period";
  yearId: string;
  item: FiscalYear;
};

export function FiscalStatusDialog({
  companyId,
  target,
  close,
}: {
  companyId: string;
  target: FiscalStatusTarget;
  close: () => void;
}) {
  const reasonId = useId();
  const client = useQueryClient();
  const reopen = target.item.status === "closed";
  const period = target.kind === "period";
  const label = reopen ? "Reopen" : "Close";
  const form = useForm<{ reason: string }>({
    resolver: zodResolver(
      z.object({
        reason: z
          .string()
          .trim()
          .refine(
            (value) => !reopen || value.length > 0,
            "Enter a reason for reopening.",
          ),
      }),
    ),
    defaultValues: { reason: "" },
  });
  const mutation = useMutation({
    mutationFn: async (reason: string) => {
      const transition = reopen ? "reopen" : "close";
      const body = reopen ? { reason } : undefined;
      return period
        ? api.changeFiscalPeriod(target.item.id, transition, body)
        : api.changeFiscalYear(target.item.id, transition, body);
    },
    onSuccess: async (result) => {
      const key = fiscalYearKey(companyId, target.yearId);
      if ("periods" in result) client.setQueryData(key, result);
      else
        client.setQueryData<FiscalYearDetail>(
          key,
          (year) =>
            year && {
              ...year,
              periods: year.periods.map((item) =>
                item.id === result.id ? result : item,
              ),
            },
        );
      await Promise.all(
        ["fiscal-years", "journal-batches", "audit"].map((resource) =>
          client.invalidateQueries({
            queryKey: ["tenant", companyId, resource],
          }),
        ),
      );
      close();
    },
    meta: { inlineError: true },
  });
  const reasonError = form.formState.errors.reason?.message;

  return (
    <Modal
      title={`${label} fiscal ${target.kind}`}
      close={close}
      busy={mutation.isPending}
    >
      <form
        noValidate
        className="space-y-4"
        onSubmit={form.handleSubmit(({ reason }) => mutation.mutate(reason))}
      >
        <p className="text-sm leading-relaxed text-muted-foreground">
          <strong className="text-foreground">{target.item.name}</strong>
          {!reopen &&
            (period
              ? " will be closed to new postings."
              : " will close once all its periods are closed.")}
        </p>
        {reopen && (
          <Field id={reasonId} label="Reason" error={reasonError}>
            <Textarea
              id={reasonId}
              aria-invalid={!!reasonError}
              aria-describedby={reasonError ? `${reasonId}-error` : undefined}
              disabled={mutation.isPending}
              {...form.register("reason")}
            />
          </Field>
        )}
        <ErrorNotice error={mutation.error} />
        {period && !reopen && <ClosingBlockers error={mutation.error} />}
        <div className="flex justify-end gap-2">
          <Button
            variant="outline"
            disabled={mutation.isPending}
            onClick={close}
          >
            Cancel
          </Button>
          <Button type="submit" disabled={mutation.isPending}>
            {label} {target.kind}
          </Button>
        </div>
      </form>
    </Modal>
  );
}

function ClosingBlockers({ error }: { error: Error | null }) {
  if (!(error instanceof ApiError) || error.code !== "conflict") return null;
  const drafts = error.details.flatMap(({ draft_ids }) => draft_ids ?? []);
  const batches = error.details.flatMap(({ batch_ids }) => batch_ids ?? []);
  return (
    <div className="space-y-3">
      {drafts.length > 0 && (
        <BlockerLinks
          label="Blocking drafts"
          ids={drafts}
          href={journalEntryPath}
        />
      )}
      {batches.length > 0 && (
        <BlockerLinks
          label="Blocking batches"
          ids={batches}
          href={journalBatchPath}
        />
      )}
    </div>
  );
}

function BlockerLinks({
  label,
  ids,
  href,
}: {
  label: string;
  ids: string[];
  href: (id: string) => string;
}) {
  return (
    <section className="rounded-md border border-border bg-canvas px-3 py-2">
      <h3 className="text-sm font-semibold">{label}</h3>
      <ul aria-label={label} className="mt-1 list-disc space-y-1 pl-4 text-xs">
        {ids.map((id) => (
          <li key={id}>
            <Link
              href={href(id)}
              className={`${accountingLink} wrap-break-word font-mono`}
            >
              {id}
            </Link>
          </li>
        ))}
      </ul>
    </section>
  );
}
