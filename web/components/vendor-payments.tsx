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
  refreshJournal,
  Totals,
  vendorPaymentKey,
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
import {
  parseTaxRate,
  type PayableListFilters,
  type ProposedBillAllocation,
  type PurchaseBill,
  type VendorPayment,
} from "@/lib/partners";
import {
  journalBatchPath,
  journalEntryPath,
  purchaseBillPath,
  routes,
  vendorPath,
  vendorPaymentPath,
} from "@/lib/routes";
import { downloadFile } from "@/lib/utils";

const paymentMethods = [
  ["cash", "Cash"],
  ["bank_transfer", "Bank transfer"],
  ["cheque", "Cheque"],
  ["mobile_money", "Mobile money"],
  ["other", "Other"],
] as const;

const hundredMillion = BigInt(1000000);
const halfMillion = BigInt(500000);

function suggestWithholdingCents(
  rate4: bigint,
  allocations: Record<string, string>,
  bills: PurchaseBill[],
): bigint {
  let netAllocated = BigInt(0);
  for (const bill of bills) {
    const raw = allocations[bill.id] ?? "";
    const allocCents = raw && parseAmount(raw) ? decimalCents(raw) : BigInt(0);
    if (allocCents <= BigInt(0)) continue;
    const totalCents = decimalCents(bill.total);
    const subCents = decimalCents(bill.subtotal);
    if (totalCents <= BigInt(0)) continue;
    // Net (before VAT) share of the allocated amount, rounded half-up to cents.
    netAllocated +=
      (allocCents * subCents + totalCents / BigInt(2)) / totalCents;
  }
  return (netAllocated * rate4 + halfMillion) / hundredMillion;
}

export function VendorPaymentsList() {
  const { company } = useWorkspace();
  return company ? <VendorPaymentsListBody companyId={company.id} /> : null;
}

function VendorPaymentsListBody({ companyId }: { companyId: string }) {
  const [page, setPage] = useState(1);
  const [filters, setFilters] = useState<PayableListFilters>({});
  const vendorsQuery = useQuery({
    queryKey: ["tenant", companyId, "vendors", "picker"],
    queryFn: ({ signal }) => api.allVendors(signal),
  });
  const query = useQuery({
    queryKey: ["tenant", companyId, "vendor-payments", "list", page, filters],
    queryFn: ({ signal }) => api.vendorPayments(page, signal, filters),
  });
  const vendorMap = useMemo(
    () => new Map((vendorsQuery.data ?? []).map((v) => [v.id, v.name])),
    [vendorsQuery.data],
  );

  return (
    <>
      <PageHeading
        title="Vendor payments"
        description="Record supplier payments, withholding tax, and purchase bill allocations."
        aside={
          <Button asChild>
            <Link href={routes.newVendorPayment}>
              <Plus aria-hidden="true" />
              New payment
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
            <Field id="vpay-search" label="Search">
              <Input
                id="vpay-search"
                name="q"
                type="search"
                placeholder="Payment number or reference"
                defaultValue={filters.q ?? ""}
              />
            </Field>
            <Field id="vpay-status" label="Status">
              <Select
                id="vpay-status"
                name="status"
                defaultValue={filters.status ?? ""}
              >
                <option value="">All statuses</option>
                <option value="draft">Draft</option>
                <option value="posted">Posted</option>
                <option value="void">Void</option>
              </Select>
            </Field>
            <Field id="vpay-vendor" label="Vendor">
              <Select
                id="vpay-vendor"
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
            <Field id="vpay-from" label="From date">
              <Input
                id="vpay-from"
                name="from"
                type="date"
                defaultValue={filters.from ?? ""}
              />
            </Field>
            <Field id="vpay-to" label="To date">
              <Input
                id="vpay-to"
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
              No vendor payments found.
            </p>
          ) : (
            <Table
              columns={[
                "Payment",
                "Vendor",
                "Date",
                "Method",
                { label: "Paid", align: "right" },
                { label: "Withholding", align: "right" },
                { label: "Unapplied", align: "right" },
                "Status",
              ]}
            >
              {query.data.items.map((p: VendorPayment) => (
                <tr key={p.id} className="hover:bg-muted/40">
                  <td>
                    <Link
                      href={vendorPaymentPath(p.id)}
                      className={accountingLink}
                    >
                      {p.payment_number ?? "Draft payment"}
                    </Link>
                  </td>
                  <td>{vendorMap.get(p.vendor_id) ?? text.none}</td>
                  <td className="whitespace-nowrap">
                    {formatDate(p.payment_date)}
                  </td>
                  <td className="capitalize">
                    {p.payment_method.replaceAll("_", " ")}
                  </td>
                  <td className="text-right tabular-nums">{p.amount_paid}</td>
                  <td className="text-right tabular-nums">
                    {p.withholding_amount}
                  </td>
                  <td className="text-right tabular-nums">
                    {p.unapplied_amount}
                  </td>
                  <td>
                    <AccountingBadge status={p.status} />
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

export function VendorPaymentForm({ id }: { id?: string }) {
  const { company, role } = useWorkspace();
  return company ? (
    <VendorPaymentFormBody
      companyId={company.id}
      postingMode={company.posting_mode}
      isAdmin={role === "admin"}
      id={id}
    />
  ) : null;
}

function VendorPaymentFormBody({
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

  const existing = useQuery({
    queryKey: vendorPaymentKey(companyId, id ?? ""),
    queryFn: ({ signal }) => api.vendorPayment(id!, signal),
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
        <p className="mb-3 text-sm">This vendor payment is not a draft.</p>
        <Link
          href={vendorPaymentPath(existing.data.id)}
          className={accountingLink}
        >
          View payment
        </Link>
      </Panel>
    );
  }

  return (
    <PaymentEditor
      key={existing.data?.id ?? "new"}
      companyId={companyId}
      postingMode={postingMode}
      isAdmin={isAdmin}
      today={today}
      existing={existing.data}
      onDone={(savedId) => {
        void refreshJournal(client, companyId);
        router.push(vendorPaymentPath(savedId));
      }}
      onAddedToBatch={(batchId) => {
        void refreshJournal(client, companyId);
        router.push(journalBatchPath(batchId));
      }}
    />
  );
}

function PaymentEditor({
  companyId,
  postingMode,
  isAdmin,
  today,
  existing,
  onDone,
  onAddedToBatch,
}: {
  companyId: string;
  postingMode: "realtime" | "batch";
  isAdmin: boolean;
  today: string;
  existing?: Awaited<ReturnType<typeof api.vendorPayment>>;
  onDone: (id: string) => void;
  onAddedToBatch: (batchId: string) => void;
}) {
  const [vendorId, setVendorId] = useState(existing?.vendor_id ?? "");
  const [paymentDate, setPaymentDate] = useState(
    existing?.payment_date ?? today,
  );
  const [accountId, setAccountId] = useState(existing?.account_id ?? "");
  const [method, setMethod] = useState(
    existing?.payment_method ?? "bank_transfer",
  );
  const [reference, setReference] = useState(existing?.reference ?? "");
  const [notes, setNotes] = useState(existing?.notes ?? "");
  const [amountPaid, setAmountPaid] = useState(existing?.amount_paid ?? "0.00");
  const [withholdingAmount, setWithholdingAmount] = useState(
    existing?.withholding_amount ?? "0.00",
  );
  const [whtManual, setWhtManual] = useState(!!existing);
  const [batchId, setBatchId] = useState("");
  const [allocMap, setAllocMap] = useState<Record<string, string>>(() => {
    const initial: Record<string, string> = {};
    for (const a of existing?.allocations ?? []) {
      if (a.status === "pending") initial[a.bill_id] = a.amount;
    }
    return initial;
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
  const batchesQuery = useQuery({
    queryKey: ["tenant", companyId, "journal-batches", "open"],
    queryFn: ({ signal }) => api.openJournalBatches(signal),
    enabled: postingMode === "batch" && !existing,
  });
  const billsQuery = useQuery({
    queryKey: ["tenant", companyId, "purchase-bills", "open", vendorId],
    queryFn: ({ signal }) =>
      api.allPurchaseBills(signal, { vendor_id: vendorId, status: "posted" }),
    enabled: !!vendorId,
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
  const openBills = useMemo(
    () =>
      (billsQuery.data ?? [])
        .filter((b) => decimalCents(b.balance_due) > BigInt(0))
        .sort((a, b) => a.due_date.localeCompare(b.due_date)),
    [billsQuery.data],
  );
  const selectedVendor = useMemo(
    () => (vendorsQuery.data ?? []).find((v) => v.id === vendorId),
    [vendorsQuery.data, vendorId],
  );
  const defaultWhtRate = useMemo(() => {
    const rid = selectedVendor?.default_withholding_rate_id;
    if (!rid) return null;
    const found = (ratesQuery.data ?? []).find(
      (r) => r.id === rid && r.is_active && r.kind === "withholding",
    );
    if (!found) return null;
    const rate4 = parseTaxRate(found.rate);
    return rate4 !== null ? { name: found.name, rate4 } : null;
  }, [selectedVendor, ratesQuery.data]);

  const paidCents = parseAmount(amountPaid)
    ? decimalCents(amountPaid)
    : BigInt(0);
  const whtCents = parseAmount(withholdingAmount)
    ? decimalCents(withholdingAmount)
    : BigInt(0);
  const totalSettledCents = paidCents + whtCents;
  const allocatedCents = Object.values(allocMap).reduce(
    (sum, val) =>
      sum + (val && parseAmount(val) ? decimalCents(val) : BigInt(0)),
    BigInt(0),
  );
  const remainderCents = totalSettledCents - allocatedCents;

  const suggestedWhtCents = useMemo(() => {
    if (!defaultWhtRate) return null;
    return suggestWithholdingCents(defaultWhtRate.rate4, allocMap, openBills);
  }, [defaultWhtRate, allocMap, openBills]);

  const allocateOldest = () => {
    let left = totalSettledCents;
    const next: Record<string, string> = {};
    for (const bill of openBills) {
      if (left <= BigInt(0)) break;
      const due = decimalCents(bill.balance_due);
      const take = due < left ? due : left;
      next[bill.id] = formatCents(take);
      left -= take;
    }
    setAllocMap(next);
    if (defaultWhtRate && !whtManual) {
      const sWht = suggestWithholdingCents(
        defaultWhtRate.rate4,
        next,
        openBills,
      );
      if (sWht > BigInt(0)) {
        setWithholdingAmount(formatCents(sWht));
      }
    }
  };

  const buildAllocations = (): ProposedBillAllocation[] =>
    Object.entries(allocMap)
      .filter(([, amt]) => amt && parseAmount(amt) && decimalCents(amt) > 0)
      .map(([bill_id, amount]) => ({ bill_id, amount: amount.trim() }));

  const saveMutation = useMutation({
    mutationFn: async (mode: "draft" | "post" | "batch") => {
      setFormError(null);
      if (!vendorId) throw new Error("Choose a vendor.");
      if (!accountId) throw new Error("Choose a payment account.");
      if (parseAmount(amountPaid) === null) throw new Error(amountInputHint);
      if (parseAmount(withholdingAmount) === null)
        throw new Error(amountInputHint);
      if (totalSettledCents <= BigInt(0)) {
        throw new Error(
          "Total settled (paid + withholding) must be above zero.",
        );
      }
      if (remainderCents < BigInt(0)) {
        throw new Error("Allocations cannot exceed total settled.");
      }
      if (mode === "batch" && !batchId) {
        throw new Error("Select an open batch.");
      }
      const body = {
        vendor_id: vendorId,
        payment_date: paymentDate,
        account_id: accountId,
        payment_method: method,
        reference,
        notes,
        amount_paid: amountPaid.trim(),
        withholding_amount: withholdingAmount.trim(),
        allocations: buildAllocations(),
      };
      const saved = existing
        ? await api.updateVendorPayment(existing.id, {
            ...body,
            version: existing.version,
          })
        : await api.createVendorPayment(body);
      if (mode === "post") {
        await api.postVendorPayment(saved.id);
      } else if (mode === "batch") {
        await api.addJournalBatchItem(batchId, "vendor_payment", saved.id);
      }
      return { saved, mode };
    },
    onSuccess: ({ saved, mode }) => {
      if (mode === "batch") {
        toast.success("Vendor payment added to batch.");
        onAddedToBatch(batchId);
      } else {
        toast.success(
          mode === "post" ? "Vendor payment posted." : "Vendor payment saved.",
        );
        onDone(saved.id);
      }
    },
    onError: (err) => setFormError(err),
  });

  const vendorOptions = (vendorsQuery.data ?? []).filter(
    (v) => v.is_active || isAdmin || v.id === existing?.vendor_id,
  );

  return (
    <div className="space-y-6">
      <Link
        href={existing ? vendorPaymentPath(existing.id) : routes.vendorPayments}
        className={`${accountingLink} mb-3 inline-flex items-center gap-2 text-sm`}
      >
        <ArrowLeft className="size-4" aria-hidden="true" />
        {existing
          ? (existing.payment_number ?? "Draft payment")
          : "Vendor payments"}
      </Link>
      <PageHeading
        title={existing ? "Edit vendor payment" : "New vendor payment"}
        description="Record a supplier payment, optionally withhold tax, and allocate across open bills."
      />
      <ErrorNotice error={formError} />
      <Panel className="space-y-4">
        <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
          <Field id="pay-vendor" label="Vendor">
            <Select
              id="pay-vendor"
              value={vendorId}
              disabled={vendorsQuery.isPending}
              onChange={(e) => {
                setVendorId(e.target.value);
                setAllocMap({});
                setWhtManual(false);
              }}
            >
              <option value="">Select vendor</option>
              {vendorOptions.map((v) => (
                <option key={v.id} value={v.id}>
                  {v.code} · {v.name}
                  {!v.is_active ? " (inactive)" : ""}
                </option>
              ))}
            </Select>
          </Field>
          <Field id="pay-date" label="Payment date">
            <Input
              id="pay-date"
              type="date"
              value={paymentDate}
              onChange={(e) => setPaymentDate(e.target.value)}
            />
          </Field>
          <Field id="pay-acct" label="Payment account">
            <Select
              id="pay-acct"
              value={accountId}
              disabled={accountsQuery.isPending}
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
          <Field id="pay-method" label="Method">
            <Select
              id="pay-method"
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
          <Field id="pay-ref" label="Reference">
            <Input
              id="pay-ref"
              value={reference}
              onChange={(e) => setReference(e.target.value)}
            />
          </Field>
          <Field id="pay-paid" label="Amount paid">
            <Input
              id="pay-paid"
              inputMode="decimal"
              value={amountPaid}
              onChange={(e) => setAmountPaid(e.target.value)}
            />
          </Field>
          <Field id="pay-wht" label="Withholding amount">
            <Input
              id="pay-wht"
              inputMode="decimal"
              value={withholdingAmount}
              onChange={(e) => {
                setWhtManual(true);
                setWithholdingAmount(e.target.value);
              }}
            />
            {defaultWhtRate && suggestedWhtCents !== null && (
              <div className="flex flex-wrap items-center gap-2 text-xs text-muted-foreground">
                <span>
                  Suggested ({defaultWhtRate.name} of net allocated):{" "}
                  <strong className="tabular-nums">
                    {formatCents(suggestedWhtCents)}
                  </strong>
                </span>
                <Button
                  type="button"
                  size="sm"
                  variant="ghost"
                  className="h-6 px-2 text-xs"
                  onClick={() => {
                    setWhtManual(false);
                    setWithholdingAmount(formatCents(suggestedWhtCents));
                  }}
                >
                  Apply suggested
                </Button>
              </div>
            )}
          </Field>
        </div>
        <Field id="pay-notes" label="Notes">
          <Textarea
            id="pay-notes"
            value={notes}
            onChange={(e) => setNotes(e.target.value)}
          />
        </Field>
        {postingMode === "batch" && !existing && (
          <Field id="pay-batch" label="Open batch">
            <Select
              id="pay-batch"
              className="max-w-xl"
              value={batchId}
              disabled={batchesQuery.isPending}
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
        <Totals
          label="Payment summary"
          live
          values={[
            { label: "Amount paid", amount: formatCents(paidCents) },
            { label: "Withholding tax", amount: formatCents(whtCents) },
            { label: "Total settled", amount: formatCents(totalSettledCents) },
            { label: "Allocated", amount: formatCents(allocatedCents) },
          ]}
        />
        <p
          role="status"
          className={
            remainderCents < BigInt(0)
              ? "text-sm font-medium text-destructive"
              : "text-sm text-muted-foreground"
          }
        >
          Unapplied remainder: {formatCents(remainderCents)}
        </p>
      </Panel>

      <Panel className="space-y-4">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <h2 className="text-base font-semibold">Open purchase bills</h2>
          <Button
            type="button"
            variant="outline"
            size="sm"
            disabled={!openBills.length || totalSettledCents <= BigInt(0)}
            onClick={allocateOldest}
          >
            Allocate oldest first
          </Button>
        </div>
        {!vendorId ? (
          <p className="text-sm text-muted-foreground">
            Select a vendor to view open bills.
          </p>
        ) : billsQuery.isPending ? (
          <Loading />
        ) : openBills.length === 0 ? (
          <p className="text-sm text-muted-foreground">
            No open purchase bills for this vendor.
          </p>
        ) : (
          <Table
            columns={[
              "Bill",
              "Supplier invoice",
              "Due date",
              { label: "Total", align: "right" },
              { label: "Balance due", align: "right" },
              { label: "Allocate", align: "right" },
            ]}
          >
            {openBills.map((bill) => (
              <tr key={bill.id}>
                <td>
                  <Link
                    href={purchaseBillPath(bill.id)}
                    className={accountingLink}
                  >
                    {bill.bill_number ?? "Bill"}
                  </Link>
                </td>
                <td>{bill.vendor_invoice_number}</td>
                <td className="whitespace-nowrap">
                  {formatDate(bill.due_date)}
                </td>
                <td className="text-right tabular-nums">{bill.total}</td>
                <td className="text-right tabular-nums">{bill.balance_due}</td>
                <td className="w-36 text-right">
                  <Input
                    aria-label={`Allocate to ${bill.bill_number ?? bill.id}`}
                    inputMode="decimal"
                    className="text-right tabular-nums"
                    placeholder="0.00"
                    value={allocMap[bill.id] ?? ""}
                    onChange={(e) =>
                      setAllocMap((prev) => ({
                        ...prev,
                        [bill.id]: e.target.value,
                      }))
                    }
                  />
                </td>
              </tr>
            ))}
          </Table>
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

export function VendorPaymentDetail({ id }: { id: string }) {
  const { company, role } = useWorkspace();
  return company ? (
    <VendorPaymentDetailBody
      companyId={company.id}
      postingMode={company.posting_mode}
      isAdmin={role === "admin"}
      id={id}
    />
  ) : null;
}

function VendorPaymentDetailBody({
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
    queryKey: vendorPaymentKey(companyId, id),
    queryFn: ({ signal }) => api.vendorPayment(id, signal),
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
    updated?: Awaited<ReturnType<typeof api.vendorPayment>>,
  ) => {
    if (updated) client.setQueryData(vendorPaymentKey(companyId, id), updated);
    await refreshJournal(client, companyId);
  };

  const postMutation = useMutation({
    mutationFn: () => api.postVendorPayment(id),
    onSuccess: async (saved) => {
      await refresh(saved);
      toast.success("Vendor payment posted.");
    },
    onError: (err) => setActionError(err),
  });
  const deleteMutation = useMutation({
    mutationFn: () => api.deleteVendorPayment(id),
    onSuccess: async () => {
      toast.success("Draft payment deleted.");
      await refreshJournal(client, companyId, vendorPaymentKey(companyId, id));
      router.replace(routes.vendorPayments);
    },
    onError: (err) => setActionError(err),
  });
  const voidMutation = useMutation({
    mutationFn: () =>
      api.voidVendorPayment(id, {
        reason: voidReason,
        void_date: voidDate || undefined,
      }),
    onSuccess: async (saved) => {
      setVoidOpen(false);
      await refresh(saved);
      toast.success("Vendor payment voided.");
    },
    onError: (err) => setActionError(err),
  });
  const allocateMutation = useMutation({
    mutationFn: () =>
      api.allocateVendorPayment(id, {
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
      await client.invalidateQueries({
        queryKey: vendorPaymentKey(companyId, id),
      });
      await refreshJournal(client, companyId);
      toast.success("Allocation reversed.");
    },
    onError: (err) => setActionError(err),
  });
  const pdfMutation = useMutation({
    mutationFn: () => api.vendorPaymentPDF(id),
    onSuccess: (blob) =>
      downloadFile(
        blob,
        query.data?.payment_number
          ? `${query.data.payment_number}.pdf`
          : `draft-vendor-payment-${id.slice(0, 8)}.pdf`,
      ),
    onError: (err) => setActionError(err),
  });

  if (query.isPending) return <Loading />;
  if (query.isError) {
    return (
      <ErrorState error={query.error} retry={() => void query.refetch()} />
    );
  }
  const payment = query.data;
  const vendor = (vendorsQuery.data ?? []).find(
    (v) => v.id === payment.vendor_id,
  );
  const billMap = new Map((billsQuery.data ?? []).map((b) => [b.id, b]));
  const openBills = (billsQuery.data ?? []).filter(
    (b) => decimalCents(b.balance_due) > BigInt(0),
  );
  const canApply =
    payment.status === "posted" &&
    decimalCents(payment.unapplied_amount) > BigInt(0);

  return (
    <div className="space-y-5">
      <Link
        href={routes.vendorPayments}
        className={`${accountingLink} mb-3 inline-flex items-center gap-2 text-sm`}
      >
        <ArrowLeft className="size-4" aria-hidden="true" />
        Vendor payments
      </Link>
      <PageHeading
        title={payment.payment_number ?? "Draft vendor payment"}
        description={vendor ? `${vendor.code} · ${vendor.name}` : undefined}
        aside={<AccountingBadge status={payment.status} />}
      />
      <ErrorNotice error={actionError} />
      <Panel className="space-y-4">
        <div className="flex flex-wrap items-start justify-between gap-4">
          <dl className="flex flex-wrap gap-x-6 gap-y-2 text-sm">
            <div>
              <dt className="text-xs text-muted-foreground">Payment date</dt>
              <dd className="mt-1 font-semibold">
                {formatDate(payment.payment_date)}
              </dd>
            </div>
            <div>
              <dt className="text-xs text-muted-foreground">Method</dt>
              <dd className="mt-1 capitalize">
                {payment.payment_method.replaceAll("_", " ")}
              </dd>
            </div>
            <div>
              <dt className="text-xs text-muted-foreground">Reference</dt>
              <dd className="mt-1">{payment.reference || text.none}</dd>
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
            {payment.journal_entry_id && (
              <div>
                <dt className="text-xs text-muted-foreground">Journal entry</dt>
                <dd className="mt-1">
                  <Link
                    href={journalEntryPath(payment.journal_entry_id)}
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
            {payment.status === "draft" && postingMode === "realtime" && (
              <Button
                size="sm"
                disabled={postMutation.isPending}
                onClick={() => postMutation.mutate()}
              >
                Post
              </Button>
            )}
            {payment.status === "draft" && (
              <>
                <Button asChild size="sm" variant="outline">
                  <Link href={`${vendorPaymentPath(id)}/edit`}>Edit draft</Link>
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
            {isAdmin && payment.status === "posted" && (
              <Button size="sm" onClick={() => setVoidOpen(true)}>
                Void payment
              </Button>
            )}
          </div>
        </div>
        {payment.void_reason && (
          <p className="text-sm text-muted-foreground">
            Voided: {payment.void_reason}
          </p>
        )}
        <Totals
          label="Payment totals"
          values={[
            { label: "Amount paid", amount: payment.amount_paid },
            { label: "Withholding tax", amount: payment.withholding_amount },
            { label: "Total settled", amount: payment.total_settled },
            { label: "Allocated", amount: payment.amount_allocated },
            { label: "Unapplied", amount: payment.unapplied_amount },
          ]}
        />
      </Panel>

      <Panel className="space-y-4">
        <h2 className="text-base font-semibold">Allocations</h2>
        {(payment.allocations ?? []).length === 0 ? (
          <p className="text-sm text-muted-foreground">
            No bill allocations yet.
          </p>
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
            {(payment.allocations ?? []).map((a) => (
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
                <td>
                  <span className="capitalize">{a.status}</span>
                </td>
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
              <Field id="apply-bill" label="Apply to open bill">
                <Select
                  id="apply-bill"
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
              <Field id="apply-amt" label="Amount">
                <Input
                  id="apply-amt"
                  inputMode="decimal"
                  placeholder={payment.unapplied_amount}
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
          title="Void payment"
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
            <Field id="vpay-void-date" label="Void date">
              <Input
                id="vpay-void-date"
                type="date"
                value={voidDate}
                onChange={(e) => setVoidDate(e.target.value)}
              />
            </Field>
            <Field id="vpay-void-reason" label="Reason">
              <Textarea
                id="vpay-void-reason"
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
                Void payment
              </Button>
            </div>
          </form>
        </Modal>
      )}
    </div>
  );
}
