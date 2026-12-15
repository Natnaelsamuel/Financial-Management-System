"use client";

import Link from "next/link";
import { useRouter } from "next/navigation";
import { useId, useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { zodResolver } from "@hookform/resolvers/zod";
import { useForm } from "react-hook-form";
import { ArrowLeft, Download, Plus } from "lucide-react";
import { toast } from "sonner";
import { z } from "zod";
import {
  accountLabel,
  AccountingBadge,
  accountingLink,
  refreshJournal,
  salesInvoiceKey,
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
import {
  type InvoiceFilters,
  type SalesInvoice,
  type TaxRate,
} from "@/lib/partners";
import { api, type Company } from "@/lib/api";
import { formatDate } from "@/lib/dates";
import { text } from "@/lib/i18n";
import {
  customerPath,
  journalEntryPath,
  routes,
  salesInvoicePath,
} from "@/lib/routes";
import { downloadFile } from "@/lib/utils";

export function SalesInvoices({
  initialStatus,
}: {
  initialStatus?: SalesInvoice["status"];
}) {
  const { company } = useWorkspace();
  return company ? (
    <InvoiceList
      key={`${company.id}-${initialStatus ?? "all"}`}
      companyId={company.id}
      initialStatus={initialStatus}
    />
  ) : null;
}

function InvoiceList({
  companyId,
  initialStatus,
}: {
  companyId: string;
  initialStatus?: SalesInvoice["status"];
}) {
  const id = useId();
  const [page, setPage] = useState(1);
  const [filters, setFilters] = useState<InvoiceFilters>({
    status: initialStatus,
  });
  const [status, setStatus] = useState(initialStatus ?? "");
  const [overdue, setOverdue] = useState(false);
  const customers = useQuery({
    queryKey: ["tenant", companyId, "customers", "all"],
    queryFn: ({ signal }) => api.allCustomers(signal),
  });
  const query = useQuery({
    queryKey: ["tenant", companyId, "sales-invoices", "list", page, filters],
    queryFn: ({ signal }) => api.salesInvoices(page, signal, filters),
  });
  const names = new Map(
    (customers.data ?? []).map((customer) => [
      customer.id,
      `${customer.code} · ${customer.name}`,
    ]),
  );
  function apply(next: InvoiceFilters) {
    setFilters(next);
    setPage(1);
  }
  return (
    <>
      <PageHeading
        title="Sales invoices"
        description="Bill customers, post invoices, and follow their payment status."
        aside={
          <Button asChild>
            <Link href={routes.newSalesInvoice}>
              <Plus aria-hidden="true" />
              New invoice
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
              customer_id: String(data.get("customer_id") ?? ""),
              from: String(data.get("from") ?? ""),
              to: String(data.get("to") ?? ""),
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
          <div className="grid gap-3 sm:grid-cols-2 xl:grid-cols-5">
            <Field id={`${id}-q`} label="Search invoices">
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
            <Field id={`${id}-customer`} label="Customer">
              <Select
                id={`${id}-customer`}
                name="customer_id"
                disabled={customers.isPending}
              >
                <option value="">All customers</option>
                {(customers.data ?? []).map((customer) => (
                  <option key={customer.id} value={customer.id}>
                    {customer.code} · {customer.name}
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
                "Invoice",
                "Customer",
                "Date",
                { label: "Total", align: "right" },
                { label: "Balance due", align: "right" },
                "Status",
                "Payment",
              ]}
            >
              {query.data.items.map((invoice) => (
                <tr key={invoice.id} className="hover:bg-muted/40">
                  <td className="whitespace-nowrap">
                    <Link
                      href={salesInvoicePath(invoice.id)}
                      className={accountingLink}
                    >
                      {invoice.invoice_number ?? "Draft"}
                    </Link>
                  </td>
                  <td className="min-w-36 wrap-break-word">
                    {invoice.customer_id
                      ? (names.get(invoice.customer_id) ?? invoice.customer_id)
                      : text.none}
                  </td>
                  <td className="whitespace-nowrap">
                    {formatDate(invoice.invoice_date)}
                  </td>
                  <td className="text-right tabular-nums">{invoice.total}</td>
                  <td className="text-right tabular-nums">
                    {invoice.balance_due}
                  </td>
                  <td>
                    <AccountingBadge status={invoice.status} />
                  </td>
                  <td>
                    <AccountingBadge status={invoice.payment_status} />
                  </td>
                </tr>
              ))}
            </Table>
          ) : (
            <p className="p-8 text-center text-sm text-muted-foreground">
              No sales invoices match these filters.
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
  reason: z.string().trim().min(1, "Enter a reason for voiding the invoice."),
  void_date: z.union([z.literal(""), z.iso.date("Enter a valid void date.")]),
});

type InvoiceAction =
  | { type: "post" | "delete" }
  | { type: "void"; reason: string; void_date?: string };

export function SalesInvoicePage({ id }: { id: string }) {
  const { company, role } = useWorkspace();
  return company ? (
    <InvoiceDetails
      key={`${company.id}-${id}`}
      company={company}
      id={id}
      isAdmin={role === "admin"}
    />
  ) : null;
}

function InvoiceDetails({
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
    queryKey: salesInvoiceKey(company.id, id),
    queryFn: ({ signal }) => api.salesInvoice(id, signal),
    meta: { inlineError: true },
  });
  const accounts = useChartAccounts(company.id);
  const rates = useQuery({
    queryKey: ["tenant", company.id, "tax-rates", "all"],
    queryFn: ({ signal }) => api.allTaxRates(signal),
  });
  const customers = useQuery({
    queryKey: ["tenant", company.id, "customers", "all"],
    queryFn: ({ signal }) => api.allCustomers(signal),
  });
  const action = useMutation({
    mutationFn: async (action: InvoiceAction) => {
      switch (action.type) {
        case "post":
          return api.postSalesInvoice(id);
        case "delete":
          return api.deleteSalesInvoice(id);
        case "void":
          return api.voidSalesInvoice(id, {
            reason: action.reason,
            void_date: action.void_date,
          });
      }
    },
    onSuccess: async (saved, action) => {
      setDialog(null);
      if (action.type === "delete") {
        router.replace(routes.salesInvoices);
        toast.success("Draft invoice deleted.");
        return refreshJournal(
          client,
          company.id,
          salesInvoiceKey(company.id, id),
        );
      }
      if (saved)
        client.setQueryData(salesInvoiceKey(company.id, saved.id), saved);
      await refreshJournal(client, company.id);
    },
    meta: { inlineError: true },
  });
  const download = useMutation({
    mutationFn: () => api.salesInvoicePDF(id),
    onSuccess: (file) =>
      downloadFile(
        file,
        query.data?.invoice_number
          ? `${query.data.invoice_number}.pdf`
          : `draft-sales-invoice-${id.slice(0, 8)}.pdf`,
      ),
    meta: { inlineError: true },
  });
  if (query.isPending) return <Loading />;
  if (query.isError)
    return (
      <ErrorState error={query.error} retry={() => void query.refetch()} />
    );

  const invoice = query.data;
  const draft = invoice.status === "draft";
  const canPost = draft && company.posting_mode === "realtime";
  const canVoid =
    isAdmin &&
    invoice.status === "posted" &&
    !!invoice.journal_entry_id &&
    !invoice.is_opening;
  const customerName = invoice.customer_id
    ? (customers.data ?? []).find((item) => item.id === invoice.customer_id)
    : undefined;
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
        href={routes.salesInvoices}
        className={`${accountingLink} mb-3 inline-flex items-center gap-2 text-sm`}
      >
        <ArrowLeft className="size-4" aria-hidden="true" />
        Sales invoices
      </Link>
      <PageHeading
        title={invoice.invoice_number ?? "Draft sales invoice"}
        description={
          customerName
            ? `${customerName.code} · ${customerName.name}`
            : undefined
        }
        aside={
          <div className="flex flex-wrap items-center gap-1.5">
            <AccountingBadge status={invoice.status} />
            {invoice.status === "posted" && (
              <AccountingBadge status={invoice.payment_status} />
            )}
          </div>
        }
      />
      <div className="space-y-5">
        <Panel className="space-y-4">
          <div className="flex flex-wrap items-start justify-between gap-4">
            <dl className="flex flex-wrap items-start gap-x-6 gap-y-2 text-sm">
              <div>
                <dt className="text-xs text-muted-foreground">Invoice date</dt>
                <dd className="mt-1 font-semibold">
                  {formatDate(invoice.invoice_date)}
                </dd>
              </div>
              <div>
                <dt className="text-xs text-muted-foreground">Due date</dt>
                <dd className="mt-1 font-semibold">
                  {formatDate(invoice.due_date)}
                </dd>
              </div>
              <div>
                <dt className="text-xs text-muted-foreground">Reference</dt>
                <dd className="mt-1">{invoice.reference || text.none}</dd>
              </div>
              {customerName && (
                <div>
                  <dt className="text-xs text-muted-foreground">Customer</dt>
                  <dd className="mt-1">
                    <Link
                      className={accountingLink}
                      href={customerPath(customerName.id)}
                    >
                      View customer
                    </Link>
                  </dd>
                </div>
              )}
              {invoice.journal_entry_id && (
                <div>
                  <dt className="text-xs text-muted-foreground">
                    Journal entry
                  </dt>
                  <dd className="mt-1">
                    <Link
                      className={accountingLink}
                      href={journalEntryPath(invoice.journal_entry_id)}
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
                disabled={download.isPending}
                onClick={() => download.mutate()}
              >
                <Download aria-hidden="true" />
                Download PDF
              </Button>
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
                  <Link href={`${salesInvoicePath(id)}/edit`}>Edit draft</Link>
                </Button>
              )}
              <Button
                size="sm"
                variant="outline"
                onClick={() =>
                  router.push(`${routes.newSalesInvoice}?copy=${id}`)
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
                  Void invoice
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
          {invoice.void_reason && (
            <p className="text-sm text-muted-foreground">
              Voided for this reason: {invoice.void_reason}
            </p>
          )}
          {invoice.warnings.includes("credit_limit_exceeded") && (
            <p className="rounded-md bg-warning px-3 py-2.5 text-sm text-warning-foreground">
              This customer now exceeds their credit limit.
            </p>
          )}
          {!dialog && <ErrorNotice error={action.error ?? download.error} />}
          <Totals
            label="Invoice totals"
            values={[
              { label: "Subtotal", amount: invoice.subtotal },
              { label: "VAT", amount: invoice.vat_total },
              { label: "Total", amount: invoice.total },
              { label: "Amount allocated", amount: invoice.amount_allocated },
              { label: "Balance due", amount: invoice.balance_due },
            ]}
          />
        </Panel>
        <section className="overflow-hidden rounded-xl border border-border bg-card shadow-xs">
          <h2 className="px-4 py-4 text-lg font-semibold">Invoice lines</h2>
          {invoice.lines?.length ? (
            <Table
              columns={[
                "Line",
                "Description",
                { label: "Quantity", align: "right" },
                { label: "Unit price", align: "right" },
                "Revenue account",
                "Tax rate",
                { label: "Net", align: "right" },
                { label: "VAT", align: "right" },
                { label: "Total", align: "right" },
              ]}
            >
              {invoice.lines.map((line) => (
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
              This invoice has no lines.
            </p>
          )}
        </section>
      </div>
      {dialog === "delete" && (
        <Confirm
          title="Delete draft"
          description="Permanently delete this draft invoice and its lines?"
          close={close}
          confirm={() => action.mutate({ type: "delete" })}
          error={action.error}
          busy={action.isPending}
        />
      )}
      {dialog === "void" && (
        <VoidInvoice
          close={close}
          error={action.error}
          busy={action.isPending}
          submit={(values) => action.mutate({ type: "void", ...values })}
        />
      )}
    </>
  );
}

function VoidInvoice({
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
    <Modal title="Void invoice" close={close} busy={busy}>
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
            Void invoice
          </Button>
        </div>
      </form>
    </Modal>
  );
}
