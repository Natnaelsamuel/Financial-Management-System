"use client";

import Link from "next/link";
import { useId, useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { zodResolver } from "@hookform/resolvers/zod";
import { useForm } from "react-hook-form";
import { z } from "zod";
import {
  JournalBadges,
  refreshJournal,
  Totals,
} from "@/components/accounting-ui";
import { Loading } from "@/components/chrome";
import { ErrorNotice, Field, Panel, Table } from "@/components/feature-ui";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { ErrorState, useWorkspace } from "@/components/workspace";
import { PageHeading } from "@/components/workspace-pages";
import type { OpeningBalancePreview } from "@/lib/accounting";
import { api, ApiError } from "@/lib/api";
import { formatDate } from "@/lib/dates";
import { text } from "@/lib/i18n";
import { journalEntryPath } from "@/lib/routes";

const openingDateSchema = z.object({
  opening_date: z.iso.date("Enter an opening date."),
});
const maxCSVSize = 2 * 1024 * 1024;

function openingBalanceKey(companyId: string) {
  return ["tenant", companyId, "opening-balances"] as const;
}

export function OpeningBalances() {
  const { company, role } = useWorkspace();
  return company && role === "admin" ? (
    <OpeningBalanceContent key={company.id} companyId={company.id} />
  ) : null;
}

function OpeningBalanceContent({ companyId }: { companyId: string }) {
  const query = useQuery({
    queryKey: openingBalanceKey(companyId),
    queryFn: ({ signal }) => api.openingBalance(signal),
  });
  const entry = query.data;
  return (
    <>
      <PageHeading title="Opening balances" />
      {query.isPending ? (
        <Loading />
      ) : query.isError ? (
        <ErrorState error={query.error} retry={() => void query.refetch()} />
      ) : entry ? (
        <Panel className="space-y-4">
          <div className="flex flex-wrap items-start justify-between gap-3">
            <div>
              <h2 className="text-lg font-semibold">Current opening balance</h2>
              <p className="mt-1 text-sm text-muted-foreground">
                {formatDate(entry.entry_date)}
                {entry.entry_number && ` · ${entry.entry_number}`}
              </p>
            </div>
            <JournalBadges entry={entry} />
          </div>
          <Totals
            label="Opening balance totals"
            values={[
              { label: "Total debit", amount: entry.total_debit },
              { label: "Total credit", amount: entry.total_credit },
            ]}
          />
          <Button asChild>
            <Link href={journalEntryPath(entry.id)}>
              {entry.status === "draft" ? "Review draft" : "View journal entry"}
            </Link>
          </Button>
        </Panel>
      ) : (
        <OpeningBalanceWizard companyId={companyId} />
      )}
    </>
  );
}

type OpeningUpload = { file: File; date: string };

function OpeningBalanceWizard({ companyId }: { companyId: string }) {
  const prefix = useId();
  const client = useQueryClient();
  const [file, setFile] = useState<File | null>(null);
  const form = useForm<z.infer<typeof openingDateSchema>>({
    resolver: zodResolver(openingDateSchema),
    defaultValues: { opening_date: "" },
  });
  const preview = useMutation({
    mutationFn: ({ file, date }: OpeningUpload) =>
      api.previewOpeningBalance(file, date),
    meta: { inlineError: true },
  });
  const create = useMutation({
    mutationFn: ({ file, date }: OpeningUpload) =>
      api.importOpeningBalance(file, date),
    onSuccess: (draft) => {
      client.setQueryData(openingBalanceKey(companyId), draft);
      void refreshJournal(client, companyId);
    },
    onError: (error) => {
      if (error instanceof ApiError && error.code === "conflict")
        void client.invalidateQueries({
          queryKey: openingBalanceKey(companyId),
        });
    },
    meta: { inlineError: true },
  });
  const busy = preview.isPending || create.isPending;
  const fileError =
    file && file.size > maxCSVSize
      ? "Choose a CSV file up to 2 MiB."
      : undefined;
  const dateError = form.formState.errors.opening_date?.message;
  const invalidRows =
    create.error instanceof ApiError
      ? create.error.details.filter(
          (issue) => issue.line && issue.errors?.length,
        )
      : [];

  function resetPreview() {
    preview.reset();
    create.reset();
  }

  return (
    <div className="space-y-5">
      <Panel>
        <form
          noValidate
          onSubmit={form.handleSubmit(({ opening_date }) => {
            if (file && !fileError) {
              create.reset();
              preview.mutate({ file, date: opening_date });
            }
          })}
        >
          <fieldset disabled={busy} className="space-y-4">
            <div className="grid gap-4 md:grid-cols-[minmax(10rem,1fr)_minmax(14rem,2fr)]">
              <Field
                id={`${prefix}-date`}
                label="Opening date"
                error={dateError}
              >
                <Input
                  id={`${prefix}-date`}
                  type="date"
                  aria-invalid={!!dateError}
                  aria-describedby={
                    dateError ? `${prefix}-date-error` : undefined
                  }
                  {...form.register("opening_date", { onChange: resetPreview })}
                />
              </Field>
              <Field id={`${prefix}-file`} label="CSV file" error={fileError}>
                <Input
                  id={`${prefix}-file`}
                  type="file"
                  accept=".csv,text/csv"
                  className="h-auto cursor-pointer py-2 file:mr-3 file:rounded-sm file:bg-accent file:px-2 file:py-1 file:text-accent-foreground"
                  aria-invalid={!!fileError}
                  aria-describedby={`${prefix}-columns${fileError ? ` ${prefix}-file-error` : ""}`}
                  onChange={(event) => {
                    setFile(event.target.files?.[0] ?? null);
                    resetPreview();
                  }}
                />
                <p
                  id={`${prefix}-columns`}
                  className="text-xs text-muted-foreground"
                >
                  Include the account_code, debit, and credit columns.
                </p>
              </Field>
            </div>
            <Button type="submit" disabled={!file || !!fileError}>
              {preview.isPending ? "Previewing…" : "Preview import"}
            </Button>
            <ErrorNotice error={preview.error} />
          </fieldset>
        </form>
      </Panel>
      {preview.data && (
        <Panel className="space-y-4">
          <h2 className="text-lg font-semibold">Import preview</h2>
          <PreviewResults report={preview.data} />
          <ErrorNotice error={create.error} />
          {invalidRows.length > 0 && (
            <ul
              aria-label="Import issues"
              className="list-disc space-y-1 pl-5 text-sm text-destructive"
            >
              {invalidRows.map(({ line, account_code, errors }) => (
                <li key={line}>
                  Line {line}
                  {account_code && ` · ${account_code}`} —{" "}
                  {errors?.map(({ message }) => message).join(". ")}
                </li>
              ))}
            </ul>
          )}
          <div className="flex justify-end">
            <Button
              disabled={!preview.data.can_import || busy}
              onClick={() => {
                if (preview.variables) create.mutate(preview.variables);
              }}
            >
              {create.isPending ? "Creating draft…" : "Create draft"}
            </Button>
          </div>
        </Panel>
      )}
    </div>
  );
}

function PreviewResults({ report }: { report: OpeningBalancePreview }) {
  return (
    <>
      <Totals
        label="Preview totals"
        values={[
          { label: "Total debit", amount: report.total_debit },
          { label: "Total credit", amount: report.total_credit },
          { label: "Difference", amount: report.difference },
        ]}
      />
      {report.warnings.length > 0 && (
        <div
          role="status"
          className="space-y-1 rounded-md bg-warning p-3 text-sm text-warning-foreground"
        >
          <ul className="list-disc pl-5">
            {report.warnings.map((warning) => (
              <li key={warning}>{warning}</li>
            ))}
          </ul>
          {report.can_import && <p>Balance the draft before posting.</p>}
        </div>
      )}
      <div className="overflow-hidden rounded-lg border border-border">
        <Table
          columns={[
            "Line",
            "Account code",
            { label: "Debit", align: "right" },
            { label: "Credit", align: "right" },
            "Issues",
          ]}
        >
          {report.rows.map((row) => (
            <tr key={row.line}>
              <td className="tabular-nums">{row.line}</td>
              <td className="max-w-32 wrap-break-word font-mono">
                {row.account_code || text.none}
              </td>
              <td className="max-w-32 wrap-break-word text-right tabular-nums">
                {row.debit || text.none}
              </td>
              <td className="max-w-32 wrap-break-word text-right tabular-nums">
                {row.credit || text.none}
              </td>
              <td className="min-w-40">
                {row.errors.length ? (
                  <ul className="list-disc space-y-1 pl-4 text-destructive">
                    {row.errors.map((issue, index) => (
                      <li key={`${issue.field}-${index}`}>{issue.message}</li>
                    ))}
                  </ul>
                ) : (
                  text.none
                )}
              </td>
            </tr>
          ))}
        </Table>
      </div>
    </>
  );
}
