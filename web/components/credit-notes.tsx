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
import { decimalCents, formatCents, parseAmount } from "@/lib/accounting";
import { api } from "@/lib/api";
import { formatDate } from "@/lib/dates";
import { text } from "@/lib/i18n";
import {
  invoiceLineCents,
  invoiceVatCents,
  parseDecimal4,
  parseTaxRate,
  type CreditNote,
  type DocumentListFilters,
  type ProposedAllocation,
  type SalesInvoice,
} from "@/lib/partners";
import {
  creditNotePath,
  customerPath,
  journalBatchPath,
  journalEntryPath,
  routes,
  salesInvoicePath,
} from "@/lib/routes";
import { downloadFile } from "@/lib/utils";

export function CreditNotesList() {
  const { company } = useWorkspace();
  return company ? <CreditNotesListBody companyId={company.id} /> : null;
}

function CreditNotesListBody({ companyId }: { companyId: string }) {
  const [page, setPage] = useState(1);
  const [filters, setFilters] = useState<DocumentListFilters>({});
  const customersQuery = useQuery({
    queryKey: ["tenant", companyId, "customers", "picker"],
    queryFn: ({ signal }) => api.customers(1, signal, {}),
  });
  const query = useQuery({
    queryKey: ["tenant", companyId, "credit-notes", "list", page, filters],
    queryFn: ({ signal }) => api.creditNotes(page, signal, filters),
  });
  const customerMap = useMemo(
    () =>
      new Map((customersQuery.data?.items ?? []).map((c) => [c.id, c.name])),
    [customersQuery.data],
  );

  return (
    <>
      <PageHeading
        title="Credit notes"
        description="Issue customer credits, apply them to open invoices, or leave them unapplied."
        aside={
          <Button asChild>
            <Link href={routes.newCreditNote}>
              <Plus aria-hidden="true" />
              New credit note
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
            <Field id="cn-q" label="Search">
              <Input
                id="cn-q"
                name="q"
                type="search"
                placeholder="Number, reason, or reference"
                defaultValue={filters.q ?? ""}
              />
            </Field>
            <Field id="cn-status" label="Status">
              <Select
                id="cn-status"
                name="status"
                defaultValue={filters.status ?? ""}
              >
                <option value="">All statuses</option>
                <option value="draft">Draft</option>
                <option value="posted">Posted</option>
                <option value="void">Void</option>
              </Select>
            </Field>
            <Field id="cn-cust" label="Customer">
              <Select
                id="cn-cust"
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
            <Field id="cn-from" label="From date">
              <Input
                id="cn-from"
                name="from"
                type="date"
                defaultValue={filters.from ?? ""}
              />
            </Field>
            <Field id="cn-to" label="Through date">
              <Input
                id="cn-to"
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
              No credit notes match these filters.
            </p>
          ) : (
            <Table
              columns={[
                "Credit note",
                "Customer",
                "Date",
                "Reason",
                { label: "Total", align: "right" },
                { label: "Unapplied", align: "right" },
                "Status",
              ]}
            >
              {query.data.items.map((cn: CreditNote) => (
                <tr key={cn.id} className="hover:bg-muted/40">
                  <td className="whitespace-nowrap">
                    <Link
                      href={creditNotePath(cn.id)}
                      className={accountingLink}
                    >
                      {cn.credit_note_number ?? "Draft credit note"}
                    </Link>
                  </td>
                  <td className="min-w-36 wrap-break-word">
                    {customerMap.get(cn.customer_id) ?? cn.customer_id}
                  </td>
                  <td className="whitespace-nowrap">
                    {formatDate(cn.credit_note_date)}
                  </td>
                  <td>{cn.reason || text.none}</td>
                  <td className="text-right tabular-nums">{cn.total}</td>
                  <td className="text-right tabular-nums">
                    {cn.unapplied_amount}
                  </td>
                  <td>
                    <AccountingBadge status={cn.status} />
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

type DraftCNLine = {
  description: string;
  quantity: string;
  unit_price: string;
  account_id: string;
  tax_rate_id: string;
};

export function CreditNoteEditor({ id }: { id?: string }) {
  const { company } = useWorkspace();
  return company ? (
    <CreditNoteEditorBody
      companyId={company.id}
      postingMode={company.posting_mode}
      id={id}
    />
  ) : null;
}

function CreditNoteEditorBody({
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

  const existingQuery = useQuery({
    queryKey: ["tenant", companyId, "credit-notes", "detail", id],
    queryFn: ({ signal }) => api.creditNote(id!, signal),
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
  const [originalInvoiceId, setOriginalInvoiceId] = useState("");
  const [creditDate, setCreditDate] = useState(today);
  const [reason, setReason] = useState("");
  const [reference, setReference] = useState("");
  const [notes, setNotes] = useState("");
  const [lines, setLines] = useState<DraftCNLine[]>([
    {
      description: "",
      quantity: "1",
      unit_price: "",
      account_id: "",
      tax_rate_id: "",
    },
  ]);
  const [allocMap, setAllocMap] = useState<Record<string, string>>({});
  const [batchId, setBatchId] = useState("");
  const [hydratedId, setHydratedId] = useState<string | null>(null);
  const [formError, setFormError] = useState<Error | null>(null);

  if (existing && hydratedId !== existing.id) {
    setHydratedId(existing.id);
    setCustomerId(existing.customer_id);
    setOriginalInvoiceId(existing.original_invoice_id ?? "");
    setCreditDate(existing.credit_note_date);
    setReason(existing.reason);
    setReference(existing.reference);
    setNotes(existing.notes);
    setLines(
      existing.lines.map((l) => ({
        description: l.description,
        quantity: l.quantity,
        unit_price: l.unit_price,
        account_id: l.account_id,
        tax_rate_id: l.tax_rate_id ?? "",
      })),
    );
    const nextMap: Record<string, string> = {};
    for (const a of existing.allocations ?? [])
      nextMap[a.invoice_id] = a.amount;
    setAllocMap(nextMap);
  }

  const invoicesQuery = useQuery({
    queryKey: [
      "tenant",
      companyId,
      "sales-invoices",
      "for-cn-customer",
      customerId,
    ],
    queryFn: ({ signal }) =>
      api.salesInvoices(1, signal, {
        status: "posted",
        customer_id: customerId,
      }),
    enabled: Boolean(customerId),
  });

  const customerInvoices = invoicesQuery.data?.items ?? [];
  const revenueAccounts = useMemo(
    () =>
      (accountsQuery.data?.items ?? []).filter(
        (a) => a.is_active && a.type === "revenue",
      ),
    [accountsQuery.data],
  );
  const vatRates = useMemo(
    () =>
      (taxRatesQuery.data?.items ?? []).filter(
        (r) => r.is_active && r.kind === "vat",
      ),
    [taxRatesQuery.data],
  );
  const vatRateMap = useMemo(
    () => new Map(vatRates.map((r) => [r.id, r])),
    [vatRates],
  );

  const preview = useMemo(() => {
    let sub = BigInt(0);
    let vat = BigInt(0);
    for (const l of lines) {
      const q = parseDecimal4(l.quantity);
      const p = parseDecimal4(l.unit_price);
      if (q && p) {
        const net = invoiceLineCents(q, p);
        sub += net;
        const rate = l.tax_rate_id ? vatRateMap.get(l.tax_rate_id) : undefined;
        const r4 = rate ? parseTaxRate(rate.rate) : null;
        if (r4) vat += invoiceVatCents(net, r4);
      }
    }
    return { sub, vat, total: sub + vat };
  }, [lines, vatRateMap]);

  const onOriginalInvoiceChange = (invId: string) => {
    setOriginalInvoiceId(invId);
    if (!invId) return;
    const inv = customerInvoices.find((i: SalesInvoice) => i.id === invId);
    if (!inv) return;
    const due = decimalCents(inv.balance_due);
    if (due > BigInt(0) && preview.total > BigInt(0)) {
      const suggest = preview.total < due ? preview.total : due;
      setAllocMap((prev) => ({ ...prev, [inv.id]: formatCents(suggest) }));
    }
  };

  const saveMutation = useMutation({
    mutationFn: async (mode: "draft" | "post" | "batch") => {
      setFormError(null);
      if (!customerId) throw new Error("Select a customer.");
      if (!reason.trim()) throw new Error("Provide a credit note reason.");
      const allocations: ProposedAllocation[] = [];
      for (const [invoice_id, amt] of Object.entries(allocMap)) {
        const c = parseAmount(amt);
        if (c && c > BigInt(0))
          allocations.push({ invoice_id, amount: formatCents(c) });
      }
      const payload = {
        customer_id: customerId,
        original_invoice_id: originalInvoiceId || null,
        credit_note_date: creditDate,
        reason,
        reference,
        notes,
        lines: lines.map((l) => ({
          description: l.description,
          quantity: l.quantity,
          unit_price: l.unit_price,
          account_id: l.account_id,
          tax_rate_id: l.tax_rate_id || null,
        })),
        allocations,
      };
      const saved = id
        ? await api.updateCreditNote(id, {
            ...payload,
            version: existing!.version,
          })
        : await api.createCreditNote(payload);
      if (mode === "post") {
        const posted = await api.postCreditNote(saved.id);
        return { dest: creditNotePath(posted.id), msg: "Credit note posted" };
      }
      if (mode === "batch") {
        if (!batchId) throw new Error("Select an open batch.");
        await api.addJournalBatchItem(batchId, "credit_note", saved.id);
        return {
          dest: journalBatchPath(batchId),
          msg: "Added credit note to batch",
        };
      }
      return { dest: creditNotePath(saved.id), msg: "Credit note saved" };
    },
    onSuccess: async ({ dest, msg }) => {
      await client.invalidateQueries({
        queryKey: ["tenant", companyId, "credit-notes"],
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
        title={id ? "Edit draft credit note" : "New credit note"}
        aside={
          <Button asChild variant="outline">
            <Link href={id ? creditNotePath(id) : routes.creditNotes}>
              <ArrowLeft aria-hidden="true" />
              Back
            </Link>
          </Button>
        }
      />
      <ErrorNotice error={formError} />
      <Panel>
        <div className="grid gap-4 md:grid-cols-3">
          <Field id="cn-cust-ed" label="Customer">
            <Select
              id="cn-cust-ed"
              value={customerId}
              onChange={(e) => {
                setCustomerId(e.target.value);
                setOriginalInvoiceId("");
                setAllocMap({});
              }}
            >
              <option value="">Select customer</option>
              {(customersQuery.data?.items ?? []).map((c) => (
                <option key={c.id} value={c.id}>
                  {c.code} · {c.name}
                </option>
              ))}
            </Select>
          </Field>
          <Field id="cn-orig" label="Original invoice (optional)">
            <Select
              id="cn-orig"
              value={originalInvoiceId}
              onChange={(e) => onOriginalInvoiceChange(e.target.value)}
            >
              <option value="">Standalone credit note</option>
              {customerInvoices.map((inv) => (
                <option key={inv.id} value={inv.id}>
                  {inv.invoice_number} · Due {inv.balance_due}
                </option>
              ))}
            </Select>
          </Field>
          <Field id="cn-date" label="Credit note date">
            <Input
              id="cn-date"
              type="date"
              value={creditDate}
              onChange={(e) => setCreditDate(e.target.value)}
            />
          </Field>
          <Field id="cn-reason" label="Reason">
            <Input
              id="cn-reason"
              value={reason}
              onChange={(e) => setReason(e.target.value)}
              placeholder="Return or price adjustment"
            />
          </Field>
          <Field id="cn-ref" label="Reference">
            <Input
              id="cn-ref"
              value={reference}
              onChange={(e) => setReference(e.target.value)}
            />
          </Field>
          <Field id="cn-notes" label="Notes">
            <Textarea
              id="cn-notes"
              rows={2}
              value={notes}
              onChange={(e) => setNotes(e.target.value)}
            />
          </Field>
        </div>
      </Panel>

      <Panel>
        <div className="mb-3 flex flex-wrap items-center justify-between gap-2">
          <h2 className="text-base font-semibold">Credit note lines</h2>
          <Button
            type="button"
            size="sm"
            variant="outline"
            onClick={() =>
              setLines((prev) => [
                ...prev,
                {
                  description: "",
                  quantity: "1",
                  unit_price: "",
                  account_id: "",
                  tax_rate_id: "",
                },
              ])
            }
          >
            <Plus aria-hidden="true" />
            Add line
          </Button>
        </div>
        <div className="space-y-3">
          {lines.map((l, idx) => (
            <div key={idx} className="grid gap-2 md:grid-cols-12">
              <div className="md:col-span-3">
                <Input
                  placeholder="Description"
                  value={l.description}
                  onChange={(e) =>
                    setLines((prev) =>
                      prev.map((row, i) =>
                        i === idx
                          ? { ...row, description: e.target.value }
                          : row,
                      ),
                    )
                  }
                />
              </div>
              <div className="md:col-span-2">
                <Input
                  placeholder="Qty"
                  value={l.quantity}
                  onChange={(e) =>
                    setLines((prev) =>
                      prev.map((row, i) =>
                        i === idx ? { ...row, quantity: e.target.value } : row,
                      ),
                    )
                  }
                />
              </div>
              <div className="md:col-span-2">
                <Input
                  placeholder="Unit price"
                  value={l.unit_price}
                  onChange={(e) =>
                    setLines((prev) =>
                      prev.map((row, i) =>
                        i === idx
                          ? { ...row, unit_price: e.target.value }
                          : row,
                      ),
                    )
                  }
                />
              </div>
              <div className="md:col-span-2">
                <Select
                  value={l.account_id}
                  onChange={(e) =>
                    setLines((prev) =>
                      prev.map((row, i) =>
                        i === idx
                          ? { ...row, account_id: e.target.value }
                          : row,
                      ),
                    )
                  }
                >
                  <option value="">Revenue account</option>
                  {revenueAccounts.map((a) => (
                    <option key={a.id} value={a.id}>
                      {a.code} · {a.name}
                    </option>
                  ))}
                </Select>
              </div>
              <div className="md:col-span-2">
                <Select
                  value={l.tax_rate_id}
                  onChange={(e) =>
                    setLines((prev) =>
                      prev.map((row, i) =>
                        i === idx
                          ? { ...row, tax_rate_id: e.target.value }
                          : row,
                      ),
                    )
                  }
                >
                  <option value="">No VAT</option>
                  {vatRates.map((r) => (
                    <option key={r.id} value={r.id}>
                      {r.name} ({r.rate}%)
                    </option>
                  ))}
                </Select>
              </div>
              <div className="md:col-span-1">
                <Button
                  type="button"
                  size="icon"
                  variant="outline"
                  disabled={lines.length === 1}
                  onClick={() =>
                    setLines((prev) => prev.filter((_, i) => i !== idx))
                  }
                >
                  <Trash2 aria-hidden="true" />
                </Button>
              </div>
            </div>
          ))}
        </div>
        <div className="mt-4 flex flex-wrap gap-6 text-sm font-medium">
          <span>Subtotal: {formatCents(preview.sub)}</span>
          <span>VAT: {formatCents(preview.vat)}</span>
          <span>Total: {formatCents(preview.total)}</span>
        </div>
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

export function CreditNoteDetailView({ id }: { id: string }) {
  const { company, role } = useWorkspace();
  return company ? (
    <CreditNoteDetailBody
      companyId={company.id}
      isAdmin={role === "admin"}
      id={id}
    />
  ) : null;
}

function CreditNoteDetailBody({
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
    queryKey: ["tenant", companyId, "credit-notes", "detail", id],
    queryFn: ({ signal }) => api.creditNote(id, signal),
  });
  const cn = query.data;
  const openInvoicesQuery = useQuery({
    queryKey: [
      "tenant",
      companyId,
      "sales-invoices",
      "open-for-cn",
      cn?.customer_id,
    ],
    queryFn: ({ signal }) =>
      api.salesInvoices(1, signal, {
        status: "posted",
        customer_id: cn!.customer_id,
      }),
    enabled: Boolean(
      cn &&
      cn.status === "posted" &&
      decimalCents(cn.unapplied_amount) > BigInt(0),
    ),
  });

  const action = useMutation({
    mutationFn: async (op: "post" | "void" | "delete") => {
      if (op === "post") return api.postCreditNote(id);
      if (op === "void")
        return api.voidCreditNote(id, {
          reason: voidReason,
          void_date: voidDate.trim() || undefined,
        });
      await api.deleteCreditNote(id);
      return null;
    },
    onSuccess: async (res, op) => {
      await client.invalidateQueries({
        queryKey: ["tenant", companyId, "credit-notes"],
      });
      if (op === "delete") {
        toast.success("Draft deleted");
        router.push(routes.creditNotes);
        return;
      }
      if (res) {
        client.setQueryData(
          ["tenant", companyId, "credit-notes", "detail", id],
          res,
        );
        await refreshJournal(client, companyId);
        await client.invalidateQueries({
          queryKey: customerKey(companyId, res.customer_id),
        });
      }
      setVoidOpen(false);
      toast.success(
        op === "post" ? "Credit note posted" : "Credit note voided",
      );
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
      let latest = await api.allocateCreditNote(id, allocations[0]);
      for (const allocation of allocations.slice(1)) {
        latest = await api.allocateCreditNote(id, allocation);
      }
      return latest;
    },
    onSuccess: async (res) => {
      client.setQueryData(
        ["tenant", companyId, "credit-notes", "detail", id],
        res,
      );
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
      if (cn)
        await client.invalidateQueries({
          queryKey: customerKey(companyId, cn.customer_id),
        });
      toast.success("Allocation reversed");
    },
  });

  const download = useMutation({
    mutationFn: () => api.creditNotePDF(id),
    onSuccess: (file) =>
      downloadFile(
        file,
        cn?.credit_note_number
          ? `${cn.credit_note_number}.pdf`
          : `draft-credit-note-${id.slice(0, 8)}.pdf`,
      ),
  });

  if (query.isPending) return <Loading />;
  if (query.isError)
    return (
      <ErrorState error={query.error} retry={() => void query.refetch()} />
    );
  if (!cn) return null;

  const openInvoices = (openInvoicesQuery.data?.items ?? []).filter(
    (inv) => decimalCents(inv.balance_due) > BigInt(0),
  );

  return (
    <>
      <Link
        href={routes.creditNotes}
        className={`${accountingLink} mb-3 inline-flex items-center gap-2 text-sm`}
      >
        <ArrowLeft aria-hidden="true" className="size-4" />
        Back to credit notes
      </Link>
      <div className="space-y-6">
        <Panel className="space-y-5">
          <div className="flex flex-wrap items-start justify-between gap-4">
            <div>
              <div className="flex flex-wrap items-center gap-2">
                <h1 className="text-2xl font-bold tracking-tight">
                  {cn.credit_note_number ?? "Draft credit note"}
                </h1>
                <AccountingBadge status={cn.status} />
              </div>
              <p className="mt-1 text-sm text-muted-foreground">
                Credit note details, ledger link, and invoice allocations.
              </p>
            </div>
          </div>
          <dl className="grid gap-4 text-sm sm:grid-cols-2 lg:grid-cols-4">
            <div>
              <dt className="text-xs text-muted-foreground">
                Credit note date
              </dt>
              <dd className="mt-1 font-semibold">
                {formatDate(cn.credit_note_date)}
              </dd>
            </div>
            <div>
              <dt className="text-xs text-muted-foreground">Reason</dt>
              <dd className="mt-1 font-semibold">{cn.reason || text.none}</dd>
            </div>
            <div>
              <dt className="text-xs text-muted-foreground">Reference</dt>
              <dd className="mt-1">{cn.reference || text.none}</dd>
            </div>
            <div>
              <dt className="text-xs text-muted-foreground">Customer</dt>
              <dd className="mt-1">
                <Link
                  href={customerPath(cn.customer_id)}
                  className={accountingLink}
                >
                  Customer profile
                </Link>
              </dd>
            </div>
            {cn.journal_entry_id && (
              <div>
                <dt className="text-xs text-muted-foreground">Journal entry</dt>
                <dd className="mt-1">
                  <Link
                    href={journalEntryPath(cn.journal_entry_id)}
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
            {cn.status === "draft" && (
              <>
                <Button asChild size="sm" variant="outline">
                  <Link href={`${creditNotePath(id)}/edit`}>Edit</Link>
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
            {cn.status === "posted" && isAdmin && (
              <Button
                size="sm"
                variant="outline"
                onClick={() => setVoidOpen(true)}
              >
                Void
              </Button>
            )}
          </div>
          {cn.void_reason && (
            <p className="text-sm text-muted-foreground">
              Voided for this reason: {cn.void_reason}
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
            label="Credit note totals"
            values={[
              { label: "Subtotal", amount: cn.subtotal },
              { label: "VAT", amount: cn.vat_total },
              { label: "Total", amount: cn.total },
              { label: "Allocated", amount: cn.amount_allocated },
              { label: "Unapplied", amount: cn.unapplied_amount },
            ]}
          />
        </Panel>
        <section className="overflow-hidden rounded-xl border border-border bg-card shadow-xs">
          <h2 className="px-4 py-4 text-lg font-semibold">Lines</h2>
          <Table
            columns={[
              "Description",
              { label: "Qty", align: "right" },
              { label: "Unit price", align: "right" },
              { label: "VAT", align: "right" },
              { label: "Total", align: "right" },
            ]}
          >
            {cn.lines.map((l) => (
              <tr key={l.id} className="hover:bg-muted/40">
                <td>{l.description}</td>
                <td className="text-right tabular-nums">{l.quantity}</td>
                <td className="text-right tabular-nums">{l.unit_price}</td>
                <td className="text-right tabular-nums">{l.vat_amount}</td>
                <td className="text-right tabular-nums">{l.line_total}</td>
              </tr>
            ))}
          </Table>
        </section>
        <section className="overflow-hidden rounded-xl border border-border bg-card shadow-xs">
          <h2 className="px-4 py-4 text-lg font-semibold">Allocations</h2>
          {(cn.allocations ?? []).length === 0 ? (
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
              {(cn.allocations ?? []).map((a) => (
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
                    {a.status === "active" && cn.status === "posted" && (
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

        {cn.status === "posted" &&
          decimalCents(cn.unapplied_amount) > BigInt(0) &&
          openInvoices.length > 0 && (
            <section className="overflow-hidden rounded-xl border border-border bg-card shadow-xs">
              <div className="flex flex-wrap items-center justify-between gap-2 px-4 py-4">
                <h2 className="text-lg font-semibold">
                  Apply unapplied credit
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
          title="Void credit note"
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
              Reverse this posted credit note in the ledger. Active allocations
              must be reversed first.
            </p>
            <Field id="void-cn-date" label="Void date">
              <Input
                id="void-cn-date"
                type="date"
                value={voidDate}
                onChange={(e) => setVoidDate(e.target.value)}
              />
              <p className="text-xs text-muted-foreground">
                Leave blank to use today’s UTC date.
              </p>
            </Field>
            <Field id="void-cn-reason" label="Reason">
              <Input
                id="void-cn-reason"
                value={voidReason}
                onChange={(e) => setVoidReason(e.target.value)}
              />
            </Field>
            <div className="flex justify-end gap-2">
              <Button
                type="button"
                variant="outline"
                onClick={() => setVoidOpen(false)}
              >
                Cancel
              </Button>
              <Button type="submit" disabled={action.isPending}>
                Void credit note
              </Button>
            </div>
          </form>
        </Modal>
      )}
    </>
  );
}
