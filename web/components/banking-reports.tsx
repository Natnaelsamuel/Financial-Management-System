"use client";

import Link from "next/link";
import { useMemo, useState } from "react";
import { useMutation, useQuery } from "@tanstack/react-query";
import { ArrowLeft, ArrowRight, Download, Landmark } from "lucide-react";
import { accountingLink } from "@/components/accounting-ui";
import { Loading } from "@/components/chrome";
import {
  ErrorNotice,
  Field,
  Pagination,
  Panel,
  Select,
  Table,
} from "@/components/feature-ui";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { ErrorState, useWorkspace } from "@/components/workspace";
import { PageHeading } from "@/components/workspace-pages";
import { api, type BankRegisterStatus } from "@/lib/api";
import { formatDate } from "@/lib/dates";
import {
  bankAccountReconciliationsPath,
  bankAccountStatementsPath,
  journalEntryPath,
  reconciliationPath,
  routes,
} from "@/lib/routes";
import { cn, downloadFile } from "@/lib/utils";

export function BankRegisterPage({ id }: { id: string }) {
  const { company } = useWorkspace();
  if (!company) return null;
  return (
    <BankRegisterBody
      key={`${company.id}:${id}`}
      companyId={company.id}
      id={id}
    />
  );
}

function BankRegisterBody({
  companyId,
  id,
}: {
  companyId: string;
  id: string;
}) {
  const [page, setPage] = useState(1);
  const [from, setFrom] = useState("");
  const [to, setTo] = useState("");
  const [status, setStatus] = useState<BankRegisterStatus>("all");
  const [applied, setApplied] = useState<{
    from: string;
    to: string;
    status: BankRegisterStatus;
  }>({ from: "", to: "", status: "all" });

  const accountQuery = useQuery({
    queryKey: ["tenant", companyId, "bank-accounts", "detail", id],
    queryFn: ({ signal }) => api.bankAccount(id, signal),
  });
  const registerQuery = useQuery({
    queryKey: ["tenant", companyId, "reports", "register", id, page, applied],
    queryFn: ({ signal }) =>
      api.bankRegister(
        id,
        page,
        {
          from: applied.from || undefined,
          to: applied.to || undefined,
          status: applied.status,
        },
        signal,
      ),
  });

  const downloadPdf = useMutation({
    mutationFn: () =>
      api.bankRegisterPdf(id, {
        from: applied.from || undefined,
        to: applied.to || undefined,
      }),
    onSuccess: (blob) => downloadFile(blob, `register-${id.slice(0, 8)}.pdf`),
    meta: { inlineError: true },
  });

  if (accountQuery.isPending) return <Loading />;
  if (accountQuery.isError) {
    return (
      <ErrorState
        error={accountQuery.error}
        retry={() => void accountQuery.refetch()}
      />
    );
  }

  return (
    <div className="space-y-6">
      <PageHeading
        title="Bank register"
        description={`${accountQuery.data.name} · Ledger lines with running balance and cleared status.`}
        aside={
          <div className="flex flex-wrap gap-2">
            <Button
              size="sm"
              variant="outline"
              disabled={downloadPdf.isPending}
              onClick={() => downloadPdf.mutate()}
            >
              <Download aria-hidden="true" />
              Download PDF
            </Button>
            {accountQuery.data.kind === "bank" && (
              <>
                <Button asChild size="sm" variant="outline">
                  <Link href={bankAccountStatementsPath(id)}>Statements</Link>
                </Button>
                <Button asChild size="sm" variant="outline">
                  <Link href={bankAccountReconciliationsPath(id)}>
                    Reconciliations
                  </Link>
                </Button>
              </>
            )}
            <Button asChild size="sm" variant="outline">
              <Link href={routes.bankAccounts}>
                <ArrowLeft aria-hidden="true" />
                Back
              </Link>
            </Button>
          </div>
        }
      />

      <Panel>
        <form
          className="grid gap-3 sm:grid-cols-4"
          onSubmit={(e) => {
            e.preventDefault();
            setPage(1);
            setApplied({ from, to, status });
          }}
        >
          <Field id="reg-from" label="From date">
            <Input
              id="reg-from"
              type="date"
              value={from}
              onChange={(e) => setFrom(e.target.value)}
            />
          </Field>
          <Field id="reg-to" label="To date">
            <Input
              id="reg-to"
              type="date"
              value={to}
              onChange={(e) => setTo(e.target.value)}
            />
          </Field>
          <Field id="reg-status" label="Status">
            <Select
              id="reg-status"
              value={status}
              onChange={(e) => setStatus(e.target.value as BankRegisterStatus)}
            >
              <option value="all">All</option>
              <option value="cleared">Cleared</option>
              <option value="uncleared">Uncleared</option>
            </Select>
          </Field>
          <div className="flex items-end">
            <Button type="submit" className="w-full">
              Apply
            </Button>
          </div>
        </form>
        <ErrorNotice error={downloadPdf.error} />
      </Panel>

      {registerQuery.isPending ? (
        <Loading />
      ) : registerQuery.isError ? (
        <ErrorState
          error={registerQuery.error}
          retry={() => void registerQuery.refetch()}
        />
      ) : (
        <>
          <dl className="grid gap-3 sm:grid-cols-2">
            <div className="rounded-xl border border-border bg-card px-5 py-4 shadow-xs">
              <dt className="text-xs font-medium text-muted-foreground">
                Opening balance
              </dt>
              <dd className="mt-1 text-2xl font-semibold tabular-nums">
                {registerQuery.data.opening_balance}
              </dd>
            </div>
            <div className="rounded-xl border border-border bg-card px-5 py-4 shadow-xs">
              <dt className="text-xs font-medium text-muted-foreground">
                Closing balance
              </dt>
              <dd className="mt-1 text-2xl font-semibold tabular-nums">
                {registerQuery.data.closing_balance}
              </dd>
            </div>
          </dl>

          <div className="overflow-hidden rounded-xl border border-border bg-card shadow-xs">
            {registerQuery.data.items.length === 0 ? (
              <p className="p-8 text-center text-sm text-muted-foreground">
                No ledger lines match the current filter.
              </p>
            ) : (
              <Table
                columns={[
                  "Date",
                  "Entry",
                  "Description",
                  "Source",
                  { label: "Amount", align: "right" },
                  { label: "Running balance", align: "right" },
                  "Cleared",
                ]}
              >
                {registerQuery.data.items.map((item) => (
                  <tr key={item.journal_line_id} className="hover:bg-muted/40">
                    <td>{formatDate(item.date)}</td>
                    <td>
                      <Link
                        href={journalEntryPath(item.entry_id)}
                        className={accountingLink}
                      >
                        {item.number || item.entry_id.slice(0, 8)}
                      </Link>
                    </td>
                    <td>{item.description || "—"}</td>
                    <td className="capitalize text-muted-foreground">
                      {item.source.replace(/_/g, " ")}
                    </td>
                    <td className="text-right tabular-nums">
                      {item.signed_amount}
                    </td>
                    <td className="text-right font-semibold tabular-nums">
                      {item.running_balance}
                    </td>
                    <td>
                      {item.cleared ? (
                        <span className="inline-flex items-center gap-1.5">
                          <span className="inline-flex rounded-full bg-accent px-2.5 py-1 text-xs leading-none font-semibold text-accent-foreground">
                            Cleared
                          </span>
                          {item.reconciliation_id && (
                            <Link
                              href={reconciliationPath(item.reconciliation_id)}
                              className={cn(accountingLink, "text-xs")}
                            >
                              {item.reconciliation_number ?? "Reconciliation"}
                            </Link>
                          )}
                        </span>
                      ) : (
                        <span className="inline-flex rounded-full bg-muted px-2.5 py-1 text-xs leading-none font-semibold text-muted-foreground">
                          Uncleared
                        </span>
                      )}
                    </td>
                  </tr>
                ))}
              </Table>
            )}
            <Pagination
              page={page}
              size={registerQuery.data.page_size}
              length={registerQuery.data.items.length}
              change={setPage}
            />
          </div>
        </>
      )}
    </div>
  );
}

export function OutstandingItemsPage({
  initialBankAccountId = "",
  initialAsOf = "",
}: {
  initialBankAccountId?: string;
  initialAsOf?: string;
}) {
  const { company } = useWorkspace();
  if (!company) return null;
  return (
    <OutstandingItemsBody
      key={`${company.id}:${initialBankAccountId}:${initialAsOf}`}
      companyId={company.id}
      initialBankAccountId={initialBankAccountId}
      initialAsOf={initialAsOf}
    />
  );
}

function OutstandingItemsBody({
  companyId,
  initialBankAccountId,
  initialAsOf,
}: {
  companyId: string;
  initialBankAccountId: string;
  initialAsOf: string;
}) {
  const accountsQuery = useQuery({
    queryKey: ["tenant", companyId, "bank-accounts", "all"],
    queryFn: ({ signal }) => api.allBankAccounts(signal),
  });
  const bankAccounts = useMemo(
    () => (accountsQuery.data ?? []).filter((a) => a.kind === "bank"),
    [accountsQuery.data],
  );
  const [selectedId, setSelectedId] = useState(initialBankAccountId);
  const [asOf, setAsOf] = useState(initialAsOf);
  const [applied, setApplied] = useState({
    bankAccountId: initialBankAccountId,
    asOf: initialAsOf,
  });

  const activeId = applied.bankAccountId || bankAccounts[0]?.id || "";
  const reportQuery = useQuery({
    queryKey: [
      "tenant",
      companyId,
      "reports",
      "outstanding-items",
      activeId,
      applied.asOf,
    ],
    queryFn: ({ signal }) =>
      api.outstandingItemsReport(activeId, applied.asOf || undefined, signal),
    enabled: Boolean(activeId),
  });

  return (
    <div className="space-y-6">
      <PageHeading
        title="Outstanding items"
        description="Uncleared deposits in transit and payments as of a selected date."
      />
      <Panel>
        <form
          className="grid gap-3 sm:grid-cols-3"
          onSubmit={(e) => {
            e.preventDefault();
            setApplied({
              bankAccountId: selectedId || bankAccounts[0]?.id || "",
              asOf,
            });
          }}
        >
          <Field id="out-bank" label="Bank account">
            <Select
              id="out-bank"
              value={selectedId || bankAccounts[0]?.id || ""}
              onChange={(e) => setSelectedId(e.target.value)}
            >
              {bankAccounts.length === 0 && (
                <option value="">No bank accounts</option>
              )}
              {bankAccounts.map((a) => (
                <option key={a.id} value={a.id}>
                  {a.name}
                </option>
              ))}
            </Select>
          </Field>
          <Field id="out-as-of" label="As of">
            <Input
              id="out-as-of"
              type="date"
              value={asOf}
              onChange={(e) => setAsOf(e.target.value)}
            />
          </Field>
          <div className="flex items-end">
            <Button
              type="submit"
              className="w-full"
              disabled={!bankAccounts.length}
            >
              Apply
            </Button>
          </div>
        </form>
      </Panel>

      {accountsQuery.isPending ? (
        <Loading />
      ) : !activeId ? (
        <Panel>
          <p className="text-sm text-muted-foreground">
            Create a bank account to view outstanding items.
          </p>
        </Panel>
      ) : reportQuery.isPending ? (
        <Loading />
      ) : reportQuery.isError ? (
        <ErrorState
          error={reportQuery.error}
          retry={() => void reportQuery.refetch()}
        />
      ) : (
        <div className="space-y-5">
          <dl className="grid gap-3 sm:grid-cols-3">
            <div className="rounded-xl border border-border bg-card px-5 py-4 shadow-xs">
              <dt className="text-xs font-medium text-muted-foreground">
                Deposits in transit ({reportQuery.data.deposits_count})
              </dt>
              <dd className="mt-1 text-2xl font-semibold tabular-nums">
                {reportQuery.data.deposits_total}
              </dd>
            </div>
            <div className="rounded-xl border border-border bg-card px-5 py-4 shadow-xs">
              <dt className="text-xs font-medium text-muted-foreground">
                Outstanding payments ({reportQuery.data.payments_count})
              </dt>
              <dd className="mt-1 text-2xl font-semibold tabular-nums">
                {reportQuery.data.payments_total}
              </dd>
            </div>
            <div className="rounded-xl border border-border bg-card px-5 py-4 shadow-xs">
              <dt className="text-xs font-medium text-muted-foreground">
                Net outstanding ({reportQuery.data.total_count})
              </dt>
              <dd className="mt-1 text-2xl font-semibold tabular-nums">
                {reportQuery.data.net_total}
              </dd>
            </div>
          </dl>

          <section className="overflow-hidden rounded-xl border border-border bg-card shadow-xs">
            <h2 className="px-5 py-4 text-base font-semibold">
              Deposits in transit
            </h2>
            {reportQuery.data.deposits.length === 0 ? (
              <p className="border-t border-border p-6 text-center text-sm text-muted-foreground">
                No outstanding deposits as of {reportQuery.data.as_of}.
              </p>
            ) : (
              <Table
                columns={[
                  "Date",
                  "Number",
                  "Description",
                  "Source",
                  { label: "Amount", align: "right" },
                ]}
              >
                {reportQuery.data.deposits.map((it) => (
                  <tr key={`${it.type}-${it.id}`}>
                    <td>{formatDate(it.date)}</td>
                    <td className="font-mono text-xs">{it.number || "—"}</td>
                    <td>{it.description || "—"}</td>
                    <td className="capitalize text-muted-foreground">
                      {it.source.replace(/_/g, " ")}
                    </td>
                    <td className="text-right tabular-nums">
                      {it.signed_amount}
                    </td>
                  </tr>
                ))}
              </Table>
            )}
          </section>

          <section className="overflow-hidden rounded-xl border border-border bg-card shadow-xs">
            <h2 className="px-5 py-4 text-base font-semibold">
              Outstanding payments
            </h2>
            {reportQuery.data.payments.length === 0 ? (
              <p className="border-t border-border p-6 text-center text-sm text-muted-foreground">
                No outstanding payments as of {reportQuery.data.as_of}.
              </p>
            ) : (
              <Table
                columns={[
                  "Date",
                  "Number",
                  "Description",
                  "Source",
                  { label: "Amount", align: "right" },
                ]}
              >
                {reportQuery.data.payments.map((it) => (
                  <tr key={`${it.type}-${it.id}`}>
                    <td>{formatDate(it.date)}</td>
                    <td className="font-mono text-xs">{it.number || "—"}</td>
                    <td>{it.description || "—"}</td>
                    <td className="capitalize text-muted-foreground">
                      {it.source.replace(/_/g, " ")}
                    </td>
                    <td className="text-right tabular-nums">
                      {it.signed_amount}
                    </td>
                  </tr>
                ))}
              </Table>
            )}
          </section>
        </div>
      )}
    </div>
  );
}

export function CashPositionPage({
  initialAsOf = "",
}: {
  initialAsOf?: string;
}) {
  const { company } = useWorkspace();
  if (!company) return null;
  return (
    <CashPositionBody
      key={`${company.id}:${initialAsOf}`}
      companyId={company.id}
      initialAsOf={initialAsOf}
    />
  );
}

function CashPositionBody({
  companyId,
  initialAsOf,
}: {
  companyId: string;
  initialAsOf: string;
}) {
  const [asOf, setAsOf] = useState(initialAsOf);
  const [applied, setApplied] = useState(initialAsOf);
  const query = useQuery({
    queryKey: ["tenant", companyId, "reports", "cash-position", applied],
    queryFn: ({ signal }) =>
      api.cashPositionReport(applied || undefined, signal),
  });

  return (
    <div className="space-y-6">
      <PageHeading
        title="Cash position"
        description="Ledger balances, last reconciled dates, and outstanding items across all bank and cash accounts."
      />
      <Panel>
        <form
          className="flex flex-wrap items-end gap-3"
          onSubmit={(e) => {
            e.preventDefault();
            setApplied(asOf);
          }}
        >
          <div className="w-56">
            <Field id="cp-as-of" label="As of">
              <Input
                id="cp-as-of"
                type="date"
                value={asOf}
                onChange={(e) => setAsOf(e.target.value)}
              />
            </Field>
          </div>
          <Button type="submit">Apply</Button>
        </form>
      </Panel>

      {query.isPending ? (
        <Loading />
      ) : query.isError ? (
        <ErrorState error={query.error} retry={() => void query.refetch()} />
      ) : (
        <div className="space-y-5">
          <dl className="grid gap-3 sm:grid-cols-2 lg:grid-cols-4">
            <div className="rounded-xl border border-border bg-card px-5 py-4 shadow-xs">
              <dt className="text-xs font-medium text-muted-foreground">
                Bank accounts
              </dt>
              <dd className="mt-1 text-2xl font-semibold tabular-nums">
                {query.data.total_bank_balance}
              </dd>
            </div>
            <div className="rounded-xl border border-border bg-card px-5 py-4 shadow-xs">
              <dt className="text-xs font-medium text-muted-foreground">
                Cash accounts
              </dt>
              <dd className="mt-1 text-2xl font-semibold tabular-nums">
                {query.data.total_cash_balance}
              </dd>
            </div>
            <div className="rounded-xl border border-border bg-card px-5 py-4 shadow-xs">
              <dt className="text-xs font-medium text-muted-foreground">
                Total cash &amp; bank
              </dt>
              <dd className="mt-1 text-2xl font-semibold tabular-nums">
                {query.data.total_ledger_balance}
              </dd>
            </div>
            <div className="rounded-xl border border-border bg-card px-5 py-4 shadow-xs">
              <dt className="text-xs font-medium text-muted-foreground">
                Outstanding ({query.data.total_outstanding_count})
              </dt>
              <dd className="mt-1 text-2xl font-semibold tabular-nums">
                {query.data.total_outstanding_amount}
              </dd>
            </div>
          </dl>

          <div className="overflow-hidden rounded-xl border border-border bg-card shadow-xs">
            {query.data.accounts.length === 0 ? (
              <p className="p-8 text-center text-sm text-muted-foreground">
                No bank or cash accounts configured yet.
              </p>
            ) : (
              <Table
                columns={[
                  "Account",
                  "Kind",
                  { label: "Ledger balance", align: "right" },
                  "Last reconciled",
                  { label: "Statement balance", align: "right" },
                  { label: "Outstanding", align: "right" },
                ]}
              >
                {query.data.accounts.map((a) => (
                  <tr key={a.bank_account_id} className="hover:bg-muted/40">
                    <td className="font-semibold">
                      <Link
                        href={`/bank-accounts/${a.bank_account_id}/register`}
                        className={accountingLink}
                      >
                        {a.name}
                      </Link>
                    </td>
                    <td className="capitalize">{a.kind}</td>
                    <td className="text-right font-semibold tabular-nums">
                      {a.ledger_balance}
                    </td>
                    <td className="text-muted-foreground">
                      {a.last_reconciled_date
                        ? formatDate(a.last_reconciled_date)
                        : "—"}
                    </td>
                    <td className="text-right tabular-nums text-muted-foreground">
                      {a.last_statement_balance ?? "—"}
                    </td>
                    <td className="text-right tabular-nums">
                      {a.outstanding_count} ({a.outstanding_total})
                    </td>
                  </tr>
                ))}
              </Table>
            )}
          </div>
        </div>
      )}
    </div>
  );
}

export function CashPositionCard() {
  const { company } = useWorkspace();
  const query = useQuery({
    queryKey: ["tenant", company?.id, "reports", "cash-position", "dashboard"],
    queryFn: ({ signal }) => api.cashPositionReport(undefined, signal),
    enabled: Boolean(company),
  });
  if (!company) return null;

  return (
    <section className="mt-5 rounded-xl border border-border bg-card p-5 shadow-xs sm:p-6">
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div className="flex items-center gap-3">
          <div className="grid size-9 place-items-center rounded-lg bg-accent text-accent-foreground">
            <Landmark className="size-4" aria-hidden="true" />
          </div>
          <div>
            <h2 className="text-base font-semibold">Cash position</h2>
            <p className="text-xs text-muted-foreground">
              Total ledger balance across bank and cash accounts
            </p>
          </div>
        </div>
        <Button asChild size="sm" variant="outline">
          <Link href={routes.cashPosition} prefetch={false}>
            View report
            <ArrowRight aria-hidden="true" />
          </Link>
        </Button>
      </div>
      {query.isPending ? (
        <p className="mt-4 text-sm text-muted-foreground">Loading…</p>
      ) : query.isError ? (
        <p className="mt-4 text-sm text-muted-foreground">
          Unable to load cash position right now.
        </p>
      ) : (
        <dl className="mt-5 grid gap-3 sm:grid-cols-4">
          <div className="rounded-lg border border-border bg-canvas px-4 py-3">
            <dt className="text-xs text-muted-foreground">
              Total cash &amp; bank
            </dt>
            <dd className="mt-1 text-xl font-semibold tabular-nums">
              {query.data.total_ledger_balance}
            </dd>
          </div>
          <div className="rounded-lg border border-border bg-canvas px-4 py-3">
            <dt className="text-xs text-muted-foreground">Bank</dt>
            <dd className="mt-1 text-xl font-semibold tabular-nums">
              {query.data.total_bank_balance}
            </dd>
          </div>
          <div className="rounded-lg border border-border bg-canvas px-4 py-3">
            <dt className="text-xs text-muted-foreground">Cash</dt>
            <dd className="mt-1 text-xl font-semibold tabular-nums">
              {query.data.total_cash_balance}
            </dd>
          </div>
          <div className="rounded-lg border border-border bg-canvas px-4 py-3">
            <dt className="text-xs text-muted-foreground">
              Outstanding ({query.data.total_outstanding_count})
            </dt>
            <dd className="mt-1 text-xl font-semibold tabular-nums">
              {query.data.total_outstanding_amount}
            </dd>
          </div>
        </dl>
      )}
    </section>
  );
}
