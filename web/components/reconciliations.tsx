"use client";

import Link from "next/link";
import { useRouter } from "next/navigation";
import { useMemo, useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import {
  ArrowLeft,
  CheckCircle2,
  Download,
  Plus,
  Sparkles,
  Trash2,
} from "lucide-react";
import { toast } from "sonner";
import {
  accountLabel,
  accountingLink,
  reconciliationKey,
  refreshJournal,
  useChartAccounts,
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
  api,
  type BankAccount,
  type BankStatementLine,
  type MatchSuggestion,
  type ReconciliationCandidate,
  type ReconciliationDetail,
  type ReconciliationItemRef,
} from "@/lib/api";
import { suggestLineCounterAccount } from "@/lib/banking";
import { formatDate } from "@/lib/dates";
import {
  bankAccountReconciliationSetupPath,
  bankAccountReconciliationsPath,
  bankAccountRegisterPath,
  bankAccountStatementsPath,
  reconciliationPath,
  routes,
} from "@/lib/routes";
import { cn, downloadFile } from "@/lib/utils";

function candidateKey(item: Pick<ReconciliationCandidate, "type" | "id">) {
  return `${item.type}:${item.id}`;
}

export function ReconciliationsListPage({ id }: { id: string }) {
  const { company, role } = useWorkspace();
  if (!company) return null;
  return (
    <ReconciliationsListBody
      key={`${company.id}:${id}`}
      companyId={company.id}
      id={id}
      isAdmin={role === "admin"}
    />
  );
}

function ReconciliationsListBody({
  companyId,
  id,
  isAdmin,
}: {
  companyId: string;
  id: string;
  isAdmin: boolean;
}) {
  const router = useRouter();
  const [page, setPage] = useState(1);
  const [newOpen, setNewOpen] = useState(false);
  const [stmtDate, setStmtDate] = useState("");
  const [endBalance, setEndBalance] = useState("");
  const [stmtId, setStmtId] = useState("");

  const accountQuery = useQuery({
    queryKey: ["tenant", companyId, "bank-accounts", "detail", id],
    queryFn: ({ signal }) => api.bankAccount(id, signal),
  });
  const listQuery = useQuery({
    queryKey: ["tenant", companyId, "reconciliations", "list", id, page],
    queryFn: ({ signal }) =>
      api.bankAccountReconciliationsPage(id, page, signal),
  });
  const statementsQuery = useQuery({
    queryKey: ["tenant", companyId, "bank-statements", "all", id],
    queryFn: ({ signal }) => api.allBankStatements(id, signal),
    enabled: newOpen,
  });

  const createMutation = useMutation({
    mutationFn: () =>
      api.createReconciliation(id, {
        statement_date: stmtDate,
        statement_ending_balance: endBalance,
        statement_id: stmtId || null,
      }),
    onSuccess: (created) => {
      toast.success("Reconciliation draft created.");
      setNewOpen(false);
      router.push(reconciliationPath(created.id));
    },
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

  const acct = accountQuery.data;
  const activated = Boolean(acct.reconcile_activated_at);

  return (
    <div className="space-y-6">
      <PageHeading
        title="Reconciliations"
        description={`${acct.name} · Match bank statements against the ledger and lock completed periods.`}
        aside={
          <div className="flex flex-wrap gap-2">
            {acct.kind === "bank" && (
              <>
                <Button asChild size="sm" variant="outline">
                  <Link href={bankAccountStatementsPath(id)}>Statements</Link>
                </Button>
                {isAdmin && (
                  <Button asChild size="sm" variant="outline">
                    <Link href={bankAccountReconciliationSetupPath(id)}>
                      Setup
                    </Link>
                  </Button>
                )}
                <Button asChild size="sm" variant="outline">
                  <Link href={bankAccountRegisterPath(id)}>Register</Link>
                </Button>
                {activated && (
                  <Button
                    size="sm"
                    onClick={() => {
                      createMutation.reset();
                      setNewOpen(true);
                    }}
                  >
                    <Plus aria-hidden="true" />
                    New reconciliation
                  </Button>
                )}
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

      {acct.kind !== "bank" ? (
        <Panel>
          <p className="text-sm text-muted-foreground">
            Cash accounts do not support reconciliation.
          </p>
        </Panel>
      ) : !activated ? (
        <Panel className="space-y-3">
          <p className="text-sm text-muted-foreground">
            Reconciliation setup must be activated before starting your first
            reconciliation.
          </p>
          {isAdmin && (
            <Button asChild size="sm">
              <Link href={bankAccountReconciliationSetupPath(id)}>
                Open reconciliation setup
              </Link>
            </Button>
          )}
        </Panel>
      ) : listQuery.isPending ? (
        <Loading />
      ) : listQuery.isError ? (
        <ErrorState
          error={listQuery.error}
          retry={() => void listQuery.refetch()}
        />
      ) : (
        <div className="overflow-hidden rounded-xl border border-border bg-card shadow-xs">
          {listQuery.data.items.length === 0 ? (
            <p className="p-8 text-center text-sm text-muted-foreground">
              No reconciliations yet. Start your first reconciliation above.
            </p>
          ) : (
            <Table
              columns={[
                "Number",
                "Statement date",
                { label: "Beginning balance", align: "right" },
                { label: "Ending balance", align: "right" },
                "Status",
                "Actions",
              ]}
            >
              {listQuery.data.items.map((rec) => (
                <tr key={rec.id} className="hover:bg-muted/40">
                  <td className="font-semibold">
                    <Link
                      href={reconciliationPath(rec.id)}
                      className={accountingLink}
                    >
                      {rec.reconciliation_number ?? "Draft"}
                    </Link>
                  </td>
                  <td>{formatDate(rec.statement_date)}</td>
                  <td className="text-right tabular-nums">
                    {rec.beginning_balance}
                  </td>
                  <td className="text-right tabular-nums">
                    {rec.statement_ending_balance}
                  </td>
                  <td>
                    <RecStatusBadge status={rec.status} />
                  </td>
                  <td>
                    <Button asChild size="sm" variant="outline">
                      <Link href={reconciliationPath(rec.id)}>
                        {rec.status === "draft" ? "Open workspace" : "View"}
                      </Link>
                    </Button>
                  </td>
                </tr>
              ))}
            </Table>
          )}
          <Pagination
            page={page}
            size={listQuery.data.page_size}
            length={listQuery.data.items.length}
            change={setPage}
          />
        </div>
      )}

      {newOpen && (
        <Modal
          title="New reconciliation"
          close={() => setNewOpen(false)}
          busy={createMutation.isPending}
        >
          <form
            className="space-y-4"
            onSubmit={(e) => {
              e.preventDefault();
              createMutation.mutate();
            }}
          >
            <Field id="new-rec-stmt" label="Imported statement (optional)">
              <Select
                id="new-rec-stmt"
                value={stmtId}
                onChange={(e) => {
                  const nextId = e.target.value;
                  setStmtId(nextId);
                  const found = statementsQuery.data?.find(
                    (s) => s.id === nextId,
                  );
                  if (found) {
                    setStmtDate(found.period_to);
                    if (found.closing_balance) {
                      setEndBalance(found.closing_balance);
                    }
                  }
                }}
              >
                <option value="">None</option>
                {(statementsQuery.data ?? []).map((st) => (
                  <option key={st.id} value={st.id}>
                    {st.file_name} ({st.period_from} – {st.period_to})
                  </option>
                ))}
              </Select>
            </Field>
            <Field id="new-rec-date" label="Statement date">
              <Input
                id="new-rec-date"
                type="date"
                value={stmtDate}
                onChange={(e) => setStmtDate(e.target.value)}
                required
              />
            </Field>
            <Field id="new-rec-end" label="Ending balance">
              <Input
                id="new-rec-end"
                value={endBalance}
                onChange={(e) => setEndBalance(e.target.value)}
                placeholder="0.00"
                required
              />
            </Field>
            <ErrorNotice error={createMutation.error} />
            <div className="flex justify-end gap-2">
              <Button
                type="button"
                variant="outline"
                onClick={() => setNewOpen(false)}
              >
                Cancel
              </Button>
              <Button type="submit" disabled={createMutation.isPending}>
                Start reconciliation
              </Button>
            </div>
          </form>
        </Modal>
      )}
    </div>
  );
}

function RecStatusBadge({
  status,
}: {
  status: "draft" | "completed" | "undone";
}) {
  return (
    <span
      className={cn(
        "inline-flex rounded-full px-2.5 py-1 text-xs leading-none font-semibold",
        status === "completed"
          ? "bg-accent text-accent-foreground"
          : status === "undone"
            ? "bg-warning text-warning-foreground"
            : "bg-muted text-muted-foreground",
      )}
    >
      {status === "completed"
        ? "Completed"
        : status === "undone"
          ? "Undone"
          : "Draft"}
    </span>
  );
}

export function ReconciliationPage({ id }: { id: string }) {
  const { company, role } = useWorkspace();
  if (!company) return null;
  return (
    <ReconciliationLoader
      key={`${company.id}:${id}`}
      companyId={company.id}
      id={id}
      isAdmin={role === "admin"}
    />
  );
}

function ReconciliationLoader({
  companyId,
  id,
  isAdmin,
}: {
  companyId: string;
  id: string;
  isAdmin: boolean;
}) {
  const recQuery = useQuery({
    queryKey: reconciliationKey(companyId, id),
    queryFn: ({ signal }) => api.reconciliation(id, signal),
  });
  const accountQuery = useQuery({
    queryKey: [
      "tenant",
      companyId,
      "bank-accounts",
      "detail",
      recQuery.data?.bank_account_id,
    ],
    queryFn: ({ signal }) =>
      api.bankAccount(recQuery.data!.bank_account_id, signal),
    enabled: Boolean(recQuery.data?.bank_account_id),
  });

  if (recQuery.isPending || (recQuery.data && accountQuery.isPending)) {
    return <Loading />;
  }
  if (recQuery.isError) {
    return (
      <ErrorState
        error={recQuery.error}
        retry={() => void recQuery.refetch()}
      />
    );
  }
  if (accountQuery.isError || !accountQuery.data) {
    return (
      <ErrorState
        error={accountQuery.error ?? new Error()}
        retry={() => void accountQuery.refetch()}
      />
    );
  }

  return recQuery.data.status === "draft" ? (
    <ReconciliationWorkspace
      companyId={companyId}
      rec={recQuery.data}
      account={accountQuery.data}
    />
  ) : (
    <ReconciliationReportView
      companyId={companyId}
      rec={recQuery.data}
      account={accountQuery.data}
      isAdmin={isAdmin}
    />
  );
}

function ReconciliationWorkspace({
  companyId,
  rec,
  account,
}: {
  companyId: string;
  rec: ReconciliationDetail;
  account: BankAccount;
}) {
  const router = useRouter();
  const client = useQueryClient();

  const [search, setSearch] = useState("");
  const [sortBy, setSortBy] = useState<"date" | "number" | "amount">("date");
  const [sortDir, setSortDir] = useState<"asc" | "desc">("asc");
  const [selectedStmtLineId, setSelectedStmtLineId] = useState<string>("");
  const [selectedMatchKeys, setSelectedMatchKeys] = useState<string[]>([]);
  const [pendingTicks, setPendingTicks] = useState<Record<string, boolean>>({});
  const [suggestionsOpen, setSuggestionsOpen] = useState(false);
  const [selectedSuggestionIds, setSelectedSuggestionIds] = useState<string[]>(
    [],
  );
  const [editOpen, setEditOpen] = useState(false);
  const [editDate, setEditDate] = useState(rec.statement_date);
  const [editEndBal, setEditEndBal] = useState(rec.statement_ending_balance);
  const [deleteOpen, setDeleteOpen] = useState(false);
  const [createLine, setCreateLine] = useState<BankStatementLine | null>(null);
  const [counterAccountId, setCounterAccountId] = useState("");
  const [createDesc, setCreateDesc] = useState("");

  const chartQuery = useChartAccounts(companyId);
  const mappingsQuery = useQuery({
    queryKey: ["tenant", companyId, "account-mappings"],
    queryFn: ({ signal }) => api.accountMappings(signal),
  });
  const allBankQuery = useQuery({
    queryKey: ["tenant", companyId, "bank-accounts", "all"],
    queryFn: ({ signal }) => api.allBankAccounts(signal),
  });

  // Load statement lines in the reconciliation window from all statements of this bank account.
  const statementsQuery = useQuery({
    queryKey: [
      "tenant",
      companyId,
      "bank-statements",
      "workspace-lines",
      account.id,
      rec.statement_date,
    ],
    queryFn: async ({ signal }) => {
      const statements = await api.allBankStatements(account.id, signal);
      const start = account.reconcile_start_date ?? "";
      const relevant = statements.filter(
        (st) => st.period_from <= rec.statement_date && st.period_to > start,
      );
      const details = await Promise.all(
        relevant.map((st) => api.bankStatement(st.id, 1, signal, 100)),
      );
      const lines: BankStatementLine[] = [];
      for (const d of details) {
        for (const l of d.items) {
          if (l.txn_date > start && l.txn_date <= rec.statement_date) {
            lines.push(l);
          }
        }
      }
      return lines.sort(
        (a, b) =>
          a.txn_date.localeCompare(b.txn_date) || a.line_number - b.line_number,
      );
    },
  });

  const suggestionsQuery = useQuery({
    queryKey: ["tenant", companyId, "reconciliations", "suggestions", rec.id],
    queryFn: ({ signal }) => api.matchSuggestions(rec.id, signal),
    enabled: suggestionsOpen,
  });

  const counterOptions = useMemo(() => {
    const controlIds = new Set(
      (mappingsQuery.data?.items ?? [])
        .filter(
          (m) =>
            m.key === "accounts_receivable" || m.key === "accounts_payable",
        )
        .map((m) => m.account_id),
    );
    const linkedIds = new Set(
      (allBankQuery.data ?? []).map((b) => b.account_id),
    );
    return (chartQuery.data ?? []).filter(
      (a) =>
        a.is_active &&
        a.is_postable &&
        !controlIds.has(a.id) &&
        !linkedIds.has(a.id),
    );
  }, [chartQuery.data, mappingsQuery.data, allBankQuery.data]);

  const syncDetail = async (updated: ReconciliationDetail) => {
    client.setQueryData(reconciliationKey(companyId, rec.id), updated);
    await client.invalidateQueries({
      queryKey: ["tenant", companyId, "bank-statements"],
    });
    if (suggestionsOpen) {
      await client.invalidateQueries({
        queryKey: [
          "tenant",
          companyId,
          "reconciliations",
          "suggestions",
          rec.id,
        ],
      });
    }
  };

  const tickMutation = useMutation({
    mutationFn: ({
      tick,
      untick,
    }: {
      tick: ReconciliationItemRef[];
      untick: ReconciliationItemRef[];
    }) => api.updateReconciliationItems(rec.id, { tick, untick }),
    onSuccess: async (updated) => {
      setPendingTicks({});
      await syncDetail(updated);
    },
    onError: () => {
      setPendingTicks({});
    },
    meta: { inlineError: true },
  });

  const updateHeaderMutation = useMutation({
    mutationFn: () =>
      api.updateReconciliation(rec.id, {
        version: rec.version,
        statement_date: editDate,
        statement_ending_balance: editEndBal,
      }),
    onSuccess: async (updated) => {
      setEditOpen(false);
      await syncDetail(updated);
      toast.success("Reconciliation updated.");
    },
    meta: { inlineError: true },
  });

  const acceptSuggestionsMutation = useMutation({
    mutationFn: (pairs: MatchSuggestion[]) =>
      api.acceptMatchSuggestions(
        rec.id,
        pairs.map((p) => ({
          statement_line_id: p.statement_line.id,
          item: { type: p.item.type, id: p.item.id },
        })),
      ),
    onSuccess: async (updated) => {
      setSelectedSuggestionIds([]);
      await syncDetail(updated);
      toast.success("Suggestions accepted.");
    },
    meta: { inlineError: true },
  });

  const manualMatchMutation = useMutation({
    mutationFn: () => {
      if (!selectedStmtLineId) {
        throw new Error("Select an unmatched statement line on the left.");
      }
      const items = rec.candidates
        .filter((c) => !c.ticked && selectedMatchKeys.includes(candidateKey(c)))
        .map((c) => ({ type: c.type, id: c.id }));
      if (items.length === 0) {
        throw new Error("Select one or more unticked ledger items to match.");
      }
      return api.manualMatchStatementLine(rec.id, {
        statement_line_id: selectedStmtLineId,
        items,
      });
    },
    onSuccess: async (updated) => {
      setSelectedStmtLineId("");
      setSelectedMatchKeys([]);
      await syncDetail(updated);
      toast.success("Matched statement line.");
    },
    meta: { inlineError: true },
  });

  const lineStatusMutation = useMutation({
    mutationFn: ({
      lineId,
      status,
    }: {
      lineId: string;
      status: "ignored" | "unmatched";
    }) => api.updateStatementLineStatus(lineId, status),
    onSuccess: async () => {
      await client.invalidateQueries({
        queryKey: ["tenant", companyId, "bank-statements"],
      });
      if (suggestionsOpen) {
        await client.invalidateQueries({
          queryKey: [
            "tenant",
            companyId,
            "reconciliations",
            "suggestions",
            rec.id,
          ],
        });
      }
    },
    meta: { inlineError: true },
  });

  const createTxnMutation = useMutation({
    mutationFn: async (postNow: boolean) => {
      if (!createLine) throw new Error("No statement line selected.");
      const res = await api.createTransactionFromStatementLine(createLine.id, {
        counter_account_id: counterAccountId || undefined,
        description: createDesc.trim() || undefined,
      });
      if (postNow) {
        await api.postBankTransaction(res.transaction.id);
      }
      return postNow;
    },
    onSuccess: async (postNow) => {
      setCreateLine(null);
      toast.success(
        postNow
          ? "Transaction created and posted."
          : "Draft transaction created.",
      );
      await refreshJournal(client, companyId);
    },
    meta: { inlineError: true },
  });

  const completeMutation = useMutation({
    mutationFn: () => api.completeReconciliation(rec.id),
    onSuccess: async (updated) => {
      client.setQueryData(reconciliationKey(companyId, rec.id), updated);
      await refreshJournal(client, companyId);
      toast.success(
        `Reconciliation ${updated.reconciliation_number ?? ""} completed.`,
      );
    },
    meta: { inlineError: true },
  });

  const deleteMutation = useMutation({
    mutationFn: () => api.deleteReconciliation(rec.id),
    onSuccess: async () => {
      toast.success("Draft reconciliation deleted.");
      await refreshJournal(
        client,
        companyId,
        reconciliationKey(companyId, rec.id),
      );
      router.push(bankAccountReconciliationsPath(account.id));
    },
    meta: { inlineError: true },
  });

  const visibleCandidates = useMemo(() => {
    const q = search.trim().toLowerCase();
    const filtered = rec.candidates.filter((c) => {
      if (!q) return true;
      return (
        c.description.toLowerCase().includes(q) ||
        c.number.toLowerCase().includes(q) ||
        c.date.includes(q) ||
        c.signed_amount.includes(q)
      );
    });
    return [...filtered].sort((a, b) => {
      const mul = sortDir === "asc" ? 1 : -1;
      if (sortBy === "amount") {
        return (Number(a.signed_amount) - Number(b.signed_amount)) * mul;
      }
      if (sortBy === "number") {
        return a.number.localeCompare(b.number) * mul;
      }
      return (
        (a.date.localeCompare(b.date) || a.number.localeCompare(b.number)) * mul
      );
    });
  }, [rec.candidates, search, sortBy, sortDir]);

  const isZero = rec.difference === "0.00";
  const suggestions = suggestionsQuery.data?.items ?? [];
  const highSuggestions = suggestions.filter((s) => s.score === "high");
  const selectedSuggestions = suggestions.filter((s) =>
    selectedSuggestionIds.includes(s.statement_line.id),
  );

  function openCreateTxn(line: BankStatementLine) {
    createTxnMutation.reset();
    setCreateLine(line);
    setCreateDesc(line.description);
    setCounterAccountId(
      suggestLineCounterAccount(account, line.description) ?? "",
    );
  }

  return (
    <div className="space-y-5">
      <PageHeading
        title={`Reconciliation · ${account.name}`}
        description={`Statement ending ${formatDate(rec.statement_date)} · Draft workspace (ticks save automatically).`}
        aside={
          <div className="flex flex-wrap gap-2">
            <Button
              size="sm"
              variant="outline"
              onClick={() => {
                setEditDate(rec.statement_date);
                setEditEndBal(rec.statement_ending_balance);
                setEditOpen(true);
              }}
            >
              Edit statement
            </Button>
            <Button
              size="sm"
              variant="outline"
              onClick={() => setDeleteOpen(true)}
            >
              <Trash2 aria-hidden="true" />
              Delete draft
            </Button>
            <Button asChild size="sm" variant="outline">
              <Link href={bankAccountReconciliationsPath(account.id)}>
                <ArrowLeft aria-hidden="true" />
                Back
              </Link>
            </Button>
          </div>
        }
      />

      <Panel className="space-y-4">
        <dl className="grid gap-3 sm:grid-cols-2 lg:grid-cols-5">
          <div className="rounded-lg border border-border bg-canvas px-4 py-3">
            <dt className="text-xs text-muted-foreground">Statement date</dt>
            <dd className="mt-1 text-lg font-semibold">
              {formatDate(rec.statement_date)}
            </dd>
          </div>
          <div className="rounded-lg border border-border bg-canvas px-4 py-3">
            <dt className="text-xs text-muted-foreground">Beginning balance</dt>
            <dd className="mt-1 text-lg font-semibold tabular-nums">
              {rec.beginning_balance}
            </dd>
          </div>
          <div className="rounded-lg border border-border bg-canvas px-4 py-3">
            <dt className="text-xs text-muted-foreground">Cleared balance</dt>
            <dd className="mt-1 text-lg font-semibold tabular-nums">
              {rec.cleared_balance}
            </dd>
          </div>
          <div className="rounded-lg border border-border bg-canvas px-4 py-3">
            <dt className="text-xs text-muted-foreground">Ending balance</dt>
            <dd className="mt-1 text-lg font-semibold tabular-nums">
              {rec.statement_ending_balance}
            </dd>
          </div>
          <div
            className={cn(
              "rounded-lg border px-4 py-3",
              isZero
                ? "border-accent bg-accent/50 text-accent-foreground"
                : "border-warning bg-warning/30 text-warning-foreground",
            )}
          >
            <dt className="text-xs font-medium">Difference</dt>
            <dd
              data-testid="rec-difference"
              className="mt-1 text-xl font-bold tabular-nums"
            >
              {rec.difference}
            </dd>
          </div>
        </dl>

        <div className="flex flex-wrap items-center gap-2">
          <Button
            type="button"
            size="sm"
            variant="outline"
            onClick={() => {
              setSuggestionsOpen(true);
              void suggestionsQuery.refetch();
            }}
          >
            <Sparkles aria-hidden="true" />
            Suggest matches
          </Button>
          <Button
            type="button"
            size="sm"
            variant="outline"
            disabled={
              !selectedStmtLineId ||
              selectedMatchKeys.length === 0 ||
              manualMatchMutation.isPending
            }
            onClick={() => manualMatchMutation.mutate()}
          >
            Match selected
          </Button>
          <Button
            type="button"
            size="sm"
            variant="outline"
            disabled={
              tickMutation.isPending || visibleCandidates.every((c) => c.ticked)
            }
            onClick={() => {
              const unticked = visibleCandidates
                .filter((c) => !c.ticked)
                .map((c) => ({ type: c.type, id: c.id }));
              if (unticked.length > 0) {
                tickMutation.mutate({ tick: unticked, untick: [] });
              }
            }}
          >
            Tick all visible
          </Button>
          <Button
            type="button"
            size="sm"
            disabled={!isZero || completeMutation.isPending}
            onClick={() => completeMutation.mutate()}
          >
            <CheckCircle2 aria-hidden="true" />
            Complete
          </Button>
          <span className="ml-auto text-xs text-muted-foreground">
            {tickMutation.isPending
              ? "Saving…"
              : `${rec.ticked_count} ticked · ${rec.unticked_count} unticked`}
          </span>
        </div>

        <ErrorNotice
          error={
            tickMutation.error ??
            manualMatchMutation.error ??
            acceptSuggestionsMutation.error ??
            completeMutation.error ??
            lineStatusMutation.error
          }
        />
      </Panel>

      {suggestionsOpen && (
        <Panel className="space-y-4">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <h2 className="text-base font-semibold">Suggested matches</h2>
            <div className="flex flex-wrap gap-2">
              <Button
                type="button"
                size="sm"
                variant="outline"
                disabled={
                  selectedSuggestions.length === 0 ||
                  acceptSuggestionsMutation.isPending
                }
                onClick={() =>
                  acceptSuggestionsMutation.mutate(selectedSuggestions)
                }
              >
                Accept selected ({selectedSuggestions.length})
              </Button>
              <Button
                type="button"
                size="sm"
                disabled={
                  highSuggestions.length === 0 ||
                  acceptSuggestionsMutation.isPending
                }
                onClick={() =>
                  acceptSuggestionsMutation.mutate(highSuggestions)
                }
              >
                Accept all high ({highSuggestions.length})
              </Button>
              <Button
                type="button"
                size="sm"
                variant="ghost"
                onClick={() => setSuggestionsOpen(false)}
              >
                Close
              </Button>
            </div>
          </div>

          {suggestionsQuery.isPending ? (
            <Loading />
          ) : suggestionsQuery.isError ? (
            <ErrorState
              error={suggestionsQuery.error}
              retry={() => void suggestionsQuery.refetch()}
            />
          ) : suggestions.length === 0 ? (
            <p className="text-sm text-muted-foreground">
              No automatic match suggestions found for unmatched lines.
            </p>
          ) : (
            <Table
              columns={[
                "",
                "Confidence",
                "Statement line",
                "Ledger / opening item",
                { label: "Amount", align: "right" },
              ]}
            >
              {suggestions.map((s) => {
                const checked = selectedSuggestionIds.includes(
                  s.statement_line.id,
                );
                return (
                  <tr key={s.statement_line.id}>
                    <td className="w-10">
                      <input
                        type="checkbox"
                        aria-label={`Select suggestion for ${s.statement_line.description}`}
                        checked={checked}
                        onChange={(e) =>
                          setSelectedSuggestionIds((prev) =>
                            e.target.checked
                              ? [...prev, s.statement_line.id]
                              : prev.filter((x) => x !== s.statement_line.id),
                          )
                        }
                      />
                    </td>
                    <td>
                      <span
                        className={cn(
                          "inline-flex rounded-full px-2.5 py-1 text-xs leading-none font-semibold capitalize",
                          s.score === "high"
                            ? "bg-accent text-accent-foreground"
                            : s.score === "medium"
                              ? "bg-warning text-warning-foreground"
                              : "bg-muted text-muted-foreground",
                        )}
                      >
                        {s.score}
                      </span>
                    </td>
                    <td>
                      <div className="font-medium">
                        {s.statement_line.description}
                      </div>
                      <div className="text-xs text-muted-foreground">
                        {formatDate(s.statement_line.txn_date)}
                        {s.statement_line.reference
                          ? ` · ${s.statement_line.reference}`
                          : ""}
                      </div>
                    </td>
                    <td>
                      <div className="font-medium">{s.item.description}</div>
                      <div className="text-xs text-muted-foreground">
                        {formatDate(s.item.date)} · {s.item.number || "—"} (
                        {s.date_diff_days}d apart)
                      </div>
                    </td>
                    <td className="text-right tabular-nums">
                      {s.statement_line.amount}
                    </td>
                  </tr>
                );
              })}
            </Table>
          )}
        </Panel>
      )}

      <div className="grid gap-5 lg:grid-cols-2">
        <section className="overflow-hidden rounded-xl border border-border bg-card shadow-xs">
          <div className="border-b border-border px-4 py-3">
            <h2 className="text-base font-semibold">Statement lines</h2>
            <p className="text-xs text-muted-foreground">
              Pick one unmatched line to manually match or create a transaction.
            </p>
          </div>
          {statementsQuery.isPending ? (
            <div className="p-6">
              <Loading />
            </div>
          ) : statementsQuery.isError ? (
            <div className="p-4">
              <ErrorState
                error={statementsQuery.error}
                retry={() => void statementsQuery.refetch()}
              />
            </div>
          ) : statementsQuery.data.length === 0 ? (
            <p className="p-6 text-center text-sm text-muted-foreground">
              No imported statement lines in this date range.
            </p>
          ) : (
            <Table
              columns={[
                "",
                "Date",
                "Description",
                { label: "Amount", align: "right" },
                "Status",
                "Actions",
              ]}
            >
              {statementsQuery.data.map((line) => (
                <tr
                  key={line.id}
                  className={cn(
                    selectedStmtLineId === line.id && "bg-accent/30",
                  )}
                >
                  <td className="w-8">
                    {line.status === "unmatched" && (
                      <input
                        type="radio"
                        name="manual-stmt-line"
                        aria-label={`Select statement line ${line.description}`}
                        checked={selectedStmtLineId === line.id}
                        onChange={() => setSelectedStmtLineId(line.id)}
                      />
                    )}
                  </td>
                  <td className="whitespace-nowrap">
                    {formatDate(line.txn_date)}
                  </td>
                  <td>
                    <div className="font-medium">{line.description}</div>
                    {line.reference && (
                      <div className="text-xs text-muted-foreground">
                        {line.reference}
                      </div>
                    )}
                  </td>
                  <td className="text-right tabular-nums whitespace-nowrap">
                    {line.amount}
                  </td>
                  <td>
                    <span
                      className={cn(
                        "inline-flex rounded-full px-2 py-0.5 text-xs font-semibold capitalize",
                        line.status === "matched"
                          ? "bg-accent text-accent-foreground"
                          : line.status === "ignored"
                            ? "bg-warning text-warning-foreground"
                            : "bg-muted text-muted-foreground",
                      )}
                    >
                      {line.status}
                    </span>
                  </td>
                  <td>
                    {line.status !== "matched" && (
                      <div className="flex flex-wrap gap-1.5">
                        {line.status === "unmatched" && (
                          <Button
                            size="sm"
                            variant="outline"
                            onClick={() => openCreateTxn(line)}
                          >
                            Create transaction
                          </Button>
                        )}
                        <Button
                          size="sm"
                          variant="ghost"
                          disabled={lineStatusMutation.isPending}
                          onClick={() =>
                            lineStatusMutation.mutate({
                              lineId: line.id,
                              status:
                                line.status === "ignored"
                                  ? "unmatched"
                                  : "ignored",
                            })
                          }
                        >
                          {line.status === "ignored" ? "Unignore" : "Ignore"}
                        </Button>
                      </div>
                    )}
                  </td>
                </tr>
              ))}
            </Table>
          )}
        </section>

        <section className="overflow-hidden rounded-xl border border-border bg-card shadow-xs">
          <div className="space-y-3 border-b border-border px-4 py-3">
            <div>
              <h2 className="text-base font-semibold">
                Ledger &amp; opening items
              </h2>
              <p className="text-xs text-muted-foreground">
                Use Space or click checkboxes to clear items (saves
                automatically).
              </p>
            </div>
            <div className="flex flex-wrap gap-2">
              <Input
                aria-label="Search ledger items"
                placeholder="Search number, description, amount…"
                value={search}
                onChange={(e) => setSearch(e.target.value)}
                className="flex-1 min-w-40"
              />
              <Select
                aria-label="Sort ledger items"
                value={`${sortBy}:${sortDir}`}
                onChange={(e) => {
                  const [col, dir] = e.target.value.split(":") as [
                    "date" | "number" | "amount",
                    "asc" | "desc",
                  ];
                  setSortBy(col);
                  setSortDir(dir);
                }}
                className="w-40"
              >
                <option value="date:asc">Date (oldest)</option>
                <option value="date:desc">Date (newest)</option>
                <option value="number:asc">Number (A–Z)</option>
                <option value="amount:asc">Amount (low–high)</option>
                <option value="amount:desc">Amount (high–low)</option>
              </Select>
            </div>
          </div>
          {visibleCandidates.length === 0 ? (
            <p className="p-6 text-center text-sm text-muted-foreground">
              No ledger or opening items match your search.
            </p>
          ) : (
            <Table
              columns={[
                "Clear",
                "Date",
                "Item",
                { label: "Amount", align: "right" },
                ...(selectedStmtLineId ? ["Match"] : []),
              ]}
            >
              {visibleCandidates.map((cand) => {
                const key = candidateKey(cand);
                const isChecked = pendingTicks[key] ?? cand.ticked;
                return (
                  <tr key={key} className={cn(isChecked && "bg-accent/25")}>
                    <td className="w-12">
                      <input
                        type="checkbox"
                        aria-label={`Clear ${cand.number || cand.description}`}
                        checked={isChecked}
                        disabled={tickMutation.isPending}
                        onChange={(e) => {
                          const next = e.target.checked;
                          setPendingTicks((prev) => ({ ...prev, [key]: next }));
                          tickMutation.mutate({
                            tick: next
                              ? [{ type: cand.type, id: cand.id }]
                              : [],
                            untick: next
                              ? []
                              : [{ type: cand.type, id: cand.id }],
                          });
                        }}
                        className="size-4 accent-primary focus-visible:ring-2 focus-visible:ring-ring"
                      />
                    </td>
                    <td className="whitespace-nowrap">
                      {formatDate(cand.date)}
                    </td>
                    <td>
                      <div className="font-medium">{cand.description}</div>
                      <div className="text-xs text-muted-foreground">
                        {cand.number || "Opening"} ·{" "}
                        {cand.source.replace(/_/g, " ")}
                      </div>
                    </td>
                    <td className="text-right tabular-nums whitespace-nowrap">
                      {cand.signed_amount}
                    </td>
                    {selectedStmtLineId && (
                      <td className="w-12">
                        {!cand.ticked && (
                          <input
                            type="checkbox"
                            aria-label={`Include ${cand.number || cand.description} in manual match`}
                            checked={selectedMatchKeys.includes(key)}
                            onChange={(e) =>
                              setSelectedMatchKeys((prev) =>
                                e.target.checked
                                  ? [...prev, key]
                                  : prev.filter((x) => x !== key),
                              )
                            }
                            className="size-4 accent-primary"
                          />
                        )}
                      </td>
                    )}
                  </tr>
                );
              })}
            </Table>
          )}
        </section>
      </div>

      {editOpen && (
        <Modal
          title="Edit statement details"
          close={() => setEditOpen(false)}
          busy={updateHeaderMutation.isPending}
        >
          <form
            className="space-y-4"
            onSubmit={(e) => {
              e.preventDefault();
              updateHeaderMutation.mutate();
            }}
          >
            <Field id="edit-rec-date" label="Statement date">
              <Input
                id="edit-rec-date"
                type="date"
                value={editDate}
                onChange={(e) => setEditDate(e.target.value)}
                required
              />
            </Field>
            <Field id="edit-rec-end" label="Ending balance">
              <Input
                id="edit-rec-end"
                value={editEndBal}
                onChange={(e) => setEditEndBal(e.target.value)}
                required
              />
            </Field>
            <ErrorNotice error={updateHeaderMutation.error} />
            <div className="flex justify-end gap-2">
              <Button
                type="button"
                variant="outline"
                onClick={() => setEditOpen(false)}
              >
                Cancel
              </Button>
              <Button type="submit" disabled={updateHeaderMutation.isPending}>
                Save changes
              </Button>
            </div>
          </form>
        </Modal>
      )}

      {deleteOpen && (
        <Confirm
          title="Delete draft reconciliation"
          description="Delete this draft reconciliation and release any linked statement lines?"
          close={() => setDeleteOpen(false)}
          confirm={() => deleteMutation.mutate()}
          error={deleteMutation.error}
          busy={deleteMutation.isPending}
        />
      )}

      {createLine && (
        <Modal
          title="Create transaction from statement line"
          close={() => setCreateLine(null)}
          busy={createTxnMutation.isPending}
        >
          <form
            className="space-y-4"
            onSubmit={(e) => {
              e.preventDefault();
              createTxnMutation.mutate(true);
            }}
          >
            <dl className="grid grid-cols-2 gap-3 rounded-lg border border-border bg-canvas p-3 text-sm">
              <div>
                <dt className="text-xs text-muted-foreground">Date</dt>
                <dd className="font-semibold">
                  {formatDate(createLine.txn_date)}
                </dd>
              </div>
              <div>
                <dt className="text-xs text-muted-foreground">Amount</dt>
                <dd className="font-semibold tabular-nums">
                  {createLine.amount}
                </dd>
              </div>
            </dl>
            <Field id="stl-desc" label="Description">
              <Input
                id="stl-desc"
                value={createDesc}
                onChange={(e) => setCreateDesc(e.target.value)}
              />
            </Field>
            <Field id="stl-counter" label="Counter account">
              <Select
                id="stl-counter"
                value={counterAccountId}
                onChange={(e) => setCounterAccountId(e.target.value)}
              >
                <option value="">Select counter account</option>
                {counterOptions.map((a) => (
                  <option key={a.id} value={a.id}>
                    {accountLabel(a)}
                  </option>
                ))}
              </Select>
            </Field>
            <ErrorNotice error={createTxnMutation.error} />
            <div className="flex flex-wrap justify-end gap-2">
              <Button
                type="button"
                variant="outline"
                disabled={createTxnMutation.isPending}
                onClick={() => setCreateLine(null)}
              >
                Cancel
              </Button>
              <Button
                type="button"
                variant="outline"
                disabled={createTxnMutation.isPending || !counterAccountId}
                onClick={() => createTxnMutation.mutate(false)}
              >
                Save draft
              </Button>
              <Button
                type="submit"
                disabled={createTxnMutation.isPending || !counterAccountId}
              >
                Create and post
              </Button>
            </div>
          </form>
        </Modal>
      )}
    </div>
  );
}

function ReconciliationReportView({
  companyId,
  rec,
  account,
  isAdmin,
}: {
  companyId: string;
  rec: ReconciliationDetail;
  account: BankAccount;
  isAdmin: boolean;
}) {
  const client = useQueryClient();
  const [undoOpen, setUndoOpen] = useState(false);
  const [undoReason, setUndoReason] = useState("");

  const reportQuery = useQuery({
    queryKey: ["tenant", companyId, "reports", "reconciliation", rec.id],
    queryFn: ({ signal }) => api.reconciliationReport(rec.id, signal),
  });
  const listQuery = useQuery({
    queryKey: ["tenant", companyId, "reconciliations", "all", account.id],
    queryFn: ({ signal }) => api.bankAccountReconciliations(account.id, signal),
  });

  const latestCompletedId = useMemo(() => {
    const completed = (listQuery.data ?? []).filter(
      (r) => r.status === "completed",
    );
    completed.sort(
      (a, b) =>
        b.statement_date.localeCompare(a.statement_date) ||
        (b.number_seq ?? 0) - (a.number_seq ?? 0),
    );
    return completed[0]?.id ?? null;
  }, [listQuery.data]);

  const downloadPdf = useMutation({
    mutationFn: () => api.reconciliationPdf(rec.id),
    onSuccess: (blob) =>
      downloadFile(
        blob,
        `${rec.reconciliation_number ?? `reconciliation-${rec.id.slice(0, 8)}`}.pdf`,
      ),
    meta: { inlineError: true },
  });

  const undoMutation = useMutation({
    mutationFn: () => api.undoReconciliation(rec.id, undoReason.trim()),
    onSuccess: async (updated) => {
      setUndoOpen(false);
      setUndoReason("");
      client.setQueryData(reconciliationKey(companyId, rec.id), updated);
      await refreshJournal(client, companyId);
      toast.success("Reconciliation undone.");
    },
    meta: { inlineError: true },
  });

  const canUndo =
    isAdmin && rec.status === "completed" && latestCompletedId === rec.id;

  return (
    <div className="space-y-6">
      <PageHeading
        title={rec.reconciliation_number ?? "Reconciliation"}
        description={`${account.name} · Statement date ${formatDate(rec.statement_date)}`}
        aside={
          <div className="flex flex-wrap items-center gap-2">
            <RecStatusBadge status={rec.status} />
            <Button
              size="sm"
              variant="outline"
              disabled={downloadPdf.isPending}
              onClick={() => downloadPdf.mutate()}
            >
              <Download aria-hidden="true" />
              Download PDF
            </Button>
            {canUndo && (
              <Button
                size="sm"
                variant="outline"
                onClick={() => {
                  undoMutation.reset();
                  setUndoOpen(true);
                }}
              >
                Undo
              </Button>
            )}
            <Button asChild size="sm" variant="outline">
              <Link href={bankAccountReconciliationsPath(account.id)}>
                <ArrowLeft aria-hidden="true" />
                Back
              </Link>
            </Button>
          </div>
        }
      />

      {rec.status === "undone" && rec.undo_reason && (
        <p className="rounded-md bg-warning px-4 py-3 text-sm text-warning-foreground">
          Undone reason: {rec.undo_reason}
        </p>
      )}

      <ErrorNotice error={downloadPdf.error} />

      {reportQuery.isPending ? (
        <Loading />
      ) : reportQuery.isError ? (
        <ErrorState
          error={reportQuery.error}
          retry={() => void reportQuery.refetch()}
        />
      ) : (
        <div className="space-y-5">
          <Panel>
            <dl className="grid gap-3 sm:grid-cols-2 lg:grid-cols-4">
              <div className="rounded-lg border border-border bg-canvas px-4 py-3">
                <dt className="text-xs text-muted-foreground">
                  Beginning balance
                </dt>
                <dd className="mt-1 text-lg font-semibold tabular-nums">
                  {reportQuery.data.beginning_balance}
                </dd>
              </div>
              <div className="rounded-lg border border-border bg-canvas px-4 py-3">
                <dt className="text-xs text-muted-foreground">
                  Cleared deposits ({reportQuery.data.cleared_deposits_count})
                </dt>
                <dd className="mt-1 text-lg font-semibold tabular-nums">
                  {reportQuery.data.cleared_deposits_total}
                </dd>
              </div>
              <div className="rounded-lg border border-border bg-canvas px-4 py-3">
                <dt className="text-xs text-muted-foreground">
                  Cleared payments ({reportQuery.data.cleared_payments_count})
                </dt>
                <dd className="mt-1 text-lg font-semibold tabular-nums">
                  {reportQuery.data.cleared_payments_total}
                </dd>
              </div>
              <div className="rounded-lg border border-border bg-canvas px-4 py-3">
                <dt className="text-xs text-muted-foreground">
                  Statement ending balance
                </dt>
                <dd className="mt-1 text-lg font-semibold tabular-nums">
                  {reportQuery.data.statement_ending_balance}
                </dd>
              </div>
              <div className="rounded-lg border border-border bg-canvas px-4 py-3">
                <dt className="text-xs text-muted-foreground">
                  Outstanding total
                </dt>
                <dd className="mt-1 text-lg font-semibold tabular-nums">
                  {reportQuery.data.outstanding_total}
                </dd>
              </div>
              <div className="rounded-lg border border-border bg-canvas px-4 py-3">
                <dt className="text-xs text-muted-foreground">
                  Adjusted ledger balance
                </dt>
                <dd className="mt-1 text-lg font-semibold tabular-nums">
                  {reportQuery.data.adjusted_ledger_balance}
                </dd>
              </div>
              <div className="rounded-lg border border-border bg-canvas px-4 py-3">
                <dt className="text-xs text-muted-foreground">
                  Ledger balance
                </dt>
                <dd className="mt-1 text-lg font-semibold tabular-nums">
                  {reportQuery.data.ledger_balance}
                </dd>
              </div>
              <div
                className={cn(
                  "rounded-lg border px-4 py-3",
                  reportQuery.data.proof_difference === "0.00"
                    ? "border-accent bg-accent/50 text-accent-foreground"
                    : "border-warning bg-warning/30 text-warning-foreground",
                )}
              >
                <dt className="text-xs font-medium">Proof difference</dt>
                <dd
                  data-testid="rec-proof-difference"
                  className="mt-1 text-lg font-bold tabular-nums"
                >
                  {reportQuery.data.proof_difference}
                </dd>
              </div>
            </dl>
          </Panel>

          <section className="overflow-hidden rounded-xl border border-border bg-card shadow-xs">
            <h2 className="px-5 py-4 text-base font-semibold">
              Outstanding items at statement date
            </h2>
            {reportQuery.data.outstanding_deposits.length === 0 &&
            reportQuery.data.outstanding_payments.length === 0 ? (
              <p className="border-t border-border p-6 text-center text-sm text-muted-foreground">
                No outstanding items as of {reportQuery.data.statement_date}.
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
                {[
                  ...reportQuery.data.outstanding_deposits,
                  ...reportQuery.data.outstanding_payments,
                ].map((it) => (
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

      {undoOpen && (
        <Modal
          title="Undo reconciliation"
          close={() => setUndoOpen(false)}
          busy={undoMutation.isPending}
        >
          <form
            className="space-y-4"
            onSubmit={(e) => {
              e.preventDefault();
              undoMutation.mutate();
            }}
          >
            <p className="text-sm text-muted-foreground">
              Undo this completed reconciliation so linked transactions and
              statement lines become available again.
            </p>
            <Field id="undo-rec-reason" label="Reason">
              <Textarea
                id="undo-rec-reason"
                value={undoReason}
                onChange={(e) => setUndoReason(e.target.value)}
                required
              />
            </Field>
            <ErrorNotice error={undoMutation.error} />
            <div className="flex justify-end gap-2">
              <Button
                type="button"
                variant="outline"
                onClick={() => setUndoOpen(false)}
              >
                Cancel
              </Button>
              <Button
                type="submit"
                disabled={undoMutation.isPending || !undoReason.trim()}
              >
                Undo reconciliation
              </Button>
            </div>
          </form>
        </Modal>
      )}
    </div>
  );
}
