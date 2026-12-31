"use client";

import Link from "next/link";
import { useId, useState } from "react";
import { useRouter } from "next/navigation";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { zodResolver } from "@hookform/resolvers/zod";
import { useForm } from "react-hook-form";
import { ArrowLeft, Plus } from "lucide-react";
import { toast } from "sonner";
import { z } from "zod";
import {
  accountLabel,
  accountingLink,
  JournalBadges,
  journalEntryKey,
  refreshJournal,
  Totals,
  useChartAccounts,
} from "@/components/accounting-ui";
import { JournalAuditHistory } from "@/components/audit-log";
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
import type {
  JournalEntry,
  JournalEntryDetail,
  JournalFilters,
} from "@/lib/accounting";
import { api, type Company } from "@/lib/api";
import { formatDate } from "@/lib/dates";
import { text } from "@/lib/i18n";
import { journalBatchPath, journalEntryPath, routes } from "@/lib/routes";

const filterFields = [
  ["q", "Search entries", "text"],
  ["from", "From date", "date"],
  ["to", "To date", "date"],
] as const;

export function JournalEntries({
  initialStatus,
}: {
  initialStatus?: JournalEntry["status"];
}) {
  const { company } = useWorkspace();
  return company ? (
    <JournalList
      key={`${company.id}-${initialStatus ?? "all"}`}
      companyId={company.id}
      initialStatus={initialStatus}
    />
  ) : null;
}

function JournalList({
  companyId,
  initialStatus,
}: {
  companyId: string;
  initialStatus?: JournalEntry["status"];
}) {
  const id = useId();
  const [filters, setFilters] = useState<JournalFilters>({
    status: initialStatus,
  });
  const [status, setStatus] = useState(initialStatus ?? "");
  const [page, setPage] = useState(1);
  const accounts = useChartAccounts(companyId);
  const query = useQuery({
    queryKey: ["tenant", companyId, "journal-entries", "list", page, filters],
    queryFn: ({ signal }) => api.journalEntries(page, signal, filters),
  });
  function updateFilters(next: JournalFilters) {
    setFilters(next);
    setPage(1);
  }

  return (
    <>
      <PageHeading
        title="Journal entries"
        aside={
          <Button asChild>
            <Link href={routes.newJournalEntry}>
              <Plus aria-hidden="true" />
              New journal entry
            </Link>
          </Button>
        }
      />
      <Panel className="mb-5">
        <form
          className="space-y-4"
          onSubmit={(event) => {
            event.preventDefault();
            const data = new FormData(event.currentTarget);
            updateFilters(
              Object.fromEntries(
                ["status", "from", "to", "account_id", "q"].map((key) => [
                  key,
                  String(data.get(key) ?? "").trim(),
                ]),
              ),
            );
          }}
          onReset={() => {
            setStatus("");
            updateFilters({});
          }}
        >
          <div className="grid gap-3 sm:grid-cols-2 xl:grid-cols-5">
            {filterFields.map(([name, label, type]) => (
              <Field key={name} id={`${id}-${name}`} label={label}>
                <Input id={`${id}-${name}`} type={type} name={name} />
              </Field>
            ))}
            <Field id={`${id}-account`} label="Account">
              <Select
                id={`${id}-account`}
                name="account_id"
                disabled={!accounts.data}
              >
                <option value="">All accounts</option>
                {accounts.data?.map((account) => (
                  <option key={account.id} value={account.id}>
                    {accountLabel(account)}
                  </option>
                ))}
              </Select>
            </Field>
            <Field id={`${id}-status`} label="Status">
              <Select
                id={`${id}-status`}
                name="status"
                value={status}
                onChange={(event) =>
                  setStatus(event.target.value as typeof status)
                }
              >
                <option value="">All statuses</option>
                <option value="draft">Draft</option>
                <option value="posted">Posted</option>
              </Select>
            </Field>
          </div>
          <div className="flex flex-wrap items-center gap-2">
            <Button type="submit" size="sm">
              Apply filters
            </Button>
            <Button type="reset" variant="outline" size="sm">
              Clear filters
            </Button>
            {accounts.isError && (
              <Button
                size="sm"
                variant="ghost"
                onClick={() => void accounts.refetch()}
              >
                Retry loading accounts
              </Button>
            )}
          </div>
        </form>
      </Panel>
      {query.isPending ? (
        <Loading />
      ) : query.isError ? (
        <ErrorState error={query.error} retry={() => void query.refetch()} />
      ) : (
        <div className="overflow-hidden rounded-xl border border-border bg-card shadow-xs">
          {query.data.items.length ? (
            <Table
              columns={[
                "Entry",
                "Date",
                "Description",
                "Status",
                { label: "Debit", align: "right" },
                { label: "Credit", align: "right" },
              ]}
            >
              {query.data.items.map((entry) => (
                <tr key={entry.id} className="hover:bg-muted/40">
                  <td className="whitespace-nowrap">
                    <Link
                      href={journalEntryPath(entry.id)}
                      className={accountingLink}
                    >
                      {entry.entry_number ?? "Draft"}
                    </Link>
                  </td>
                  <td className="whitespace-nowrap">
                    {formatDate(entry.entry_date)}
                  </td>
                  <td className="min-w-36 wrap-break-word">
                    {entry.description || text.none}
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
                </tr>
              ))}
            </Table>
          ) : (
            <p className="p-8 text-center text-sm text-muted-foreground">
              No journal entries match these filters.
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
    </>
  );
}

type JournalAction =
  | { type: "copy" | "delete" | "post" }
  | { type: "reverse"; reason: string; reversal_date?: string };

export function JournalEntry({ id }: { id: string }) {
  const { company, role } = useWorkspace();
  return company ? (
    <JournalDetails
      key={`${company.id}-${id}`}
      company={company}
      id={id}
      isAdmin={role === "admin"}
    />
  ) : null;
}

function JournalDetails({
  company,
  id,
  isAdmin,
}: {
  company: Company;
  id: string;
  isAdmin: boolean;
}) {
  const router = useRouter();
  const client = useQueryClient();
  const [dialog, setDialog] = useState<"delete" | "reverse" | null>(null);
  const query = useQuery({
    queryKey: journalEntryKey(company.id, id),
    queryFn: ({ signal }) => api.journalEntry(id, signal),
    meta: { inlineError: true },
  });
  const accounts = useChartAccounts(company.id);
  const action = useMutation({
    mutationFn: async (action: JournalAction) => {
      switch (action.type) {
        case "copy":
          return api.copyJournalEntry(id);
        case "delete":
          return api.deleteJournalDraft(id);
        case "post":
          return api.postJournalEntry(id);
        case "reverse":
          return api.reverseJournalEntry(id, {
            reason: action.reason,
            reversal_date: action.reversal_date,
          });
      }
    },
    onSuccess: async (entry, action) => {
      setDialog(null);
      if (action.type === "delete") {
        router.replace(routes.journalEntries);
        toast.success("Draft deleted.");
        return refreshJournal(
          client,
          company.id,
          journalEntryKey(company.id, id),
        );
      }
      if (entry) {
        client.setQueryData(journalEntryKey(company.id, entry.id), entry);
        if (entry.id !== id) router.push(journalEntryPath(entry.id));
      }
      await refreshJournal(client, company.id);
    },
    meta: { inlineError: true },
  });
  if (query.isPending) return <Loading />;
  if (query.isError)
    return (
      <ErrorState error={query.error} retry={() => void query.refetch()} />
    );

  const entry = query.data;
  const draft = entry.status === "draft";
  const canPost =
    draft &&
    !entry.batch_id &&
    (company.posting_mode === "realtime" || entry.source_type !== "manual");
  const isDocumentManaged = !["manual", "opening_balance", "reversal"].includes(
    entry.source_type,
  );
  const canReverse =
    isAdmin &&
    !draft &&
    !entry.reversed_by_entry_id &&
    !isDocumentManaged &&
    entry.source_type !== "reversal";
  const accountNames = new Map(
    accounts.data?.map((account) => [account.id, accountLabel(account)]),
  );
  const close = () => {
    setDialog(null);
    action.reset();
  };

  return (
    <>
      <Link
        href={routes.journalEntries}
        className={`${accountingLink} mb-3 inline-flex items-center gap-2 text-sm`}
      >
        <ArrowLeft className="size-4" aria-hidden="true" />
        Journal entries
      </Link>
      <PageHeading
        title={entry.entry_number ?? "Draft journal entry"}
        description={entry.description || undefined}
        aside={<JournalBadges entry={entry} />}
      />
      <div className="space-y-5">
        <Panel className="space-y-4">
          <div className="flex flex-wrap items-start justify-between gap-4">
            <dl className="flex flex-wrap items-start gap-x-6 gap-y-2 text-sm">
              <div>
                <dt className="text-xs text-muted-foreground">Entry date</dt>
                <dd className="mt-1 font-semibold">
                  {formatDate(entry.entry_date)}
                </dd>
              </div>
              {entry.batch_id && (
                <div>
                  <dt className="text-xs text-muted-foreground">Batch</dt>
                  <dd className="mt-1">
                    <Link
                      className={accountingLink}
                      href={journalBatchPath(entry.batch_id)}
                    >
                      View batch
                    </Link>
                  </dd>
                </div>
              )}
              {entry.reverses_entry_id && (
                <div>
                  <dt className="text-xs text-muted-foreground">
                    Original entry
                  </dt>
                  <dd className="mt-1">
                    <Link
                      className={accountingLink}
                      href={journalEntryPath(entry.reverses_entry_id)}
                    >
                      View original entry
                    </Link>
                  </dd>
                </div>
              )}
              {entry.reversed_by_entry_id && (
                <div>
                  <dt className="text-xs text-muted-foreground">
                    Reversal entry
                  </dt>
                  <dd className="mt-1">
                    <Link
                      className={accountingLink}
                      href={journalEntryPath(entry.reversed_by_entry_id)}
                    >
                      View reversal
                    </Link>
                  </dd>
                </div>
              )}
            </dl>
            <div className="flex flex-wrap gap-2">
              {canPost && (
                <Button
                  size="sm"
                  disabled={
                    action.isPending ||
                    !entry.is_balanced ||
                    entry.lines.length < 2
                  }
                  onClick={() => action.mutate({ type: "post" })}
                >
                  Post
                </Button>
              )}
              {canReverse && (
                <Button
                  size="sm"
                  disabled={action.isPending}
                  onClick={() => {
                    action.reset();
                    setDialog("reverse");
                  }}
                >
                  Reverse
                </Button>
              )}
              {draft && (
                <Button asChild size="sm" variant="outline">
                  <Link href={`${journalEntryPath(id)}/edit`}>Edit draft</Link>
                </Button>
              )}
              {!isDocumentManaged && (
                <Button
                  size="sm"
                  variant="outline"
                  disabled={action.isPending}
                  onClick={() => action.mutate({ type: "copy" })}
                >
                  Copy as draft
                </Button>
              )}
              {draft && (
                <Button
                  size="sm"
                  variant="ghost"
                  className="text-destructive"
                  disabled={action.isPending}
                  onClick={() => {
                    action.reset();
                    setDialog("delete");
                  }}
                >
                  Delete draft
                </Button>
              )}
            </div>
          </div>
          {isDocumentManaged && (
            <p className="rounded-md bg-muted px-3 py-2 text-sm text-muted-foreground">
              Managed by its source document (
              {entry.source_type.replace(/_/g, " ")}). Void through that
              document instead of reversing or copying this entry.
            </p>
          )}
          {draft && !canPost && !entry.batch_id && (
            <p className="text-sm text-muted-foreground">
              Add this draft to a{" "}
              <Link href={routes.journalBatches} className={accountingLink}>
                journal batch
              </Link>{" "}
              to post it.
            </p>
          )}
          {!dialog && <ErrorNotice error={action.error} />}
          <Totals
            label="Journal totals"
            values={[
              { label: "Total debit", amount: entry.total_debit },
              { label: "Total credit", amount: entry.total_credit },
            ]}
          />
        </Panel>
        <section className="overflow-hidden rounded-xl border border-border bg-card shadow-xs">
          <h2 className="px-4 py-4 text-lg font-semibold">Journal lines</h2>
          <JournalLines entry={entry} accountNames={accountNames} />
        </section>
        <section>
          <JournalAuditHistory scope={company.id} entryId={entry.id} />
        </section>
      </div>
      {dialog === "delete" && (
        <Confirm
          title="Delete draft"
          description="Permanently delete this draft and its lines?"
          close={close}
          confirm={() => action.mutate({ type: "delete" })}
          error={action.error}
          busy={action.isPending}
        />
      )}
      {dialog === "reverse" && (
        <ReverseEntry
          close={close}
          error={action.error}
          busy={action.isPending}
          submit={(values) => action.mutate({ type: "reverse", ...values })}
        />
      )}
    </>
  );
}

function JournalLines({
  entry,
  accountNames,
}: {
  entry: JournalEntryDetail;
  accountNames: Map<string, string>;
}) {
  if (!entry.lines.length)
    return (
      <p className="border-t border-border px-4 py-6 text-sm text-muted-foreground">
        This draft has no lines.
      </p>
    );
  return (
    <Table
      columns={[
        "Line",
        "Account",
        { label: "Debit", align: "right" },
        { label: "Credit", align: "right" },
        "Memo",
      ]}
    >
      {entry.lines.map((line) => (
        <tr key={line.id}>
          <td className="text-muted-foreground tabular-nums">
            {line.line_number}
          </td>
          <td className="min-w-40 wrap-break-word">
            {accountNames.get(line.account_id) ?? line.account_id}
          </td>
          <td className="text-right tabular-nums">{line.debit}</td>
          <td className="text-right tabular-nums">{line.credit}</td>
          <td className="min-w-32 wrap-break-word">{line.memo || text.none}</td>
        </tr>
      ))}
    </Table>
  );
}

const reversalSchema = z.object({
  reason: z.string().trim().min(1, "Enter a reason for the reversal."),
  reversal_date: z.union([
    z.literal(""),
    z.iso.date("Enter a valid reversal date."),
  ]),
});

function ReverseEntry({
  close,
  busy,
  error,
  submit,
}: {
  close: () => void;
  busy: boolean;
  error: Error | null;
  submit: (values: { reason: string; reversal_date?: string }) => void;
}) {
  const id = useId();
  const {
    register,
    handleSubmit,
    formState: { errors },
  } = useForm<z.infer<typeof reversalSchema>>({
    resolver: zodResolver(reversalSchema),
    defaultValues: { reason: "", reversal_date: "" },
  });
  return (
    <Modal title="Reverse journal entry" close={close} busy={busy}>
      <form
        noValidate
        className="space-y-4"
        onSubmit={handleSubmit(({ reason, reversal_date }) =>
          submit({ reason, reversal_date: reversal_date || undefined }),
        )}
      >
        <Field
          id={`${id}-date`}
          label="Reversal date"
          error={errors.reversal_date?.message}
        >
          <Input
            id={`${id}-date`}
            type="date"
            disabled={busy}
            aria-describedby={`${id}-date-hint${errors.reversal_date ? ` ${id}-date-error` : ""}`}
            aria-invalid={!!errors.reversal_date}
            {...register("reversal_date")}
          />
          <p id={`${id}-date-hint`} className="text-xs text-muted-foreground">
            Leave blank to use today’s UTC date.
          </p>
        </Field>
        <Field
          id={`${id}-reason`}
          label="Reason"
          error={errors.reason?.message}
        >
          <Textarea
            id={`${id}-reason`}
            disabled={busy}
            aria-invalid={!!errors.reason}
            aria-describedby={errors.reason ? `${id}-reason-error` : undefined}
            {...register("reason")}
          />
        </Field>
        <ErrorNotice error={error} />
        <div className="flex justify-end gap-2">
          <Button variant="outline" disabled={busy} onClick={close}>
            Cancel
          </Button>
          <Button type="submit" disabled={busy}>
            Post reversal
          </Button>
        </div>
      </form>
    </Modal>
  );
}
