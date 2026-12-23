"use client";

import Link from "next/link";
import { useRouter } from "next/navigation";
import { useId, useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { zodResolver } from "@hookform/resolvers/zod";
import { useForm } from "react-hook-form";
import { ArrowLeft, Plus } from "lucide-react";
import { toast } from "sonner";
import { z } from "zod";
import {
  accountLabel,
  AccountingBadge,
  accountingLink,
  purchaseBillKey,
  refreshJournal,
  Totals,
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
import type { BillFilters, PurchaseBill, TaxRate } from "@/lib/partners";
import { api, type Company } from "@/lib/api";
import { formatDate } from "@/lib/dates";
import { text } from "@/lib/i18n";
import {
  journalEntryPath,
  purchaseBillPath,
  routes,
  vendorPath,
} from "@/lib/routes";

export function PurchaseBills({
  initialStatus,
  initialVendorId,
  initialDueFrom,
  initialDueTo,
}: {
  initialStatus?: PurchaseBill["status"];
  initialVendorId?: string;
  initialDueFrom?: string;
  initialDueTo?: string;
}) {
  const { company } = useWorkspace();
  return company ? (
    <BillList
      key={`${company.id}-${initialStatus ?? "all"}-${initialVendorId ?? ""}-${initialDueFrom ?? ""}-${initialDueTo ?? ""}`}
      companyId={company.id}
      initialStatus={initialStatus}
      initialVendorId={initialVendorId}
      initialDueFrom={initialDueFrom}
      initialDueTo={initialDueTo}
    />
  ) : null;
}

function BillList({
  companyId,
  initialStatus,
  initialVendorId,
  initialDueFrom,
  initialDueTo,
}: {
  companyId: string;
  initialStatus?: PurchaseBill["status"];
  initialVendorId?: string;
  initialDueFrom?: string;
  initialDueTo?: string;
}) {
  const id = useId();
  const [page, setPage] = useState(1);
  const [filters, setFilters] = useState<BillFilters>({
    status: initialStatus,
    vendor_id: initialVendorId,
    due_from: initialDueFrom,
    due_to: initialDueTo,
  });
  const [status, setStatus] = useState(initialStatus ?? "");
  const [overdue, setOverdue] = useState(false);
  const vendors = useQuery({
    queryKey: ["tenant", companyId, "vendors", "all"],
    queryFn: ({ signal }) => api.allVendors(signal),
  });
  const query = useQuery({
    queryKey: ["tenant", companyId, "purchase-bills", "list", page, filters],
    queryFn: ({ signal }) => api.purchaseBills(page, signal, filters),
  });
  const names = new Map(
    (vendors.data ?? []).map((vendor) => [
      vendor.id,
      `${vendor.code} · ${vendor.name}`,
    ]),
  );
  function apply(next: BillFilters) {
    setFilters(next);
    setPage(1);
  }
  return (
    <>
      <PageHeading
        title="Purchase bills"
        description="Record vendor bills, track due dates, and follow payment status."
        aside={
          <Button asChild>
            <Link href={routes.newPurchaseBill}>
              <Plus aria-hidden="true" />
              New bill
            </Link>
          </Button>
        }
      />
      <Panel className="mb-5">
        <form
          className="space-y-4"
          onSubmit={(event) => {
            event.preventDefault();
            const data = new FormData(event.currentTarget);
            apply({
              status: String(data.get("status") ?? ""),
              vendor_id: String(data.get("vendor_id") ?? ""),
              from: String(data.get("from") ?? ""),
              to: String(data.get("to") ?? ""),
              due_from: String(data.get("due_from") ?? ""),
              due_to: String(data.get("due_to") ?? ""),
              overdue: overdue ? "true" : "",
              q: String(data.get("q") ?? "").trim(),
            });
          }}
          onReset={() => {
            setStatus("");
            setOverdue(false);
            apply({});
          }}
        >
          <div className="grid gap-3 sm:grid-cols-2 xl:grid-cols-4">
            <Field id={`${id}-q`} label="Search bills">
              <Input id={`${id}-q`} name="q" type="search" />
            </Field>
            <Field id={`${id}-status`} label="Status">
              <Select
                id={`${id}-status`}
                name="status"
                value={status}
                onChange={(event) =>
                  setStatus(event.target.value as typeof status)
                }
              >
                <option value="">All statuses</option>
                <option value="draft">Draft</option>
                <option value="posted">Posted</option>
                <option value="void">Void</option>
              </Select>
            </Field>
            <Field id={`${id}-vendor`} label="Vendor">
              <Select
                id={`${id}-vendor`}
                name="vendor_id"
                defaultValue={initialVendorId ?? ""}
                disabled={vendors.isPending}
              >
                <option value="">All vendors</option>
                {(vendors.data ?? []).map((vendor) => (
                  <option key={vendor.id} value={vendor.id}>
                    {vendor.code} · {vendor.name}
                  </option>
                ))}
              </Select>
            </Field>
            <Field id={`${id}-from`} label="From date">
              <Input id={`${id}-from`} name="from" type="date" />
            </Field>
            <Field id={`${id}-to`} label="To date">
              <Input id={`${id}-to`} name="to" type="date" />
            </Field>
            <Field id={`${id}-due-from`} label="Due from">
              <Input
                id={`${id}-due-from`}
                name="due_from"
                type="date"
                defaultValue={filters.due_from ?? ""}
              />
            </Field>
            <Field id={`${id}-due-to`} label="Due to">
              <Input
                id={`${id}-due-to`}
                name="due_to"
                type="date"
                defaultValue={filters.due_to ?? ""}
              />
            </Field>
          </div>
          <div className="flex flex-wrap items-center gap-4">
            <label className="flex items-center gap-2 text-sm font-semibold">
              <input
                type="checkbox"
                className="size-4 accent-primary"
                checked={overdue}
                onChange={(event) => setOverdue(event.target.checked)}
              />
              Overdue only
            </label>
            <Button
              type="button"
              variant="outline"
              size="sm"
              onClick={() => {
                const start = new Date();
                const end = new Date(start);
                end.setUTCDate(end.getUTCDate() + 7);
                apply({
                  ...filters,
                  status: "posted",
                  due_from: start.toISOString().slice(0, 10),
                  due_to: end.toISOString().slice(0, 10),
                });
              }}
            >
              Due this week
            </Button>
            <Button type="submit" size="sm">
              Apply filters
            </Button>
            <Button type="reset" variant="outline" size="sm">
              Clear filters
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
          {query.data.items.length ? (
            <Table
              columns={[
                "Bill",
                "Vendor",
                "Supplier invoice",
                "Date",
                "Due",
                { label: "Total", align: "right" },
                { label: "Balance due", align: "right" },
                "Status",
                "Payment",
              ]}
            >
              {query.data.items.map((bill) => (
                <tr key={bill.id} className="hover:bg-muted/40">
                  <td className="whitespace-nowrap">
                    <Link
                      href={purchaseBillPath(bill.id)}
                      className={accountingLink}
                    >
                      {bill.bill_number ?? "Draft"}
                    </Link>
                  </td>
                  <td className="min-w-36 wrap-break-word">
                    {names.get(bill.vendor_id) ?? bill.vendor_id}
                  </td>
                  <td>{bill.vendor_invoice_number || text.none}</td>
                  <td className="whitespace-nowrap">
                    {formatDate(bill.bill_date)}
                  </td>
                  <td className="whitespace-nowrap">
                    {formatDate(bill.due_date)}
                  </td>
                  <td className="text-right tabular-nums">{bill.total}</td>
                  <td className="text-right tabular-nums">
                    {bill.balance_due}
                  </td>
                  <td>
                    <AccountingBadge status={bill.status} />
                  </td>
                  <td>
                    <AccountingBadge status={bill.payment_status} />
                  </td>
                </tr>
              ))}
            </Table>
          ) : (
            <p className="p-8 text-center text-sm text-muted-foreground">
              No purchase bills match these filters.
            </p>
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

const voidSchema = z.object({
  reason: z.string().trim().min(1, "Enter a reason for voiding the bill."),
  void_date: z.union([z.literal(""), z.iso.date("Enter a valid void date.")]),
});

type BillAction =
  | { type: "post" | "delete" }
  | { type: "void"; reason: string; void_date?: string };

export function PurchaseBillPage({ id }: { id: string }) {
  const { company, role } = useWorkspace();
  return company ? (
    <BillDetails
      key={`${company.id}-${id}`}
      company={company}
      id={id}
      isAdmin={role === "admin"}
    />
  ) : null;
}

function BillDetails({
  company,
  id,
  isAdmin,
}: {
  company: Company;
  id: string;
  isAdmin: boolean;
}) {
  const router = useRouter();
  const client = useQueryClient();
  const [dialog, setDialog] = useState<"delete" | "void" | null>(null);
  const query = useQuery({
    queryKey: purchaseBillKey(company.id, id),
    queryFn: ({ signal }) => api.purchaseBill(id, signal),
    meta: { inlineError: true },
  });
  const accounts = useChartAccounts(company.id);
  const rates = useQuery({
    queryKey: ["tenant", company.id, "tax-rates", "all"],
    queryFn: ({ signal }) => api.allTaxRates(signal),
  });
  const vendors = useQuery({
    queryKey: ["tenant", company.id, "vendors", "all"],
    queryFn: ({ signal }) => api.allVendors(signal),
  });
  const action = useMutation({
    mutationFn: async (action: BillAction) => {
      switch (action.type) {
        case "post":
          return api.postPurchaseBill(id);
        case "delete":
          return api.deletePurchaseBill(id);
        case "void":
          return api.voidPurchaseBill(id, {
            reason: action.reason,
            void_date: action.void_date,
          });
      }
    },
    onSuccess: async (saved, action) => {
      setDialog(null);
      if (action.type === "delete") {
        router.replace(routes.purchaseBills);
        toast.success("Draft bill deleted.");
        return refreshJournal(
          client,
          company.id,
          purchaseBillKey(company.id, id),
        );
      }
      if (saved)
        client.setQueryData(purchaseBillKey(company.id, saved.id), saved);
      await refreshJournal(client, company.id);
    },
    meta: { inlineError: true },
  });
  if (query.isPending) return <Loading />;
  if (query.isError)
    return (
      <ErrorState error={query.error} retry={() => void query.refetch()} />
    );

  const bill = query.data;
  const draft = bill.status === "draft";
  const canPost = draft && company.posting_mode === "realtime";
  const canVoid =
    isAdmin &&
    bill.status === "posted" &&
    !!bill.journal_entry_id &&
    !bill.is_opening;
  const vendor = (vendors.data ?? []).find(
    (item) => item.id === bill.vendor_id,
  );
  const accountNames = new Map(
    (accounts.data ?? []).map((account) => [account.id, accountLabel(account)]),
  );
  const rateNames = new Map(
    (rates.data ?? []).map((rate: TaxRate) => [rate.id, rate.name]),
  );
  const close = () => {
    setDialog(null);
    action.reset();
  };
  return (
    <>
      <Link
        href={routes.purchaseBills}
        className={`${accountingLink} mb-3 inline-flex items-center gap-2 text-sm`}
      >
        <ArrowLeft className="size-4" aria-hidden="true" />
        Purchase bills
      </Link>
      <PageHeading
        title={bill.bill_number ?? "Draft purchase bill"}
        description={vendor ? `${vendor.code} · ${vendor.name}` : undefined}
        aside={
          <div className="flex flex-wrap items-center gap-1.5">
            <AccountingBadge status={bill.status} />
            {bill.status === "posted" && (
              <AccountingBadge status={bill.payment_status} />
            )}
          </div>
        }
      />
      <div className="space-y-5">
        <Panel className="space-y-4">
          <div className="flex flex-wrap items-start justify-between gap-4">
            <dl className="flex flex-wrap items-start gap-x-6 gap-y-2 text-sm">
              <div>
                <dt className="text-xs text-muted-foreground">Bill date</dt>
                <dd className="mt-1 font-semibold">
                  {formatDate(bill.bill_date)}
                </dd>
              </div>
              <div>
                <dt className="text-xs text-muted-foreground">Due date</dt>
                <dd className="mt-1 font-semibold">
                  {formatDate(bill.due_date)}
                </dd>
              </div>
              <div>
                <dt className="text-xs text-muted-foreground">
                  Supplier invoice
                </dt>
                <dd className="mt-1">
                  {bill.vendor_invoice_number || text.none}
                </dd>
              </div>
              {vendor && (
                <div>
                  <dt className="text-xs text-muted-foreground">Vendor</dt>
                  <dd className="mt-1">
                    <Link
                      className={accountingLink}
                      href={vendorPath(vendor.id)}
                    >
                      View vendor
                    </Link>
                  </dd>
                </div>
              )}
              {bill.journal_entry_id && (
                <div>
                  <dt className="text-xs text-muted-foreground">
                    Journal entry
                  </dt>
                  <dd className="mt-1">
                    <Link
                      className={accountingLink}
                      href={journalEntryPath(bill.journal_entry_id)}
                    >
                      View journal entry
                    </Link>
                  </dd>
                </div>
              )}
            </dl>
            <div className="flex flex-wrap gap-2">
              {canPost && (
                <Button
                  size="sm"
                  disabled={action.isPending}
                  onClick={() => action.mutate({ type: "post" })}
                >
                  Post
                </Button>
              )}
              {draft && (
                <Button asChild size="sm" variant="outline">
                  <Link href={`${purchaseBillPath(id)}/edit`}>Edit draft</Link>
                </Button>
              )}
              <Button
                size="sm"
                variant="outline"
                onClick={() =>
                  router.push(`${routes.newPurchaseBill}?copy=${id}`)
                }
              >
                Copy as draft
              </Button>
              {canVoid && (
                <Button
                  size="sm"
                  disabled={action.isPending}
                  onClick={() => {
                    action.reset();
                    setDialog("void");
                  }}
                >
                  Void bill
                </Button>
              )}
              {draft && (
                <Button
                  size="sm"
                  variant="ghost"
                  className="text-destructive"
                  disabled={action.isPending}
                  onClick={() => {
                    action.reset();
                    setDialog("delete");
                  }}
                >
                  Delete draft
                </Button>
              )}
            </div>
          </div>
          {draft && !canPost && company.posting_mode === "batch" && (
            <p className="text-sm text-muted-foreground">
              Add this draft to a{" "}
              <Link href={routes.journalBatches} className={accountingLink}>
                journal batch
              </Link>{" "}
              to post it.
            </p>
          )}
          {bill.void_reason && (
            <p className="text-sm text-muted-foreground">
              Voided for this reason: {bill.void_reason}
            </p>
          )}
          {!dialog && <ErrorNotice error={action.error} />}
          <Totals
            label="Bill totals"
            values={[
              { label: "Subtotal", amount: bill.subtotal },
              { label: "VAT", amount: bill.vat_total },
              { label: "Total", amount: bill.total },
              { label: "Amount allocated", amount: bill.amount_allocated },
              { label: "Balance due", amount: bill.balance_due },
            ]}
          />
        </Panel>
        <section className="rounded-xl border border-border bg-card p-5 shadow-xs">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <div>
              <h2 className="text-lg font-semibold">Allocations</h2>
              <p className="mt-1 text-sm text-muted-foreground">
                Allocated: {bill.amount_allocated} · Balance due:{" "}
                {bill.balance_due}
              </p>
            </div>
            {vendor && (
              <Link
                href={vendorPath(vendor.id)}
                className={`${accountingLink} text-sm`}
              >
                View vendor payments &amp; debit notes
              </Link>
            )}
          </div>
        </section>
        <section className="overflow-hidden rounded-xl border border-border bg-card shadow-xs">
          <h2 className="px-4 py-4 text-lg font-semibold">Bill lines</h2>
          {bill.lines?.length ? (
            <Table
              columns={[
                "Line",
                "Description",
                { label: "Quantity", align: "right" },
                { label: "Unit price", align: "right" },
                "Expense or asset account",
                "Tax rate",
                { label: "Net", align: "right" },
                { label: "VAT", align: "right" },
                { label: "Total", align: "right" },
              ]}
            >
              {bill.lines.map((line) => (
                <tr key={line.id}>
                  <td className="text-muted-foreground tabular-nums">
                    {line.line_number}
                  </td>
                  <td className="min-w-36 wrap-break-word">
                    {line.description || text.none}
                  </td>
                  <td className="text-right tabular-nums">{line.quantity}</td>
                  <td className="text-right tabular-nums">{line.unit_price}</td>
                  <td className="min-w-32">
                    {accountNames.get(line.account_id) ?? line.account_id}
                  </td>
                  <td>
                    {line.tax_rate_id
                      ? (rateNames.get(line.tax_rate_id) ?? text.none)
                      : text.none}
                  </td>
                  <td className="text-right tabular-nums">{line.line_net}</td>
                  <td className="text-right tabular-nums">{line.vat_amount}</td>
                  <td className="text-right tabular-nums">{line.line_total}</td>
                </tr>
              ))}
            </Table>
          ) : (
            <p className="border-t border-border px-4 py-6 text-sm text-muted-foreground">
              This bill has no lines.
            </p>
          )}
        </section>
      </div>
      {dialog === "delete" && (
        <Confirm
          title="Delete draft"
          description="Permanently delete this draft bill and its lines?"
          close={close}
          confirm={() => action.mutate({ type: "delete" })}
          error={action.error}
          busy={action.isPending}
        />
      )}
      {dialog === "void" && (
        <VoidBill
          close={close}
          error={action.error}
          busy={action.isPending}
          submit={(values) => action.mutate({ type: "void", ...values })}
        />
      )}
    </>
  );
}

function VoidBill({
  close,
  busy,
  error,
  submit,
}: {
  close: () => void;
  busy: boolean;
  error: Error | null;
  submit: (values: { reason: string; void_date?: string }) => void;
}) {
  const id = useId();
  const {
    register,
    handleSubmit,
    formState: { errors },
  } = useForm<z.infer<typeof voidSchema>>({
    resolver: zodResolver(voidSchema),
    defaultValues: { reason: "", void_date: "" },
  });
  return (
    <Modal title="Void bill" close={close} busy={busy}>
      <form
        noValidate
        className="space-y-4"
        onSubmit={handleSubmit(({ reason, void_date }) =>
          submit({ reason, void_date: void_date || undefined }),
        )}
      >
        <Field
          id={`${id}-date`}
          label="Void date"
          error={errors.void_date?.message}
        >
          <Input
            id={`${id}-date`}
            type="date"
            disabled={busy}
            aria-describedby={`${id}-date-hint`}
            {...register("void_date")}
          />
          <p id={`${id}-date-hint`} className="text-xs text-muted-foreground">
            Leave blank to use today’s UTC date.
          </p>
        </Field>
        <Field
          id={`${id}-reason`}
          label="Reason"
          error={errors.reason?.message}
        >
          <Textarea
            id={`${id}-reason`}
            disabled={busy}
            {...register("reason")}
          />
        </Field>
        <ErrorNotice error={error} />
        <div className="flex justify-end gap-2">
          <Button variant="outline" disabled={busy} onClick={close}>
            Cancel
          </Button>
          <Button type="submit" disabled={busy}>
            Void bill
          </Button>
        </div>
      </form>
    </Modal>
  );
}
