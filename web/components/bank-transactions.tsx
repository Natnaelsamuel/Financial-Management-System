"use client";

import Link from "next/link";
import { useRouter } from "next/navigation";
import { useId, useMemo, useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { ArrowLeft, Download, Plus } from "lucide-react";
import { toast } from "sonner";
import {
  AccountingBadge,
  accountLabel,
  accountingLink,
  bankTransactionKey,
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
import { parseAmount, formatCents } from "@/lib/accounting";
import {
  api,
  ApiError,
  type BankAccount,
  type BankTransaction,
  type BankTransactionKind,
  type BankTransactionStatus,
  type BankTxnFilters,
} from "@/lib/api";
import { formatDate } from "@/lib/dates";
import { text } from "@/lib/i18n";
import {
  bankTransactionPath,
  journalBatchPath,
  journalEntryPath,
  reconciliationPath,
  routes,
} from "@/lib/routes";
import { cn, downloadFile } from "@/lib/utils";

const kindTabs: { key: BankTransactionKind; label: string }[] = [
  { key: "deposit", label: "Deposit" },
  { key: "withdrawal", label: "Withdrawal" },
  { key: "transfer", label: "Transfer" },
];

export function BankTransactionsList() {
  const { company } = useWorkspace();
  return company ? (
    <BankTransactionsListBody key={company.id} companyId={company.id} />
  ) : null;
}

function BankTransactionsListBody({ companyId }: { companyId: string }) {
  const [page, setPage] = useState(1);
  const [filters, setFilters] = useState<BankTxnFilters>({});
  const bankQuery = useQuery({
    queryKey: ["tenant", companyId, "bank-accounts", "all"],
    queryFn: ({ signal }) => api.allBankAccounts(signal),
  });
  const chartQuery = useChartAccounts(companyId);
  const query = useQuery({
    queryKey: ["tenant", companyId, "bank-transactions", "list", page, filters],
    queryFn: ({ signal }) => api.bankTransactions(page, signal, filters),
  });

  const bankMap = useMemo(
    () => new Map((bankQuery.data ?? []).map((b) => [b.id, b.name])),
    [bankQuery.data],
  );
  const glMap = useMemo(
    () => new Map((chartQuery.data ?? []).map((a) => [a.id, a])),
    [chartQuery.data],
  );

  return (
    <>
      <PageHeading
        title="Bank transactions"
        description="Record deposits, withdrawals, and transfers across bank and cash accounts."
        aside={
          <Button asChild>
            <Link href={routes.newBankTransaction}>
              <Plus aria-hidden="true" />
              New transaction
            </Link>
          </Button>
        }
      />
      <Panel className="mb-5">
        <form
          className="space-y-4"
          onSubmit={(e) => {
            e.preventDefault();
            const fd = new FormData(e.currentTarget);
            setPage(1);
            setFilters({
              kind: String(fd.get("kind") ?? "") as "" | BankTransactionKind,
              status: String(fd.get("status") ?? "") as
                "" | BankTransactionStatus,
              bank_account_id: String(fd.get("bank_account_id") ?? ""),
              from: String(fd.get("from") ?? ""),
              to: String(fd.get("to") ?? ""),
              q: String(fd.get("q") ?? "").trim(),
            });
          }}
          onReset={() => {
            setPage(1);
            setFilters({});
          }}
        >
          <div className="grid gap-3 sm:grid-cols-2 xl:grid-cols-6">
            <Field id="bt-filter-kind" label="Kind">
              <Select id="bt-filter-kind" name="kind" defaultValue="">
                <option value="">All kinds</option>
                <option value="deposit">Deposit</option>
                <option value="withdrawal">Withdrawal</option>
                <option value="transfer">Transfer</option>
              </Select>
            </Field>
            <Field id="bt-filter-status" label="Status">
              <Select id="bt-filter-status" name="status" defaultValue="">
                <option value="">All statuses</option>
                <option value="draft">Draft</option>
                <option value="posted">Posted</option>
                <option value="void">Void</option>
              </Select>
            </Field>
            <Field id="bt-filter-acct" label="Account">
              <Select
                id="bt-filter-acct"
                name="bank_account_id"
                defaultValue=""
              >
                <option value="">All accounts</option>
                {(bankQuery.data ?? []).map((b) => (
                  <option key={b.id} value={b.id}>
                    {b.name}
                  </option>
                ))}
              </Select>
            </Field>
            <Field id="bt-filter-from" label="From date">
              <Input id="bt-filter-from" name="from" type="date" />
            </Field>
            <Field id="bt-filter-to" label="Through date">
              <Input id="bt-filter-to" name="to" type="date" />
            </Field>
            <Field id="bt-filter-q" label="Search">
              <Input
                id="bt-filter-q"
                name="q"
                placeholder="Number, ref, description"
              />
            </Field>
          </div>
          <div className="flex flex-wrap gap-2">
            <Button type="submit" size="sm">
              {text.features.applyFilters}
            </Button>
            <Button type="reset" size="sm" variant="outline">
              {text.features.clearFilters}
            </Button>
          </div>
        </form>
      </Panel>
      {query.isPending ? (
        <Loading />
      ) : query.isError ? (
        <ErrorState error={query.error} retry={() => void query.refetch()} />
      ) : (
        <div className="overflow-hidden rounded-xl border border-border bg-card shadow-xs">
          {query.data.items.length === 0 ? (
            <p className="p-8 text-center text-sm text-muted-foreground">
              No bank transactions found.
            </p>
          ) : (
            <Table
              columns={[
                "Number",
                "Kind",
                "Date",
                "Account",
                "Description",
                { label: "Amount", align: "right" },
                "Status",
              ]}
            >
              {query.data.items.map((txn) => {
                const src = bankMap.get(txn.bank_account_id) ?? "—";
                const dst = txn.to_bank_account_id
                  ? (bankMap.get(txn.to_bank_account_id) ?? "—")
                  : null;
                const counter = txn.counter_account_id
                  ? glMap.get(txn.counter_account_id)
                  : undefined;
                const accountText =
                  txn.kind === "transfer" && dst ? `${src} → ${dst}` : src;
                return (
                  <tr key={txn.id} className="hover:bg-muted/40">
                    <td className="whitespace-nowrap">
                      <Link
                        href={bankTransactionPath(txn.id)}
                        className={accountingLink}
                      >
                        {txn.number ?? "Draft"}
                      </Link>
                    </td>
                    <td className="capitalize">{txn.kind}</td>
                    <td className="whitespace-nowrap">
                      {formatDate(txn.txn_date)}
                    </td>
                    <td>{accountText}</td>
                    <td className="min-w-44 text-muted-foreground">
                      {txn.description ||
                        (counter ? accountLabel(counter) : txn.reference) ||
                        text.none}
                    </td>
                    <td className="text-right tabular-nums">{txn.amount}</td>
                    <td>
                      <AccountingBadge status={txn.status} />
                    </td>
                  </tr>
                );
              })}
            </Table>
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

export function NewBankTransaction() {
  const { company } = useWorkspace();
  if (!company) return null;
  return (
    <BankTransactionEditor
      key={company.id}
      companyId={company.id}
      postingMode={company.posting_mode}
    />
  );
}

export function EditBankTransaction({ id }: { id: string }) {
  const { company } = useWorkspace();
  if (!company) return null;
  return (
    <EditBankTransactionLoader
      key={`${company.id}-${id}`}
      companyId={company.id}
      postingMode={company.posting_mode}
      id={id}
    />
  );
}

function EditBankTransactionLoader({
  companyId,
  postingMode,
  id,
}: {
  companyId: string;
  postingMode: "realtime" | "batch";
  id: string;
}) {
  const query = useQuery({
    queryKey: bankTransactionKey(companyId, id),
    queryFn: ({ signal }) => api.bankTransaction(id, signal),
  });
  if (query.isPending) return <Loading />;
  if (query.isError)
    return (
      <ErrorState error={query.error} retry={() => void query.refetch()} />
    );
  if (query.data.status !== "draft") {
    return (
      <Panel>
        <p className="text-sm text-muted-foreground">
          Only draft bank transactions can be edited.
        </p>
        <Button asChild size="sm" variant="outline" className="mt-4">
          <Link href={bankTransactionPath(id)}>Back to transaction</Link>
        </Button>
      </Panel>
    );
  }
  return (
    <BankTransactionEditor
      companyId={companyId}
      postingMode={postingMode}
      existing={query.data}
    />
  );
}

function BankTransactionEditor({
  companyId,
  postingMode,
  existing,
}: {
  companyId: string;
  postingMode: "realtime" | "batch";
  existing?: BankTransaction;
}) {
  const router = useRouter();
  const client = useQueryClient();
  const formId = useId();
  const today = new Date().toISOString().slice(0, 10);

  const [kind, setKind] = useState<BankTransactionKind>(
    existing?.kind ?? "deposit",
  );
  const [bankAccountId, setBankAccountId] = useState(
    existing?.bank_account_id ?? "",
  );
  const [counterAccountId, setCounterAccountId] = useState(
    existing?.counter_account_id ?? "",
  );
  const [toBankAccountId, setToBankAccountId] = useState(
    existing?.to_bank_account_id ?? "",
  );
  const [txnDate, setTxnDate] = useState(existing?.txn_date ?? today);
  const [amount, setAmount] = useState(existing?.amount ?? "");
  const [reference, setReference] = useState(existing?.reference ?? "");
  const [description, setDescription] = useState(existing?.description ?? "");
  const [batchId, setBatchId] = useState(existing?.batch_id ?? "");
  const [savedDraft, setSavedDraft] = useState<{
    id: string;
    version: number;
  } | null>(null);
  const [localError, setLocalError] = useState<string | null>(null);

  const bankQuery = useQuery({
    queryKey: ["tenant", companyId, "bank-accounts", "all"],
    queryFn: ({ signal }) => api.allBankAccounts(signal),
  });
  const chartQuery = useChartAccounts(companyId);
  const mappingsQuery = useQuery({
    queryKey: ["tenant", companyId, "account-mappings"],
    queryFn: ({ signal }) => api.accountMappings(signal),
  });
  const batchesQuery = useQuery({
    queryKey: ["tenant", companyId, "journal-batches", "open"],
    queryFn: ({ signal }) => api.openJournalBatches(signal),
    enabled: postingMode === "batch" && !existing,
  });

  const glMap = useMemo(
    () => new Map((chartQuery.data ?? []).map((a) => [a.id, a])),
    [chartQuery.data],
  );
  const controlIds = useMemo(() => {
    const set = new Set<string>();
    for (const m of mappingsQuery.data?.items ?? []) {
      if (m.key === "accounts_receivable" || m.key === "accounts_payable") {
        set.add(m.account_id);
      }
    }
    return set;
  }, [mappingsQuery.data]);
  const linkedGlIds = useMemo(
    () => new Set((bankQuery.data ?? []).map((b) => b.account_id)),
    [bankQuery.data],
  );

  const activeBankAccounts = useMemo(
    () =>
      (bankQuery.data ?? [])
        .filter((b) => b.is_active)
        .sort((a, b) => a.name.localeCompare(b.name)),
    [bankQuery.data],
  );
  const destinationBankAccounts = useMemo(
    () => activeBankAccounts.filter((b) => b.id !== bankAccountId),
    [activeBankAccounts, bankAccountId],
  );
  const counterAccounts = useMemo(
    () =>
      (chartQuery.data ?? []).filter(
        (a) =>
          a.is_active &&
          a.is_postable &&
          !controlIds.has(a.id) &&
          !linkedGlIds.has(a.id),
      ),
    [chartQuery.data, controlIds, linkedGlIds],
  );

  function bankOptionLabel(b: BankAccount) {
    const gl = glMap.get(b.account_id);
    return gl ? `${b.name} (${accountLabel(gl)})` : b.name;
  }

  const save = useMutation({
    mutationFn: async (mode: "draft" | "post" | "batch") => {
      if (!bankAccountId) throw new Error("Select a bank account.");
      if (kind === "transfer") {
        if (!toBankAccountId)
          throw new Error("Select a destination bank account.");
        if (toBankAccountId === bankAccountId)
          throw new Error("Source and destination accounts must differ.");
      } else if (!counterAccountId) {
        throw new Error("Select a counter account.");
      }
      const cents = parseAmount(amount);
      if (cents === null || cents <= BigInt(0))
        throw new Error("Enter a positive amount.");
      if (!txnDate) throw new Error("Select a transaction date.");
      if (mode === "batch" && !batchId)
        throw new Error("Select an open journal batch.");

      const common = {
        kind,
        bank_account_id: bankAccountId,
        counter_account_id: kind === "transfer" ? null : counterAccountId,
        to_bank_account_id: kind === "transfer" ? toBankAccountId : null,
        txn_date: txnDate,
        amount: formatCents(cents),
        reference: reference.trim(),
        description: description.trim(),
      };

      const target = existing ?? savedDraft;
      if (target) {
        const updated = await api.updateBankTransaction(target.id, {
          ...common,
          version: target.version,
        });
        setSavedDraft({ id: updated.id, version: updated.version });
        if (!existing && mode === "post") {
          await api.postBankTransaction(updated.id);
        }
        return {
          mode,
          id: updated.id,
          batchId: mode === "batch" ? batchId : "",
        };
      }

      const created = await api.createBankTransaction({
        ...common,
        batch_id: mode === "batch" ? batchId : null,
      });
      setSavedDraft({ id: created.id, version: created.version });
      if (mode === "post") {
        await api.postBankTransaction(created.id);
      }
      return {
        mode,
        id: created.id,
        batchId: mode === "batch" ? batchId : "",
      };
    },
    onSuccess: async ({ mode, id, batchId: targetBatch }) => {
      await refreshJournal(client, companyId);
      if (mode === "batch" && targetBatch) {
        toast.success("Bank transaction added to batch.");
        router.push(journalBatchPath(targetBatch));
        return;
      }
      toast.success(
        mode === "post"
          ? "Bank transaction posted."
          : existing
            ? "Bank transaction updated."
            : "Draft bank transaction saved.",
      );
      router.push(bankTransactionPath(id));
    },
    onError: (err) => {
      if (err instanceof Error && !("status" in err)) {
        setLocalError(err.message);
      } else {
        setLocalError(null);
      }
    },
    meta: { inlineError: true },
  });

  const busy = save.isPending;

  return (
    <>
      <Link
        href={
          existing ? bankTransactionPath(existing.id) : routes.bankTransactions
        }
        className={`${accountingLink} mb-3 inline-flex items-center gap-2 text-sm`}
      >
        <ArrowLeft className="size-4" aria-hidden="true" />
        {existing ? "Back to transaction" : "Bank transactions"}
      </Link>
      <PageHeading
        title={existing ? "Edit bank transaction" : "New bank transaction"}
        description="Record money entering, leaving, or moving between your registered bank and cash accounts."
      />
      <Panel>
        <div
          role="tablist"
          aria-label="Transaction kind"
          className="mb-5 flex flex-wrap gap-2 border-b border-border pb-4"
        >
          {kindTabs.map((tab) => {
            const active = kind === tab.key;
            return (
              <button
                key={tab.key}
                type="button"
                role="tab"
                aria-selected={active}
                disabled={busy}
                onClick={() => {
                  setKind(tab.key);
                  setLocalError(null);
                  if (tab.key === "transfer") setCounterAccountId("");
                  else setToBankAccountId("");
                }}
                className={cn(
                  "rounded-lg px-4 py-2 text-sm font-semibold transition-colors focus-visible:ring-2 focus-visible:ring-ring focus-visible:outline-none",
                  active
                    ? "bg-primary text-primary-foreground"
                    : "bg-muted text-muted-foreground hover:text-foreground",
                )}
              >
                {tab.label}
              </button>
            );
          })}
        </div>

        <form
          noValidate
          className="space-y-4"
          onSubmit={(e) => {
            e.preventDefault();
            setLocalError(null);
            if (existing) save.mutate("draft");
            else if (postingMode === "batch") save.mutate("batch");
            else save.mutate("post");
          }}
        >
          <fieldset disabled={busy} className="space-y-4">
            <div className="grid gap-4 sm:grid-cols-2">
              <Field
                id={`${formId}-bank`}
                label={kind === "transfer" ? "From account" : "Bank account"}
              >
                <Select
                  id={`${formId}-bank`}
                  value={bankAccountId}
                  onChange={(e) => {
                    const nextId = e.target.value;
                    setBankAccountId(nextId);
                    if (toBankAccountId === nextId) setToBankAccountId("");
                  }}
                >
                  <option value="">Select bank or cash account</option>
                  {activeBankAccounts.map((b) => (
                    <option key={b.id} value={b.id}>
                      {bankOptionLabel(b)}
                    </option>
                  ))}
                </Select>
              </Field>
              {kind === "transfer" ? (
                <Field id={`${formId}-to-bank`} label="To account">
                  <Select
                    id={`${formId}-to-bank`}
                    value={toBankAccountId}
                    onChange={(e) => setToBankAccountId(e.target.value)}
                  >
                    <option value="">Select destination account</option>
                    {destinationBankAccounts.map((b) => (
                      <option key={b.id} value={b.id}>
                        {bankOptionLabel(b)}
                      </option>
                    ))}
                  </Select>
                </Field>
              ) : (
                <Field id={`${formId}-counter`} label="Counter account">
                  <Select
                    id={`${formId}-counter`}
                    value={counterAccountId}
                    onChange={(e) => setCounterAccountId(e.target.value)}
                  >
                    <option value="">Select counter account</option>
                    {counterAccounts.map((a) => (
                      <option key={a.id} value={a.id}>
                        {accountLabel(a)}
                      </option>
                    ))}
                  </Select>
                </Field>
              )}
            </div>

            <div className="grid gap-4 sm:grid-cols-3">
              <Field id={`${formId}-date`} label="Date">
                <Input
                  id={`${formId}-date`}
                  type="date"
                  value={txnDate}
                  onChange={(e) => setTxnDate(e.target.value)}
                />
              </Field>
              <Field id={`${formId}-amount`} label="Amount">
                <Input
                  id={`${formId}-amount`}
                  inputMode="decimal"
                  placeholder="0.00"
                  value={amount}
                  onChange={(e) => setAmount(e.target.value)}
                />
              </Field>
              <Field id={`${formId}-ref`} label="Reference">
                <Input
                  id={`${formId}-ref`}
                  placeholder="Optional"
                  value={reference}
                  onChange={(e) => setReference(e.target.value)}
                />
              </Field>
            </div>

            <Field id={`${formId}-desc`} label="Description">
              <Textarea
                id={`${formId}-desc`}
                placeholder="Optional"
                value={description}
                onChange={(e) => setDescription(e.target.value)}
              />
            </Field>

            {postingMode === "batch" && !existing && (
              <Field id={`${formId}-batch`} label="Open batch">
                <Select
                  id={`${formId}-batch`}
                  value={batchId}
                  onChange={(e) => setBatchId(e.target.value)}
                >
                  <option value="">Select open batch</option>
                  {(batchesQuery.data ?? []).map((b) => (
                    <option key={b.id} value={b.id}>
                      {b.batch_number} · {b.name}
                    </option>
                  ))}
                </Select>
              </Field>
            )}
          </fieldset>

          {localError ? (
            <p
              role="alert"
              className="rounded-md bg-danger px-3 py-2.5 text-sm text-destructive"
            >
              {localError}
            </p>
          ) : (
            <ErrorNotice error={save.error} />
          )}

          {savedDraft && !existing && save.error && (
            <p className="text-xs text-muted-foreground">
              This transaction was saved as a draft. Retrying will update that
              draft instead of creating a duplicate, or you can{" "}
              <Link
                href={bankTransactionPath(savedDraft.id)}
                className={accountingLink}
              >
                open the draft
              </Link>
              .
            </p>
          )}

          <div className="flex flex-wrap gap-2">
            {existing ? (
              <Button type="submit" disabled={busy}>
                Save changes
              </Button>
            ) : postingMode === "batch" ? (
              <>
                <Button type="submit" disabled={busy}>
                  Add to batch
                </Button>
                <Button
                  type="button"
                  variant="outline"
                  disabled={busy}
                  onClick={() => {
                    setLocalError(null);
                    save.mutate("draft");
                  }}
                >
                  Save draft
                </Button>
              </>
            ) : (
              <>
                <Button type="submit" disabled={busy}>
                  Save and post
                </Button>
                <Button
                  type="button"
                  variant="outline"
                  disabled={busy}
                  onClick={() => {
                    setLocalError(null);
                    save.mutate("draft");
                  }}
                >
                  Save draft
                </Button>
              </>
            )}
            <Button asChild variant="ghost" disabled={busy}>
              <Link
                href={
                  existing
                    ? bankTransactionPath(existing.id)
                    : routes.bankTransactions
                }
              >
                Cancel
              </Link>
            </Button>
          </div>
        </form>
      </Panel>
    </>
  );
}

export function BankTransactionDetail({ id }: { id: string }) {
  const { company, role } = useWorkspace();
  if (!company) return null;
  return (
    <BankTransactionDetailBody
      key={`${company.id}-${id}`}
      companyId={company.id}
      id={id}
      isAdmin={role === "admin"}
    />
  );
}

function BankTransactionDetailBody({
  companyId,
  id,
  isAdmin,
}: {
  companyId: string;
  id: string;
  isAdmin: boolean;
}) {
  const router = useRouter();
  const client = useQueryClient();
  const [voidOpen, setVoidOpen] = useState(false);
  const [deleteOpen, setDeleteOpen] = useState(false);
  const [voidReason, setVoidReason] = useState("");
  const [voidDate, setVoidDate] = useState(
    new Date().toISOString().slice(0, 10),
  );
  const [clearedRefs, setClearedRefs] = useState<
    { label: string; id: string | null }[]
  >([]);

  const query = useQuery({
    queryKey: bankTransactionKey(companyId, id),
    queryFn: ({ signal }) => api.bankTransaction(id, signal),
  });
  const bankQuery = useQuery({
    queryKey: ["tenant", companyId, "bank-accounts", "all"],
    queryFn: ({ signal }) => api.allBankAccounts(signal),
  });
  const chartQuery = useChartAccounts(companyId);

  const action = useMutation({
    mutationFn: async (type: "post" | "delete") => {
      if (type === "post") return api.postBankTransaction(id);
      return api.deleteBankTransaction(id);
    },
    onSuccess: async (_saved, type) => {
      if (type === "delete") {
        router.replace(routes.bankTransactions);
        toast.success("Draft bank transaction deleted.");
        return refreshJournal(
          client,
          companyId,
          bankTransactionKey(companyId, id),
        );
      }
      toast.success("Bank transaction posted.");
      await refreshJournal(client, companyId);
    },
    meta: { inlineError: true },
  });

  const voidMutation = useMutation({
    mutationFn: () =>
      api.voidBankTransaction(id, {
        reason: voidReason.trim(),
        void_date: voidDate || undefined,
      }),
    onSuccess: async () => {
      setVoidOpen(false);
      setClearedRefs([]);
      toast.success("Bank transaction voided.");
      await refreshJournal(client, companyId);
    },
    onError: async (err) => {
      if (
        err instanceof ApiError &&
        err.code === "has_cleared_bank_lines" &&
        query.data
      ) {
        const numbers = err.details.flatMap(
          (d) => d.reconciliation_numbers ?? [],
        );
        try {
          const recs = await api.bankAccountReconciliations(
            query.data.bank_account_id,
          );
          const byNum = new Map(
            recs
              .filter((r) => r.reconciliation_number)
              .map((r) => [r.reconciliation_number!, r.id]),
          );
          setClearedRefs(
            numbers.map((label) => ({
              label,
              id: label.startsWith("draft:")
                ? label.slice("draft:".length)
                : (byNum.get(label) ?? null),
            })),
          );
        } catch {
          setClearedRefs(
            numbers.map((label) => ({
              label,
              id: label.startsWith("draft:")
                ? label.slice("draft:".length)
                : null,
            })),
          );
        }
      } else {
        setClearedRefs([]);
      }
    },
    meta: { inlineError: true },
  });

  const download = useMutation({
    mutationFn: () => api.bankTransactionPdf(id),
    onSuccess: (blob) => {
      const num = query.data?.number;
      downloadFile(
        blob,
        num ? `${num}.pdf` : `bank-transaction-${id.slice(0, 8)}.pdf`,
      );
    },
    meta: { inlineError: true },
  });

  if (query.isPending) return <Loading />;
  if (query.isError)
    return (
      <ErrorState error={query.error} retry={() => void query.refetch()} />
    );

  const txn = query.data;
  const bankMap = new Map((bankQuery.data ?? []).map((b) => [b.id, b.name]));
  const glMap = new Map((chartQuery.data ?? []).map((a) => [a.id, a]));
  const counterAcct = txn.counter_account_id
    ? glMap.get(txn.counter_account_id)
    : undefined;
  const toBankName = txn.to_bank_account_id
    ? (bankMap.get(txn.to_bank_account_id) ?? txn.to_bank_account_id)
    : null;

  return (
    <>
      <Link
        href={routes.bankTransactions}
        className={`${accountingLink} mb-3 inline-flex items-center gap-2 text-sm`}
      >
        <ArrowLeft className="size-4" aria-hidden="true" />
        Bank transactions
      </Link>
      <PageHeading
        title={txn.number ?? "Draft bank transaction"}
        description={`${txn.kind.charAt(0).toUpperCase()}${txn.kind.slice(1)} transaction`}
        aside={<AccountingBadge status={txn.status} />}
      />
      <Panel className="space-y-5">
        <dl className="grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
          <div>
            <dt className="text-xs text-muted-foreground">Date</dt>
            <dd className="mt-1 font-medium">{formatDate(txn.txn_date)}</dd>
          </div>
          <div>
            <dt className="text-xs text-muted-foreground">Amount</dt>
            <dd className="mt-1 text-lg font-semibold tabular-nums">
              {txn.amount}
            </dd>
          </div>
          <div>
            <dt className="text-xs text-muted-foreground">
              {txn.kind === "transfer" ? "From account" : "Bank account"}
            </dt>
            <dd className="mt-1 font-medium">
              {bankMap.get(txn.bank_account_id) ?? txn.bank_account_id}
            </dd>
          </div>
          <div>
            <dt className="text-xs text-muted-foreground">
              {txn.kind === "transfer" ? "To account" : "Counter account"}
            </dt>
            <dd className="mt-1 font-medium">
              {txn.kind === "transfer"
                ? (toBankName ?? text.none)
                : counterAcct
                  ? accountLabel(counterAcct)
                  : text.none}
            </dd>
          </div>
          <div>
            <dt className="text-xs text-muted-foreground">Reference</dt>
            <dd className="mt-1">{txn.reference || text.none}</dd>
          </div>
          <div>
            <dt className="text-xs text-muted-foreground">Description</dt>
            <dd className="mt-1">{txn.description || text.none}</dd>
          </div>
          {txn.journal_entry_id && (
            <div>
              <dt className="text-xs text-muted-foreground">Journal entry</dt>
              <dd className="mt-1">
                <Link
                  href={journalEntryPath(txn.journal_entry_id)}
                  className={accountingLink}
                >
                  Journal entry
                </Link>
              </dd>
            </div>
          )}
          {txn.batch_id && (
            <div>
              <dt className="text-xs text-muted-foreground">Batch</dt>
              <dd className="mt-1">
                <Link
                  href={journalBatchPath(txn.batch_id)}
                  className={accountingLink}
                >
                  View batch
                </Link>
              </dd>
            </div>
          )}
        </dl>

        <div className="flex flex-wrap gap-2">
          <Button
            size="sm"
            variant="outline"
            disabled={download.isPending}
            onClick={() => download.mutate()}
          >
            <Download aria-hidden="true" />
            Download PDF
          </Button>
          {txn.status === "draft" && (
            <>
              <Button asChild size="sm" variant="outline">
                <Link href={`${bankTransactionPath(id)}/edit`}>Edit</Link>
              </Button>
              <Button
                size="sm"
                disabled={action.isPending}
                onClick={() => action.mutate("post")}
              >
                Post
              </Button>
              <Button
                size="sm"
                variant="outline"
                disabled={action.isPending}
                onClick={() => setDeleteOpen(true)}
              >
                Delete draft
              </Button>
            </>
          )}
          {txn.status === "posted" && isAdmin && (
            <Button
              size="sm"
              variant="outline"
              onClick={() => {
                voidMutation.reset();
                setClearedRefs([]);
                setVoidOpen(true);
              }}
            >
              Void
            </Button>
          )}
        </div>

        {txn.void_reason && (
          <p className="text-sm text-muted-foreground">
            Voided reason: {txn.void_reason}
          </p>
        )}

        <ErrorNotice error={action.error ?? download.error} />
      </Panel>

      {deleteOpen && (
        <Confirm
          title="Delete draft bank transaction"
          description="Permanently delete this draft bank transaction?"
          close={() => setDeleteOpen(false)}
          confirm={() => action.mutate("delete")}
          error={action.error}
          busy={action.isPending}
        />
      )}

      {voidOpen && (
        <Modal
          title="Void bank transaction"
          close={() => setVoidOpen(false)}
          busy={voidMutation.isPending}
        >
          <form
            noValidate
            className="space-y-4"
            onSubmit={(e) => {
              e.preventDefault();
              voidMutation.mutate();
            }}
          >
            <Field id="bt-void-reason" label="Reason">
              <Textarea
                id="bt-void-reason"
                value={voidReason}
                onChange={(e) => setVoidReason(e.target.value)}
                required
              />
            </Field>
            <Field id="bt-void-date" label="Void date">
              <Input
                id="bt-void-date"
                type="date"
                value={voidDate}
                onChange={(e) => setVoidDate(e.target.value)}
              />
            </Field>
            {voidMutation.error instanceof ApiError &&
            voidMutation.error.code === "has_cleared_bank_lines" ? (
              <div
                role="alert"
                className="space-y-2 rounded-md bg-danger px-3 py-2.5 text-sm text-destructive"
              >
                <p className="font-semibold">{voidMutation.error.apiMessage}</p>
                {clearedRefs.length > 0 && (
                  <ul className="list-disc space-y-1 pl-5">
                    {clearedRefs.map((ref) => (
                      <li key={ref.label}>
                        {ref.id ? (
                          <Link
                            href={reconciliationPath(ref.id)}
                            className="underline underline-offset-2"
                          >
                            {ref.label}
                          </Link>
                        ) : (
                          <span>{ref.label}</span>
                        )}
                      </li>
                    ))}
                  </ul>
                )}
              </div>
            ) : (
              <ErrorNotice error={voidMutation.error} />
            )}
            <div className="flex justify-end gap-2">
              <Button
                variant="outline"
                disabled={voidMutation.isPending}
                onClick={() => setVoidOpen(false)}
              >
                {text.features.cancel}
              </Button>
              <Button
                type="submit"
                disabled={voidMutation.isPending || !voidReason.trim()}
              >
                Void bank transaction
              </Button>
            </div>
          </form>
        </Modal>
      )}
    </>
  );
}
