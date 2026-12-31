"use client";

import Link from "next/link";
import { useRouter } from "next/navigation";
import { useMemo, useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { ArrowLeft, Download, Plus } from "lucide-react";
import { toast } from "sonner";
import {
  AccountingBadge,
  accountingLink,
  ClearedBankLinesNotice,
  customerKey,
  refreshJournal,
  Totals,
} from "@/components/accounting-ui";
import { Loading } from "@/components/chrome";
import {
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
  parseAmount,
} from "@/lib/accounting";
import { api } from "@/lib/api";
import { orderCashAccounts } from "@/lib/banking";
import { formatDate } from "@/lib/dates";
import { text } from "@/lib/i18n";
import type {
  DocumentListFilters,
  ProposedAllocation,
  Receipt,
  SalesInvoice,
} from "@/lib/partners";
import {
  customerPath,
  journalBatchPath,
  journalEntryPath,
  receiptPath,
  routes,
  salesInvoicePath,
} from "@/lib/routes";
import { downloadFile } from "@/lib/utils";

const paymentMethods = [
  ["cash", "Cash"],
  ["bank_transfer", "Bank transfer"],
  ["cheque", "Cheque"],
  ["mobile_money", "Mobile money"],
  ["other", "Other"],
] as const;

export function ReceiptsList() {
  const { company } = useWorkspace();
  return company ? <ReceiptsListBody companyId={company.id} /> : null;
}

function ReceiptsListBody({ companyId }: { companyId: string }) {
  const [page, setPage] = useState(1);
  const [filters, setFilters] = useState<DocumentListFilters>({});
  const customersQuery = useQuery({
    queryKey: ["tenant", companyId, "customers", "picker"],
    queryFn: ({ signal }) => api.customers(1, signal, {}),
  });
  const query = useQuery({
    queryKey: ["tenant", companyId, "receipts", "list", page, filters],
    queryFn: ({ signal }) => api.receipts(page, signal, filters),
  });
  const customerMap = useMemo(
    () =>
      new Map((customersQuery.data?.items ?? []).map((c) => [c.id, c.name])),
    [customersQuery.data],
  );

  return (
    <>
      <PageHeading
        title="Receipts"
        description="Record customer payments, withholding tax, and invoice allocations."
        aside={
          <Button asChild>
            <Link href={routes.newReceipt}>
              <Plus aria-hidden="true" />
              New receipt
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
              status: String(fd.get("status") ?? ""),
              customer_id: String(fd.get("customer_id") ?? ""),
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
          <div className="grid gap-3 sm:grid-cols-2 xl:grid-cols-5">
            <Field id="rct-search" label="Search">
              <Input
                id="rct-search"
                name="q"
                type="search"
                placeholder="Receipt number or reference"
                defaultValue={filters.q ?? ""}
              />
            </Field>
            <Field id="rct-status" label="Status">
              <Select
                id="rct-status"
                name="status"
                defaultValue={filters.status ?? ""}
              >
                <option value="">All statuses</option>
                <option value="draft">Draft</option>
                <option value="posted">Posted</option>
                <option value="void">Void</option>
              </Select>
            </Field>
            <Field id="rct-customer" label="Customer">
              <Select
                id="rct-customer"
                name="customer_id"
                defaultValue={filters.customer_id ?? ""}
              >
                <option value="">All customers</option>
                {(customersQuery.data?.items ?? []).map((c) => (
                  <option key={c.id} value={c.id}>
                    {c.code} · {c.name}
                  </option>
                ))}
              </Select>
            </Field>
            <Field id="rct-from" label="From date">
              <Input
                id="rct-from"
                name="from"
                type="date"
                defaultValue={filters.from ?? ""}
              />
            </Field>
            <Field id="rct-to" label="Through date">
              <Input
                id="rct-to"
                name="to"
                type="date"
                defaultValue={filters.to ?? ""}
              />
            </Field>
          </div>
          <div className="flex flex-wrap items-center gap-2">
            <Button type="submit" variant="outline">
              Apply filters
            </Button>
            <Button type="reset" variant="ghost">
              Clear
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
              No receipts match these filters.
            </p>
          ) : (
            <Table
              columns={[
                "Receipt",
                "Customer",
                "Date",
                "Method",
                { label: "Received", align: "right" },
                { label: "Unapplied", align: "right" },
                "Status",
              ]}
            >
              {query.data.items.map((r: Receipt) => (
                <tr key={r.id} className="hover:bg-muted/40">
                  <td className="whitespace-nowrap">
                    <Link href={receiptPath(r.id)} className={accountingLink}>
                      {r.receipt_number ?? "Draft receipt"}
                    </Link>
                  </td>
                  <td className="min-w-36 wrap-break-word">
                    {customerMap.get(r.customer_id) ?? r.customer_id}
                  </td>
                  <td className="whitespace-nowrap">
                    {formatDate(r.receipt_date)}
                  </td>
                  <td className="capitalize">
                    {r.payment_method.replace("_", " ")}
                  </td>
                  <td className="text-right tabular-nums">
                    {r.amount_received}
                  </td>
                  <td className="text-right tabular-nums">
                    {r.unapplied_amount}
                  </td>
                  <td>
                    <AccountingBadge status={r.status} />
                  </td>
                </tr>
              ))}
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

export function ReceiptEditor({ id }: { id?: string }) {
  const { company, role } = useWorkspace();
  if (!company) return null;
  return (
    <ReceiptEditorBody
      companyId={company.id}
      postingMode={company.posting_mode}
      isAdmin={role === "admin"}
      id={id}
    />
  );
}

function ReceiptEditorBody({
  companyId,
  postingMode,
  isAdmin,
  id,
}: {
  companyId: string;
  postingMode: "realtime" | "batch";
  isAdmin: boolean;
  id?: string;
}) {
  const router = useRouter();
  const client = useQueryClient();
  const today = new Date().toISOString().slice(0, 10);

  const existingQuery = useQuery({
    queryKey: ["tenant", companyId, "receipts", "detail", id],
    queryFn: ({ signal }) => api.receipt(id!, signal),
    enabled: Boolean(id),
  });
  const customersQuery = useQuery({
    queryKey: ["tenant", companyId, "customers", "active"],
    queryFn: ({ signal }) => api.customers(1, signal, { is_active: "true" }),
  });
  const accountsQuery = useQuery({
    queryKey: ["tenant", companyId, "accounts", "active"],
    queryFn: ({ signal }) => api.accounts(1, signal),
  });
  const taxRatesQuery = useQuery({
    queryKey: ["tenant", companyId, "tax-rates"],
    queryFn: ({ signal }) => api.taxRates(1, signal),
  });
  const batchesQuery = useQuery({
    queryKey: ["tenant", companyId, "journal-batches", "open"],
    queryFn: ({ signal }) => api.journalBatches(1, signal, "open"),
    enabled: postingMode === "batch",
  });

  const existing = existingQuery.data;
  const [customerId, setCustomerId] = useState("");
  const [receiptDate, setReceiptDate] = useState(today);
  const [accountId, setAccountId] = useState("");
  const [paymentMethod, setPaymentMethod] = useState("cash");
  const [reference, setReference] = useState("");
  const [notes, setNotes] = useState("");
  const [amountReceived, setAmountReceived] = useState("");
  const [withholdingAmount, setWithholdingAmount] = useState("0.00");
  const [forceWithholding, setForceWithholding] = useState(false);
  const [allocMap, setAllocMap] = useState<Record<string, string>>({});
  const [batchId, setBatchId] = useState("");
  const [hydratedId, setHydratedId] = useState<string | null>(null);
  const [formError, setFormError] = useState<Error | null>(null);

  if (existing && hydratedId !== existing.id) {
    setHydratedId(existing.id);
    setCustomerId(existing.customer_id);
    setReceiptDate(existing.receipt_date);
    setAccountId(existing.account_id);
    setPaymentMethod(existing.payment_method);
    setReference(existing.reference);
    setNotes(existing.notes);
    setAmountReceived(existing.amount_received);
    setWithholdingAmount(existing.withholding_amount);
    setForceWithholding(existing.force_withholding);
    const nextMap: Record<string, string> = {};
    for (const a of existing.allocations ?? []) {
      nextMap[a.invoice_id] = a.amount;
    }
    setAllocMap(nextMap);
  }

  const openInvoicesQuery = useQuery({
    queryKey: [
      "tenant",
      companyId,
      "sales-invoices",
      "open-for-customer",
      customerId,
    ],
    queryFn: ({ signal }) =>
      api.salesInvoices(1, signal, {
        status: "posted",
        customer_id: customerId,
      }),
    enabled: Boolean(customerId),
  });

  const openInvoices = useMemo(
    () =>
      (openInvoicesQuery.data?.items ?? [])
        .filter((inv) => decimalCents(inv.balance_due) > BigInt(0))
        .sort((a, b) => a.due_date.localeCompare(b.due_date)),
    [openInvoicesQuery.data],
  );

  const customers = customersQuery.data?.items ?? [];
  const selectedCustomer = customers.find((c) => c.id === customerId);
  const bankAccountsQuery = useQuery({
    queryKey: ["tenant", companyId, "bank-accounts", "all"],
    queryFn: ({ signal }) => api.allBankAccounts(signal),
  });
  const cashAccounts = useMemo(
    () =>
      orderCashAccounts(
        accountsQuery.data?.items ?? [],
        bankAccountsQuery.data ?? [],
      ),
    [accountsQuery.data, bankAccountsQuery.data],
  );
  const whtRates = useMemo(
    () =>
      (taxRatesQuery.data?.items ?? []).filter(
        (r) => r.is_active && r.kind === "withholding",
      ),
    [taxRatesQuery.data],
  );

  const receivedCents = parseAmount(amountReceived) ?? BigInt(0);
  const whtCents = parseAmount(withholdingAmount) ?? BigInt(0);
  const totalSettledCents = receivedCents + whtCents;
  const allocatedCents = useMemo(() => {
    let sum = BigInt(0);
    for (const val of Object.values(allocMap)) {
      const c = parseAmount(val);
      if (c && c > BigInt(0)) sum += c;
    }
    return sum;
  }, [allocMap]);
  const unappliedCents = totalSettledCents - allocatedCents;

  const suggestWHT = (custId: string, amtStr: string) => {
    const cust = customers.find((c) => c.id === custId);
    const base = parseAmount(amtStr);
    if (!cust?.is_withholding_agent || !base || whtRates.length === 0) return;
    const rate = parseAmount(whtRates[0].rate);
    if (!rate) return;
    // Suggest standard withholding amount from active withholding rate
    const suggested = (base * rate + BigInt(5000)) / BigInt(10000);
    setWithholdingAmount(formatCents(suggested));
  };

  const allocateOldestFirst = () => {
    let remaining = totalSettledCents;
    const next: Record<string, string> = {};
    for (const inv of openInvoices) {
      if (remaining <= BigInt(0)) break;
      const due = decimalCents(inv.balance_due);
      const take = remaining < due ? remaining : due;
      if (take > BigInt(0)) {
        next[inv.id] = formatCents(take);
        remaining -= take;
      }
    }
    setAllocMap(next);
  };

  const saveMutation = useMutation({
    mutationFn: async (mode: "draft" | "post" | "batch") => {
      setFormError(null);
      if (!customerId) throw new Error("Select a customer.");
      if (!accountId) throw new Error("Select a deposit account.");
      const rec = parseAmount(amountReceived);
      const wht = parseAmount(withholdingAmount || "0.00");
      if (
        rec === null ||
        rec < BigInt(0) ||
        wht === null ||
        wht < BigInt(0) ||
        rec + wht <= BigInt(0)
      ) {
        throw new Error(`Enter a valid amount (${amountInputHint}).`);
      }
      const allocations: ProposedAllocation[] = [];
      for (const [invoice_id, amt] of Object.entries(allocMap)) {
        const c = parseAmount(amt);
        if (c && c > BigInt(0)) {
          allocations.push({ invoice_id, amount: formatCents(c) });
        }
      }
      const payload = {
        customer_id: customerId,
        receipt_date: receiptDate,
        account_id: accountId,
        payment_method: paymentMethod,
        reference,
        notes,
        amount_received: formatCents(rec),
        withholding_amount: formatCents(wht),
        force_withholding: isAdmin ? forceWithholding : false,
        allocations,
      };
      const saved = id
        ? await api.updateReceipt(id, {
            ...payload,
            version: existing!.version,
          })
        : await api.createReceipt(payload);

      if (mode === "post") {
        const posted = await api.postReceipt(saved.id);
        return { dest: receiptPath(posted.id), msg: "Receipt posted" };
      }
      if (mode === "batch") {
        if (!batchId) throw new Error("Select an open batch.");
        await api.addJournalBatchItem(batchId, "receipt", saved.id);
        return {
          dest: journalBatchPath(batchId),
          msg: "Added receipt to batch",
        };
      }
      return { dest: receiptPath(saved.id), msg: "Receipt saved" };
    },
    onSuccess: async ({ dest, msg }) => {
      await client.invalidateQueries({
        queryKey: ["tenant", companyId, "receipts"],
      });
      toast.success(msg);
      router.push(dest);
    },
    onError: (err) => setFormError(err),
  });

  if (
    (id && existingQuery.isPending) ||
    customersQuery.isPending ||
    accountsQuery.isPending
  ) {
    return <Loading />;
  }

  return (
    <div className="space-y-6">
      <PageHeading
        title={id ? "Edit draft receipt" : "New receipt"}
        aside={
          <Button asChild variant="outline">
            <Link href={id ? receiptPath(id) : routes.receipts}>
              <ArrowLeft aria-hidden="true" />
              Back
            </Link>
          </Button>
        }
      />
      <ErrorNotice error={formError} />
      <Panel>
        <div className="grid gap-4 md:grid-cols-3">
          <Field id="rct-cust" label="Customer">
            <Select
              id="rct-cust"
              value={customerId}
              onChange={(e) => {
                setCustomerId(e.target.value);
                setAllocMap({});
                suggestWHT(e.target.value, amountReceived);
              }}
            >
              <option value="">Select customer</option>
              {customers.map((c) => (
                <option key={c.id} value={c.id}>
                  {c.code} · {c.name}
                </option>
              ))}
            </Select>
          </Field>
          <Field id="rct-date" label="Receipt date">
            <Input
              id="rct-date"
              type="date"
              value={receiptDate}
              onChange={(e) => setReceiptDate(e.target.value)}
            />
          </Field>
          <Field id="rct-acct" label="Deposit account">
            <Select
              id="rct-acct"
              value={accountId}
              onChange={(e) => setAccountId(e.target.value)}
            >
              <option value="">Select cash or bank account</option>
              {cashAccounts.map((a) => (
                <option key={a.id} value={a.id}>
                  {a.label}
                </option>
              ))}
            </Select>
          </Field>
          <Field id="rct-method" label="Payment method">
            <Select
              id="rct-method"
              value={paymentMethod}
              onChange={(e) => setPaymentMethod(e.target.value)}
            >
              {paymentMethods.map(([val, lbl]) => (
                <option key={val} value={val}>
                  {lbl}
                </option>
              ))}
            </Select>
          </Field>
          <Field id="rct-amt" label="Amount received">
            <Input
              id="rct-amt"
              value={amountReceived}
              onChange={(e) => {
                setAmountReceived(e.target.value);
                suggestWHT(customerId, e.target.value);
              }}
              placeholder="0.00"
            />
          </Field>
          <Field id="rct-wht" label="Withholding amount">
            <Input
              id="rct-wht"
              value={withholdingAmount}
              onChange={(e) => setWithholdingAmount(e.target.value)}
              placeholder="0.00"
            />
          </Field>
          <Field id="rct-ref" label="Reference">
            <Input
              id="rct-ref"
              value={reference}
              onChange={(e) => setReference(e.target.value)}
              placeholder="Check or transfer ref"
            />
          </Field>
          <div className="md:col-span-2">
            <Field id="rct-notes" label="Notes">
              <Textarea
                id="rct-notes"
                rows={2}
                value={notes}
                onChange={(e) => setNotes(e.target.value)}
              />
            </Field>
          </div>
          {isAdmin &&
            selectedCustomer &&
            !selectedCustomer.is_withholding_agent && (
              <label className="flex items-center gap-2 text-sm">
                <input
                  type="checkbox"
                  checked={forceWithholding}
                  onChange={(e) => setForceWithholding(e.target.checked)}
                />
                Allow withholding override (Admin)
              </label>
            )}
        </div>
      </Panel>

      <Panel>
        <div className="mb-3 flex flex-wrap items-center justify-between gap-2">
          <h2 className="text-base font-semibold">Invoice allocations</h2>
          <Button
            type="button"
            variant="outline"
            size="sm"
            disabled={
              openInvoices.length === 0 || totalSettledCents <= BigInt(0)
            }
            onClick={allocateOldestFirst}
          >
            Allocate oldest first
          </Button>
        </div>
        <div className="mb-3 flex flex-wrap gap-6 text-sm">
          <span>Total settled: {formatCents(totalSettledCents)}</span>
          <span>Allocated: {formatCents(allocatedCents)}</span>
          <span className="font-medium">
            Unapplied remainder: {formatCents(unappliedCents)}
          </span>
        </div>
        {!customerId ? (
          <p className="text-sm text-muted-foreground">
            Select a customer to view open invoices.
          </p>
        ) : openInvoices.length === 0 ? (
          <p className="text-sm text-muted-foreground">
            No open posted invoices for this customer. The receipt will remain
            unapplied.
          </p>
        ) : (
          <Table
            columns={[
              "Invoice",
              "Due date",
              { label: "Total", align: "right" },
              { label: "Balance due", align: "right" },
              { label: "Allocate", align: "right" },
            ]}
          >
            {openInvoices.map((inv: SalesInvoice) => (
              <tr key={inv.id}>
                <td>{inv.invoice_number ?? inv.id}</td>
                <td className="whitespace-nowrap">
                  {formatDate(inv.due_date)}
                </td>
                <td className="text-right tabular-nums">{inv.total}</td>
                <td className="text-right tabular-nums">{inv.balance_due}</td>
                <td className="w-40 text-right">
                  <Input
                    aria-label={`Allocate ${inv.invoice_number ?? inv.id}`}
                    className="text-right tabular-nums"
                    value={allocMap[inv.id] ?? ""}
                    onChange={(e) =>
                      setAllocMap((prev) => ({
                        ...prev,
                        [inv.id]: e.target.value,
                      }))
                    }
                    placeholder="0.00"
                  />
                </td>
              </tr>
            ))}
          </Table>
        )}
      </Panel>

      <div className="flex flex-wrap items-center justify-end gap-3">
        <Button
          type="button"
          variant="outline"
          disabled={saveMutation.isPending}
          onClick={() => saveMutation.mutate("draft")}
        >
          Save draft
        </Button>
        {postingMode === "batch" ? (
          <>
            <div className="w-56">
              <Select
                aria-label="Open batch"
                value={batchId}
                onChange={(e) => setBatchId(e.target.value)}
              >
                <option value="">Select open batch</option>
                {(batchesQuery.data?.items ?? []).map((b) => (
                  <option key={b.id} value={b.id}>
                    {b.batch_number} · {b.name}
                  </option>
                ))}
              </Select>
            </div>
            <Button
              type="button"
              disabled={saveMutation.isPending}
              onClick={() => saveMutation.mutate("batch")}
            >
              Add to batch
            </Button>
          </>
        ) : (
          <Button
            type="button"
            disabled={saveMutation.isPending}
            onClick={() => saveMutation.mutate("post")}
          >
            Save and post
          </Button>
        )}
      </div>
    </div>
  );
}

export function ReceiptDetailView({ id }: { id: string }) {
  const { company, role } = useWorkspace();
  return company ? (
    <ReceiptDetailBody
      companyId={company.id}
      isAdmin={role === "admin"}
      id={id}
    />
  ) : null;
}

function ReceiptDetailBody({
  companyId,
  isAdmin,
  id,
}: {
  companyId: string;
  isAdmin: boolean;
  id: string;
}) {
  const router = useRouter();
  const client = useQueryClient();
  const [voidOpen, setVoidOpen] = useState(false);
  const [voidReason, setVoidReason] = useState("");
  const [voidDate, setVoidDate] = useState("");
  const [allocMap, setAllocMap] = useState<Record<string, string>>({});

  const query = useQuery({
    queryKey: ["tenant", companyId, "receipts", "detail", id],
    queryFn: ({ signal }) => api.receipt(id, signal),
  });
  const rct = query.data;
  const openInvoicesQuery = useQuery({
    queryKey: [
      "tenant",
      companyId,
      "sales-invoices",
      "open-for-customer",
      rct?.customer_id,
    ],
    queryFn: ({ signal }) =>
      api.salesInvoices(1, signal, {
        status: "posted",
        customer_id: rct!.customer_id,
      }),
    enabled: Boolean(
      rct &&
      rct.status === "posted" &&
      decimalCents(rct.unapplied_amount) > BigInt(0),
    ),
  });

  const action = useMutation({
    mutationFn: async (op: "post" | "void" | "delete") => {
      if (op === "post") return api.postReceipt(id);
      if (op === "void")
        return api.voidReceipt(id, {
          reason: voidReason,
          void_date: voidDate.trim() || undefined,
        });
      await api.deleteReceipt(id);
      return null;
    },
    onSuccess: async (res, op) => {
      await client.invalidateQueries({
        queryKey: ["tenant", companyId, "receipts"],
      });
      if (op === "delete") {
        toast.success("Draft deleted");
        router.push(routes.receipts);
        return;
      }
      if (res) {
        client.setQueryData(
          ["tenant", companyId, "receipts", "detail", id],
          res,
        );
        await refreshJournal(client, companyId);
        await client.invalidateQueries({
          queryKey: customerKey(companyId, res.customer_id),
        });
      }
      setVoidOpen(false);
      toast.success(op === "post" ? "Receipt posted" : "Receipt voided");
    },
  });

  const applyAlloc = useMutation({
    mutationFn: async () => {
      const allocations: ProposedAllocation[] = [];
      for (const [invoice_id, amt] of Object.entries(allocMap)) {
        const c = parseAmount(amt);
        if (c && c > BigInt(0))
          allocations.push({ invoice_id, amount: formatCents(c) });
      }
      if (allocations.length === 0) {
        throw new Error("Enter at least one allocation amount.");
      }
      let latest = await api.allocateReceipt(id, allocations[0]);
      for (const allocation of allocations.slice(1)) {
        latest = await api.allocateReceipt(id, allocation);
      }
      return latest;
    },
    onSuccess: async (res) => {
      client.setQueryData(["tenant", companyId, "receipts", "detail", id], res);
      setAllocMap({});
      await client.invalidateQueries({
        queryKey: customerKey(companyId, res.customer_id),
      });
      toast.success("Allocations applied");
    },
  });

  const reverseAlloc = useMutation({
    mutationFn: (allocId: string) => api.reverseAllocation(allocId),
    onSuccess: async () => {
      await query.refetch();
      if (rct)
        await client.invalidateQueries({
          queryKey: customerKey(companyId, rct.customer_id),
        });
      toast.success("Allocation reversed");
    },
  });

  const download = useMutation({
    mutationFn: () => api.receiptPDF(id),
    onSuccess: (file) =>
      downloadFile(
        file,
        rct?.receipt_number
          ? `${rct.receipt_number}.pdf`
          : `draft-receipt-${id.slice(0, 8)}.pdf`,
      ),
  });

  if (query.isPending) return <Loading />;
  if (query.isError)
    return (
      <ErrorState error={query.error} retry={() => void query.refetch()} />
    );
  if (!rct) return null;

  const openInvoices = (openInvoicesQuery.data?.items ?? []).filter(
    (inv) => decimalCents(inv.balance_due) > BigInt(0),
  );

  return (
    <>
      <Link
        href={routes.receipts}
        className={`${accountingLink} mb-3 inline-flex items-center gap-2 text-sm`}
      >
        <ArrowLeft aria-hidden="true" className="size-4" />
        Back to receipts
      </Link>
      <div className="space-y-6">
        <Panel className="space-y-5">
          <div className="flex flex-wrap items-start justify-between gap-4">
            <div>
              <div className="flex flex-wrap items-center gap-2">
                <h1 className="text-2xl font-bold tracking-tight">
                  {rct.receipt_number ?? "Draft receipt"}
                </h1>
                <AccountingBadge status={rct.status} />
              </div>
              <p className="mt-1 text-sm text-muted-foreground">
                Customer receipt summary, ledger link, and invoice allocations.
              </p>
            </div>
          </div>
          <dl className="grid gap-4 text-sm sm:grid-cols-2 lg:grid-cols-4">
            <div>
              <dt className="text-xs text-muted-foreground">Receipt date</dt>
              <dd className="mt-1 font-semibold">
                {formatDate(rct.receipt_date)}
              </dd>
            </div>
            <div>
              <dt className="text-xs text-muted-foreground">Payment method</dt>
              <dd className="mt-1 font-semibold capitalize">
                {rct.payment_method.replace("_", " ")}
              </dd>
            </div>
            <div>
              <dt className="text-xs text-muted-foreground">Reference</dt>
              <dd className="mt-1">{rct.reference || text.none}</dd>
            </div>
            <div>
              <dt className="text-xs text-muted-foreground">Customer</dt>
              <dd className="mt-1">
                <Link
                  href={customerPath(rct.customer_id)}
                  className={accountingLink}
                >
                  Customer profile
                </Link>
              </dd>
            </div>
            {rct.journal_entry_id && (
              <div>
                <dt className="text-xs text-muted-foreground">Journal entry</dt>
                <dd className="mt-1">
                  <Link
                    href={journalEntryPath(rct.journal_entry_id)}
                    className={accountingLink}
                  >
                    Journal entry
                  </Link>
                </dd>
              </div>
            )}
          </dl>
          <div className="flex flex-wrap gap-2">
            <Button
              size="sm"
              variant="outline"
              onClick={() => download.mutate()}
              disabled={download.isPending}
            >
              <Download aria-hidden="true" />
              Download PDF
            </Button>
            {rct.status === "draft" && (
              <>
                <Button asChild size="sm" variant="outline">
                  <Link href={`${receiptPath(id)}/edit`}>Edit</Link>
                </Button>
                <Button
                  size="sm"
                  onClick={() => action.mutate("post")}
                  disabled={action.isPending}
                >
                  Post
                </Button>
                <Button
                  size="sm"
                  variant="outline"
                  onClick={() => action.mutate("delete")}
                  disabled={action.isPending}
                >
                  Delete draft
                </Button>
              </>
            )}
            {rct.status === "posted" && isAdmin && (
              <Button
                size="sm"
                variant="outline"
                onClick={() => {
                  action.reset();
                  setVoidOpen(true);
                }}
              >
                Void
              </Button>
            )}
          </div>
          {rct.void_reason && (
            <p className="text-sm text-muted-foreground">
              Voided for this reason: {rct.void_reason}
            </p>
          )}
          <ErrorNotice
            error={
              action.error ??
              applyAlloc.error ??
              reverseAlloc.error ??
              download.error
            }
          />
          <Totals
            label="Receipt totals"
            values={[
              { label: "Amount received", amount: rct.amount_received },
              { label: "Withholding tax", amount: rct.withholding_amount },
              { label: "Total settled", amount: rct.total_settled },
              { label: "Allocated", amount: rct.amount_allocated },
              { label: "Unapplied", amount: rct.unapplied_amount },
            ]}
          />
        </Panel>
        <section className="overflow-hidden rounded-xl border border-border bg-card shadow-xs">
          <h2 className="px-4 py-4 text-lg font-semibold">Allocations</h2>
          {(rct.allocations ?? []).length === 0 ? (
            <p className="border-t border-border p-8 text-center text-sm text-muted-foreground">
              No allocations yet.
            </p>
          ) : (
            <Table
              columns={[
                "Invoice",
                "Applied on",
                { label: "Amount", align: "right" },
                "Status",
                "Actions",
              ]}
            >
              {(rct.allocations ?? []).map((a) => (
                <tr key={a.id} className="hover:bg-muted/40">
                  <td>
                    <Link
                      href={salesInvoicePath(a.invoice_id)}
                      className={accountingLink}
                    >
                      {a.invoice_id.slice(0, 8)}
                    </Link>
                  </td>
                  <td>{a.applied_on ? formatDate(a.applied_on) : text.none}</td>
                  <td className="text-right tabular-nums">{a.amount}</td>
                  <td>
                    <AccountingBadge
                      status={
                        a.status === "active"
                          ? "posted"
                          : a.status === "reversed"
                            ? "void"
                            : "draft"
                      }
                    />
                  </td>
                  <td>
                    {a.status === "active" && rct.status === "posted" && (
                      <Button
                        size="sm"
                        variant="outline"
                        disabled={reverseAlloc.isPending}
                        onClick={() => reverseAlloc.mutate(a.id)}
                      >
                        Reverse
                      </Button>
                    )}
                  </td>
                </tr>
              ))}
            </Table>
          )}
        </section>

        {rct.status === "posted" &&
          decimalCents(rct.unapplied_amount) > BigInt(0) &&
          openInvoices.length > 0 && (
            <section className="overflow-hidden rounded-xl border border-border bg-card shadow-xs">
              <div className="flex flex-wrap items-center justify-between gap-2 px-4 py-4">
                <h2 className="text-lg font-semibold">
                  Apply unapplied amount
                </h2>
                <Button
                  size="sm"
                  onClick={() => applyAlloc.mutate()}
                  disabled={applyAlloc.isPending}
                >
                  Apply allocations
                </Button>
              </div>
              <Table
                columns={[
                  "Invoice",
                  "Due date",
                  { label: "Balance due", align: "right" },
                  { label: "Allocate", align: "right" },
                ]}
              >
                {openInvoices.map((inv) => (
                  <tr key={inv.id} className="hover:bg-muted/40">
                    <td>{inv.invoice_number ?? inv.id}</td>
                    <td>{formatDate(inv.due_date)}</td>
                    <td className="text-right tabular-nums">
                      {inv.balance_due}
                    </td>
                    <td className="w-40 text-right">
                      <Input
                        className="text-right tabular-nums"
                        value={allocMap[inv.id] ?? ""}
                        onChange={(e) =>
                          setAllocMap((prev) => ({
                            ...prev,
                            [inv.id]: e.target.value,
                          }))
                        }
                        placeholder="0.00"
                      />
                    </td>
                  </tr>
                ))}
              </Table>
            </section>
          )}
      </div>

      {voidOpen && (
        <Modal
          title="Void receipt"
          close={() => setVoidOpen(false)}
          busy={action.isPending}
        >
          <form
            className="space-y-4"
            onSubmit={(e) => {
              e.preventDefault();
              action.mutate("void");
            }}
          >
            <p className="text-sm text-muted-foreground">
              Reverse this posted receipt in the ledger. Active allocations must
              be reversed first.
            </p>
            <Field id="void-rct-date" label="Void date">
              <Input
                id="void-rct-date"
                type="date"
                value={voidDate}
                onChange={(e) => setVoidDate(e.target.value)}
              />
              <p className="text-xs text-muted-foreground">
                Leave blank to use today’s UTC date.
              </p>
            </Field>
            <Field id="void-rct-reason" label="Reason">
              <Input
                id="void-rct-reason"
                value={voidReason}
                onChange={(e) => setVoidReason(e.target.value)}
              />
            </Field>
            <ClearedBankLinesNotice
              error={action.error}
              glAccountId={rct.account_id}
            />
            <div className="flex justify-end gap-2">
              <Button
                type="button"
                variant="outline"
                onClick={() => setVoidOpen(false)}
              >
                Cancel
              </Button>
              <Button type="submit" disabled={action.isPending}>
                Void receipt
              </Button>
            </div>
          </form>
        </Modal>
      )}
    </>
  );
}
