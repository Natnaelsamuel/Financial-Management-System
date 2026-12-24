"use client";

import Link from "next/link";
import { useId, useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { zodResolver } from "@hookform/resolvers/zod";
import { useForm } from "react-hook-form";
import { z } from "zod";
import { Plus, Trash2 } from "lucide-react";
import {
  JournalBadges,
  refreshJournal,
  Totals,
} from "@/components/accounting-ui";
import { Loading } from "@/components/chrome";
import {
  ErrorNotice,
  Field,
  Panel,
  Select,
  Table,
} from "@/components/feature-ui";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { ErrorState, useWorkspace } from "@/components/workspace";
import { PageHeading } from "@/components/workspace-pages";
import {
  formatCents,
  parseAmount,
  type OpeningBalancePreview,
} from "@/lib/accounting";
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
type ManualLine = {
  account_id: string;
  debit: string;
  credit: string;
  memo: string;
};

const emptyManualLine: ManualLine = {
  account_id: "",
  debit: "",
  credit: "",
  memo: "",
};

function OpeningBalanceWizard({ companyId }: { companyId: string }) {
  const [mode, setMode] = useState<"csv" | "manual">("csv");
  return (
    <div className="space-y-5">
      <div
        role="tablist"
        aria-label="Opening balance entry method"
        className="inline-flex rounded-lg border border-border bg-muted/40 p-1"
      >
        <Button
          type="button"
          role="tab"
          aria-selected={mode === "csv"}
          variant={mode === "csv" ? "default" : "ghost"}
          size="sm"
          onClick={() => setMode("csv")}
        >
          CSV import
        </Button>
        <Button
          type="button"
          role="tab"
          aria-selected={mode === "manual"}
          variant={mode === "manual" ? "default" : "ghost"}
          size="sm"
          onClick={() => setMode("manual")}
        >
          Manual entry
        </Button>
      </div>
      {mode === "csv" ? (
        <OpeningBalanceCSVWizard companyId={companyId} />
      ) : (
        <OpeningBalanceManualForm companyId={companyId} />
      )}
    </div>
  );
}

function OpeningBalanceManualForm({ companyId }: { companyId: string }) {
  const prefix = useId();
  const client = useQueryClient();
  const [openingDate, setOpeningDate] = useState("");
  const [description, setDescription] = useState("");
  const [lines, setLines] = useState<ManualLine[]>([
    { ...emptyManualLine },
    { ...emptyManualLine },
  ]);
  const [formError, setFormError] = useState<Error | null>(null);

  const accountsQuery = useQuery({
    queryKey: ["tenant", companyId, "accounts", "all"],
    queryFn: ({ signal }) => api.allAccounts(signal),
  });
  const postableAccounts = (accountsQuery.data ?? []).filter(
    (a) => a.is_active && a.is_postable,
  );

  let totalDebit = BigInt(0);
  let totalCredit = BigInt(0);
  for (const line of lines) {
    const d = parseAmount(line.debit);
    const c = parseAmount(line.credit);
    if (d !== null) totalDebit += d;
    if (c !== null) totalCredit += c;
  }
  const difference = totalDebit - totalCredit;

  const save = useMutation({
    mutationFn: async (postAfter: boolean) => {
      setFormError(null);
      if (!openingDate) {
        throw new Error("Enter an opening date.");
      }
      const populated = lines.filter(
        (l) =>
          l.account_id || l.debit.trim() || l.credit.trim() || l.memo.trim(),
      );
      if (populated.length < 2 && postAfter) {
        throw new Error("Add at least two lines to post an opening balance.");
      }
      const bodyLines = populated.map((l, i) => {
        if (!l.account_id) {
          throw new Error(`Select an account on line ${i + 1}.`);
        }
        const debit = parseAmount(l.debit);
        const credit = parseAmount(l.credit);
        if (debit === null || credit === null) {
          throw new Error(`Enter valid decimal amounts on line ${i + 1}.`);
        }
        const hasDebit = debit > BigInt(0);
        const hasCredit = credit > BigInt(0);
        if (hasDebit === hasCredit) {
          throw new Error(
            `Enter a positive debit or credit (not both) on line ${i + 1}.`,
          );
        }
        return {
          account_id: l.account_id,
          debit: hasDebit ? l.debit.trim() : null,
          credit: hasCredit ? l.credit.trim() : null,
          memo: l.memo.trim(),
        };
      });
      if (postAfter && difference !== BigInt(0)) {
        throw new Error("Debits and credits must balance before posting.");
      }
      const draft = await api.createOpeningBalance({
        opening_date: openingDate,
        description: description.trim() || undefined,
        lines: bodyLines,
      });
      if (!postAfter) return draft;
      try {
        return await api.postJournalEntry(draft.id);
      } catch (err) {
        client.setQueryData(openingBalanceKey(companyId), draft);
        void refreshJournal(client, companyId);
        throw err;
      }
    },
    onSuccess: (entry) => {
      client.setQueryData(openingBalanceKey(companyId), entry);
      void refreshJournal(client, companyId);
    },
    onError: (err) => {
      setFormError(err);
      if (err instanceof ApiError && err.code === "conflict") {
        void client.invalidateQueries({
          queryKey: openingBalanceKey(companyId),
        });
      }
    },
    meta: { inlineError: true },
  });

  const updateLine = (index: number, patch: Partial<ManualLine>) => {
    setLines((prev) =>
      prev.map((row, idx) => (idx === index ? { ...row, ...patch } : row)),
    );
  };

  return (
    <div className="space-y-5">
      <Panel className="space-y-4">
        <div className="grid gap-4 md:grid-cols-[minmax(10rem,1fr)_minmax(14rem,2fr)]">
          <Field id={`${prefix}-manual-date`} label="Opening date">
            <Input
              id={`${prefix}-manual-date`}
              type="date"
              value={openingDate}
              onChange={(e) => setOpeningDate(e.target.value)}
            />
          </Field>
          <Field id={`${prefix}-manual-desc`} label="Description">
            <Input
              id={`${prefix}-manual-desc`}
              placeholder="Opening balances"
              value={description}
              onChange={(e) => setDescription(e.target.value)}
            />
          </Field>
        </div>
        <p className="text-xs text-muted-foreground">
          Control accounts such as Accounts Receivable and Accounts Payable are
          allowed in opening balance entries.
        </p>
      </Panel>

      <Panel className="space-y-4">
        <div className="flex items-center justify-between">
          <h2 className="text-base font-semibold">Opening balance lines</h2>
          <Button
            type="button"
            variant="outline"
            size="sm"
            onClick={() =>
              setLines((prev) => [...prev, { ...emptyManualLine }])
            }
          >
            <Plus aria-hidden="true" />
            Add line
          </Button>
        </div>
        <ErrorNotice error={formError} />
        <div className="space-y-3">
          {lines.map((line, i) => (
            <div
              key={i}
              className="grid items-end gap-3 border-b border-border pb-3 sm:grid-cols-2 lg:grid-cols-[1.8fr_0.9fr_0.9fr_1.2fr_auto]"
            >
              <Field id={`${prefix}-l-${i}-acct`} label={`Account ${i + 1}`}>
                <Select
                  id={`${prefix}-l-${i}-acct`}
                  value={line.account_id}
                  onChange={(e) =>
                    updateLine(i, { account_id: e.target.value })
                  }
                >
                  <option value="">Select account</option>
                  {postableAccounts.map((a) => (
                    <option key={a.id} value={a.id}>
                      {a.code} · {a.name}
                    </option>
                  ))}
                </Select>
              </Field>
              <Field id={`${prefix}-l-${i}-debit`} label={`Debit ${i + 1}`}>
                <Input
                  id={`${prefix}-l-${i}-debit`}
                  inputMode="decimal"
                  placeholder="0.00"
                  value={line.debit}
                  onChange={(e) => updateLine(i, { debit: e.target.value })}
                />
              </Field>
              <Field id={`${prefix}-l-${i}-credit`} label={`Credit ${i + 1}`}>
                <Input
                  id={`${prefix}-l-${i}-credit`}
                  inputMode="decimal"
                  placeholder="0.00"
                  value={line.credit}
                  onChange={(e) => updateLine(i, { credit: e.target.value })}
                />
              </Field>
              <Field id={`${prefix}-l-${i}-memo`} label={`Memo ${i + 1}`}>
                <Input
                  id={`${prefix}-l-${i}-memo`}
                  value={line.memo}
                  onChange={(e) => updateLine(i, { memo: e.target.value })}
                />
              </Field>
              <Button
                type="button"
                variant="ghost"
                size="icon"
                className="text-destructive"
                aria-label={`Remove line ${i + 1}`}
                disabled={lines.length <= 2}
                onClick={() =>
                  setLines((prev) => prev.filter((_, idx) => idx !== i))
                }
              >
                <Trash2 aria-hidden="true" />
              </Button>
            </div>
          ))}
        </div>
        <Totals
          label="Opening balance totals"
          live
          values={[
            { label: "Total debit", amount: formatCents(totalDebit) },
            { label: "Total credit", amount: formatCents(totalCredit) },
            { label: "Difference", amount: formatCents(difference) },
          ]}
        />
        <div className="flex flex-wrap justify-end gap-2">
          <Button
            type="button"
            variant="outline"
            disabled={save.isPending}
            onClick={() => save.mutate(false)}
          >
            Save draft
          </Button>
          <Button
            type="button"
            disabled={save.isPending}
            onClick={() => save.mutate(true)}
          >
            {save.isPending ? "Saving…" : "Save and post"}
          </Button>
        </div>
      </Panel>
    </div>
  );
}

function OpeningBalanceCSVWizard({ companyId }: { companyId: string }) {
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
