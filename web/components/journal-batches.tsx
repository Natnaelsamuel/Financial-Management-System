"use client";

import Link from "next/link";
import { useRouter } from "next/navigation";
import { useId, useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { zodResolver } from "@hookform/resolvers/zod";
import { useForm, useWatch } from "react-hook-form";
import { ArrowLeft, Plus } from "lucide-react";
import { toast } from "sonner";
import { z } from "zod";
import {
  AccountingBadge,
  accountingLink,
  JournalBadges,
  refreshJournal,
  Totals,
} from "@/components/accounting-ui";
import { Loading } from "@/components/chrome";
import {
  Confirm,
  ErrorNotice,
  Field,
  Modal,
  Pagination,
  Panel,
  Select,
  Table,
  Textarea,
} from "@/components/feature-ui";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { ErrorState, useWorkspace } from "@/components/workspace";
import { PageHeading } from "@/components/workspace-pages";
import {
  amountInputHint,
  decimalCents,
  formatCents,
  journalReference,
  parseAmount,
  type JournalBatch,
  type JournalBatchDetail,
  type JournalIssue,
} from "@/lib/accounting";
import { api, ApiError, type Company } from "@/lib/api";
import { formatDate } from "@/lib/dates";
import { text } from "@/lib/i18n";
import {
  bankTransactionPath,
  creditNotePath,
  debitNotePath,
  journalBatchPath,
  journalEntryPath,
  purchaseBillPath,
  receiptPath,
  refundPath,
  routes,
  salesInvoicePath,
  vendorPaymentPath,
} from "@/lib/routes";

type BatchDocType =
  | "sales_invoice"
  | "receipt"
  | "credit_note"
  | "purchase_bill"
  | "vendor_payment"
  | "debit_note"
  | "refund"
  | "bank_transaction";

function batchItemHref(itemType: string, itemId: string) {
  switch (itemType) {
    case "sales_invoice":
      return salesInvoicePath(itemId);
    case "receipt":
      return receiptPath(itemId);
    case "credit_note":
      return creditNotePath(itemId);
    case "purchase_bill":
      return purchaseBillPath(itemId);
    case "vendor_payment":
      return vendorPaymentPath(itemId);
    case "debit_note":
      return debitNotePath(itemId);
    case "refund":
      return refundPath(itemId);
    case "bank_transaction":
      return bankTransactionPath(itemId);
    default:
      return journalEntryPath(itemId);
  }
}

const controlSchema = z.object({
  control_total: z
    .string()
    .trim()
    .refine((value) => parseAmount(value) !== null, amountInputHint),
});
const batchSchema = controlSchema.extend({
  name: z
    .string()
    .trim()
    .min(1, "Enter a batch name.")
    .refine((value) => [...value].length <= 200, "Use up to 200 characters."),
  description: z.string(),
});

export function JournalBatches({ initialStatus }: { initialStatus?: "open" }) {
  const { company } = useWorkspace();
  return company ? (
    <BatchList
      key={`${company.id}-${initialStatus ?? "all"}`}
      companyId={company.id}
      status={initialStatus}
    />
  ) : null;
}

function BatchList({
  companyId,
  status,
}: {
  companyId: string;
  status?: "open";
}) {
  const client = useQueryClient();
  const router = useRouter();
  const [page, setPage] = useState(1);
  const [creating, setCreating] = useState(false);
  const query = useQuery({
    queryKey: ["tenant", companyId, "journal-batches", "list", page, status],
    queryFn: ({ signal }) => api.journalBatches(page, signal, status),
  });
  return (
    <>
      <PageHeading
        title="Journal batches"
        description={status === "open" ? "Open batches" : undefined}
        aside={
          <div className="flex flex-wrap gap-2">
            {status && (
              <Button asChild variant="outline">
                <Link href={routes.journalBatches}>Show all batches</Link>
              </Button>
            )}
            <Button onClick={() => setCreating(true)}>
              <Plus aria-hidden="true" />
              New batch
            </Button>
          </div>
        }
      />
      {query.isPending ? (
        <Loading />
      ) : query.isError ? (
        <ErrorState error={query.error} retry={() => void query.refetch()} />
      ) : (
        <div className="overflow-hidden rounded-xl border border-border bg-card shadow-xs">
          {query.data.items.length ? (
            <Table
              columns={[
                "Batch",
                "Name",
                "Status",
                { label: "Control total", align: "right" },
              ]}
            >
              {query.data.items.map((batch) => (
                <tr key={batch.id} className="hover:bg-muted/40">
                  <td className="whitespace-nowrap">{batch.batch_number}</td>
                  <td className="min-w-40">
                    <Link
                      href={journalBatchPath(batch.id)}
                      className={accountingLink}
                    >
                      {batch.name}
                    </Link>
                  </td>
                  <td>
                    <AccountingBadge status={batch.status} />
                  </td>
                  <td className="text-right tabular-nums">
                    {batch.control_total ?? text.none}
                  </td>
                </tr>
              ))}
            </Table>
          ) : (
            <p className="p-8 text-center text-sm text-muted-foreground">
              No journal batches on this page.
            </p>
          )}
          <Pagination
            page={page}
            size={query.data.page_size}
            length={query.data.items.length}
            change={setPage}
          />
        </div>
      )}
      {creating && (
        <CreateBatch
          close={() => setCreating(false)}
          created={(batch) => {
            setCreating(false);
            void refreshJournal(client, companyId);
            router.push(journalBatchPath(batch.id));
          }}
        />
      )}
    </>
  );
}

function CreateBatch({
  close,
  created,
}: {
  close: () => void;
  created: (batch: JournalBatch) => void;
}) {
  const id = useId();
  const form = useForm<z.infer<typeof batchSchema>>({
    resolver: zodResolver(batchSchema),
    defaultValues: { name: "", description: "", control_total: "" },
  });
  const mutation = useMutation({
    mutationFn: api.createJournalBatch,
    onSuccess: created,
    meta: { inlineError: true },
  });
  const errors = form.formState.errors;
  return (
    <Modal title="New batch" close={close} busy={mutation.isPending}>
      <form
        noValidate
        className="space-y-4"
        onSubmit={form.handleSubmit(({ control_total, ...values }) =>
          mutation.mutate({ ...values, control_total: control_total || null }),
        )}
      >
        <fieldset disabled={mutation.isPending} className="space-y-4">
          <Field
            id={`${id}-name`}
            label="Batch name"
            error={errors.name?.message}
          >
            <Input
              id={`${id}-name`}
              aria-invalid={!!errors.name}
              aria-describedby={errors.name ? `${id}-name-error` : undefined}
              {...form.register("name")}
            />
          </Field>
          <Field id={`${id}-description`} label="Description">
            <Textarea
              id={`${id}-description`}
              {...form.register("description")}
            />
          </Field>
          <Field
            id={`${id}-control`}
            label="Control total"
            error={errors.control_total?.message}
          >
            <Input
              id={`${id}-control`}
              inputMode="decimal"
              placeholder="Optional"
              aria-invalid={!!errors.control_total}
              aria-describedby={
                errors.control_total ? `${id}-control-error` : undefined
              }
              {...form.register("control_total")}
            />
          </Field>
        </fieldset>
        <ErrorNotice error={mutation.error} />
        <div className="flex justify-end gap-2">
          <Button
            variant="outline"
            disabled={mutation.isPending}
            onClick={close}
          >
            Cancel
          </Button>
          <Button type="submit" disabled={mutation.isPending}>
            Create batch
          </Button>
        </div>
      </form>
    </Modal>
  );
}

function batchKey(companyId: string, batchId: string) {
  return ["tenant", companyId, "journal-batches", "detail", batchId] as const;
}

export function JournalBatchPage({ id }: { id: string }) {
  const { company, user } = useWorkspace();
  return company ? (
    <BatchData
      key={`${company.id}-${id}`}
      company={company}
      id={id}
      userId={user.id}
    />
  ) : null;
}

function BatchData({
  company,
  id,
  userId,
}: {
  company: Company;
  id: string;
  userId: string;
}) {
  const query = useQuery({
    queryKey: batchKey(company.id, id),
    queryFn: ({ signal }) => api.journalBatch(id, signal),
    meta: { inlineError: true },
  });
  if (query.isPending) return <Loading />;
  if (query.isError)
    return (
      <ErrorState error={query.error} retry={() => void query.refetch()} />
    );
  return <BatchDetails company={company} batch={query.data} userId={userId} />;
}

type BatchAction =
  | { type: "post" | "delete" }
  | { type: "add" | "remove"; entryId: string }
  | {
      type: "addItem" | "removeItem";
      itemType: BatchDocType;
      itemId: string;
    };

function BatchDetails({
  company,
  batch,
  userId,
}: {
  company: Company;
  batch: JournalBatchDetail;
  userId: string;
}) {
  const router = useRouter();
  const client = useQueryClient();
  const controlId = useId();
  const [dialog, setDialog] = useState<"delete" | "add" | null>(null);
  const [version, setVersion] = useState(batch.version);
  const open = batch.status === "open";
  const documents = (batch.items ?? []).filter(
    (item) => item.item_type !== "journal_entry",
  );
  const hasBatchContent = documents.length > 0 || batch.entries.length > 0;
  const needsSecondPoster =
    company.batch_requires_second_poster && batch.created_by === userId;
  const control = useForm<z.infer<typeof controlSchema>>({
    resolver: zodResolver(controlSchema),
    defaultValues: { control_total: batch.control_total ?? "" },
  });
  const controlInput = useWatch({
    control: control.control,
    name: "control_total",
  });
  const draftTotal =
    open && control.formState.isDirty
      ? controlInput.trim()
      : (batch.control_total ?? "");
  const controlCents = draftTotal ? parseAmount(draftTotal) : null;
  const difference =
    controlCents === null
      ? text.none
      : formatCents(decimalCents(batch.total_debit) - controlCents);

  const action = useMutation({
    mutationFn: async (action: BatchAction) => {
      switch (action.type) {
        case "post":
          return api.postJournalBatch(batch.id);
        case "delete":
          return api.deleteJournalBatch(batch.id);
        case "add":
          return api.addJournalBatchEntry(batch.id, action.entryId);
        case "addItem":
          return api.addJournalBatchItem(
            batch.id,
            action.itemType,
            action.itemId,
          );
        case "remove":
          return api.removeJournalBatchEntry(batch.id, action.entryId);
        case "removeItem":
          return api.removeJournalBatchItem(
            batch.id,
            action.itemType,
            action.itemId,
          );
      }
    },
    onSuccess: async (saved, action) => {
      setDialog(null);
      if (action.type === "delete") {
        router.replace(routes.journalBatches);
        toast.success("Batch deleted.");
        return refreshJournal(
          client,
          company.id,
          batchKey(company.id, batch.id),
        );
      }
      if (saved) client.setQueryData(batchKey(company.id, batch.id), saved);
      await refreshJournal(client, company.id);
    },
    onError: (_error, action) => {
      if (action.type === "post")
        void client.invalidateQueries({
          queryKey: batchKey(company.id, batch.id),
        });
    },
    meta: { inlineError: true },
  });
  const saveControl = useMutation({
    mutationFn: ({ control_total }: z.infer<typeof controlSchema>) =>
      api.setJournalBatchControl(batch.id, {
        version,
        control_total: control_total || null,
      }),
    onSuccess: async (saved) => {
      setVersion(saved.version);
      control.reset({ control_total: saved.control_total ?? "" });
      action.reset();
      client.setQueryData<JournalBatchDetail>(
        batchKey(company.id, batch.id),
        (current) => (current ? { ...current, ...saved } : current),
      );
      await refreshJournal(client, company.id);
    },
    onError: (error) => {
      if (error instanceof ApiError && error.code === "version_conflict")
        void client.invalidateQueries({
          queryKey: batchKey(company.id, batch.id),
        });
    },
    meta: { inlineError: true },
  });
  const busy = action.isPending || saveControl.isPending;
  const controlError = control.formState.errors.control_total?.message;
  const close = () => {
    setDialog(null);
    action.reset();
  };
  return (
    <>
      <Link
        href={routes.journalBatches}
        className={`${accountingLink} mb-3 inline-flex items-center gap-2 text-sm`}
      >
        <ArrowLeft className="size-4" aria-hidden="true" />
        Journal batches
      </Link>
      <PageHeading
        title={batch.name}
        description={batch.description || undefined}
        aside={
          <div className="flex items-center gap-3">
            <span className="font-mono text-sm text-muted-foreground">
              {batch.batch_number}
            </span>
            <AccountingBadge status={batch.status} />
          </div>
        }
      />
      <div className="space-y-5">
        <Panel className="space-y-4">
          {open && (
            <div className="flex flex-wrap items-start justify-between gap-3">
              <div className="space-y-1">
                <Button
                  disabled={
                    busy ||
                    !hasBatchContent ||
                    needsSecondPoster ||
                    control.formState.isDirty
                  }
                  onClick={() => action.mutate({ type: "post" })}
                >
                  Post batch
                </Button>
                {needsSecondPoster && (
                  <p className="text-xs text-muted-foreground">
                    A different company member must post this batch.
                  </p>
                )}
                {control.formState.isDirty && (
                  <p className="text-xs text-muted-foreground">
                    Save the control total before posting.
                  </p>
                )}
              </div>
              <div className="flex flex-wrap gap-2">
                <Button
                  variant="outline"
                  disabled={busy}
                  onClick={() => {
                    action.reset();
                    setDialog("add");
                  }}
                >
                  <Plus aria-hidden="true" />
                  Add existing draft
                </Button>
                {!hasBatchContent && (
                  <Button
                    variant="ghost"
                    className="text-destructive"
                    disabled={busy}
                    onClick={() => {
                      action.reset();
                      setDialog("delete");
                    }}
                  >
                    Delete batch
                  </Button>
                )}
              </div>
            </div>
          )}
          {!dialog && <BatchFailure batch={batch} error={action.error} />}
          <Totals
            label="Batch totals"
            live
            values={[
              { label: "Total debit", amount: batch.total_debit },
              { label: "Total credit", amount: batch.total_credit },
              {
                label: "Control total",
                amount:
                  controlCents === null ? text.none : formatCents(controlCents),
              },
              { label: "Difference", amount: difference },
            ]}
          />
          {open && (
            <form
              noValidate
              className="space-y-2 border-t border-border pt-4"
              onSubmit={control.handleSubmit((values) =>
                saveControl.mutate(values),
              )}
            >
              <div className="flex flex-wrap items-end gap-3">
                <div className="w-52">
                  <Field
                    id={controlId}
                    label="Control total"
                    error={controlError}
                  >
                    <Input
                      id={controlId}
                      inputMode="decimal"
                      placeholder="Optional"
                      aria-invalid={!!controlError}
                      aria-describedby={
                        controlError ? `${controlId}-error` : undefined
                      }
                      disabled={busy}
                      {...control.register("control_total")}
                    />
                  </Field>
                </div>
                <Button
                  type="submit"
                  variant="outline"
                  disabled={busy || !control.formState.isDirty}
                >
                  Save control total
                </Button>
                {batch.version !== version && (
                  <Button
                    variant="outline"
                    disabled={busy}
                    onClick={() => {
                      control.reset({
                        control_total: batch.control_total ?? "",
                      });
                      setVersion(batch.version);
                      saveControl.reset();
                    }}
                  >
                    Reload control total
                  </Button>
                )}
              </div>
              <p className="text-xs text-muted-foreground">
                The difference is total debits minus the control total.
              </p>
              <ErrorNotice error={saveControl.error} />
            </form>
          )}
        </Panel>
        <section className="overflow-hidden rounded-xl border border-border bg-card shadow-xs">
          <h2 className="px-4 py-4 text-lg font-semibold">Batch entries</h2>
          {batch.entries.length ? (
            <Table
              columns={[
                "Entry",
                "Date",
                "Status",
                { label: "Debit", align: "right" },
                { label: "Credit", align: "right" },
                "Posting issues",
                ...(open ? ["Actions"] : []),
              ]}
            >
              {batch.entries.map((entry) => (
                <tr key={entry.id}>
                  <td className="min-w-36">
                    <Link
                      href={journalEntryPath(entry.id)}
                      className={accountingLink}
                    >
                      {journalReference(entry)}
                    </Link>
                  </td>
                  <td className="whitespace-nowrap">
                    {formatDate(entry.entry_date)}
                  </td>
                  <td>
                    <JournalBadges entry={entry} />
                  </td>
                  <td className="text-right tabular-nums">
                    {entry.total_debit}
                  </td>
                  <td className="text-right tabular-nums">
                    {entry.total_credit}
                  </td>
                  <td className="min-w-40">
                    {entry.validation_issues.length ? (
                      <IssueList issues={entry.validation_issues} />
                    ) : (
                      <span className="text-muted-foreground">{text.none}</span>
                    )}
                  </td>
                  {open && (
                    <td>
                      <Button
                        size="sm"
                        variant="ghost"
                        aria-label={`Remove ${journalReference(entry)} from batch`}
                        disabled={busy}
                        onClick={() =>
                          action.mutate({ type: "remove", entryId: entry.id })
                        }
                      >
                        Remove
                      </Button>
                    </td>
                  )}
                </tr>
              ))}
            </Table>
          ) : (
            <p className="border-t border-border px-4 py-6 text-sm text-muted-foreground">
              This batch has no entries.
            </p>
          )}
        </section>
        <section className="overflow-hidden rounded-xl border border-border bg-card shadow-xs">
          <h2 className="px-4 py-4 text-lg font-semibold">Batch documents</h2>
          {documents.length ? (
            <Table
              columns={[
                "Document",
                "Type",
                "Date",
                "Status",
                { label: "Debit", align: "right" },
                { label: "Credit", align: "right" },
                "Posting issues",
                ...(open ? ["Actions"] : []),
              ]}
            >
              {documents.map((item) => (
                <tr key={`${item.item_type}-${item.item_id}`}>
                  <td className="min-w-36">
                    <Link
                      href={batchItemHref(item.item_type, item.item_id)}
                      className={accountingLink}
                    >
                      {(item.document_number ?? item.reference) ||
                        `Draft ${item.item_type.replaceAll("_", " ")}`}
                    </Link>
                  </td>
                  <td className="text-muted-foreground">
                    {item.item_type.replaceAll("_", " ")}
                  </td>
                  <td className="whitespace-nowrap">{formatDate(item.date)}</td>
                  <td>
                    <AccountingBadge status={item.status as "draft"} />
                  </td>
                  <td className="text-right tabular-nums">
                    {item.debit_total}
                  </td>
                  <td className="text-right tabular-nums">
                    {item.credit_total}
                  </td>
                  <td className="min-w-40">
                    {item.validation_issues.length ? (
                      <IssueList issues={item.validation_issues} />
                    ) : (
                      <span className="text-muted-foreground">{text.none}</span>
                    )}
                  </td>
                  {open && (
                    <td>
                      <Button
                        size="sm"
                        variant="ghost"
                        aria-label={`Remove ${
                          item.document_number ??
                          item.item_type.replace(/_/g, " ")
                        } from batch`}
                        disabled={busy}
                        onClick={() =>
                          action.mutate({
                            type: "removeItem",
                            itemType: item.item_type as BatchDocType,
                            itemId: item.item_id,
                          })
                        }
                      >
                        Remove
                      </Button>
                    </td>
                  )}
                </tr>
              ))}
            </Table>
          ) : (
            <p className="border-t border-border px-4 py-6 text-sm text-muted-foreground">
              This batch has no documents.
            </p>
          )}
        </section>
      </div>
      {dialog === "delete" && (
        <Confirm
          title="Delete batch"
          description="Permanently delete this empty batch?"
          close={close}
          confirm={() => action.mutate({ type: "delete" })}
          error={action.error}
          busy={busy}
        />
      )}
      {dialog === "add" && (
        <AddBatchDraft
          companyId={company.id}
          close={close}
          add={(draft) =>
            action.mutate(
              draft.item_type === "journal_entry"
                ? { type: "add", entryId: draft.id }
                : {
                    type: "addItem",
                    itemType: draft.item_type,
                    itemId: draft.id,
                  },
            )
          }
          busy={busy}
          error={action.error}
        />
      )}
    </>
  );
}

function IssueList({ issues }: { issues: JournalIssue[] }) {
  return (
    <ul className="list-disc space-y-1 pl-4 text-sm">
      {issues.map((issue, index) => (
        <li key={`${issue.code}-${index}`}>{issue.message}</li>
      ))}
    </ul>
  );
}

function BatchFailure({
  batch,
  error,
}: {
  batch: JournalBatchDetail;
  error: Error | null;
}) {
  if (!(error instanceof ApiError)) return <ErrorNotice error={error} />;
  if (error.code === "batch_validation_failed") {
    return (
      <div
        role="alert"
        className="space-y-2 rounded-lg bg-danger p-4 text-destructive"
      >
        <p className="text-sm font-semibold">{error.apiMessage}</p>
        <ul className="space-y-2">
          {error.details.map(({ entry_id, issues }) => {
            if (!entry_id || !issues?.length) return null;
            const entry = batch.entries.find(
              (candidate) => candidate.id === entry_id,
            );
            const documentItem = (batch.items ?? []).find(
              (candidate) => candidate.item_id === entry_id,
            );
            const label = entry
              ? journalReference(entry)
              : documentItem
                ? (documentItem.document_number ??
                  `Draft ${documentItem.item_type.replaceAll("_", " ")}`)
                : entry_id;
            const href = documentItem
              ? batchItemHref(documentItem.item_type, entry_id)
              : journalEntryPath(entry_id);
            return (
              <li key={entry_id}>
                {entry || documentItem ? (
                  <Link
                    href={href}
                    className="text-sm font-semibold underline underline-offset-2"
                  >
                    {label}
                  </Link>
                ) : (
                  <span className="text-sm font-semibold">{label}</span>
                )}
                <IssueList issues={issues} />
              </li>
            );
          })}
        </ul>
      </div>
    );
  }
  if (error.code === "control_total_mismatch" && error.details[0]) {
    const { expected, actual, difference } = error.details[0];
    return (
      <div
        role="alert"
        className="space-y-1 rounded-lg bg-danger p-4 text-sm text-destructive"
      >
        <p className="font-semibold">{error.apiMessage}</p>
        <p>
          Expected {expected} · Actual {actual} · Difference {difference}
        </p>
      </div>
    );
  }
  return <ErrorNotice error={error} />;
}

function AddBatchDraft({
  companyId,
  close,
  add,
  busy,
  error,
}: {
  companyId: string;
  close: () => void;
  add: (draft: {
    item_type: "journal_entry" | BatchDocType;
    id: string;
  }) => void;
  busy: boolean;
  error: Error | null;
}) {
  const id = useId();
  const [selected, setSelected] = useState("");
  const drafts = useQuery({
    queryKey: ["tenant", companyId, "journal-entries", "unassigned"],
    queryFn: ({ signal }) => api.unassignedBatchDrafts(signal),
  });
  const chosen = drafts.data?.find((item) => item.key === selected);
  return (
    <Modal title="Add existing draft" close={close} busy={busy}>
      {drafts.isPending ? (
        <Loading />
      ) : drafts.isError ? (
        <ErrorState error={drafts.error} retry={() => void drafts.refetch()} />
      ) : drafts.data.length === 0 ? (
        <p className="text-sm text-muted-foreground">
          There are no unassigned drafts.
        </p>
      ) : (
        <Field id={id} label="Draft">
          <Select
            id={id}
            value={selected}
            onChange={(event) => setSelected(event.target.value)}
            disabled={busy}
          >
            <option value="">Select a draft</option>
            {drafts.data.map((draft) => (
              <option key={draft.key} value={draft.key}>
                {draft.kind} · {draft.summary} · {formatDate(draft.date)} ·{" "}
                {draft.amount}
              </option>
            ))}
          </Select>
        </Field>
      )}
      <ErrorNotice error={error} />
      <div className="flex justify-end gap-2">
        <Button variant="outline" disabled={busy} onClick={close}>
          Cancel
        </Button>
        <Button
          disabled={busy || !chosen}
          onClick={() => chosen && add(chosen)}
        >
          Add draft
        </Button>
      </div>
    </Modal>
  );
}
