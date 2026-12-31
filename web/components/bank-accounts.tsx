"use client";

import Link from "next/link";
import { useId, useMemo, useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Plus } from "lucide-react";
import { toast } from "sonner";
import {
  accountLabel,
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
  type BankAccountFilters,
  type BankAccountKind,
} from "@/lib/api";
import {
  bankAccountReconciliationSetupPath,
  bankAccountReconciliationsPath,
  bankAccountRegisterPath,
  bankAccountStatementsPath,
} from "@/lib/routes";
import { text } from "@/lib/i18n";
import { cn } from "@/lib/utils";

export function BankAccountsList() {
  const { company, role } = useWorkspace();
  if (!company) return null;
  return (
    <BankAccountsListBody
      key={company.id}
      companyId={company.id}
      isAdmin={role === "admin"}
    />
  );
}

function BankAccountsListBody({
  companyId,
  isAdmin,
}: {
  companyId: string;
  isAdmin: boolean;
}) {
  const client = useQueryClient();
  const [page, setPage] = useState(1);
  const [filters, setFilters] = useState<BankAccountFilters>({});
  const [modal, setModal] = useState<
    | { mode: "create" }
    | { mode: "edit"; account: BankAccount }
    | { mode: "toggle"; account: BankAccount; active: boolean }
    | null
  >(null);

  const accountsQuery = useChartAccounts(companyId);
  const allBankQuery = useQuery({
    queryKey: ["tenant", companyId, "bank-accounts", "all"],
    queryFn: ({ signal }) => api.allBankAccounts(signal),
  });
  const listQuery = useQuery({
    queryKey: ["tenant", companyId, "bank-accounts", "list", page, filters],
    queryFn: ({ signal }) => api.bankAccounts(page, signal, filters),
  });
  const toggleMutation = useMutation({
    mutationFn: ({ id, active }: { id: string; active: boolean }) =>
      api.changeBankAccountActive(id, active),
    onSuccess: async (_saved, vars) => {
      setModal(null);
      toast.success(
        vars.active ? "Bank account reactivated." : "Bank account deactivated.",
      );
      await refreshJournal(client, companyId);
    },
    meta: { inlineError: true },
  });

  const glMap = useMemo(
    () => new Map((accountsQuery.data ?? []).map((a) => [a.id, a])),
    [accountsQuery.data],
  );

  return (
    <>
      <PageHeading
        title="Bank accounts"
        description="Manage bank and cash accounts linked to your chart of accounts."
        aside={
          isAdmin ? (
            <Button onClick={() => setModal({ mode: "create" })}>
              <Plus aria-hidden="true" />
              New bank account
            </Button>
          ) : undefined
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
              kind: String(fd.get("kind") ?? "") as "" | BankAccountKind,
              is_active: String(fd.get("is_active") ?? "") as
                "" | "true" | "false",
              q: String(fd.get("q") ?? "").trim(),
            });
          }}
          onReset={() => {
            setPage(1);
            setFilters({});
          }}
        >
          <div className="grid gap-3 sm:grid-cols-3">
            <Field id="ba-filter-kind" label="Kind">
              <Select id="ba-filter-kind" name="kind" defaultValue="">
                <option value="">All kinds</option>
                <option value="bank">Bank</option>
                <option value="cash">Cash</option>
              </Select>
            </Field>
            <Field id="ba-filter-status" label="Status">
              <Select id="ba-filter-status" name="is_active" defaultValue="">
                <option value="">All statuses</option>
                <option value="true">Active</option>
                <option value="false">Inactive</option>
              </Select>
            </Field>
            <Field id="ba-filter-q" label="Search">
              <Input
                id="ba-filter-q"
                name="q"
                placeholder="Name, bank, or account number"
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
      {listQuery.isPending ? (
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
              No bank or cash accounts yet.
            </p>
          ) : (
            <Table
              columns={[
                "Name",
                "Kind",
                "Ledger account",
                "Bank / Account no.",
                { label: "Balance", align: "right" },
                "Status",
                "Actions",
              ]}
            >
              {listQuery.data.items.map((acct) => {
                const gl = glMap.get(acct.account_id);
                const bankInfo = [acct.bank_name, acct.account_number]
                  .filter(Boolean)
                  .join(" · ");
                return (
                  <tr key={acct.id} className="hover:bg-muted/40">
                    <td className="font-semibold">{acct.name}</td>
                    <td className="capitalize">{acct.kind}</td>
                    <td className="text-muted-foreground">
                      {gl ? accountLabel(gl) : acct.account_id}
                    </td>
                    <td className="text-muted-foreground">
                      {bankInfo || text.none}
                    </td>
                    <td className="text-right tabular-nums">
                      <BankAccountBalanceCell
                        companyId={companyId}
                        id={acct.id}
                      />
                    </td>
                    <td>
                      <span
                        className={cn(
                          "inline-flex rounded-full px-2.5 py-1 text-xs leading-none font-semibold",
                          acct.is_active
                            ? "bg-accent text-accent-foreground"
                            : "bg-muted text-muted-foreground",
                        )}
                      >
                        {acct.is_active ? "Active" : "Inactive"}
                      </span>
                    </td>
                    <td>
                      <div className="flex flex-wrap gap-2">
                        {acct.kind === "bank" && (
                          <>
                            <Button asChild size="sm" variant="outline">
                              <Link href={bankAccountStatementsPath(acct.id)}>
                                Statements
                              </Link>
                            </Button>
                            {isAdmin && (
                              <Button asChild size="sm" variant="outline">
                                <Link
                                  href={bankAccountReconciliationSetupPath(
                                    acct.id,
                                  )}
                                >
                                  Setup
                                </Link>
                              </Button>
                            )}
                            <Button asChild size="sm" variant="outline">
                              <Link
                                href={bankAccountReconciliationsPath(acct.id)}
                              >
                                Reconciliations
                              </Link>
                            </Button>
                          </>
                        )}
                        <Button asChild size="sm" variant="outline">
                          <Link href={bankAccountRegisterPath(acct.id)}>
                            Register
                          </Link>
                        </Button>
                        {isAdmin && (
                          <>
                            <Button
                              size="sm"
                              variant="outline"
                              onClick={() =>
                                setModal({ mode: "edit", account: acct })
                              }
                            >
                              Edit
                            </Button>
                            <Button
                              size="sm"
                              variant="outline"
                              onClick={() => {
                                toggleMutation.reset();
                                setModal({
                                  mode: "toggle",
                                  account: acct,
                                  active: !acct.is_active,
                                });
                              }}
                            >
                              {acct.is_active ? "Deactivate" : "Reactivate"}
                            </Button>
                          </>
                        )}
                      </div>
                    </td>
                  </tr>
                );
              })}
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
      {modal?.mode === "create" && (
        <BankAccountFormModal
          companyId={companyId}
          existingAccounts={allBankQuery.data ?? []}
          close={() => setModal(null)}
        />
      )}
      {modal?.mode === "edit" && (
        <BankAccountFormModal
          companyId={companyId}
          account={modal.account}
          existingAccounts={allBankQuery.data ?? []}
          close={() => setModal(null)}
        />
      )}
      {modal?.mode === "toggle" && (
        <Confirm
          title={
            modal.active ? "Reactivate bank account" : "Deactivate bank account"
          }
          description={
            modal.active
              ? `Reactivate "${modal.account.name}" so it can be used on new bank transactions?`
              : `Deactivate "${modal.account.name}"? Accounts with a non-zero balance or draft transactions cannot be deactivated.`
          }
          close={() => {
            toggleMutation.reset();
            setModal(null);
          }}
          confirm={() =>
            toggleMutation.mutate({
              id: modal.account.id,
              active: modal.active,
            })
          }
          error={toggleMutation.error}
          busy={toggleMutation.isPending}
        />
      )}
    </>
  );
}

function BankAccountBalanceCell({
  companyId,
  id,
}: {
  companyId: string;
  id: string;
}) {
  const query = useQuery({
    queryKey: ["tenant", companyId, "bank-accounts", "balance", id],
    queryFn: ({ signal }) => api.bankAccountBalance(id, undefined, signal),
  });
  if (query.isPending) return <span className="text-muted-foreground">…</span>;
  if (query.isError) return <span className="text-muted-foreground">—</span>;
  return <span>{query.data.balance}</span>;
}

function BankAccountFormModal({
  companyId,
  account,
  existingAccounts,
  close,
}: {
  companyId: string;
  account?: BankAccount;
  existingAccounts: BankAccount[];
  close: () => void;
}) {
  const formId = useId();
  const client = useQueryClient();
  const isEdit = Boolean(account);
  const [name, setName] = useState(account?.name ?? "");
  const [kind, setKind] = useState<BankAccountKind>(account?.kind ?? "bank");
  const [ledgerAccountId, setLedgerAccountId] = useState(
    account?.account_id ?? "",
  );
  const [bankName, setBankName] = useState(account?.bank_name ?? "");
  const [accountNumber, setAccountNumber] = useState(
    account?.account_number ?? "",
  );
  const [feeAccountId, setFeeAccountId] = useState(
    account?.default_fee_account_id ?? "",
  );
  const [interestAccountId, setInterestAccountId] = useState(
    account?.default_interest_account_id ?? "",
  );
  const [notes, setNotes] = useState(account?.notes ?? "");
  const [localError, setLocalError] = useState<string | null>(null);

  const chartQuery = useChartAccounts(companyId);
  const mappingsQuery = useQuery({
    queryKey: ["tenant", companyId, "account-mappings"],
    queryFn: ({ signal }) => api.accountMappings(signal),
  });

  const controlIds = useMemo(() => {
    const set = new Set<string>();
    for (const m of mappingsQuery.data?.items ?? []) {
      if (m.key === "accounts_receivable" || m.key === "accounts_payable") {
        set.add(m.account_id);
      }
    }
    return set;
  }, [mappingsQuery.data]);

  const linkedIds = useMemo(
    () => new Set(existingAccounts.map((b) => b.account_id)),
    [existingAccounts],
  );

  const ledgerOptions = useMemo(() => {
    const eligible = (chartQuery.data ?? []).filter(
      (a) =>
        a.is_active &&
        a.is_postable &&
        a.type === "asset" &&
        !controlIds.has(a.id) &&
        !linkedIds.has(a.id),
    );
    const suggested = eligible.filter((a) => a.subtype === kind);
    const others = eligible.filter((a) => a.subtype !== kind);
    return [
      ...suggested.map((a) => ({
        id: a.id,
        label: `${accountLabel(a)} (Suggested)`,
      })),
      ...others.map((a) => ({ id: a.id, label: accountLabel(a) })),
    ];
  }, [chartQuery.data, controlIds, linkedIds, kind]);

  const expenseAccounts = useMemo(
    () =>
      (chartQuery.data ?? []).filter(
        (a) => a.is_active && a.is_postable && a.type === "expense",
      ),
    [chartQuery.data],
  );
  const revenueAccounts = useMemo(
    () =>
      (chartQuery.data ?? []).filter(
        (a) => a.is_active && a.is_postable && a.type === "revenue",
      ),
    [chartQuery.data],
  );

  const currentGL = useMemo(
    () => (chartQuery.data ?? []).find((a) => a.id === account?.account_id),
    [chartQuery.data, account?.account_id],
  );

  const mutation = useMutation({
    mutationFn: async () => {
      const trimmedName = name.trim();
      if (!trimmedName) throw new Error("Enter an account name.");
      if (isEdit && account) {
        return api.updateBankAccount(account.id, {
          version: account.version,
          name: trimmedName,
          bank_name: bankName.trim(),
          account_number: accountNumber.trim(),
          default_fee_account_id: feeAccountId || null,
          default_interest_account_id: interestAccountId || null,
          notes: notes.trim(),
        });
      }
      if (!ledgerAccountId) throw new Error("Select a ledger account.");
      return api.createBankAccount({
        name: trimmedName,
        kind,
        account_id: ledgerAccountId,
        bank_name: bankName.trim(),
        account_number: accountNumber.trim(),
        default_fee_account_id: feeAccountId || null,
        default_interest_account_id: interestAccountId || null,
        notes: notes.trim(),
      });
    },
    onSuccess: async () => {
      toast.success(isEdit ? "Bank account updated." : "Bank account created.");
      await refreshJournal(client, companyId);
      close();
    },
    onError: (err) => {
      if (!(err instanceof Error)) return;
      if (err.name === "Error" && !("status" in err)) {
        setLocalError(err.message);
      } else {
        setLocalError(null);
      }
    },
    meta: { inlineError: true },
  });

  const busy = mutation.isPending;

  return (
    <Modal
      title={isEdit ? "Edit bank account" : "New bank account"}
      close={close}
      busy={busy}
    >
      <form
        noValidate
        className="space-y-4"
        onSubmit={(e) => {
          e.preventDefault();
          setLocalError(null);
          mutation.mutate();
        }}
      >
        <fieldset disabled={busy} className="space-y-4">
          <div className="grid gap-4 sm:grid-cols-2">
            <Field id={`${formId}-name`} label="Account name">
              <Input
                id={`${formId}-name`}
                value={name}
                onChange={(e) => setName(e.target.value)}
                placeholder="e.g. CBE Main Checking"
              />
            </Field>
            <Field id={`${formId}-kind`} label="Kind">
              <Select
                id={`${formId}-kind`}
                value={kind}
                disabled={isEdit}
                onChange={(e) => {
                  setKind(e.target.value as BankAccountKind);
                  setLedgerAccountId("");
                }}
              >
                <option value="bank">Bank</option>
                <option value="cash">Cash</option>
              </Select>
            </Field>
          </div>
          {isEdit ? (
            <Field id={`${formId}-gl`} label="Ledger account">
              <Input
                id={`${formId}-gl`}
                readOnly
                value={
                  currentGL
                    ? accountLabel(currentGL)
                    : (account?.account_id ?? "")
                }
              />
            </Field>
          ) : (
            <Field id={`${formId}-gl`} label="Ledger account">
              <Select
                id={`${formId}-gl`}
                value={ledgerAccountId}
                onChange={(e) => setLedgerAccountId(e.target.value)}
              >
                <option value="">Select asset ledger account</option>
                {ledgerOptions.map((opt) => (
                  <option key={opt.id} value={opt.id}>
                    {opt.label}
                  </option>
                ))}
              </Select>
            </Field>
          )}
          <div className="grid gap-4 sm:grid-cols-2">
            <Field id={`${formId}-bank-name`} label="Bank name">
              <Input
                id={`${formId}-bank-name`}
                value={bankName}
                onChange={(e) => setBankName(e.target.value)}
                placeholder="Optional"
              />
            </Field>
            <Field id={`${formId}-acct-num`} label="Account number">
              <Input
                id={`${formId}-acct-num`}
                value={accountNumber}
                onChange={(e) => setAccountNumber(e.target.value)}
                placeholder="Optional"
              />
            </Field>
          </div>
          <div className="grid gap-4 sm:grid-cols-2">
            <Field id={`${formId}-fee`} label="Default fee account">
              <Select
                id={`${formId}-fee`}
                value={feeAccountId}
                onChange={(e) => setFeeAccountId(e.target.value)}
              >
                <option value="">None</option>
                {expenseAccounts.map((a) => (
                  <option key={a.id} value={a.id}>
                    {accountLabel(a)}
                  </option>
                ))}
              </Select>
            </Field>
            <Field id={`${formId}-interest`} label="Default interest account">
              <Select
                id={`${formId}-interest`}
                value={interestAccountId}
                onChange={(e) => setInterestAccountId(e.target.value)}
              >
                <option value="">None</option>
                {revenueAccounts.map((a) => (
                  <option key={a.id} value={a.id}>
                    {accountLabel(a)}
                  </option>
                ))}
              </Select>
            </Field>
          </div>
          <Field id={`${formId}-notes`} label="Notes">
            <Textarea
              id={`${formId}-notes`}
              value={notes}
              onChange={(e) => setNotes(e.target.value)}
              placeholder="Optional"
            />
          </Field>
        </fieldset>
        {localError ? (
          <p
            role="alert"
            className="rounded-md bg-danger px-3 py-2.5 text-sm text-destructive"
          >
            {localError}
          </p>
        ) : (
          <ErrorNotice error={mutation.error} />
        )}
        <div className="flex justify-end gap-2">
          <Button variant="outline" disabled={busy} onClick={close}>
            {text.features.cancel}
          </Button>
          <Button type="submit" disabled={busy}>
            {isEdit ? "Save changes" : "Create bank account"}
          </Button>
        </div>
      </form>
    </Modal>
  );
}
