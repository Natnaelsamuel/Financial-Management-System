"use client";

import Link from "next/link";
import { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { ArrowLeft, Plus, Trash2 } from "lucide-react";
import { toast } from "sonner";
import { refreshJournal } from "@/components/accounting-ui";
import { Loading } from "@/components/chrome";
import {
  ErrorNotice,
  Field,
  Modal,
  Panel,
  Select,
  Table,
} from "@/components/feature-ui";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { ErrorState, useWorkspace } from "@/components/workspace";
import { PageHeading } from "@/components/workspace-pages";
import { api, type OpeningItemKind } from "@/lib/api";
import { formatDate } from "@/lib/dates";
import { bankAccountReconciliationsPath, routes } from "@/lib/routes";
import { cn } from "@/lib/utils";

export function ReconciliationSetupPage({ id }: { id: string }) {
  const { company, role } = useWorkspace();
  if (!company || role !== "admin") return null;
  return (
    <ReconciliationSetupBody
      key={`${company.id}:${id}`}
      companyId={company.id}
      id={id}
    />
  );
}

function ReconciliationSetupBody({
  companyId,
  id,
}: {
  companyId: string;
  id: string;
}) {
  const client = useQueryClient();
  const [startDateDraft, setStartDateDraft] = useState<string | null>(null);
  const [startBalanceDraft, setStartBalanceDraft] = useState<string | null>(
    null,
  );

  const [itemKind, setItemKind] = useState<OpeningItemKind>(
    "outstanding_payment",
  );
  const [itemDateDraft, setItemDateDraft] = useState<string | null>(null);
  const [itemRef, setItemRef] = useState("");
  const [itemDesc, setItemDesc] = useState("");
  const [itemAmount, setItemAmount] = useState("");
  const [activateOpen, setActivateOpen] = useState(false);

  const accountQuery = useQuery({
    queryKey: ["tenant", companyId, "bank-accounts", "detail", id],
    queryFn: ({ signal }) => api.bankAccount(id, signal),
  });
  const setupQuery = useQuery({
    queryKey: ["tenant", companyId, "reconciliation-setup", id],
    queryFn: ({ signal }) => api.reconciliationSetup(id, signal),
  });

  const startDate =
    startDateDraft ?? setupQuery.data?.reconcile_start_date ?? "";
  const startBalance =
    startBalanceDraft ?? setupQuery.data?.reconcile_start_balance ?? "";
  const itemDate = itemDateDraft ?? setupQuery.data?.reconcile_start_date ?? "";

  const saveSetupMutation = useMutation({
    mutationFn: () =>
      api.setReconciliationSetup(id, {
        start_date: startDate,
        start_balance: startBalance,
      }),
    onSuccess: async (res) => {
      client.setQueryData(
        ["tenant", companyId, "reconciliation-setup", id],
        res,
      );
      setStartDateDraft(null);
      setStartBalanceDraft(null);
      toast.success("Start point saved.");
      await refreshJournal(client, companyId);
    },
    meta: { inlineError: true },
  });

  const addItemMutation = useMutation({
    mutationFn: () =>
      api.createOpeningItem(id, {
        kind: itemKind,
        item_date: itemDate,
        reference: itemRef.trim(),
        description: itemDesc.trim(),
        amount: itemAmount.trim(),
      }),
    onSuccess: async () => {
      setItemRef("");
      setItemDesc("");
      setItemAmount("");
      toast.success("Opening item added.");
      await client.invalidateQueries({
        queryKey: ["tenant", companyId, "reconciliation-setup", id],
      });
    },
    meta: { inlineError: true },
  });

  const deleteItemMutation = useMutation({
    mutationFn: (itemId: string) => api.deleteOpeningItem(itemId),
    onSuccess: async () => {
      toast.success("Opening item removed.");
      await client.invalidateQueries({
        queryKey: ["tenant", companyId, "reconciliation-setup", id],
      });
    },
    meta: { inlineError: true },
  });

  const activateMutation = useMutation({
    mutationFn: () => api.activateReconciliationSetup(id),
    onSuccess: async (res) => {
      setActivateOpen(false);
      client.setQueryData(
        ["tenant", companyId, "reconciliation-setup", id],
        res,
      );
      toast.success("Reconciliation setup activated.");
      await refreshJournal(client, companyId);
    },
    meta: { inlineError: true },
  });

  if (accountQuery.isPending || setupQuery.isPending) return <Loading />;
  if (accountQuery.isError) {
    return (
      <ErrorState
        error={accountQuery.error}
        retry={() => void accountQuery.refetch()}
      />
    );
  }
  if (setupQuery.isError) {
    return (
      <ErrorState
        error={setupQuery.error}
        retry={() => void setupQuery.refetch()}
      />
    );
  }

  const acct = accountQuery.data;
  const setup = setupQuery.data;
  const isZero = setup.difference === "0.00";
  const hasStart = Boolean(
    setup.reconcile_start_date && setup.reconcile_start_balance !== null,
  );
  const canActivate = !setup.is_activated && hasStart && isZero;

  return (
    <div className="space-y-6">
      <PageHeading
        title="Reconciliation setup"
        description={`${acct.name} · Prove the cutover bank statement balance against the ledger before activating reconciliation.`}
        aside={
          <div className="flex flex-wrap gap-2">
            <Button asChild size="sm" variant="outline">
              <Link href={bankAccountReconciliationsPath(id)}>
                Reconciliations
              </Link>
            </Button>
            <Button asChild size="sm" variant="outline">
              <Link href={routes.bankAccounts}>
                <ArrowLeft aria-hidden="true" />
                Back
              </Link>
            </Button>
          </div>
        }
      />

      <Panel className="space-y-5">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <h2 className="text-lg font-semibold">Proof summary</h2>
          <span
            className={cn(
              "inline-flex rounded-full px-3 py-1 text-xs font-semibold",
              setup.is_activated
                ? "bg-accent text-accent-foreground"
                : "bg-muted text-muted-foreground",
            )}
          >
            {setup.is_activated ? "Activated" : "Not activated"}
          </span>
        </div>

        <dl className="grid gap-3 sm:grid-cols-2 lg:grid-cols-4">
          <div className="rounded-lg border border-border bg-canvas px-4 py-3">
            <dt className="text-xs font-medium text-muted-foreground">
              Start statement balance
            </dt>
            <dd className="mt-1 text-lg font-semibold tabular-nums">
              {setup.reconcile_start_balance ?? "0.00"}
            </dd>
          </div>
          <div className="rounded-lg border border-border bg-canvas px-4 py-3">
            <dt className="text-xs font-medium text-muted-foreground">
              Opening items net
            </dt>
            <dd className="mt-1 text-lg font-semibold tabular-nums">
              {setup.opening_items_total}
            </dd>
          </div>
          <div className="rounded-lg border border-border bg-canvas px-4 py-3">
            <dt className="text-xs font-medium text-muted-foreground">
              Ledger balance as of start
            </dt>
            <dd className="mt-1 text-lg font-semibold tabular-nums">
              {setup.ledger_balance}
            </dd>
          </div>
          <div
            className={cn(
              "rounded-lg border px-4 py-3",
              isZero && hasStart
                ? "border-accent bg-accent/40 text-accent-foreground"
                : "border-warning bg-warning/30 text-warning-foreground",
            )}
          >
            <dt className="text-xs font-medium">Difference</dt>
            <dd
              data-testid="setup-difference"
              className="mt-1 text-lg font-semibold tabular-nums"
            >
              {setup.difference}
            </dd>
          </div>
        </dl>

        <p className="text-sm text-muted-foreground">
          Formula: <strong>Start statement balance</strong> +{" "}
          <strong>Deposits in transit</strong> −{" "}
          <strong>Outstanding payments</strong> −{" "}
          <strong>Ledger balance</strong> = <strong>Difference</strong>.
          Activation requires a difference of exactly <code>0.00</code>. After
          activation, posting to this ledger account on or before the start date
          is blocked.
        </p>

        {!setup.is_activated && (
          <div className="flex flex-wrap items-center gap-3">
            <Button
              type="button"
              disabled={!canActivate || activateMutation.isPending}
              onClick={() => {
                activateMutation.reset();
                setActivateOpen(true);
              }}
            >
              Activate
            </Button>
            {!canActivate && hasStart && !isZero && (
              <span className="text-xs text-muted-foreground">
                Adjust the start balance or add opening items until the
                difference is 0.00.
              </span>
            )}
          </div>
        )}
      </Panel>

      <Panel className="space-y-4">
        <h2 className="text-lg font-semibold">Starting statement point</h2>
        <form
          className="space-y-4"
          onSubmit={(e) => {
            e.preventDefault();
            saveSetupMutation.mutate();
          }}
        >
          <div className="grid gap-4 sm:grid-cols-2">
            <Field id="rec-setup-date" label="Start date">
              <Input
                id="rec-setup-date"
                type="date"
                value={startDate}
                disabled={setup.is_activated}
                onChange={(e) => setStartDateDraft(e.target.value)}
                required
              />
            </Field>
            <Field id="rec-setup-balance" label="Start balance">
              <Input
                id="rec-setup-balance"
                value={startBalance}
                disabled={setup.is_activated}
                onChange={(e) => setStartBalanceDraft(e.target.value)}
                placeholder="0.00"
                required
              />
            </Field>
          </div>
          <ErrorNotice error={saveSetupMutation.error} />
          {!setup.is_activated && (
            <Button type="submit" disabled={saveSetupMutation.isPending}>
              Save start point
            </Button>
          )}
        </form>
      </Panel>

      <section className="overflow-hidden rounded-xl border border-border bg-card shadow-xs">
        <div className="px-5 py-4">
          <h2 className="text-lg font-semibold">Opening items</h2>
          <p className="text-sm text-muted-foreground">
            Transactions recorded in the ledger on or before the start date that
            had not yet cleared the bank statement.
          </p>
        </div>

        {!setup.is_activated && hasStart && (
          <form
            className="grid gap-3 border-t border-border bg-canvas/50 p-5 md:grid-cols-6"
            onSubmit={(e) => {
              e.preventDefault();
              addItemMutation.mutate();
            }}
          >
            <Field id="oi-kind" label="Kind">
              <Select
                id="oi-kind"
                value={itemKind}
                onChange={(e) => setItemKind(e.target.value as OpeningItemKind)}
              >
                <option value="outstanding_payment">Outstanding payment</option>
                <option value="deposit_in_transit">Deposit in transit</option>
              </Select>
            </Field>
            <Field id="oi-date" label="Date">
              <Input
                id="oi-date"
                type="date"
                value={itemDate}
                onChange={(e) => setItemDateDraft(e.target.value)}
                required
              />
            </Field>
            <Field id="oi-ref" label="Reference">
              <Input
                id="oi-ref"
                value={itemRef}
                onChange={(e) => setItemRef(e.target.value)}
                placeholder="CHQ-101"
              />
            </Field>
            <Field id="oi-desc" label="Description">
              <Input
                id="oi-desc"
                value={itemDesc}
                onChange={(e) => setItemDesc(e.target.value)}
                placeholder="Supplier cheque"
              />
            </Field>
            <Field id="oi-amt" label="Amount">
              <Input
                id="oi-amt"
                value={itemAmount}
                onChange={(e) => setItemAmount(e.target.value)}
                placeholder="0.00"
                required
              />
            </Field>
            <div className="flex items-end">
              <Button
                type="submit"
                className="w-full"
                disabled={addItemMutation.isPending}
              >
                <Plus aria-hidden="true" />
                Add item
              </Button>
            </div>
            <div className="md:col-span-6">
              <ErrorNotice
                error={addItemMutation.error ?? deleteItemMutation.error}
              />
            </div>
          </form>
        )}

        {setup.items.length === 0 ? (
          <p className="border-t border-border p-8 text-center text-sm text-muted-foreground">
            No opening items added.
          </p>
        ) : (
          <Table
            columns={[
              "Kind",
              "Date",
              "Reference",
              "Description",
              { label: "Amount", align: "right" },
              ...(setup.is_activated ? [] : ["Actions"]),
            ]}
          >
            {setup.items.map((item) => (
              <tr key={item.id}>
                <td>
                  {item.kind === "deposit_in_transit"
                    ? "Deposit in transit (+)"
                    : "Outstanding payment (−)"}
                </td>
                <td>{formatDate(item.item_date)}</td>
                <td className="text-muted-foreground">
                  {item.reference || "—"}
                </td>
                <td>{item.description || "—"}</td>
                <td className="text-right tabular-nums">{item.amount}</td>
                {!setup.is_activated && (
                  <td>
                    <Button
                      size="sm"
                      variant="outline"
                      disabled={deleteItemMutation.isPending}
                      onClick={() => deleteItemMutation.mutate(item.id)}
                    >
                      <Trash2 aria-hidden="true" />
                      Remove
                    </Button>
                  </td>
                )}
              </tr>
            ))}
          </Table>
        )}
      </section>

      {activateOpen && (
        <Modal
          title="Activate reconciliation setup"
          close={() => setActivateOpen(false)}
          busy={activateMutation.isPending}
        >
          <p className="text-sm leading-relaxed text-muted-foreground">
            Lock the cutover point on {setup.reconcile_start_date} (
            {setup.reconcile_start_balance})? Future postings to this
            bank&apos;s ledger account dated on or before{" "}
            {setup.reconcile_start_date} will be blocked.
          </p>
          <ErrorNotice error={activateMutation.error} />
          <div className="flex justify-end gap-2">
            <Button
              variant="outline"
              disabled={activateMutation.isPending}
              onClick={() => setActivateOpen(false)}
            >
              Cancel
            </Button>
            <Button
              disabled={activateMutation.isPending}
              onClick={() => activateMutation.mutate()}
            >
              Activate
            </Button>
          </div>
        </Modal>
      )}
    </div>
  );
}
