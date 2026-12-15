"use client";

import Link from "next/link";
import { useRouter } from "next/navigation";
import { useId, useState, type ReactNode } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { zodResolver } from "@hookform/resolvers/zod";
import { useForm } from "react-hook-form";
import { ArrowLeft, Download, Plus } from "lucide-react";
import { z } from "zod";
import {
  AccountingBadge,
  accountingLink,
  customerKey,
  refreshJournal,
} from "@/components/accounting-ui";
import { Loading } from "@/components/chrome";
import {
  Confirm,
  ErrorNotice,
  Field,
  Pagination,
  Panel,
  Select,
  Table,
  Textarea,
} from "@/components/feature-ui";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { ErrorState, useWorkspace } from "@/components/workspace";
import { PageHeading, StatusBadge } from "@/components/workspace-pages";
import { amountInputHint, parseAmount } from "@/lib/accounting";
import type { Customer, CustomerFilters, CustomerInput } from "@/lib/partners";
import { api, ApiError } from "@/lib/api";
import { formatDate } from "@/lib/dates";
import { text } from "@/lib/i18n";
import {
  creditNotePath,
  customerPath,
  receiptPath,
  routes,
  salesInvoicePath,
} from "@/lib/routes";
import { cn, downloadFile } from "@/lib/utils";

const customerSchema = z.object({
  name: z
    .string()
    .trim()
    .min(1, "Enter a customer name.")
    .refine((value) => [...value].length <= 200, "Use up to 200 characters."),
  tin: z
    .string()
    .trim()
    .refine((value) => [...value].length <= 64, "Use up to 64 characters."),
  vat_registration_number: z
    .string()
    .trim()
    .refine((value) => [...value].length <= 64, "Use up to 64 characters."),
  contact_name: z
    .string()
    .trim()
    .refine((value) => [...value].length <= 200, "Use up to 200 characters."),
  phone: z
    .string()
    .trim()
    .refine((value) => [...value].length <= 64, "Use up to 64 characters."),
  email: z
    .string()
    .trim()
    .refine(
      (value) => value === "" || /^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(value),
      "Enter a valid email address.",
    ),
  address: z
    .string()
    .trim()
    .refine((value) => [...value].length <= 500, "Use up to 500 characters."),
  payment_terms_days: z
    .string()
    .trim()
    .refine(
      (value) =>
        value === "" || (/^\d+$/.test(value) && Number(value) <= 100000),
      "Enter a number of days of 0 or more.",
    ),
  credit_limit: z
    .string()
    .trim()
    .refine(
      (value) => value === "" || parseAmount(value) !== null,
      amountInputHint,
    ),
  is_withholding_agent: z.boolean(),
  notes: z
    .string()
    .trim()
    .refine((value) => [...value].length <= 2000, "Use up to 2000 characters."),
});
type CustomerValues = z.infer<typeof customerSchema>;

function customerFormValues(customer?: Customer): CustomerValues {
  return {
    name: customer?.name ?? "",
    tin: customer?.tin ?? "",
    vat_registration_number: customer?.vat_registration_number ?? "",
    contact_name: customer?.contact_name ?? "",
    phone: customer?.phone ?? "",
    email: customer?.email ?? "",
    address: customer?.address ?? "",
    payment_terms_days: customer ? String(customer.payment_terms_days) : "",
    credit_limit: customer?.credit_limit ?? "",
    is_withholding_agent: customer?.is_withholding_agent ?? false,
    notes: customer?.notes ?? "",
  };
}

function customerBody(values: CustomerValues): CustomerInput {
  return {
    name: values.name,
    tin: values.tin,
    vat_registration_number: values.vat_registration_number,
    contact_name: values.contact_name,
    phone: values.phone,
    email: values.email,
    address: values.address,
    payment_terms_days: Number(values.payment_terms_days || 0),
    credit_limit: values.credit_limit.trim() || null,
    is_withholding_agent: values.is_withholding_agent,
    notes: values.notes,
  };
}

const customerFields = [
  ["name", "Customer name", "text"],
  ["tin", "TIN", "text"],
  ["vat_registration_number", "VAT registration number", "text"],
  ["contact_name", "Contact name", "text"],
  ["phone", "Phone", "tel"],
  ["email", "Email", "email"],
] as const;

export function CustomerForm({ customer }: { customer?: Customer }) {
  const router = useRouter();
  const client = useQueryClient();
  const { company } = useWorkspace();
  const id = useId();
  const form = useForm<CustomerValues>({
    resolver: zodResolver(customerSchema),
    defaultValues: customerFormValues(customer),
  });
  const save = useMutation({
    mutationFn: (values: CustomerValues) => {
      const body = customerBody(values);
      return customer
        ? api.updateCustomer(customer.id, body)
        : api.createCustomer(body);
    },
    meta: { inlineError: true },
    onSuccess: async (saved) => {
      if (company) {
        client.setQueryData(customerKey(company.id, saved.id), saved);
        await refreshJournal(client, company.id);
      }
      router.push(customerPath(saved.id));
    },
  });
  const errors = form.formState.errors;
  return (
    <form
      noValidate
      className="space-y-5"
      onSubmit={form.handleSubmit((values) => save.mutate(values))}
    >
      <Panel className="space-y-4">
        <div className="grid gap-4 sm:grid-cols-2">
          {customerFields.map(([name, label, type]) => (
            <Field
              key={name}
              id={`${id}-${name}`}
              label={label}
              error={errors[name]?.message}
            >
              <Input
                id={`${id}-${name}`}
                type={type}
                aria-invalid={!!errors[name]}
                aria-describedby={
                  errors[name] ? `${id}-${name}-error` : undefined
                }
                {...form.register(name)}
              />
            </Field>
          ))}
        </div>
        <Field
          id={`${id}-address`}
          label="Address"
          error={errors.address?.message}
        >
          <Input id={`${id}-address`} {...form.register("address")} />
        </Field>
        <div className="grid gap-4 sm:grid-cols-2">
          <Field
            id={`${id}-terms`}
            label="Payment terms days"
            error={errors.payment_terms_days?.message}
          >
            <Input
              id={`${id}-terms`}
              inputMode="numeric"
              placeholder="0"
              aria-describedby={`${id}-terms-hint${errors.payment_terms_days ? ` ${id}-terms-error` : ""}`}
              aria-invalid={!!errors.payment_terms_days}
              {...form.register("payment_terms_days")}
            />
            <p
              id={`${id}-terms-hint`}
              className="text-xs text-muted-foreground"
            >
              New invoices default their due date this many days after the
              invoice date.
            </p>
          </Field>
          <Field
            id={`${id}-credit`}
            label="Credit limit"
            error={errors.credit_limit?.message}
          >
            <Input
              id={`${id}-credit`}
              inputMode="decimal"
              placeholder="Optional"
              aria-invalid={!!errors.credit_limit}
              aria-describedby={
                errors.credit_limit ? `${id}-credit-error` : undefined
              }
              {...form.register("credit_limit")}
            />
          </Field>
        </div>
        <label className="flex items-center gap-2 text-sm font-semibold">
          <input
            type="checkbox"
            className="size-4 accent-primary"
            {...form.register("is_withholding_agent")}
          />
          Withholding agent
        </label>
        <Field id={`${id}-notes`} label="Notes" error={errors.notes?.message}>
          <Textarea id={`${id}-notes`} {...form.register("notes")} />
        </Field>
      </Panel>
      <ErrorNotice
        error={
          save.error instanceof ApiError &&
          save.error.details.some(({ field }) =>
            [
              "name",
              "tin",
              "vat_registration_number",
              "contact_name",
              "phone",
              "email",
              "address",
              "payment_terms_days",
              "credit_limit",
              "notes",
            ].includes(field ?? ""),
          )
            ? null
            : save.error
        }
      />
      <div className="flex justify-end gap-2">
        <Button asChild variant="outline">
          <Link href={customer ? customerPath(customer.id) : routes.customers}>
            Cancel
          </Link>
        </Button>
        <Button type="submit" disabled={save.isPending}>
          {customer ? "Save customer" : "Create customer"}
        </Button>
      </div>
    </form>
  );
}

function CustomerCreateScreen() {
  return (
    <>
      <Link
        href={routes.customers}
        className={`${accountingLink} mb-3 inline-flex items-center gap-2 text-sm`}
      >
        <ArrowLeft className="size-4" aria-hidden="true" />
        Customers
      </Link>
      <PageHeading title="New customer" />
      <div className="max-w-3xl">
        <CustomerForm />
      </div>
    </>
  );
}

export function CustomerCreatePage() {
  return <CustomerCreateScreen />;
}

export function CustomerEditPage({ id }: { id: string }) {
  const { company } = useWorkspace();
  const query = useQuery({
    queryKey: customerKey(company?.id ?? "", id),
    queryFn: ({ signal }) => api.customer(id, signal),
    enabled: !!company,
  });
  if (query.isPending) return <Loading />;
  if (query.isError)
    return (
      <ErrorState error={query.error} retry={() => void query.refetch()} />
    );
  return (
    <>
      <Link
        href={customerPath(id)}
        className={`${accountingLink} mb-3 inline-flex items-center gap-2 text-sm`}
      >
        <ArrowLeft className="size-4" aria-hidden="true" />
        {query.data.name}
      </Link>
      <PageHeading title="Edit customer" />
      <div className="max-w-3xl">
        <CustomerForm customer={query.data} />
      </div>
    </>
  );
}

export function Customers() {
  const { company } = useWorkspace();
  return company ? (
    <CustomerList key={company.id} companyId={company.id} />
  ) : null;
}

function CustomerList({ companyId }: { companyId: string }) {
  const id = useId();
  const [page, setPage] = useState(1);
  const [filters, setFilters] = useState<CustomerFilters>({});
  const [active, setActive] = useState("");
  const query = useQuery({
    queryKey: ["tenant", companyId, "customers", "list", page, filters],
    queryFn: ({ signal }) => api.customers(page, signal, filters),
  });
  function apply(next: CustomerFilters) {
    setFilters(next);
    setPage(1);
  }
  return (
    <>
      <PageHeading
        title="Customers"
        description="Review the customer directory and each customer's balance."
        aside={
          <Button asChild>
            <Link href={routes.newCustomer}>
              <Plus aria-hidden="true" />
              New customer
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
              q: String(data.get("q") ?? "").trim(),
              is_active: String(data.get("is_active") ?? ""),
            });
          }}
          onReset={() => {
            setActive("");
            apply({});
          }}
        >
          <div className="grid gap-3 sm:grid-cols-2">
            <Field id={`${id}-q`} label="Search customers">
              <Input id={`${id}-q`} name="q" type="search" />
            </Field>
            <Field id={`${id}-active`} label="Active">
              <Select
                id={`${id}-active`}
                name="is_active"
                value={active}
                onChange={(event) => setActive(event.target.value)}
              >
                <option value="">All customers</option>
                <option value="true">Active only</option>
                <option value="false">Inactive only</option>
              </Select>
            </Field>
          </div>
          <div className="flex flex-wrap items-center gap-2">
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
                "Code",
                "Name",
                "TIN",
                { label: "Terms (days)", align: "right" },
                "Status",
              ]}
            >
              {query.data.items.map((customer) => (
                <tr key={customer.id} className="hover:bg-muted/40">
                  <td className="whitespace-nowrap font-mono text-xs text-muted-foreground">
                    {customer.code}
                  </td>
                  <td className="min-w-40">
                    <Link
                      href={customerPath(customer.id)}
                      className={accountingLink}
                    >
                      {customer.name}
                    </Link>
                  </td>
                  <td>{customer.tin || text.none}</td>
                  <td className="text-right tabular-nums">
                    {customer.payment_terms_days}
                  </td>
                  <td>
                    <StatusBadge
                      status={customer.is_active ? "active" : "inactive"}
                    />
                  </td>
                </tr>
              ))}
            </Table>
          ) : (
            <p className="p-8 text-center text-sm text-muted-foreground">
              No customers match these filters.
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

const tabs = ["Invoices", "Receipts", "Credit notes", "Statement"] as const;
type CustomerTab = (typeof tabs)[number];

export function CustomerDetail({ id }: { id: string }) {
  const { company, role } = useWorkspace();
  return company ? (
    <CustomerDetailData
      key={`${company.id}-${id}`}
      company={company}
      id={id}
      isAdmin={role === "admin"}
    />
  ) : null;
}

function CustomerDetailData({
  company,
  id,
  isAdmin,
}: {
  company: { id: string };
  id: string;
  isAdmin: boolean;
}) {
  const client = useQueryClient();
  const [tab, setTab] = useState<CustomerTab>("Invoices");
  const [dialog, setDialog] = useState<"deactivate" | "reactivate" | null>(
    null,
  );
  const query = useQuery({
    queryKey: customerKey(company.id, id),
    queryFn: ({ signal }) => api.customer(id, signal),
    meta: { inlineError: true },
  });
  const balance = useQuery({
    queryKey: ["tenant", company.id, "customers", "balance", id],
    queryFn: ({ signal }) => api.customerBalance(id, signal),
    meta: { inlineError: true },
  });
  const change = useMutation({
    mutationFn: () =>
      api.changeCustomerActivity(id, query.data ? !query.data.is_active : true),
    onSuccess: async (saved) => {
      setDialog(null);
      client.setQueryData(customerKey(company.id, id), saved);
      await refreshJournal(client, company.id);
    },
    meta: { inlineError: true },
  });
  if (query.isPending) return <Loading />;
  if (query.isError)
    return (
      <ErrorState error={query.error} retry={() => void query.refetch()} />
    );
  const customer = query.data;
  const close = () => {
    setDialog(null);
    change.reset();
  };
  return (
    <>
      <Link
        href={routes.customers}
        className={`${accountingLink} mb-3 inline-flex items-center gap-2 text-sm`}
      >
        <ArrowLeft className="size-4" aria-hidden="true" />
        Customers
      </Link>
      <PageHeading
        title={customer.name}
        description={`${customer.code}${customer.tin ? ` · TIN ${customer.tin}` : ""}`}
        aside={
          <div className="flex flex-wrap gap-2">
            <Button asChild size="sm" variant="outline">
              <Link href={`${customerPath(id)}/edit`}>Edit customer</Link>
            </Button>
            <Button asChild size="sm" variant="outline">
              <Link href={routes.newSalesInvoice}>New invoice</Link>
            </Button>
            {isAdmin && (
              <Button
                size="sm"
                variant="ghost"
                className="text-destructive"
                onClick={() => {
                  change.reset();
                  setDialog(customer.is_active ? "deactivate" : "reactivate");
                }}
              >
                {customer.is_active
                  ? "Deactivate customer"
                  : "Reactivate customer"}
              </Button>
            )}
          </div>
        }
      />
      <div className="space-y-5">
        <Panel className="space-y-4">
          <dl className="flex flex-wrap gap-x-8 gap-y-3 text-sm">
            {[
              ["Contact", customer.contact_name || text.none],
              ["Phone", customer.phone || text.none],
              ["Email", customer.email || text.none],
              ["Payment terms", `${customer.payment_terms_days} days`],
              ["Credit limit", customer.credit_limit ?? "No limit"],
              [
                "Withholding agent",
                customer.is_withholding_agent ? "Yes" : "No",
              ],
            ].map(([label, value]) => (
              <div key={label}>
                <dt className="text-xs text-muted-foreground">{label}</dt>
                <dd className="mt-1 font-semibold">{value}</dd>
              </div>
            ))}
          </dl>
          {!customer.is_active && (
            <p className="text-sm text-muted-foreground">
              This customer is inactive and cannot receive new posted invoices.
            </p>
          )}
          {!dialog && <ErrorNotice error={change.error} />}
          {balance.data ? (
            <div
              role="group"
              aria-label="Customer balance"
              className="grid gap-3 sm:grid-cols-3"
            >
              {[
                ["Outstanding invoices", balance.data.invoices_outstanding],
                ["Unapplied credits", balance.data.unapplied_credits],
                ["Net balance", balance.data.net_balance],
              ].map(([label, amount]) => (
                <div
                  key={label}
                  className="rounded-lg border border-border bg-canvas px-4 py-3"
                >
                  <p className="text-xs font-medium text-muted-foreground">
                    {label}
                  </p>
                  <p className="mt-1 text-lg font-semibold tabular-nums">
                    {amount}
                  </p>
                </div>
              ))}
            </div>
          ) : null}
        </Panel>
        <div className="space-y-4">
          <div
            role="tablist"
            aria-label="Customer documents"
            className="flex flex-wrap gap-2"
          >
            {tabs.map((name) => (
              <button
                key={name}
                type="button"
                role="tab"
                aria-selected={tab === name}
                className={cn(
                  "rounded-full px-4 py-2 text-sm font-semibold",
                  tab === name
                    ? "bg-accent text-accent-foreground"
                    : "bg-muted text-muted-foreground hover:bg-muted/60",
                )}
                onClick={() => setTab(name)}
              >
                {name}
              </button>
            ))}
          </div>
          {tab === "Invoices" && (
            <CustomerInvoices companyId={company.id} id={id} />
          )}
          {tab === "Receipts" && (
            <CustomerReceipts companyId={company.id} id={id} />
          )}
          {tab === "Credit notes" && (
            <CustomerCreditNotes companyId={company.id} id={id} />
          )}
          {tab === "Statement" && (
            <CustomerStatementPanel id={id} code={customer.code} />
          )}
        </div>
      </div>
      {dialog && (
        <Confirm
          title={
            dialog === "deactivate"
              ? "Deactivate customer"
              : "Reactivate customer"
          }
          description={
            dialog === "deactivate"
              ? "The customer stays in the directory but cannot receive new posted invoices."
              : "The customer will be active again."
          }
          close={close}
          confirm={() => change.mutate()}
          busy={change.isPending}
          error={change.error}
        />
      )}
    </>
  );
}

function documentShell(
  children: ReactNode,
  emptyText: string,
  hasRows: boolean,
) {
  return (
    <div className="overflow-hidden rounded-xl border border-border bg-card shadow-xs">
      {hasRows ? (
        children
      ) : (
        <p className="p-6 text-sm text-muted-foreground">{emptyText}</p>
      )}
    </div>
  );
}

function CustomerInvoices({
  companyId,
  id,
}: {
  companyId: string;
  id: string;
}) {
  const query = useQuery({
    queryKey: ["tenant", companyId, "sales-invoices", "list", "customer", id],
    queryFn: ({ signal }) => api.salesInvoices(1, signal, { customer_id: id }),
  });
  if (query.isPending) return <Loading />;
  if (query.isError)
    return (
      <ErrorState error={query.error} retry={() => void query.refetch()} />
    );
  const items = query.data.items;
  return documentShell(
    <Table
      columns={[
        "Invoice",
        "Date",
        { label: "Total", align: "right" },
        { label: "Balance due", align: "right" },
        "Status",
        "Payment",
      ]}
    >
      {items.map((invoice) => (
        <tr key={invoice.id}>
          <td>
            <Link
              href={salesInvoicePath(invoice.id)}
              className={accountingLink}
            >
              {invoice.invoice_number ?? "Draft invoice"}
            </Link>
          </td>
          <td className="whitespace-nowrap">
            {formatDate(invoice.invoice_date)}
          </td>
          <td className="text-right tabular-nums">{invoice.total}</td>
          <td className="text-right tabular-nums">{invoice.balance_due}</td>
          <td>
            <AccountingBadge status={invoice.status} />
          </td>
          <td>
            <AccountingBadge status={invoice.payment_status} />
          </td>
        </tr>
      ))}
    </Table>,
    "No invoices for this customer yet.",
    items.length > 0,
  );
}

function CustomerReceipts({
  companyId,
  id,
}: {
  companyId: string;
  id: string;
}) {
  const query = useQuery({
    queryKey: ["tenant", companyId, "receipts", "list", "customer", id],
    queryFn: ({ signal }) => api.receipts(1, signal, { customer_id: id }),
  });
  if (query.isPending) return <Loading />;
  if (query.isError)
    return (
      <ErrorState error={query.error} retry={() => void query.refetch()} />
    );
  const items = query.data.items;
  return documentShell(
    <Table
      columns={[
        "Receipt",
        "Date",
        { label: "Amount received", align: "right" },
        { label: "Unapplied", align: "right" },
        "Status",
      ]}
    >
      {items.map((receipt) => (
        <tr key={receipt.id}>
          <td>
            <Link href={receiptPath(receipt.id)} className={accountingLink}>
              {receipt.receipt_number ?? "Draft receipt"}
            </Link>
          </td>
          <td className="whitespace-nowrap">
            {formatDate(receipt.receipt_date)}
          </td>
          <td className="text-right tabular-nums">{receipt.amount_received}</td>
          <td className="text-right tabular-nums">
            {receipt.unapplied_amount}
          </td>
          <td>
            <AccountingBadge status={receipt.status} />
          </td>
        </tr>
      ))}
    </Table>,
    "No receipts for this customer yet.",
    items.length > 0,
  );
}

function CustomerCreditNotes({
  companyId,
  id,
}: {
  companyId: string;
  id: string;
}) {
  const query = useQuery({
    queryKey: ["tenant", companyId, "credit-notes", "list", "customer", id],
    queryFn: ({ signal }) => api.creditNotes(1, signal, { customer_id: id }),
  });
  if (query.isPending) return <Loading />;
  if (query.isError)
    return (
      <ErrorState error={query.error} retry={() => void query.refetch()} />
    );
  const items = query.data.items;
  return documentShell(
    <Table
      columns={[
        "Credit note",
        "Date",
        "Reason",
        { label: "Total", align: "right" },
        { label: "Unapplied", align: "right" },
        "Status",
      ]}
    >
      {items.map((note) => (
        <tr key={note.id}>
          <td>
            <Link href={creditNotePath(note.id)} className={accountingLink}>
              {note.credit_note_number ?? "Draft credit note"}
            </Link>
          </td>
          <td className="whitespace-nowrap">
            {formatDate(note.credit_note_date)}
          </td>
          <td className="min-w-32 wrap-break-word">
            {note.reason || text.none}
          </td>
          <td className="text-right tabular-nums">{note.total}</td>
          <td className="text-right tabular-nums">{note.unapplied_amount}</td>
          <td>
            <AccountingBadge status={note.status} />
          </td>
        </tr>
      ))}
    </Table>,
    "No credit notes for this customer yet.",
    items.length > 0,
  );
}

function CustomerStatementPanel({ id, code }: { id: string; code: string }) {
  const companyId = useWorkspace().company?.id ?? "";
  const today = new Date().toISOString().slice(0, 10);
  const [dates, setDates] = useState<{ from: string; to: string }>({
    from: "",
    to: "",
  });
  const query = useQuery({
    queryKey: ["tenant", companyId, "customers", "statement", id, dates],
    queryFn: ({ signal }) => api.customerStatement(id, dates, signal),
  });
  const download = useMutation({
    mutationFn: () => api.customerStatementPDF(id, dates),
    onSuccess: (file) => downloadFile(file, `statement-${code}.pdf`),
    meta: { inlineError: true },
  });
  return (
    <div className="space-y-4">
      <Panel>
        <form
          className="flex flex-wrap items-end gap-3"
          onSubmit={(event) => {
            event.preventDefault();
            const data = new FormData(event.currentTarget);
            setDates({
              from: String(data.get("from") ?? ""),
              to: String(data.get("to") ?? ""),
            });
          }}
        >
          <div className="w-44">
            <Field id={`stmt-${id}-from`} label="From date">
              <Input
                id={`stmt-${id}-from`}
                name="from"
                type="date"
                defaultValue={dates.from}
              />
            </Field>
          </div>
          <div className="w-44">
            <Field id={`stmt-${id}-to`} label="Through date">
              <Input
                id={`stmt-${id}-to`}
                name="to"
                type="date"
                defaultValue={dates.to}
              />
            </Field>
          </div>
          <Button type="submit" variant="outline">
            Apply filters
          </Button>
          <Button
            type="button"
            variant="outline"
            disabled={download.isPending}
            onClick={() => download.mutate()}
          >
            <Download aria-hidden="true" />
            Download PDF
          </Button>
          <p className="text-xs text-muted-foreground">
            Blank dates cover the full statement history through{" "}
            {formatDate(today)}.
          </p>
        </form>
        <ErrorNotice error={download.error} />
      </Panel>
      {query.isPending ? (
        <Loading />
      ) : query.isError ? (
        <ErrorState error={query.error} retry={() => void query.refetch()} />
      ) : (
        <div className="space-y-4">
          <div
            role="group"
            aria-label="Statement balances"
            className="grid gap-3 sm:grid-cols-2"
          >
            {[
              ["Opening balance", query.data.opening_balance],
              ["Closing balance", query.data.closing_balance],
            ].map(([label, amount]) => (
              <div
                key={label}
                className="rounded-lg border border-border bg-canvas px-4 py-3"
              >
                <p className="text-xs font-medium text-muted-foreground">
                  {label}
                </p>
                <p className="mt-1 text-lg font-semibold tabular-nums">
                  {amount}
                </p>
              </div>
            ))}
          </div>
          <div className="overflow-hidden rounded-xl border border-border bg-card shadow-xs">
            {query.data.lines.length ? (
              <Table
                columns={[
                  "Date",
                  "Document",
                  "Reference",
                  { label: "Debit", align: "right" },
                  { label: "Credit", align: "right" },
                  { label: "Running balance", align: "right" },
                ]}
              >
                {query.data.lines.map((line) => (
                  <tr key={`${line.type}-${line.document_id}`}>
                    <td className="whitespace-nowrap">
                      {formatDate(line.date)}
                    </td>
                    <td className="min-w-32">{line.document_number}</td>
                    <td>{line.reference || text.none}</td>
                    <td className="text-right tabular-nums">{line.debit}</td>
                    <td className="text-right tabular-nums">{line.credit}</td>
                    <td className="text-right tabular-nums">
                      {line.running_balance}
                    </td>
                  </tr>
                ))}
              </Table>
            ) : (
              <p className="p-6 text-sm text-muted-foreground">
                This statement has no lines in the selected range.
              </p>
            )}
          </div>
        </div>
      )}
    </div>
  );
}
