"use client";

import Link from "next/link";
import { useRouter } from "next/navigation";
import { useMemo, useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { ArrowLeft, Plus } from "lucide-react";
import { toast } from "sonner";
import {
  AccountingBadge,
  accountingLink,
  refundKey,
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
import { amountInputHint, decimalCents, parseAmount } from "@/lib/accounting";
import { api } from "@/lib/api";
import { orderCashAccounts } from "@/lib/banking";
import { formatDate } from "@/lib/dates";
import { text } from "@/lib/i18n";
import type { Refund, RefundFilters } from "@/lib/partners";
import {
  creditNotePath,
  customerPath,
  debitNotePath,
  journalBatchPath,
  journalEntryPath,
  receiptPath,
  refundPath,
  routes,
  vendorPath,
  vendorPaymentPath,
} from "@/lib/routes";

const paymentMethods = [
  ["cash", "Cash"],
  ["bank_transfer", "Bank transfer"],
  ["cheque", "Cheque"],
  ["mobile_money", "Mobile money"],
  ["other", "Other"],
] as const;

export function RefundsList() {
  const { company } = useWorkspace();
  return company ? <RefundsListBody companyId={company.id} /> : null;
}

function RefundsListBody({ companyId }: { companyId: string }) {
  const [page, setPage] = useState(1);
  const [filters, setFilters] = useState<RefundFilters>({});
  const query = useQuery({
    queryKey: ["tenant", companyId, "refunds", "list", page, filters],
    queryFn: ({ signal }) => api.refunds(page, signal, filters),
  });

  return (
    <>
      <PageHeading
        title="Refunds"
        description="Refund unapplied customer receipts/credit notes or vendor payments/debit notes."
        aside={
          <Button asChild>
            <Link href={routes.newRefund}>
              <Plus aria-hidden="true" />
              New refund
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
              direction: String(fd.get("direction") ?? ""),
              status: String(fd.get("status") ?? ""),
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
            <Field id="rf-q" label="Search">
              <Input
                id="rf-q"
                name="q"
                type="search"
                defaultValue={filters.q ?? ""}
              />
            </Field>
            <Field id="rf-dir" label="Direction">
              <Select
                id="rf-dir"
                name="direction"
                defaultValue={filters.direction ?? ""}
              >
                <option value="">All directions</option>
                <option value="customer">Customer</option>
                <option value="vendor">Vendor</option>
              </Select>
            </Field>
            <Field id="rf-status" label="Status">
              <Select
                id="rf-status"
                name="status"
                defaultValue={filters.status ?? ""}
              >
                <option value="">All statuses</option>
                <option value="draft">Draft</option>
                <option value="posted">Posted</option>
                <option value="void">Void</option>
              </Select>
            </Field>
            <Field id="rf-from" label="From date">
              <Input
                id="rf-from"
                name="from"
                type="date"
                defaultValue={filters.from ?? ""}
              />
            </Field>
            <Field id="rf-to" label="To date">
              <Input
                id="rf-to"
                name="to"
                type="date"
                defaultValue={filters.to ?? ""}
              />
            </Field>
          </div>
          <div className="flex gap-2">
            <Button type="submit" variant="outline" size="sm">
              Apply filters
            </Button>
            <Button type="reset" variant="ghost" size="sm">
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
              No refunds found.
            </p>
          ) : (
            <Table
              columns={[
                "Refund",
                "Direction",
                "Date",
                "Method",
                { label: "Amount", align: "right" },
                "Status",
              ]}
            >
              {query.data.items.map((rf: Refund) => (
                <tr key={rf.id} className="hover:bg-muted/40">
                  <td>
                    <Link href={refundPath(rf.id)} className={accountingLink}>
                      {rf.refund_number ?? "Draft refund"}
                    </Link>
                  </td>
                  <td className="capitalize">{rf.direction}</td>
                  <td className="whitespace-nowrap">
                    {formatDate(rf.refund_date)}
                  </td>
                  <td className="capitalize">
                    {rf.payment_method.replaceAll("_", " ")}
                  </td>
                  <td className="text-right tabular-nums">{rf.amount}</td>
                  <td>
                    <AccountingBadge status={rf.status} />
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

export function RefundForm({ id }: { id?: string }) {
  const { company } = useWorkspace();
  return company ? (
    <RefundFormBody
      companyId={company.id}
      postingMode={company.posting_mode}
      id={id}
    />
  ) : null;
}

function RefundFormBody({
  companyId,
  postingMode,
  id,
}: {
  companyId: string;
  postingMode: "realtime" | "batch";
  id?: string;
}) {
  const router = useRouter();
  const client = useQueryClient();
  const today = new Date().toISOString().slice(0, 10);

  const existing = useQuery({
    queryKey: refundKey(companyId, id ?? ""),
    queryFn: ({ signal }) => api.refund(id!, signal),
    enabled: !!id,
  });

  if (id && existing.isPending) return <Loading />;
  if (id && existing.isError) {
    return (
      <ErrorState
        error={existing.error}
        retry={() => void existing.refetch()}
      />
    );
  }
  if (existing.data && existing.data.status !== "draft") {
    return (
      <Panel>
        <p className="mb-3 text-sm">This refund is not a draft.</p>
        <Link href={refundPath(existing.data.id)} className={accountingLink}>
          View refund
        </Link>
      </Panel>
    );
  }

  return (
    <RefundEditor
      key={existing.data?.id ?? "new"}
      companyId={companyId}
      postingMode={postingMode}
      today={today}
      existing={existing.data}
      onDone={(savedId) => {
        void refreshJournal(client, companyId);
        router.push(refundPath(savedId));
      }}
      onAddedToBatch={(batchId) => {
        void refreshJournal(client, companyId);
        router.push(journalBatchPath(batchId));
      }}
    />
  );
}

type SourceOption = {
  key: string;
  kind: "receipt" | "credit_note" | "vendor_payment" | "debit_note";
  id: string;
  label: string;
  remaining: string;
};

function RefundEditor({
  companyId,
  postingMode,
  today,
  existing,
  onDone,
  onAddedToBatch,
}: {
  companyId: string;
  postingMode: "realtime" | "batch";
  today: string;
  existing?: Refund;
  onDone: (id: string) => void;
  onAddedToBatch: (batchId: string) => void;
}) {
  const [direction, setDirection] = useState<"customer" | "vendor">(
    existing?.direction ?? "vendor",
  );
  const [partnerId, setPartnerId] = useState(
    existing?.direction === "customer"
      ? (existing.customer_id ?? "")
      : (existing?.vendor_id ?? ""),
  );
  const [sourceKey, setSourceKey] = useState(() => {
    if (!existing) return "";
    if (existing.source_receipt_id)
      return `receipt:${existing.source_receipt_id}`;
    if (existing.source_credit_note_id)
      return `credit_note:${existing.source_credit_note_id}`;
    if (existing.source_payment_id)
      return `vendor_payment:${existing.source_payment_id}`;
    if (existing.source_debit_note_id)
      return `debit_note:${existing.source_debit_note_id}`;
    return "";
  });
  const [refundDate, setRefundDate] = useState(existing?.refund_date ?? today);
  const [accountId, setAccountId] = useState(existing?.account_id ?? "");
  const [method, setMethod] = useState(
    existing?.payment_method ?? "bank_transfer",
  );
  const [reference, setReference] = useState(existing?.reference ?? "");
  const [amount, setAmount] = useState(existing?.amount ?? "");
  const [notes, setNotes] = useState(existing?.notes ?? "");
  const [batchId, setBatchId] = useState("");
  const [formError, setFormError] = useState<Error | null>(null);

  const customersQuery = useQuery({
    queryKey: ["tenant", companyId, "customers", "all"],
    queryFn: ({ signal }) => api.allCustomers(signal),
    enabled: direction === "customer",
  });
  const vendorsQuery = useQuery({
    queryKey: ["tenant", companyId, "vendors", "all"],
    queryFn: ({ signal }) => api.allVendors(signal),
    enabled: direction === "vendor",
  });
  const accountsQuery = useQuery({
    queryKey: ["tenant", companyId, "accounts", "all"],
    queryFn: ({ signal }) => api.allAccounts(signal),
  });
  const batchesQuery = useQuery({
    queryKey: ["tenant", companyId, "journal-batches", "open"],
    queryFn: ({ signal }) => api.openJournalBatches(signal),
    enabled: postingMode === "batch" && !existing,
  });

  const receiptsQuery = useQuery({
    queryKey: ["tenant", companyId, "receipts", "refund-src", partnerId],
    queryFn: ({ signal }) =>
      api.allReceipts(signal, { customer_id: partnerId, status: "posted" }),
    enabled: direction === "customer" && !!partnerId,
    staleTime: 0,
  });
  const creditNotesQuery = useQuery({
    queryKey: ["tenant", companyId, "credit-notes", "refund-src", partnerId],
    queryFn: ({ signal }) =>
      api.allCreditNotes(signal, { customer_id: partnerId, status: "posted" }),
    enabled: direction === "customer" && !!partnerId,
    staleTime: 0,
  });
  const paymentsQuery = useQuery({
    queryKey: ["tenant", companyId, "vendor-payments", "refund-src", partnerId],
    queryFn: ({ signal }) =>
      api.allVendorPayments(signal, { vendor_id: partnerId, status: "posted" }),
    enabled: direction === "vendor" && !!partnerId,
    staleTime: 0,
  });
  const debitNotesQuery = useQuery({
    queryKey: ["tenant", companyId, "debit-notes", "refund-src", partnerId],
    queryFn: ({ signal }) =>
      api.allDebitNotes(signal, { vendor_id: partnerId, status: "posted" }),
    enabled: direction === "vendor" && !!partnerId,
    staleTime: 0,
  });

  const bankAccountsQuery = useQuery({
    queryKey: ["tenant", companyId, "bank-accounts", "all"],
    queryFn: ({ signal }) => api.allBankAccounts(signal),
  });
  const cashAccounts = useMemo(
    () =>
      orderCashAccounts(
        accountsQuery.data ?? [],
        bankAccountsQuery.data ?? [],
        { requirePostable: true },
      ),
    [accountsQuery.data, bankAccountsQuery.data],
  );

  const sources: SourceOption[] = useMemo(() => {
    const out: SourceOption[] = [];
    if (direction === "customer") {
      for (const r of receiptsQuery.data ?? []) {
        if (decimalCents(r.unapplied_amount) > BigInt(0)) {
          out.push({
            key: `receipt:${r.id}`,
            kind: "receipt",
            id: r.id,
            label: `${r.receipt_number ?? "Receipt"} (Remaining: ${r.unapplied_amount})`,
            remaining: r.unapplied_amount,
          });
        }
      }
      for (const cn of creditNotesQuery.data ?? []) {
        if (decimalCents(cn.unapplied_amount) > BigInt(0)) {
          out.push({
            key: `credit_note:${cn.id}`,
            kind: "credit_note",
            id: cn.id,
            label: `${cn.credit_note_number ?? "Credit note"} (Remaining: ${cn.unapplied_amount})`,
            remaining: cn.unapplied_amount,
          });
        }
      }
    } else {
      for (const p of paymentsQuery.data ?? []) {
        if (decimalCents(p.unapplied_amount) > BigInt(0)) {
          out.push({
            key: `vendor_payment:${p.id}`,
            kind: "vendor_payment",
            id: p.id,
            label: `${p.payment_number ?? "Payment"} (Remaining: ${p.unapplied_amount})`,
            remaining: p.unapplied_amount,
          });
        }
      }
      for (const dn of debitNotesQuery.data ?? []) {
        if (decimalCents(dn.unapplied_amount) > BigInt(0)) {
          out.push({
            key: `debit_note:${dn.id}`,
            kind: "debit_note",
            id: dn.id,
            label: `${dn.debit_note_number ?? "Debit note"} (Remaining: ${dn.unapplied_amount})`,
            remaining: dn.unapplied_amount,
          });
        }
      }
    }
    return out;
  }, [
    direction,
    receiptsQuery.data,
    creditNotesQuery.data,
    paymentsQuery.data,
    debitNotesQuery.data,
  ]);

  const selectedSource = sources.find((s) => s.key === sourceKey);

  const saveMutation = useMutation({
    mutationFn: async (mode: "draft" | "post" | "batch") => {
      setFormError(null);
      if (!partnerId)
        throw new Error(
          direction === "customer" ? "Select a customer." : "Select a vendor.",
        );
      if (!sourceKey) throw new Error("Select a source document.");
      if (!accountId) throw new Error("Select a cash or bank account.");
      if (!parseAmount(amount) || decimalCents(amount) <= BigInt(0)) {
        throw new Error(amountInputHint);
      }
      if (mode === "batch" && !batchId)
        throw new Error("Select an open batch.");
      const [kind, srcId] = sourceKey.split(":");
      const body = {
        direction,
        customer_id: direction === "customer" ? partnerId : null,
        vendor_id: direction === "vendor" ? partnerId : null,
        refund_date: refundDate,
        account_id: accountId,
        payment_method: method,
        reference,
        amount: amount.trim(),
        source_receipt_id: kind === "receipt" ? srcId : null,
        source_credit_note_id: kind === "credit_note" ? srcId : null,
        source_payment_id: kind === "vendor_payment" ? srcId : null,
        source_debit_note_id: kind === "debit_note" ? srcId : null,
        notes,
      };
      const saved = existing
        ? await api.updateRefund(existing.id, {
            ...body,
            version: existing.version,
          })
        : await api.createRefund(body);
      if (mode === "post") {
        await api.postRefund(saved.id);
      } else if (mode === "batch") {
        await api.addJournalBatchItem(batchId, "refund", saved.id);
      }
      return { saved, mode };
    },
    onSuccess: ({ saved, mode }) => {
      if (mode === "batch") {
        toast.success("Refund added to batch.");
        onAddedToBatch(batchId);
      } else {
        toast.success(mode === "post" ? "Refund posted." : "Refund saved.");
        onDone(saved.id);
      }
    },
    onError: (err) => setFormError(err),
  });

  return (
    <div className="space-y-6">
      <Link
        href={existing ? refundPath(existing.id) : routes.refunds}
        className={`${accountingLink} mb-3 inline-flex items-center gap-2 text-sm`}
      >
        <ArrowLeft className="size-4" aria-hidden="true" />
        {existing ? (existing.refund_number ?? "Draft refund") : "Refunds"}
      </Link>
      <PageHeading
        title={existing ? "Edit refund" : "New refund"}
        description="Refund unapplied funds from a posted receipt, credit note, vendor payment, or debit note."
      />
      <ErrorNotice error={formError} />
      <Panel className="space-y-4">
        <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
          <Field id="rf-form-dir" label="Direction">
            <Select
              id="rf-form-dir"
              value={direction}
              disabled={!!existing}
              onChange={(e) => {
                setDirection(e.target.value as "customer" | "vendor");
                setPartnerId("");
                setSourceKey("");
              }}
            >
              <option value="vendor">Vendor refund</option>
              <option value="customer">Customer refund</option>
            </Select>
          </Field>
          <Field
            id="rf-partner"
            label={direction === "customer" ? "Customer" : "Vendor"}
          >
            <Select
              id="rf-partner"
              value={partnerId}
              onChange={(e) => {
                setPartnerId(e.target.value);
                setSourceKey("");
              }}
            >
              <option value="">
                Select {direction === "customer" ? "customer" : "vendor"}
              </option>
              {direction === "customer"
                ? (customersQuery.data ?? []).map((c) => (
                    <option key={c.id} value={c.id}>
                      {c.code} · {c.name}
                    </option>
                  ))
                : (vendorsQuery.data ?? []).map((v) => (
                    <option key={v.id} value={v.id}>
                      {v.code} · {v.name}
                    </option>
                  ))}
            </Select>
          </Field>
          <Field id="rf-source" label="Source document">
            <Select
              id="rf-source"
              value={sourceKey}
              disabled={!partnerId}
              onChange={(e) => {
                setSourceKey(e.target.value);
                const opt = sources.find((s) => s.key === e.target.value);
                if (opt && !amount) setAmount(opt.remaining);
              }}
            >
              <option value="">Select source document</option>
              {sources.map((s) => (
                <option key={s.key} value={s.key}>
                  {s.label}
                </option>
              ))}
            </Select>
            {selectedSource && (
              <p className="text-xs text-muted-foreground">
                Remaining unapplied balance: {selectedSource.remaining}
              </p>
            )}
          </Field>
          <Field id="rf-date" label="Refund date">
            <Input
              id="rf-date"
              type="date"
              value={refundDate}
              onChange={(e) => setRefundDate(e.target.value)}
            />
          </Field>
          <Field id="rf-acct" label="Cash or bank account">
            <Select
              id="rf-acct"
              value={accountId}
              onChange={(e) => setAccountId(e.target.value)}
            >
              <option value="">Select account</option>
              {cashAccounts.map((a) => (
                <option key={a.id} value={a.id}>
                  {a.label}
                </option>
              ))}
            </Select>
          </Field>
          <Field id="rf-method" label="Method">
            <Select
              id="rf-method"
              value={method}
              onChange={(e) => setMethod(e.target.value)}
            >
              {paymentMethods.map(([val, lbl]) => (
                <option key={val} value={val}>
                  {lbl}
                </option>
              ))}
            </Select>
          </Field>
          <Field id="rf-ref" label="Reference">
            <Input
              id="rf-ref"
              value={reference}
              onChange={(e) => setReference(e.target.value)}
            />
          </Field>
          <Field id="rf-amt" label="Amount">
            <Input
              id="rf-amt"
              inputMode="decimal"
              value={amount}
              onChange={(e) => setAmount(e.target.value)}
            />
          </Field>
        </div>
        <Field id="rf-notes" label="Notes">
          <Textarea
            id="rf-notes"
            value={notes}
            onChange={(e) => setNotes(e.target.value)}
          />
        </Field>
        {postingMode === "batch" && !existing && (
          <Field id="rf-batch" label="Open batch">
            <Select
              id="rf-batch"
              className="max-w-xl"
              value={batchId}
              onChange={(e) => setBatchId(e.target.value)}
            >
              <option value="">Select an open batch</option>
              {(batchesQuery.data ?? []).map((b) => (
                <option key={b.id} value={b.id}>
                  {b.batch_number} · {b.name}
                </option>
              ))}
            </Select>
          </Field>
        )}
      </Panel>
      <div className="flex flex-wrap justify-end gap-2">
        <Button
          type="button"
          variant="outline"
          disabled={saveMutation.isPending}
          onClick={() => saveMutation.mutate("draft")}
        >
          Save draft
        </Button>
        {postingMode === "realtime" ? (
          <Button
            type="button"
            disabled={saveMutation.isPending}
            onClick={() => saveMutation.mutate("post")}
          >
            Save and post
          </Button>
        ) : !existing ? (
          <Button
            type="button"
            disabled={saveMutation.isPending || !batchId}
            onClick={() => saveMutation.mutate("batch")}
          >
            Add to batch
          </Button>
        ) : null}
      </div>
    </div>
  );
}

export function RefundDetail({ id }: { id: string }) {
  const { company, role } = useWorkspace();
  return company ? (
    <RefundDetailBody
      companyId={company.id}
      postingMode={company.posting_mode}
      isAdmin={role === "admin"}
      id={id}
    />
  ) : null;
}

function RefundDetailBody({
  companyId,
  postingMode,
  isAdmin,
  id,
}: {
  companyId: string;
  postingMode: "realtime" | "batch";
  isAdmin: boolean;
  id: string;
}) {
  const router = useRouter();
  const client = useQueryClient();
  const [voidOpen, setVoidOpen] = useState(false);
  const [voidReason, setVoidReason] = useState("");
  const [voidDate, setVoidDate] = useState("");
  const [actionError, setActionError] = useState<Error | null>(null);

  const query = useQuery({
    queryKey: refundKey(companyId, id),
    queryFn: ({ signal }) => api.refund(id, signal),
  });

  const refresh = async (updated?: Refund) => {
    if (updated) client.setQueryData(refundKey(companyId, id), updated);
    await refreshJournal(client, companyId);
  };

  const postMutation = useMutation({
    mutationFn: () => api.postRefund(id),
    onSuccess: async (saved) => {
      await refresh(saved);
      toast.success("Refund posted.");
    },
    onError: (err) => setActionError(err),
  });
  const deleteMutation = useMutation({
    mutationFn: () => api.deleteRefund(id),
    onSuccess: async () => {
      toast.success("Draft refund deleted.");
      await refreshJournal(client, companyId, refundKey(companyId, id));
      router.replace(routes.refunds);
    },
    onError: (err) => setActionError(err),
  });
  const voidMutation = useMutation({
    mutationFn: () =>
      api.voidRefund(id, {
        reason: voidReason,
        void_date: voidDate || undefined,
      }),
    onSuccess: async (saved) => {
      setVoidOpen(false);
      await refresh(saved);
      toast.success("Refund voided.");
    },
    onError: (err) => setActionError(err),
  });

  if (query.isPending) return <Loading />;
  if (query.isError) {
    return (
      <ErrorState error={query.error} retry={() => void query.refetch()} />
    );
  }
  const rf = query.data;
  const sourceLink = rf.source_receipt_id
    ? { label: "Source receipt", href: receiptPath(rf.source_receipt_id) }
    : rf.source_credit_note_id
      ? {
          label: "Source credit note",
          href: creditNotePath(rf.source_credit_note_id),
        }
      : rf.source_payment_id
        ? {
            label: "Source vendor payment",
            href: vendorPaymentPath(rf.source_payment_id),
          }
        : rf.source_debit_note_id
          ? {
              label: "Source debit note",
              href: debitNotePath(rf.source_debit_note_id),
            }
          : null;

  return (
    <div className="space-y-5">
      <Link
        href={routes.refunds}
        className={`${accountingLink} mb-3 inline-flex items-center gap-2 text-sm`}
      >
        <ArrowLeft className="size-4" aria-hidden="true" />
        Refunds
      </Link>
      <PageHeading
        title={rf.refund_number ?? "Draft refund"}
        description={`${rf.direction === "customer" ? "Customer" : "Vendor"} refund`}
        aside={<AccountingBadge status={rf.status} />}
      />
      <ErrorNotice error={actionError} />
      <Panel className="space-y-4">
        <div className="flex flex-wrap items-start justify-between gap-4">
          <dl className="flex flex-wrap gap-x-6 gap-y-2 text-sm">
            <div>
              <dt className="text-xs text-muted-foreground">Refund date</dt>
              <dd className="mt-1 font-semibold">
                {formatDate(rf.refund_date)}
              </dd>
            </div>
            <div>
              <dt className="text-xs text-muted-foreground">Method</dt>
              <dd className="mt-1 capitalize">
                {rf.payment_method.replaceAll("_", " ")}
              </dd>
            </div>
            <div>
              <dt className="text-xs text-muted-foreground">Reference</dt>
              <dd className="mt-1">{rf.reference || text.none}</dd>
            </div>
            {rf.customer_id && (
              <div>
                <dt className="text-xs text-muted-foreground">Customer</dt>
                <dd className="mt-1">
                  <Link
                    href={customerPath(rf.customer_id)}
                    className={accountingLink}
                  >
                    View customer
                  </Link>
                </dd>
              </div>
            )}
            {rf.vendor_id && (
              <div>
                <dt className="text-xs text-muted-foreground">Vendor</dt>
                <dd className="mt-1">
                  <Link
                    href={vendorPath(rf.vendor_id)}
                    className={accountingLink}
                  >
                    View vendor
                  </Link>
                </dd>
              </div>
            )}
            {sourceLink && (
              <div>
                <dt className="text-xs text-muted-foreground">Source</dt>
                <dd className="mt-1">
                  <Link href={sourceLink.href} className={accountingLink}>
                    {sourceLink.label}
                  </Link>
                </dd>
              </div>
            )}
            {rf.journal_entry_id && (
              <div>
                <dt className="text-xs text-muted-foreground">Journal entry</dt>
                <dd className="mt-1">
                  <Link
                    href={journalEntryPath(rf.journal_entry_id)}
                    className={accountingLink}
                  >
                    View journal entry
                  </Link>
                </dd>
              </div>
            )}
          </dl>
          <div className="flex flex-wrap gap-2">
            {rf.status === "draft" && postingMode === "realtime" && (
              <Button
                size="sm"
                disabled={postMutation.isPending}
                onClick={() => postMutation.mutate()}
              >
                Post
              </Button>
            )}
            {rf.status === "draft" && (
              <>
                <Button asChild size="sm" variant="outline">
                  <Link href={`${refundPath(id)}/edit`}>Edit draft</Link>
                </Button>
                <Button
                  size="sm"
                  variant="ghost"
                  className="text-destructive"
                  disabled={deleteMutation.isPending}
                  onClick={() => deleteMutation.mutate()}
                >
                  Delete draft
                </Button>
              </>
            )}
            {isAdmin && rf.status === "posted" && (
              <Button size="sm" onClick={() => setVoidOpen(true)}>
                Void refund
              </Button>
            )}
          </div>
        </div>
        {rf.void_reason && (
          <p className="text-sm text-muted-foreground">
            Voided: {rf.void_reason}
          </p>
        )}
        <Totals
          label="Refund summary"
          values={[{ label: "Amount", amount: rf.amount }]}
        />
      </Panel>
      {voidOpen && (
        <Modal
          title="Void refund"
          close={() => setVoidOpen(false)}
          busy={voidMutation.isPending}
        >
          <form
            className="space-y-4"
            onSubmit={(e) => {
              e.preventDefault();
              voidMutation.mutate();
            }}
          >
            <Field id="rf-void-date" label="Void date">
              <Input
                id="rf-void-date"
                type="date"
                value={voidDate}
                onChange={(e) => setVoidDate(e.target.value)}
              />
            </Field>
            <Field id="rf-void-reason" label="Reason">
              <Textarea
                id="rf-void-reason"
                required
                value={voidReason}
                onChange={(e) => setVoidReason(e.target.value)}
              />
            </Field>
            <div className="flex justify-end gap-2">
              <Button variant="outline" onClick={() => setVoidOpen(false)}>
                Cancel
              </Button>
              <Button type="submit" disabled={voidMutation.isPending}>
                Void refund
              </Button>
            </div>
          </form>
        </Modal>
      )}
    </div>
  );
}
