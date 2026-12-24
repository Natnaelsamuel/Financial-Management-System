"use client";

import Link from "next/link";
import { useRouter } from "next/navigation";
import { useMemo, useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { ArrowLeft, Download, Plus, Trash2 } from "lucide-react";
import { toast } from "sonner";
import {
  AccountingBadge,
  accountingLink,
  debitNoteKey,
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
import { decimalCents, formatCents, parseAmount } from "@/lib/accounting";
import { api } from "@/lib/api";
import { formatDate } from "@/lib/dates";
import { text } from "@/lib/i18n";
import {
  invoiceLineCents,
  invoiceVatCents,
  parseDecimal4,
  parseTaxRate,
  type DebitNote,
  type PayableListFilters,
  type ProposedBillAllocation,
  type PurchaseBillLineInput,
} from "@/lib/partners";
import {
  debitNotePath,
  journalBatchPath,
  journalEntryPath,
  purchaseBillPath,
  routes,
  vendorPath,
} from "@/lib/routes";
import { downloadFile } from "@/lib/utils";

const zero = BigInt(0);
const emptyLine: PurchaseBillLineInput = {
  description: "",
  quantity: "1",
  unit_price: "",
  account_id: "",
  tax_rate_id: "",
};

export function DebitNotesList() {
  const { company } = useWorkspace();
  return company ? <DebitNotesListBody companyId={company.id} /> : null;
}

function DebitNotesListBody({ companyId }: { companyId: string }) {
  const [page, setPage] = useState(1);
  const [filters, setFilters] = useState<PayableListFilters>({});
  const vendorsQuery = useQuery({
    queryKey: ["tenant", companyId, "vendors", "picker"],
    queryFn: ({ signal }) => api.allVendors(signal),
  });
  const query = useQuery({
    queryKey: ["tenant", companyId, "debit-notes", "list", page, filters],
    queryFn: ({ signal }) => api.debitNotes(page, signal, filters),
  });
  const vendorMap = useMemo(
    () => new Map((vendorsQuery.data ?? []).map((v) => [v.id, v.name])),
    [vendorsQuery.data],
  );

  return (
    <>
      <PageHeading
        title="Debit notes"
        description="Issue vendor debit notes for returns or adjustments and apply them to open bills."
        aside={
          <Button asChild>
            <Link href={routes.newDebitNote}>
              <Plus aria-hidden="true" />
              New debit note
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
              vendor_id: String(fd.get("vendor_id") ?? ""),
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
            <Field id="dn-q" label="Search">
              <Input
                id="dn-q"
                name="q"
                type="search"
                placeholder="Number, reason, or reference"
                defaultValue={filters.q ?? ""}
              />
            </Field>
            <Field id="dn-status" label="Status">
              <Select
                id="dn-status"
                name="status"
                defaultValue={filters.status ?? ""}
              >
                <option value="">All statuses</option>
                <option value="draft">Draft</option>
                <option value="posted">Posted</option>
                <option value="void">Void</option>
              </Select>
            </Field>
            <Field id="dn-vendor" label="Vendor">
              <Select
                id="dn-vendor"
                name="vendor_id"
                defaultValue={filters.vendor_id ?? ""}
              >
                <option value="">All vendors</option>
                {(vendorsQuery.data ?? []).map((v) => (
                  <option key={v.id} value={v.id}>
                    {v.code} · {v.name}
                  </option>
                ))}
              </Select>
            </Field>
            <Field id="dn-from" label="From date">
              <Input
                id="dn-from"
                name="from"
                type="date"
                defaultValue={filters.from ?? ""}
              />
            </Field>
            <Field id="dn-to" label="To date">
              <Input
                id="dn-to"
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
              No debit notes found.
            </p>
          ) : (
            <Table
              columns={[
                "Debit note",
                "Vendor",
                "Date",
                "Reason",
                { label: "Total", align: "right" },
                { label: "Unapplied", align: "right" },
                "Status",
              ]}
            >
              {query.data.items.map((dn: DebitNote) => (
                <tr key={dn.id} className="hover:bg-muted/40">
                  <td>
                    <Link
                      href={debitNotePath(dn.id)}
                      className={accountingLink}
                    >
                      {dn.debit_note_number ?? "Draft debit note"}
                    </Link>
                  </td>
                  <td>{vendorMap.get(dn.vendor_id) ?? text.none}</td>
                  <td className="whitespace-nowrap">
                    {formatDate(dn.debit_note_date)}
                  </td>
                  <td>{dn.reason || text.none}</td>
                  <td className="text-right tabular-nums">{dn.total}</td>
                  <td className="text-right tabular-nums">
                    {dn.unapplied_amount}
                  </td>
                  <td>
                    <AccountingBadge status={dn.status} />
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

export function DebitNoteForm({ id }: { id?: string }) {
  const { company } = useWorkspace();
  return company ? (
    <DebitNoteFormBody
      companyId={company.id}
      postingMode={company.posting_mode}
      id={id}
    />
  ) : null;
}

function DebitNoteFormBody({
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
    queryKey: debitNoteKey(companyId, id ?? ""),
    queryFn: ({ signal }) => api.debitNote(id!, signal),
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
        <p className="mb-3 text-sm">This debit note is not a draft.</p>
        <Link href={debitNotePath(existing.data.id)} className={accountingLink}>
          View debit note
        </Link>
      </Panel>
    );
  }

  return (
    <DebitNoteEditor
      key={existing.data?.id ?? "new"}
      companyId={companyId}
      postingMode={postingMode}
      today={today}
      existing={existing.data}
      onDone={(savedId) => {
        void refreshJournal(client, companyId);
        router.push(debitNotePath(savedId));
      }}
      onAddedToBatch={(batchId) => {
        void refreshJournal(client, companyId);
        router.push(journalBatchPath(batchId));
      }}
    />
  );
}

function DebitNoteEditor({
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
  existing?: Awaited<ReturnType<typeof api.debitNote>>;
  onDone: (id: string) => void;
  onAddedToBatch: (batchId: string) => void;
}) {
  const [vendorId, setVendorId] = useState(existing?.vendor_id ?? "");
  const [originalBillId, setOriginalBillId] = useState(
    existing?.original_bill_id ?? "",
  );
  const [debitNoteDate, setDebitNoteDate] = useState(
    existing?.debit_note_date ?? today,
  );
  const [reason, setReason] = useState(existing?.reason ?? "");
  const [vendorRef, setVendorRef] = useState(existing?.vendor_reference ?? "");
  const [notes, setNotes] = useState(existing?.notes ?? "");
  const [batchId, setBatchId] = useState("");
  const [lines, setLines] = useState<PurchaseBillLineInput[]>(() =>
    existing?.lines.length
      ? existing.lines.map((l) => ({
          description: l.description,
          quantity: l.quantity,
          unit_price: l.unit_price,
          account_id: l.account_id,
          tax_rate_id: l.tax_rate_id ?? "",
        }))
      : [emptyLine],
  );
  const [allocAmount, setAllocAmount] = useState(() => {
    const first = (existing?.allocations ?? []).find(
      (a) => a.status === "pending",
    );
    return first?.amount ?? "";
  });
  const [formError, setFormError] = useState<Error | null>(null);

  const vendorsQuery = useQuery({
    queryKey: ["tenant", companyId, "vendors", "all"],
    queryFn: ({ signal }) => api.allVendors(signal),
  });
  const accountsQuery = useQuery({
    queryKey: ["tenant", companyId, "accounts", "all"],
    queryFn: ({ signal }) => api.allAccounts(signal),
  });
  const ratesQuery = useQuery({
    queryKey: ["tenant", companyId, "tax-rates", "all"],
    queryFn: ({ signal }) => api.allTaxRates(signal),
  });
  const mappingsQuery = useQuery({
    queryKey: ["tenant", companyId, "account-mappings"],
    queryFn: ({ signal }) => api.accountMappings(signal),
  });
  const batchesQuery = useQuery({
    queryKey: ["tenant", companyId, "journal-batches", "open"],
    queryFn: ({ signal }) => api.openJournalBatches(signal),
    enabled: postingMode === "batch" && !existing,
  });
  const billsQuery = useQuery({
    queryKey: ["tenant", companyId, "purchase-bills", "posted", vendorId],
    queryFn: ({ signal }) =>
      api.allPurchaseBills(signal, { vendor_id: vendorId, status: "posted" }),
    enabled: !!vendorId,
    staleTime: 0,
  });

  const arId = mappingsQuery.data?.items.find(
    (m) => m.key === "accounts_receivable",
  )?.account_id;
  const lineAccounts = useMemo(
    () =>
      (accountsQuery.data ?? []).filter(
        (a) =>
          a.is_active &&
          a.is_postable &&
          (a.type === "expense" || a.type === "asset") &&
          a.id !== arId,
      ),
    [accountsQuery.data, arId],
  );
  const purchaseRates = useMemo(
    () =>
      (ratesQuery.data ?? []).filter(
        (r) =>
          r.is_active &&
          r.kind === "vat" &&
          (r.applies_to === "purchases" || r.applies_to === "both"),
      ),
    [ratesQuery.data],
  );
  const rateById = useMemo(
    () =>
      new Map(
        purchaseRates
          .map((r) => [r.id, parseTaxRate(r.rate)] as const)
          .filter((e): e is readonly [string, bigint] => e[1] !== null),
      ),
    [purchaseRates],
  );

  const totals = useMemo(() => {
    let sub = zero;
    let vat = zero;
    for (const l of lines) {
      const q = parseDecimal4(l.quantity);
      const p = parseDecimal4(l.unit_price);
      if (q === null || p === null) continue;
      const lineNet = invoiceLineCents(q, p);
      sub += lineNet;
      const r = l.tax_rate_id ? rateById.get(l.tax_rate_id) : undefined;
      if (r) vat += invoiceVatCents(lineNet, r);
    }
    return { sub, vat, total: sub + vat };
  }, [lines, rateById]);

  const origBill = (billsQuery.data ?? []).find((b) => b.id === originalBillId);

  const saveMutation = useMutation({
    mutationFn: async (mode: "draft" | "post" | "batch") => {
      setFormError(null);
      if (!vendorId) throw new Error("Choose a vendor.");
      if (!reason.trim()) throw new Error("Provide a debit note reason.");
      if (mode === "batch" && !batchId)
        throw new Error("Select an open batch.");
      const allocations: ProposedBillAllocation[] =
        originalBillId && allocAmount && parseAmount(allocAmount)
          ? [{ bill_id: originalBillId, amount: allocAmount.trim() }]
          : [];
      const body = {
        vendor_id: vendorId,
        original_bill_id: originalBillId || null,
        debit_note_date: debitNoteDate,
        reason: reason.trim(),
        vendor_reference: vendorRef.trim(),
        notes,
        lines: lines
          .filter((l) => l.account_id || l.unit_price)
          .map((l) => ({
            description: l.description,
            quantity: l.quantity.trim(),
            unit_price: l.unit_price.trim(),
            account_id: l.account_id,
            tax_rate_id: l.tax_rate_id || null,
          })),
        allocations,
      };
      const saved = existing
        ? await api.updateDebitNote(existing.id, {
            ...body,
            version: existing.version,
          })
        : await api.createDebitNote(body);
      if (mode === "post") {
        await api.postDebitNote(saved.id);
      } else if (mode === "batch") {
        await api.addJournalBatchItem(batchId, "debit_note", saved.id);
      }
      return { saved, mode };
    },
    onSuccess: ({ saved, mode }) => {
      if (mode === "batch") {
        toast.success("Debit note added to batch.");
        onAddedToBatch(batchId);
      } else {
        toast.success(
          mode === "post" ? "Debit note posted." : "Debit note saved.",
        );
        onDone(saved.id);
      }
    },
    onError: (err) => setFormError(err),
  });

  return (
    <div className="space-y-6">
      <Link
        href={existing ? debitNotePath(existing.id) : routes.debitNotes}
        className={`${accountingLink} mb-3 inline-flex items-center gap-2 text-sm`}
      >
        <ArrowLeft className="size-4" aria-hidden="true" />
        {existing
          ? (existing.debit_note_number ?? "Draft debit note")
          : "Debit notes"}
      </Link>
      <PageHeading
        title={existing ? "Edit debit note" : "New debit note"}
        description="Reduce what is owed to a vendor for returns, overcharges, or adjustments."
      />
      <ErrorNotice error={formError} />
      <Panel className="space-y-4">
        <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
          <Field id="dn-vendor-pick" label="Vendor">
            <Select
              id="dn-vendor-pick"
              value={vendorId}
              onChange={(e) => {
                setVendorId(e.target.value);
                setOriginalBillId("");
                setAllocAmount("");
              }}
            >
              <option value="">Select vendor</option>
              {(vendorsQuery.data ?? [])
                .filter((v) => v.is_active)
                .map((v) => (
                  <option key={v.id} value={v.id}>
                    {v.code} · {v.name}
                  </option>
                ))}
            </Select>
          </Field>
          <Field id="dn-orig" label="Original bill (optional)">
            <Select
              id="dn-orig"
              value={originalBillId}
              disabled={!vendorId}
              onChange={(e) => {
                const bid = e.target.value;
                setOriginalBillId(bid);
                const bill = (billsQuery.data ?? []).find((b) => b.id === bid);
                if (bill && totals.total > zero) {
                  const due = decimalCents(bill.balance_due);
                  const suggest = totals.total < due ? totals.total : due;
                  setAllocAmount(suggest > zero ? formatCents(suggest) : "");
                }
              }}
            >
              <option value="">None</option>
              {(billsQuery.data ?? []).map((b) => (
                <option key={b.id} value={b.id}>
                  {b.bill_number ?? b.vendor_invoice_number} (Due{" "}
                  {b.balance_due})
                </option>
              ))}
            </Select>
          </Field>
          <Field id="dn-date" label="Debit note date">
            <Input
              id="dn-date"
              type="date"
              value={debitNoteDate}
              onChange={(e) => setDebitNoteDate(e.target.value)}
            />
          </Field>
          <Field id="dn-reason" label="Reason">
            <Input
              id="dn-reason"
              value={reason}
              onChange={(e) => setReason(e.target.value)}
            />
          </Field>
          <Field id="dn-vref" label="Vendor reference">
            <Input
              id="dn-vref"
              value={vendorRef}
              onChange={(e) => setVendorRef(e.target.value)}
            />
          </Field>
          {origBill && (
            <Field id="dn-alloc" label="Apply to original bill">
              <Input
                id="dn-alloc"
                inputMode="decimal"
                placeholder={`Max ${origBill.balance_due}`}
                value={allocAmount}
                onChange={(e) => setAllocAmount(e.target.value)}
              />
            </Field>
          )}
        </div>
        <Field id="dn-notes" label="Notes">
          <Textarea
            id="dn-notes"
            value={notes}
            onChange={(e) => setNotes(e.target.value)}
          />
        </Field>
        {postingMode === "batch" && !existing && (
          <Field id="dn-batch" label="Open batch">
            <Select
              id="dn-batch"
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

      <Panel className="space-y-4">
        <div className="flex items-center justify-between">
          <h2 className="text-base font-semibold">Debit note lines</h2>
          <Button
            type="button"
            variant="outline"
            size="sm"
            onClick={() => setLines((prev) => [...prev, { ...emptyLine }])}
          >
            <Plus aria-hidden="true" />
            Add line
          </Button>
        </div>
        {lines.map((line, i) => (
          <div
            key={i}
            className="grid items-end gap-3 border-b border-border pb-3 sm:grid-cols-2 lg:grid-cols-[1.5fr_0.7fr_0.8fr_1.4fr_1.1fr_auto]"
          >
            <Field id={`dn-l-${i}-desc`} label={`Description ${i + 1}`}>
              <Input
                id={`dn-l-${i}-desc`}
                value={line.description}
                onChange={(e) =>
                  setLines((prev) =>
                    prev.map((row, idx) =>
                      idx === i ? { ...row, description: e.target.value } : row,
                    ),
                  )
                }
              />
            </Field>
            <Field id={`dn-l-${i}-qty`} label={`Quantity ${i + 1}`}>
              <Input
                id={`dn-l-${i}-qty`}
                inputMode="decimal"
                value={line.quantity}
                onChange={(e) =>
                  setLines((prev) =>
                    prev.map((row, idx) =>
                      idx === i ? { ...row, quantity: e.target.value } : row,
                    ),
                  )
                }
              />
            </Field>
            <Field id={`dn-l-${i}-price`} label={`Unit price ${i + 1}`}>
              <Input
                id={`dn-l-${i}-price`}
                inputMode="decimal"
                value={line.unit_price}
                onChange={(e) =>
                  setLines((prev) =>
                    prev.map((row, idx) =>
                      idx === i ? { ...row, unit_price: e.target.value } : row,
                    ),
                  )
                }
              />
            </Field>
            <Field id={`dn-l-${i}-acct`} label={`Account ${i + 1}`}>
              <Select
                id={`dn-l-${i}-acct`}
                value={line.account_id}
                onChange={(e) =>
                  setLines((prev) =>
                    prev.map((row, idx) =>
                      idx === i ? { ...row, account_id: e.target.value } : row,
                    ),
                  )
                }
              >
                <option value="">Select account</option>
                {lineAccounts.map((a) => (
                  <option key={a.id} value={a.id}>
                    {a.code} · {a.name}
                  </option>
                ))}
              </Select>
            </Field>
            <Field id={`dn-l-${i}-tax`} label={`Tax rate ${i + 1}`}>
              <Select
                id={`dn-l-${i}-tax`}
                value={line.tax_rate_id}
                onChange={(e) =>
                  setLines((prev) =>
                    prev.map((row, idx) =>
                      idx === i ? { ...row, tax_rate_id: e.target.value } : row,
                    ),
                  )
                }
              >
                <option value="">No tax</option>
                {purchaseRates.map((r) => (
                  <option key={r.id} value={r.id}>
                    {r.name}
                  </option>
                ))}
              </Select>
            </Field>
            <Button
              type="button"
              variant="ghost"
              size="icon"
              className="text-destructive"
              aria-label={`Remove line ${i + 1}`}
              disabled={lines.length <= 1}
              onClick={() =>
                setLines((prev) => prev.filter((_, idx) => idx !== i))
              }
            >
              <Trash2 aria-hidden="true" />
            </Button>
          </div>
        ))}
        <Totals
          label="Debit note totals"
          live
          values={[
            { label: "Subtotal", amount: formatCents(totals.sub) },
            { label: "VAT", amount: formatCents(totals.vat) },
            { label: "Total", amount: formatCents(totals.total) },
          ]}
        />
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

export function DebitNoteDetail({ id }: { id: string }) {
  const { company, role } = useWorkspace();
  return company ? (
    <DebitNoteDetailBody
      companyId={company.id}
      postingMode={company.posting_mode}
      isAdmin={role === "admin"}
      id={id}
    />
  ) : null;
}

function DebitNoteDetailBody({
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
  const [applyBillId, setApplyBillId] = useState("");
  const [applyAmount, setApplyAmount] = useState("");
  const [actionError, setActionError] = useState<Error | null>(null);

  const query = useQuery({
    queryKey: debitNoteKey(companyId, id),
    queryFn: ({ signal }) => api.debitNote(id, signal),
  });
  const vendorsQuery = useQuery({
    queryKey: ["tenant", companyId, "vendors", "all"],
    queryFn: ({ signal }) => api.allVendors(signal),
  });
  const billsQuery = useQuery({
    queryKey: [
      "tenant",
      companyId,
      "purchase-bills",
      "open",
      query.data?.vendor_id,
    ],
    queryFn: ({ signal }) =>
      api.allPurchaseBills(signal, {
        vendor_id: query.data!.vendor_id,
        status: "posted",
      }),
    enabled: !!query.data?.vendor_id,
  });

  const refresh = async (
    updated?: Awaited<ReturnType<typeof api.debitNote>>,
  ) => {
    if (updated) client.setQueryData(debitNoteKey(companyId, id), updated);
    await refreshJournal(client, companyId);
  };

  const postMutation = useMutation({
    mutationFn: () => api.postDebitNote(id),
    onSuccess: async (saved) => {
      await refresh(saved);
      toast.success("Debit note posted.");
    },
    onError: (err) => setActionError(err),
  });
  const deleteMutation = useMutation({
    mutationFn: () => api.deleteDebitNote(id),
    onSuccess: async () => {
      toast.success("Draft debit note deleted.");
      await refreshJournal(client, companyId, debitNoteKey(companyId, id));
      router.replace(routes.debitNotes);
    },
    onError: (err) => setActionError(err),
  });
  const voidMutation = useMutation({
    mutationFn: () =>
      api.voidDebitNote(id, {
        reason: voidReason,
        void_date: voidDate || undefined,
      }),
    onSuccess: async (saved) => {
      setVoidOpen(false);
      await refresh(saved);
      toast.success("Debit note voided.");
    },
    onError: (err) => setActionError(err),
  });
  const allocateMutation = useMutation({
    mutationFn: () =>
      api.allocateDebitNote(id, {
        bill_id: applyBillId,
        amount: applyAmount.trim(),
      }),
    onSuccess: async (saved) => {
      setApplyBillId("");
      setApplyAmount("");
      await refresh(saved);
      toast.success("Allocation applied.");
    },
    onError: (err) => setActionError(err),
  });
  const reverseMutation = useMutation({
    mutationFn: (allocId: string) => api.reversePayableAllocation(allocId),
    onSuccess: async () => {
      await client.invalidateQueries({ queryKey: debitNoteKey(companyId, id) });
      await refreshJournal(client, companyId);
      toast.success("Allocation reversed.");
    },
    onError: (err) => setActionError(err),
  });
  const pdfMutation = useMutation({
    mutationFn: () => api.debitNotePDF(id),
    onSuccess: (blob) =>
      downloadFile(
        blob,
        query.data?.debit_note_number
          ? `${query.data.debit_note_number}.pdf`
          : `draft-debit-note-${id.slice(0, 8)}.pdf`,
      ),
    onError: (err) => setActionError(err),
  });

  if (query.isPending) return <Loading />;
  if (query.isError) {
    return (
      <ErrorState error={query.error} retry={() => void query.refetch()} />
    );
  }
  const dn = query.data;
  const vendor = (vendorsQuery.data ?? []).find((v) => v.id === dn.vendor_id);
  const billMap = new Map((billsQuery.data ?? []).map((b) => [b.id, b]));
  const openBills = (billsQuery.data ?? []).filter(
    (b) => decimalCents(b.balance_due) > zero,
  );
  const canApply =
    dn.status === "posted" && decimalCents(dn.unapplied_amount) > zero;

  return (
    <div className="space-y-5">
      <Link
        href={routes.debitNotes}
        className={`${accountingLink} mb-3 inline-flex items-center gap-2 text-sm`}
      >
        <ArrowLeft className="size-4" aria-hidden="true" />
        Debit notes
      </Link>
      <PageHeading
        title={dn.debit_note_number ?? "Draft debit note"}
        description={vendor ? `${vendor.code} · ${vendor.name}` : undefined}
        aside={<AccountingBadge status={dn.status} />}
      />
      <ErrorNotice error={actionError} />
      <Panel className="space-y-4">
        <div className="flex flex-wrap items-start justify-between gap-4">
          <dl className="flex flex-wrap gap-x-6 gap-y-2 text-sm">
            <div>
              <dt className="text-xs text-muted-foreground">Date</dt>
              <dd className="mt-1 font-semibold">
                {formatDate(dn.debit_note_date)}
              </dd>
            </div>
            <div>
              <dt className="text-xs text-muted-foreground">Reason</dt>
              <dd className="mt-1">{dn.reason}</dd>
            </div>
            {vendor && (
              <div>
                <dt className="text-xs text-muted-foreground">Vendor</dt>
                <dd className="mt-1">
                  <Link href={vendorPath(vendor.id)} className={accountingLink}>
                    View vendor
                  </Link>
                </dd>
              </div>
            )}
            {dn.journal_entry_id && (
              <div>
                <dt className="text-xs text-muted-foreground">Journal entry</dt>
                <dd className="mt-1">
                  <Link
                    href={journalEntryPath(dn.journal_entry_id)}
                    className={accountingLink}
                  >
                    View journal entry
                  </Link>
                </dd>
              </div>
            )}
          </dl>
          <div className="flex flex-wrap gap-2">
            <Button
              size="sm"
              variant="outline"
              disabled={pdfMutation.isPending}
              onClick={() => pdfMutation.mutate()}
            >
              <Download aria-hidden="true" />
              Download PDF
            </Button>
            {dn.status === "draft" && postingMode === "realtime" && (
              <Button
                size="sm"
                disabled={postMutation.isPending}
                onClick={() => postMutation.mutate()}
              >
                Post
              </Button>
            )}
            {dn.status === "draft" && (
              <>
                <Button asChild size="sm" variant="outline">
                  <Link href={`${debitNotePath(id)}/edit`}>Edit draft</Link>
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
            {isAdmin && dn.status === "posted" && (
              <Button size="sm" onClick={() => setVoidOpen(true)}>
                Void debit note
              </Button>
            )}
          </div>
        </div>
        {dn.void_reason && (
          <p className="text-sm text-muted-foreground">
            Voided: {dn.void_reason}
          </p>
        )}
        <Totals
          label="Debit note totals"
          values={[
            { label: "Subtotal", amount: dn.subtotal },
            { label: "VAT", amount: dn.vat_total },
            { label: "Total", amount: dn.total },
            { label: "Allocated", amount: dn.amount_allocated },
            { label: "Unapplied", amount: dn.unapplied_amount },
          ]}
        />
      </Panel>

      <Panel>
        <h2 className="mb-3 text-base font-semibold">Lines</h2>
        <Table
          columns={[
            "Description",
            { label: "Qty", align: "right" },
            { label: "Unit price", align: "right" },
            { label: "Net", align: "right" },
            { label: "VAT", align: "right" },
            { label: "Total", align: "right" },
          ]}
        >
          {(dn.lines ?? []).map((l) => (
            <tr key={l.id}>
              <td>{l.description || text.none}</td>
              <td className="text-right tabular-nums">{l.quantity}</td>
              <td className="text-right tabular-nums">{l.unit_price}</td>
              <td className="text-right tabular-nums">{l.line_net}</td>
              <td className="text-right tabular-nums">{l.vat_amount}</td>
              <td className="text-right tabular-nums">{l.line_total}</td>
            </tr>
          ))}
        </Table>
      </Panel>

      <Panel className="space-y-4">
        <h2 className="text-base font-semibold">Allocations</h2>
        {(dn.allocations ?? []).length === 0 ? (
          <p className="text-sm text-muted-foreground">No allocations yet.</p>
        ) : (
          <Table
            columns={[
              "Bill",
              "Applied on",
              { label: "Amount", align: "right" },
              "Status",
              "Actions",
            ]}
          >
            {(dn.allocations ?? []).map((a) => (
              <tr key={a.id}>
                <td>
                  <Link
                    href={purchaseBillPath(a.bill_id)}
                    className={accountingLink}
                  >
                    {billMap.get(a.bill_id)?.bill_number ??
                      a.bill_id.slice(0, 8)}
                  </Link>
                </td>
                <td>{a.applied_on ? formatDate(a.applied_on) : text.none}</td>
                <td className="text-right tabular-nums">{a.amount}</td>
                <td className="capitalize">{a.status}</td>
                <td>
                  {a.status === "active" && (
                    <Button
                      size="sm"
                      variant="ghost"
                      className="text-destructive"
                      disabled={reverseMutation.isPending}
                      onClick={() => reverseMutation.mutate(a.id)}
                    >
                      Reverse
                    </Button>
                  )}
                </td>
              </tr>
            ))}
          </Table>
        )}
        {canApply && (
          <form
            className="flex flex-wrap items-end gap-3 border-t border-border pt-4"
            onSubmit={(e) => {
              e.preventDefault();
              if (applyBillId && applyAmount) allocateMutation.mutate();
            }}
          >
            <div className="min-w-56">
              <Field id="dn-apply-bill" label="Apply to open bill">
                <Select
                  id="dn-apply-bill"
                  value={applyBillId}
                  onChange={(e) => setApplyBillId(e.target.value)}
                >
                  <option value="">Select bill</option>
                  {openBills.map((b) => (
                    <option key={b.id} value={b.id}>
                      {b.bill_number ?? b.vendor_invoice_number} (Due{" "}
                      {b.balance_due})
                    </option>
                  ))}
                </Select>
              </Field>
            </div>
            <div className="w-36">
              <Field id="dn-apply-amt" label="Amount">
                <Input
                  id="dn-apply-amt"
                  inputMode="decimal"
                  placeholder={dn.unapplied_amount}
                  value={applyAmount}
                  onChange={(e) => setApplyAmount(e.target.value)}
                />
              </Field>
            </div>
            <Button
              type="submit"
              size="sm"
              disabled={
                allocateMutation.isPending || !applyBillId || !applyAmount
              }
            >
              Apply allocation
            </Button>
          </form>
        )}
      </Panel>

      {voidOpen && (
        <Modal
          title="Void debit note"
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
            <Field id="dn-void-date" label="Void date">
              <Input
                id="dn-void-date"
                type="date"
                value={voidDate}
                onChange={(e) => setVoidDate(e.target.value)}
              />
            </Field>
            <Field id="dn-void-reason" label="Reason">
              <Textarea
                id="dn-void-reason"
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
                Void debit note
              </Button>
            </div>
          </form>
        </Modal>
      )}
    </div>
  );
}
