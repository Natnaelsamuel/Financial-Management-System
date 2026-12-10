"use client";

import Link from "next/link";
import { useRouter } from "next/navigation";
import { useId, useState, type KeyboardEvent } from "react";
import { zodResolver } from "@hookform/resolvers/zod";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Controller, useFieldArray, useForm, useWatch } from "react-hook-form";
import { ArrowLeft, Plus, Trash2 } from "lucide-react";
import { z } from "zod";
import {
  accountingLink,
  journalEntryKey,
  refreshJournal,
  Totals,
  useChartAccounts,
} from "@/components/accounting-ui";
import { Loading } from "@/components/chrome";
import {
  ErrorNotice,
  Field,
  Panel,
  Select,
  Textarea,
} from "@/components/feature-ui";
import { JournalAccountPicker } from "@/components/journal-account-picker";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { ErrorState, useWorkspace } from "@/components/workspace";
import { PageHeading } from "@/components/workspace-pages";
import {
  amountInputHint,
  formatCents,
  maxJournalLines,
  parseAmount,
  type JournalEntryDetail,
  type JournalLineInput,
} from "@/lib/accounting";
import { api, ApiError, type Account, type Company } from "@/lib/api";
import { journalBatchPath, journalEntryPath, routes } from "@/lib/routes";

const emptyLine = { account_id: "", debit: "", credit: "", memo: "" };
const zero = BigInt(0);
const lineGrid =
  "grid items-start gap-3 sm:grid-cols-2 xl:grid-cols-[minmax(12rem,1.5fr)_minmax(7rem,1fr)_minmax(7rem,1fr)_minmax(9rem,1.3fr)_auto]";
const lineFields = [
  ["debit", "Debit"],
  ["credit", "Credit"],
  ["memo", "Memo"],
] as const;

const editorSchema = z.object({
  entry_date: z.iso.date("Enter a valid entry date."),
  description: z.string(),
  batch_id: z.string(),
  lines: z
    .array(
      z.object({
        account_id: z.string(),
        debit: z.string(),
        credit: z.string(),
        memo: z.string(),
      }),
    )
    .max(maxJournalLines),
});
type EditorValues = z.infer<typeof editorSchema>;

function hasContent(line: JournalLineInput) {
  return Boolean(
    line.account_id || line.debit.trim() || line.credit.trim() || line.memo,
  );
}

function inspectLine(line: JournalLineInput, eligible: Set<string>) {
  const debit = parseAmount(line.debit);
  const credit = parseAmount(line.credit);
  const errors: Partial<Record<keyof JournalLineInput, string>> = {};
  if (!eligible.has(line.account_id))
    errors.account_id = "Select an active postable account.";
  if (debit === null) errors.debit = amountInputHint;
  if (credit === null) errors.credit = amountInputHint;
  if (debit !== null && credit !== null && debit > zero === credit > zero) {
    errors.debit = "Enter one positive amount per line.";
  }
  if ([...line.memo].length > 500) errors.memo = "Use up to 500 characters.";
  return { debit: debit ?? zero, credit: credit ?? zero, errors };
}

function summarize(lines: JournalLineInput[], eligible: Set<string>) {
  let debit = zero;
  let credit = zero;
  let count = 0;
  let valid = true;
  for (const line of lines) {
    if (!hasContent(line)) continue;
    const current = inspectLine(line, eligible);
    debit += current.debit;
    credit += current.credit;
    count++;
    if (Object.keys(current.errors).length) valid = false;
  }
  return {
    debit,
    credit,
    balanced: valid && count >= 2 && debit > zero && debit === credit,
  };
}

function valuesFrom(entry?: JournalEntryDetail): EditorValues {
  return {
    entry_date: entry?.entry_date ?? new Date().toISOString().slice(0, 10),
    description: entry?.description ?? "",
    batch_id: "",
    lines: entry?.lines.length
      ? entry.lines.map(({ account_id, debit, credit, memo }) => ({
          account_id,
          debit: debit === "0.00" ? "" : debit,
          credit: credit === "0.00" ? "" : credit,
          memo,
        }))
      : [emptyLine],
  };
}

export function JournalEntryEditor({ id }: { id?: string }) {
  const { company } = useWorkspace();
  return company ? (
    <EditorData
      key={`${company.id}-${id ?? "new"}`}
      company={company}
      id={id}
    />
  ) : null;
}

function EditorData({ company, id }: { company: Company; id?: string }) {
  const accounts = useChartAccounts(company.id);
  const draft = useQuery({
    queryKey: journalEntryKey(company.id, id ?? ""),
    queryFn: ({ signal }) => api.journalEntry(id!, signal),
    enabled: !!id,
  });
  if (accounts.isPending || (id && draft.isPending)) return <Loading />;
  if (accounts.isError)
    return (
      <ErrorState
        error={accounts.error}
        retry={() => void accounts.refetch()}
      />
    );
  if (draft.isError)
    return (
      <ErrorState error={draft.error} retry={() => void draft.refetch()} />
    );
  if (draft.data && draft.data.status !== "draft") {
    return (
      <Panel>
        <p className="mb-3 text-sm">This entry has been posted.</p>
        <Link href={journalEntryPath(draft.data.id)} className={accountingLink}>
          View posted entry
        </Link>
      </Panel>
    );
  }
  return (
    <Editor company={company} accounts={accounts.data} entry={draft.data} />
  );
}

function Editor({
  company,
  accounts,
  entry,
}: {
  company: Company;
  accounts: Account[];
  entry?: JournalEntryDetail;
}) {
  const client = useQueryClient();
  const router = useRouter();
  const prefix = useId();
  const [version, setVersion] = useState(entry?.version);
  const newBatchEntry = !entry && company.posting_mode === "batch";
  const eligible = new Set(
    accounts
      .filter((account) => account.is_active && account.is_postable)
      .map((account) => account.id),
  );
  const batches = useQuery({
    queryKey: ["tenant", company.id, "journal-batches", "open"],
    queryFn: ({ signal }) => api.openJournalBatches(signal),
    enabled: newBatchEntry,
  });
  const form = useForm<EditorValues>({
    resolver: zodResolver(
      editorSchema.superRefine((values, ctx) => {
        if (
          newBatchEntry &&
          !batches.data?.some((batch) => batch.id === values.batch_id)
        ) {
          ctx.addIssue({
            code: "custom",
            path: ["batch_id"],
            message: "Select an open batch.",
          });
        }
        for (const [index, line] of values.lines.entries()) {
          if (!hasContent(line)) continue;
          for (const [field, message] of Object.entries(
            inspectLine(line, eligible).errors,
          )) {
            ctx.addIssue({
              code: "custom",
              path: ["lines", index, field],
              message,
            });
          }
        }
      }),
    ),
    defaultValues: valuesFrom(entry),
  });
  const lines = useFieldArray({ control: form.control, name: "lines" });
  const currentLines = useWatch({ control: form.control, name: "lines" });
  const selectedBatch = useWatch({ control: form.control, name: "batch_id" });
  const totals = summarize(currentLines, eligible);
  const canPostIndividually =
    !newBatchEntry &&
    !entry?.batch_id &&
    (company.posting_mode === "realtime" ||
      (!!entry && entry.source_type !== "manual"));

  function showSavedDraft(saved: JournalEntryDetail) {
    client.setQueryData(journalEntryKey(company.id, saved.id), saved);
    setVersion(saved.version);
    form.reset(valuesFrom(saved));
  }

  const save = useMutation({
    mutationFn: async ({
      values,
      post,
    }: {
      values: EditorValues;
      post: boolean;
    }) => {
      const body = {
        entry_date: values.entry_date,
        description: values.description,
        lines: values.lines.filter(hasContent).map((line) => ({
          ...line,
          debit: line.debit.trim() || "0.00",
          credit: line.credit.trim() || "0.00",
        })),
      };
      if (!entry)
        return api.createJournalEntry({
          ...body,
          save_as_draft: !post,
          batch_id: newBatchEntry ? values.batch_id : undefined,
        });
      const saved = await api.replaceJournalDraft(entry.id, {
        ...body,
        version: version ?? entry.version,
      });
      showSavedDraft(saved);
      if (!post) return saved;
      try {
        return await api.postJournalEntry(saved.id);
      } catch (error) {
        void refreshJournal(client, company.id);
        throw error;
      }
    },
    onSuccess: (saved) => {
      client.setQueryData(journalEntryKey(company.id, saved.id), saved);
      void refreshJournal(client, company.id);
      router.push(journalEntryPath(saved.id));
    },
    meta: { inlineError: true },
  });
  const reload = useMutation({
    mutationFn: (id: string) => api.journalEntry(id),
    onSuccess: (latest) => {
      showSavedDraft(latest);
      save.reset();
      if (latest.status !== "draft")
        router.replace(journalEntryPath(latest.id));
    },
    meta: { inlineError: true },
  });

  function addLine() {
    lines.append(emptyLine, {
      focusName: `lines.${lines.fields.length}.account_id`,
    });
  }

  function advance(event: KeyboardEvent<HTMLInputElement>, index: number) {
    const last = index === lines.fields.length - 1;
    const enter = event.key === "Enter";
    const canAppend =
      last &&
      lines.fields.length < maxJournalLines &&
      hasContent(form.getValues(`lines.${index}`));
    if (enter || (canAppend && event.key === "Tab" && !event.shiftKey)) {
      event.preventDefault();
      if (canAppend) addLine();
      else if (!last && enter) form.setFocus(`lines.${index + 1}.account_id`);
    }
  }

  const busy = save.isPending || reload.isPending;
  const conflict =
    save.error instanceof ApiError && save.error.code === "version_conflict";
  const errors = form.formState.errors;
  const dateId = `${prefix}-date`;
  const back = entry ? journalEntryPath(entry.id) : routes.journalEntries;
  return (
    <>
      <Link
        href={back}
        className={`${accountingLink} mb-3 inline-flex items-center gap-2 text-sm`}
      >
        <ArrowLeft className="size-4" aria-hidden="true" />
        {entry ? "Journal entry" : "Journal entries"}
      </Link>
      <PageHeading title={entry ? "Edit journal draft" : "New journal entry"} />
      <form
        noValidate
        onSubmit={form.handleSubmit((values) =>
          save.mutate({ values, post: false }),
        )}
      >
        <fieldset disabled={busy} className="min-w-0 space-y-5">
          <Panel className="grid gap-4 sm:grid-cols-[minmax(11rem,1fr)_minmax(0,3fr)]">
            <Field
              id={dateId}
              label="Entry date"
              error={errors.entry_date?.message}
            >
              <Input
                id={dateId}
                type="date"
                aria-invalid={!!errors.entry_date}
                aria-describedby={
                  errors.entry_date ? `${dateId}-error` : undefined
                }
                {...form.register("entry_date")}
              />
            </Field>
            <Field id={`${prefix}-description`} label="Description">
              <Textarea
                id={`${prefix}-description`}
                rows={2}
                className="min-h-11"
                {...form.register("description")}
              />
            </Field>
            {newBatchEntry && (
              <div className="space-y-2 sm:col-span-2">
                <Field
                  id={`${prefix}-batch`}
                  label="Batch"
                  error={errors.batch_id?.message}
                >
                  <Select
                    id={`${prefix}-batch`}
                    className="max-w-xl"
                    disabled={batches.isPending || batches.isError}
                    aria-invalid={!!errors.batch_id}
                    aria-describedby={
                      errors.batch_id ? `${prefix}-batch-error` : undefined
                    }
                    {...form.register("batch_id")}
                  >
                    <option value="">
                      {batches.isPending
                        ? "Loading batches…"
                        : "Select an open batch"}
                    </option>
                    {batches.data?.map((batch) => (
                      <option key={batch.id} value={batch.id}>
                        {batch.batch_number} · {batch.name}
                      </option>
                    ))}
                  </Select>
                </Field>
                {batches.isError && (
                  <ErrorState
                    error={batches.error}
                    retry={() => void batches.refetch()}
                  />
                )}
                {batches.data?.length === 0 && (
                  <p className="text-sm text-muted-foreground">
                    <Link
                      href={routes.journalBatches}
                      className={accountingLink}
                    >
                      Create a batch
                    </Link>{" "}
                    to save this entry.
                  </p>
                )}
              </div>
            )}
            {entry?.batch_id && (
              <p className="text-sm sm:col-span-2">
                <Link
                  href={journalBatchPath(entry.batch_id)}
                  className={accountingLink}
                >
                  View batch
                </Link>
              </p>
            )}
          </Panel>
          <Panel className="space-y-4">
            <div className="flex flex-wrap items-start justify-between gap-3">
              <div>
                <h2 className="text-lg font-semibold">Journal lines</h2>
                <p className="mt-1 text-xs text-muted-foreground">
                  Press Tab or Enter in the last memo to add a line.
                </p>
              </div>
              <Button
                variant="outline"
                size="sm"
                disabled={lines.fields.length >= maxJournalLines}
                onClick={addLine}
              >
                <Plus aria-hidden="true" />
                Add line
              </Button>
            </div>
            <div
              className={`${lineGrid} hidden border-b border-border pb-2 text-xs font-semibold text-muted-foreground xl:grid`}
              aria-hidden="true"
            >
              <span>Account</span>
              {lineFields.map(([name, label]) => (
                <span key={name}>{label}</span>
              ))}
              <span className="w-10" />
            </div>
            {lines.fields.map((line, index) => {
              const rowId = `${prefix}-line-${index}`;
              const rowErrors = errors.lines?.[index];
              return (
                <div
                  key={line.id}
                  className={`${lineGrid} border-b border-border pb-3`}
                >
                  <Field
                    id={`${rowId}-account`}
                    label="Account"
                    labelClassName="xl:sr-only"
                    error={rowErrors?.account_id?.message}
                  >
                    <Controller
                      name={`lines.${index}.account_id`}
                      control={form.control}
                      render={({ field }) => (
                        <JournalAccountPicker
                          id={`${rowId}-account`}
                          label={`Account ${index + 1}`}
                          accounts={accounts}
                          value={field.value}
                          change={field.onChange}
                          blur={field.onBlur}
                          inputRef={field.ref}
                          error={rowErrors?.account_id?.message}
                        />
                      )}
                    />
                  </Field>
                  {lineFields.map(([name, label]) => {
                    const id = `${rowId}-${name}`;
                    const error = rowErrors?.[name]?.message;
                    return (
                      <Field
                        key={name}
                        id={id}
                        label={label}
                        labelClassName="xl:sr-only"
                        error={error}
                      >
                        <Input
                          id={id}
                          aria-label={`${label} ${index + 1}`}
                          aria-invalid={!!error}
                          aria-describedby={error ? `${id}-error` : undefined}
                          className="h-10"
                          inputMode={name === "memo" ? undefined : "decimal"}
                          placeholder={name === "memo" ? undefined : "0.00"}
                          onKeyDown={
                            name === "memo"
                              ? (event) => advance(event, index)
                              : undefined
                          }
                          {...form.register(`lines.${index}.${name}`)}
                        />
                      </Field>
                    );
                  })}
                  <Button
                    variant="ghost"
                    size="icon"
                    className="justify-self-end"
                    aria-label={`Remove line ${index + 1}`}
                    onClick={() => lines.remove(index)}
                  >
                    <Trash2 aria-hidden="true" />
                  </Button>
                </div>
              );
            })}
            <Totals
              label="Journal totals"
              live
              values={[
                { label: "Total debit", amount: formatCents(totals.debit) },
                { label: "Total credit", amount: formatCents(totals.credit) },
                {
                  label: "Difference",
                  amount: formatCents(totals.debit - totals.credit),
                },
              ]}
            />
          </Panel>
          <ErrorNotice error={conflict ? null : save.error} />
          {entry && conflict && (
            <div
              role="alert"
              className="flex flex-wrap items-center justify-between gap-3 rounded-md bg-warning p-3 text-sm text-warning-foreground"
            >
              <p>
                This draft has changed. Reload it before saving again. Reloading
                replaces your edits.
              </p>
              <Button
                variant="outline"
                size="sm"
                onClick={() => reload.mutate(entry.id)}
              >
                Reload draft
              </Button>
            </div>
          )}
          <ErrorNotice error={reload.error} />
          <div className="flex flex-wrap justify-end gap-2">
            <Button asChild variant="ghost">
              <Link href={back}>Cancel</Link>
            </Button>
            <Button
              type="submit"
              variant={canPostIndividually ? "outline" : "default"}
              disabled={conflict || (newBatchEntry && !selectedBatch)}
            >
              {newBatchEntry ? "Save to batch" : "Save draft"}
            </Button>
            {canPostIndividually && (
              <Button
                disabled={!totals.balanced || conflict}
                onClick={form.handleSubmit((values) =>
                  save.mutate({ values, post: true }),
                )}
              >
                Post
              </Button>
            )}
          </div>
        </fieldset>
      </form>
    </>
  );
}
