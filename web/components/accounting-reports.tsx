"use client";

import Link from "next/link";
import { useId, useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { zodResolver } from "@hookform/resolvers/zod";
import { useForm } from "react-hook-form";
import { ArrowLeft, CheckCircle2, Download, TriangleAlert } from "lucide-react";
import { z } from "zod";
import {
  accountLabel,
  accountingLink,
  Totals,
} from "@/components/accounting-ui";
import { Loading } from "@/components/chrome";
import { Field, Pagination, Panel, Table } from "@/components/feature-ui";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { ErrorState, useWorkspace } from "@/components/workspace";
import { PageHeading } from "@/components/workspace-pages";
import type {
  ReportWarnings,
  TrialBalance,
  TrialBalanceAmounts,
} from "@/lib/accounting";
import { api } from "@/lib/api";
import { formatDate } from "@/lib/dates";
import { text } from "@/lib/i18n";
import { accountLedgerPath, journalEntryPath, routes } from "@/lib/routes";
import { cn, downloadFile } from "@/lib/utils";

const optionalDate = z.union([
  z.literal(""),
  z.iso.date("Enter a valid date."),
]);
const dateRange = z
  .object({ from: optionalDate, to: optionalDate, rollup: z.boolean() })
  .refine(({ from, to }) => !from || !to || from <= to, {
    path: ["to"],
    message: "End date must be on or after the start date.",
  });
type ReportFilters = z.infer<typeof dateRange>;
const emptyFilters: ReportFilters = { from: "", to: "", rollup: false };

function ReportFilterForm({
  apply,
  showRollup = false,
}: {
  apply: (values: ReportFilters) => void;
  showRollup?: boolean;
}) {
  const prefix = useId();
  const {
    register,
    handleSubmit,
    reset,
    formState: { errors },
  } = useForm<ReportFilters>({
    resolver: zodResolver(dateRange),
    defaultValues: emptyFilters,
  });
  return (
    <Panel>
      <form
        className="flex flex-wrap items-start gap-4"
        noValidate
        onSubmit={handleSubmit(apply)}
      >
        <div className="grid w-full gap-3 min-[420px]:grid-cols-2 sm:w-auto">
          {(
            [
              ["from", "From date"],
              ["to", "To date"],
            ] as const
          ).map(([name, label]) => {
            const id = `${prefix}-${name}`;
            const error = errors[name]?.message;
            return (
              <Field key={name} id={id} label={label} error={error}>
                <Input
                  id={id}
                  type="date"
                  aria-invalid={!!error}
                  aria-describedby={error ? `${id}-error` : undefined}
                  {...register(name)}
                />
              </Field>
            );
          })}
        </div>
        {showRollup && (
          <label className="flex h-11 items-center gap-2 text-sm font-medium sm:mt-6">
            <input
              type="checkbox"
              className="size-4 accent-primary"
              {...register("rollup")}
            />
            Roll up headers
          </label>
        )}
        <div className="flex flex-wrap gap-2 sm:mt-6">
          <Button type="submit">Apply filters</Button>
          <Button
            variant="outline"
            onClick={() => {
              reset();
              apply(emptyFilters);
            }}
          >
            Clear filters
          </Button>
        </div>
      </form>
    </Panel>
  );
}

function UnpostedActivity({
  unposted_draft_count: drafts,
  open_batch_count: batches,
}: ReportWarnings) {
  const { company } = useWorkspace();
  if (company?.posting_mode !== "batch" || (!drafts && !batches)) return null;
  return (
    <aside
      role="region"
      aria-label="Unposted activity"
      className="flex items-start gap-3 rounded-xl bg-warning px-4 py-3 text-sm text-warning-foreground"
    >
      <TriangleAlert className="mt-0.5 size-4 shrink-0" aria-hidden="true" />
      <div className="space-y-1">
        <p>This report includes posted activity only.</p>
        <ul className="flex flex-wrap gap-x-4 gap-y-1 font-semibold">
          {drafts > 0 && (
            <li>
              <Link
                className="underline underline-offset-2"
                href={`${routes.journalEntries}?status=draft`}
              >
                {drafts} unposted {drafts === 1 ? "draft" : "drafts"}
              </Link>
            </li>
          )}
          {batches > 0 && (
            <li>
              <Link
                className="underline underline-offset-2"
                href={`${routes.journalBatches}?status=open`}
              >
                {batches} open {batches === 1 ? "batch" : "batches"}
              </Link>
            </li>
          )}
        </ul>
      </div>
    </aside>
  );
}

export function AccountLedger({ id }: { id: string }) {
  const { company } = useWorkspace();
  return company ? (
    <LedgerReport key={`${company.id}-${id}`} companyId={company.id} id={id} />
  ) : null;
}

function LedgerReport({ companyId, id }: { companyId: string; id: string }) {
  const [dates, setDates] = useState(emptyFilters);
  const [page, setPage] = useState(1);
  const account = useQuery({
    queryKey: ["tenant", companyId, "accounts", "detail", id],
    queryFn: ({ signal }) => api.account(id, signal),
  });
  const ledger = useQuery({
    queryKey: ["tenant", companyId, "reports", "ledger", id, page, dates],
    queryFn: ({ signal }) =>
      api.accountLedger(id, page, { from: dates.from, to: dates.to }, signal),
  });
  return (
    <>
      <Link
        href={routes.accounts}
        className={`${accountingLink} mb-3 inline-flex items-center gap-2 text-sm`}
      >
        <ArrowLeft className="size-4" aria-hidden="true" />
        Chart of accounts
      </Link>
      <PageHeading
        title="Account ledger"
        description={
          account.data
            ? `${accountLabel(account.data)} · Normal balance ${account.data.normal_balance}`
            : undefined
        }
      />
      <div className="space-y-5">
        <ReportFilterForm
          apply={(values) => {
            setDates(values);
            setPage(1);
          }}
        />
        {account.isError ? (
          <ErrorState
            error={account.error}
            retry={() => void account.refetch()}
          />
        ) : ledger.isPending ? (
          <Loading />
        ) : ledger.isError ? (
          <ErrorState
            error={ledger.error}
            retry={() => void ledger.refetch()}
          />
        ) : (
          <>
            <UnpostedActivity {...ledger.data} />
            <Totals
              label="Ledger balances"
              values={[
                {
                  label: "Opening balance",
                  amount: ledger.data.opening_balance,
                },
                {
                  label: "Closing balance",
                  amount: ledger.data.closing_balance,
                },
              ]}
            />
            <div className="overflow-hidden rounded-xl border border-border bg-card shadow-xs">
              {ledger.data.items.length ? (
                <Table
                  columns={[
                    "Date",
                    "Entry",
                    "Description",
                    "Memo",
                    { label: "Debit", align: "right" },
                    { label: "Credit", align: "right" },
                    { label: "Running balance", align: "right" },
                  ]}
                >
                  {ledger.data.items.map((line) => (
                    <tr key={`${line.entry_id}-${line.line_number}`}>
                      <td className="whitespace-nowrap">
                        {formatDate(line.entry_date)}
                      </td>
                      <td className="whitespace-nowrap">
                        <Link
                          href={journalEntryPath(line.entry_id)}
                          className={accountingLink}
                        >
                          {line.entry_number}
                        </Link>
                      </td>
                      <td className="min-w-32 wrap-break-word">
                        {line.description || text.none}
                      </td>
                      <td className="min-w-24 wrap-break-word text-muted-foreground">
                        {line.memo || text.none}
                      </td>
                      <td className="text-right tabular-nums">{line.debit}</td>
                      <td className="text-right tabular-nums">{line.credit}</td>
                      <td className="text-right font-semibold tabular-nums">
                        {line.running_balance}
                      </td>
                    </tr>
                  ))}
                </Table>
              ) : (
                <p className="p-8 text-center text-sm text-muted-foreground">
                  No posted lines on this page.
                </p>
              )}
              <Pagination
                page={page}
                size={ledger.data.page_size}
                length={ledger.data.items.length}
                change={setPage}
              />
            </div>
          </>
        )}
      </div>
    </>
  );
}

const balanceColumns = [
  ["opening_debit", "Opening debit"],
  ["opening_credit", "Opening credit"],
  ["period_debit", "Period debit"],
  ["period_credit", "Period credit"],
  ["closing_debit", "Closing debit"],
  ["closing_credit", "Closing credit"],
] as const;

function encodeCSVField(text: string) {
  return /[",\r\n]/.test(text) ? `"${text.replaceAll('"', '""')}"` : text;
}

function exportTrialBalance(report: TrialBalance) {
  const amountValues = (amounts: TrialBalanceAmounts) =>
    balanceColumns.map(([key]) => amounts[key]);
  const rows = [
    [
      "account_code",
      "account_name",
      "is_postable",
      ...balanceColumns.map(([key]) => key),
    ],
    ...report.items.map((row) => [
      row.code,
      /^\s*[=+@-]/u.test(row.name) ? `'${row.name}` : row.name,
      String(row.is_postable),
      ...amountValues(row),
    ]),
    ["", "Totals", "", ...amountValues(report.totals)],
  ];
  const csv = rows.map((row) => row.map(encodeCSVField).join(",")).join("\r\n");
  downloadFile(
    new Blob([csv + "\r\n"], { type: "text/csv;charset=utf-8" }),
    "trial-balance.csv",
  );
}

export function TrialBalancePage() {
  const { company } = useWorkspace();
  return company ? (
    <TrialBalanceReport key={company.id} companyId={company.id} />
  ) : null;
}

function TrialBalanceReport({ companyId }: { companyId: string }) {
  const [filters, setFilters] = useState(emptyFilters);
  const query = useQuery({
    queryKey: ["tenant", companyId, "reports", "trial-balance", filters],
    queryFn: ({ signal }) =>
      api.trialBalance(
        { from: filters.from, to: filters.to },
        filters.rollup,
        signal,
      ),
  });
  const report = query.data;
  return (
    <>
      <PageHeading
        title="Trial balance"
        aside={
          <Button
            variant="outline"
            disabled={!report || query.isError}
            onClick={() => {
              if (report) exportTrialBalance(report);
            }}
          >
            <Download aria-hidden="true" />
            Export CSV
          </Button>
        }
      />
      <div className="space-y-5">
        <ReportFilterForm showRollup apply={setFilters} />
        {query.isPending ? (
          <Loading />
        ) : query.isError ? (
          <ErrorState error={query.error} retry={() => void query.refetch()} />
        ) : (
          <>
            <UnpostedActivity {...query.data} />
            <section className="overflow-hidden rounded-xl border border-border bg-card shadow-xs">
              <div className="border-b border-border px-4 py-3">
                <p
                  role="status"
                  className={cn(
                    "inline-flex items-center gap-1.5 rounded-full px-2.5 py-1 text-xs font-semibold",
                    query.data.balanced
                      ? "bg-accent text-accent-foreground"
                      : "bg-danger text-destructive",
                  )}
                >
                  {query.data.balanced ? (
                    <CheckCircle2 className="size-3.5" aria-hidden="true" />
                  ) : (
                    <TriangleAlert className="size-3.5" aria-hidden="true" />
                  )}
                  {query.data.balanced ? "Balanced" : "Out of balance"}
                </p>
              </div>
              <Table
                columns={[
                  "Account",
                  ...balanceColumns.map(([, label]) => ({
                    label,
                    align: "right" as const,
                  })),
                ]}
                footer={
                  <tr className="font-semibold">
                    <th scope="row">Totals</th>
                    {balanceColumns.map(([key]) => (
                      <td key={key} className="text-right tabular-nums">
                        {query.data.totals[key]}
                      </td>
                    ))}
                  </tr>
                }
              >
                {query.data.items.length ? (
                  query.data.items.map((row) => (
                    <tr
                      key={row.account_id}
                      className={
                        row.is_postable
                          ? undefined
                          : "bg-muted/40 font-semibold"
                      }
                    >
                      <td className="min-w-48 wrap-break-word">
                        {row.is_postable ? (
                          <Link
                            className={accountingLink}
                            href={accountLedgerPath(row.account_id)}
                          >
                            {accountLabel(row)}
                          </Link>
                        ) : (
                          accountLabel(row)
                        )}
                      </td>
                      {balanceColumns.map(([key]) => (
                        <td key={key} className="text-right tabular-nums">
                          {row[key]}
                        </td>
                      ))}
                    </tr>
                  ))
                ) : (
                  <tr>
                    <td
                      colSpan={balanceColumns.length + 1}
                      className="text-center text-muted-foreground"
                    >
                      No balances or posted activity for this range.
                    </td>
                  </tr>
                )}
              </Table>
            </section>
          </>
        )}
      </div>
    </>
  );
}
