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
  refreshJournal,
  vendorKey,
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
import type {
  TaxRate,
  Vendor,
  VendorFilters,
  VendorInput,
} from "@/lib/partners";
import { api, ApiError } from "@/lib/api";
import { formatDate } from "@/lib/dates";
import { text } from "@/lib/i18n";
import {
  debitNotePath,
  purchaseBillPath,
  routes,
  vendorPath,
  vendorPaymentPath,
} from "@/lib/routes";
import { cn, downloadFile } from "@/lib/utils";

const vendorSchema = z.object({
  name: z
    .string()
    .trim()
    .min(1, "Enter a vendor name.")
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
  bank_name: z
    .string()
    .trim()
    .refine((value) => [...value].length <= 200, "Use up to 200 characters."),
  bank_account_number: z
    .string()
    .trim()
    .refine((value) => [...value].length <= 100, "Use up to 100 characters."),
  payment_terms_days: z
    .string()
    .trim()
    .refine(
      (value) =>
        value === "" || (/^\d+$/.test(value) && Number(value) <= 100000),
      "Enter a number of days of 0 or more.",
    ),
  default_withholding_rate_id: z.string(),
  notes: z
    .string()
    .trim()
    .refine((value) => [...value].length <= 2000, "Use up to 2000 characters."),
});
type VendorValues = z.infer<typeof vendorSchema>;

function vendorFormValues(vendor?: Vendor): VendorValues {
  return {
    name: vendor?.name ?? "",
    tin: vendor?.tin ?? "",
    vat_registration_number: vendor?.vat_registration_number ?? "",
    contact_name: vendor?.contact_name ?? "",
    phone: vendor?.phone ?? "",
    email: vendor?.email ?? "",
    address: vendor?.address ?? "",
    bank_name: vendor?.bank_name ?? "",
    bank_account_number: vendor?.bank_account_number ?? "",
    payment_terms_days: vendor ? String(vendor.payment_terms_days) : "",
    default_withholding_rate_id: vendor?.default_withholding_rate_id ?? "",
    notes: vendor?.notes ?? "",
  };
}

function vendorBody(values: VendorValues): VendorInput {
  return {
    name: values.name,
    tin: values.tin,
    vat_registration_number: values.vat_registration_number,
    contact_name: values.contact_name,
    phone: values.phone,
    email: values.email,
    address: values.address,
    bank_name: values.bank_name,
    bank_account_number: values.bank_account_number,
    payment_terms_days: Number(values.payment_terms_days || 0),
    default_withholding_rate_id: values.default_withholding_rate_id || null,
    notes: values.notes,
  };
}

const vendorFields = [
  ["name", "Vendor name", "text"],
  ["tin", "TIN", "text"],
  ["vat_registration_number", "VAT registration number", "text"],
  ["contact_name", "Contact name", "text"],
  ["phone", "Phone", "tel"],
  ["email", "Email", "email"],
  ["bank_name", "Bank name", "text"],
  ["bank_account_number", "Bank account number", "text"],
] as const;

export function VendorForm({ vendor }: { vendor?: Vendor }) {
  const router = useRouter();
  const client = useQueryClient();
  const { company } = useWorkspace();
  const id = useId();
  const rates = useQuery({
    queryKey: ["tenant", company?.id, "tax-rates", "all"],
    queryFn: ({ signal }) => api.allTaxRates(signal),
    enabled: !!company,
  });
  const withholdingRates = (rates.data ?? []).filter(
    (rate: TaxRate) =>
      rate.is_active &&
      rate.kind === "withholding" &&
      (rate.applies_to === "purchases" || rate.applies_to === "both"),
  );
  const form = useForm<VendorValues>({
    resolver: zodResolver(vendorSchema),
    defaultValues: vendorFormValues(vendor),
  });
  const save = useMutation({
    mutationFn: (values: VendorValues) => {
      const body = vendorBody(values);
      return vendor
        ? api.updateVendor(vendor.id, body)
        : api.createVendor(body);
    },
    meta: { inlineError: true },
    onSuccess: async (saved) => {
      if (company) {
        client.setQueryData(vendorKey(company.id, saved.id), saved);
        await refreshJournal(client, company.id);
      }
      router.push(vendorPath(saved.id));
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
          {vendorFields.map(([name, label, type]) => (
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
              New bills default their due date this many days after the bill
              date.
            </p>
          </Field>
          <Field
            id={`${id}-wht`}
            label="Default withholding rate"
            error={errors.default_withholding_rate_id?.message}
          >
            <Select
              id={`${id}-wht`}
              disabled={rates.isPending}
              {...form.register("default_withholding_rate_id")}
            >
              <option value="">No default withholding rate</option>
              {withholdingRates.map((rate) => (
                <option key={rate.id} value={rate.id}>
                  {rate.name}
                </option>
              ))}
            </Select>
          </Field>
        </div>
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
              "bank_name",
              "bank_account_number",
              "payment_terms_days",
              "default_withholding_rate_id",
              "notes",
            ].includes(field ?? ""),
          )
            ? null
            : save.error
        }
      />
      <div className="flex justify-end gap-2">
        <Button asChild variant="outline">
          <Link href={vendor ? vendorPath(vendor.id) : routes.vendors}>
            Cancel
          </Link>
        </Button>
        <Button type="submit" disabled={save.isPending}>
          {vendor ? "Save vendor" : "Create vendor"}
        </Button>
      </div>
    </form>
  );
}

export function VendorCreatePage() {
  return (
    <>
      <Link
        href={routes.vendors}
        className={`${accountingLink} mb-3 inline-flex items-center gap-2 text-sm`}
      >
        <ArrowLeft className="size-4" aria-hidden="true" />
        Vendors
      </Link>
      <PageHeading title="New vendor" />
      <div className="max-w-3xl">
        <VendorForm />
      </div>
    </>
  );
}

export function VendorEditPage({ id }: { id: string }) {
  const { company } = useWorkspace();
  const query = useQuery({
    queryKey: vendorKey(company?.id ?? "", id),
    queryFn: ({ signal }) => api.vendor(id, signal),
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
        href={vendorPath(id)}
        className={`${accountingLink} mb-3 inline-flex items-center gap-2 text-sm`}
      >
        <ArrowLeft className="size-4" aria-hidden="true" />
        {query.data.name}
      </Link>
      <PageHeading title="Edit vendor" />
      <div className="max-w-3xl">
        <VendorForm vendor={query.data} />
      </div>
    </>
  );
}

export function Vendors() {
  const { company } = useWorkspace();
  return company ? (
    <VendorList key={company.id} companyId={company.id} />
  ) : null;
}

function VendorList({ companyId }: { companyId: string }) {
  const id = useId();
  const [page, setPage] = useState(1);
  const [filters, setFilters] = useState<VendorFilters>({});
  const [active, setActive] = useState("");
  const query = useQuery({
    queryKey: ["tenant", companyId, "vendors", "list", page, filters],
    queryFn: ({ signal }) => api.vendors(page, signal, filters),
  });
  function apply(next: VendorFilters) {
    setFilters(next);
    setPage(1);
  }
  return (
    <>
      <PageHeading
        title="Vendors"
        description="Manage suppliers, payment terms, withholding rates, and vendor balances."
        aside={
          <Button asChild>
            <Link href={routes.newVendor}>
              <Plus aria-hidden="true" />
              New vendor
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
            <Field id={`${id}-q`} label="Search vendors">
              <Input id={`${id}-q`} name="q" type="search" />
            </Field>
            <Field id={`${id}-active`} label="Active">
              <Select
                id={`${id}-active`}
                name="is_active"
                value={active}
                onChange={(event) => setActive(event.target.value)}
              >
                <option value="">All vendors</option>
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
              {query.data.items.map((vendor) => (
                <tr key={vendor.id} className="hover:bg-muted/40">
                  <td className="whitespace-nowrap font-mono text-xs text-muted-foreground">
                    {vendor.code}
                  </td>
                  <td className="min-w-40">
                    <Link
                      href={vendorPath(vendor.id)}
                      className={accountingLink}
                    >
                      {vendor.name}
                    </Link>
                  </td>
                  <td>{vendor.tin || text.none}</td>
                  <td className="text-right tabular-nums">
                    {vendor.payment_terms_days}
                  </td>
                  <td>
                    <StatusBadge
                      status={vendor.is_active ? "active" : "inactive"}
                    />
                  </td>
                </tr>
              ))}
            </Table>
          ) : (
            <p className="p-8 text-center text-sm text-muted-foreground">
              No vendors match these filters.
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

const tabs = ["Bills", "Payments", "Debit notes", "Statement"] as const;
type VendorTab = (typeof tabs)[number];

export function VendorDetail({ id }: { id: string }) {
  const { company, role } = useWorkspace();
  return company ? (
    <VendorDetailData
      key={`${company.id}-${id}`}
      company={company}
      id={id}
      isAdmin={role === "admin"}
    />
  ) : null;
}

function VendorDetailData({
  company,
  id,
  isAdmin,
}: {
  company: { id: string };
  id: string;
  isAdmin: boolean;
}) {
  const client = useQueryClient();
  const [tab, setTab] = useState<VendorTab>("Bills");
  const [dialog, setDialog] = useState<"deactivate" | "reactivate" | null>(
    null,
  );
  const query = useQuery({
    queryKey: vendorKey(company.id, id),
    queryFn: ({ signal }) => api.vendor(id, signal),
    meta: { inlineError: true },
  });
  const balance = useQuery({
    queryKey: ["tenant", company.id, "vendors", "balance", id],
    queryFn: ({ signal }) => api.vendorBalance(id, signal),
    meta: { inlineError: true },
  });
  const rates = useQuery({
    queryKey: ["tenant", company.id, "tax-rates", "all"],
    queryFn: ({ signal }) => api.allTaxRates(signal),
  });
  const change = useMutation({
    mutationFn: () =>
      api.changeVendorActivity(id, query.data ? !query.data.is_active : true),
    onSuccess: async (saved) => {
      setDialog(null);
      client.setQueryData(vendorKey(company.id, id), saved);
      await refreshJournal(client, company.id);
    },
    meta: { inlineError: true },
  });
  if (query.isPending) return <Loading />;
  if (query.isError)
    return (
      <ErrorState error={query.error} retry={() => void query.refetch()} />
    );
  const vendor = query.data;
  const whtRate = vendor.default_withholding_rate_id
    ? (rates.data ?? []).find(
        (r) => r.id === vendor.default_withholding_rate_id,
      )?.name
    : undefined;
  const close = () => {
    setDialog(null);
    change.reset();
  };
  return (
    <>
      <Link
        href={routes.vendors}
        className={`${accountingLink} mb-3 inline-flex items-center gap-2 text-sm`}
      >
        <ArrowLeft className="size-4" aria-hidden="true" />
        Vendors
      </Link>
      <PageHeading
        title={vendor.name}
        description={`${vendor.code}${vendor.tin ? ` · TIN ${vendor.tin}` : ""}`}
        aside={
          <div className="flex flex-wrap gap-2">
            <Button asChild size="sm" variant="outline">
              <Link href={`${vendorPath(id)}/edit`}>Edit vendor</Link>
            </Button>
            <Button asChild size="sm" variant="outline">
              <Link href={routes.newPurchaseBill}>New bill</Link>
            </Button>
            {isAdmin && (
              <Button
                size="sm"
                variant="ghost"
                className="text-destructive"
                onClick={() => {
                  change.reset();
                  setDialog(vendor.is_active ? "deactivate" : "reactivate");
                }}
              >
                {vendor.is_active ? "Deactivate vendor" : "Reactivate vendor"}
              </Button>
            )}
          </div>
        }
      />
      <div className="space-y-5">
        <Panel className="space-y-4">
          <dl className="flex flex-wrap gap-x-8 gap-y-3 text-sm">
            {[
              ["Contact", vendor.contact_name || text.none],
              ["Phone", vendor.phone || text.none],
              ["Email", vendor.email || text.none],
              ["Bank", vendor.bank_name || text.none],
              ["Bank account", vendor.bank_account_number || text.none],
              ["Payment terms", `${vendor.payment_terms_days} days`],
              ["Default withholding", whtRate ?? text.none],
            ].map(([label, value]) => (
              <div key={label}>
                <dt className="text-xs text-muted-foreground">{label}</dt>
                <dd className="mt-1 font-semibold">{value}</dd>
              </div>
            ))}
          </dl>
          {!vendor.is_active && (
            <p className="text-sm text-muted-foreground">
              This vendor is inactive and cannot receive new posted bills.
            </p>
          )}
          {!dialog && <ErrorNotice error={change.error} />}
          {balance.data ? (
            <div
              role="group"
              aria-label="Vendor balance"
              className="grid gap-3 sm:grid-cols-3"
            >
              {[
                ["Outstanding bills", balance.data.bills_outstanding],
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
            aria-label="Vendor documents"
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
          {tab === "Bills" && <VendorBills companyId={company.id} id={id} />}
          {tab === "Payments" && (
            <VendorPayments companyId={company.id} id={id} />
          )}
          {tab === "Debit notes" && (
            <VendorDebitNotes companyId={company.id} id={id} />
          )}
          {tab === "Statement" && (
            <VendorStatementPanel id={id} code={vendor.code} />
          )}
        </div>
      </div>
      {dialog && (
        <Confirm
          title={
            dialog === "deactivate" ? "Deactivate vendor" : "Reactivate vendor"
          }
          description={
            dialog === "deactivate"
              ? "The vendor stays in the directory but cannot receive new posted bills."
              : "The vendor will be active again."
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

function VendorBills({ companyId, id }: { companyId: string; id: string }) {
  const query = useQuery({
    queryKey: ["tenant", companyId, "purchase-bills", "list", "vendor", id],
    queryFn: ({ signal }) => api.purchaseBills(1, signal, { vendor_id: id }),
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
        "Bill",
        "Supplier invoice",
        "Date",
        { label: "Total", align: "right" },
        { label: "Balance due", align: "right" },
        "Status",
        "Payment",
      ]}
    >
      {items.map((bill) => (
        <tr key={bill.id}>
          <td>
            <Link href={purchaseBillPath(bill.id)} className={accountingLink}>
              {bill.bill_number ?? "Draft bill"}
            </Link>
          </td>
          <td>{bill.vendor_invoice_number || text.none}</td>
          <td className="whitespace-nowrap">{formatDate(bill.bill_date)}</td>
          <td className="text-right tabular-nums">{bill.total}</td>
          <td className="text-right tabular-nums">{bill.balance_due}</td>
          <td>
            <AccountingBadge status={bill.status} />
          </td>
          <td>
            <AccountingBadge status={bill.payment_status} />
          </td>
        </tr>
      ))}
    </Table>,
    "No bills for this vendor yet.",
    items.length > 0,
  );
}

function VendorPayments({ companyId, id }: { companyId: string; id: string }) {
  const query = useQuery({
    queryKey: ["tenant", companyId, "vendor-payments", "list", "vendor", id],
    queryFn: ({ signal }) => api.vendorPayments(1, signal, { vendor_id: id }),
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
        "Payment",
        "Date",
        { label: "Amount paid", align: "right" },
        { label: "Withholding", align: "right" },
        { label: "Unapplied", align: "right" },
        "Status",
      ]}
    >
      {items.map((payment) => (
        <tr key={payment.id}>
          <td className="font-semibold">
            <Link
              href={vendorPaymentPath(payment.id)}
              className={accountingLink}
            >
              {payment.payment_number ?? "Draft payment"}
            </Link>
          </td>
          <td className="whitespace-nowrap">
            {formatDate(payment.payment_date)}
          </td>
          <td className="text-right tabular-nums">{payment.amount_paid}</td>
          <td className="text-right tabular-nums">
            {payment.withholding_amount}
          </td>
          <td className="text-right tabular-nums">
            {payment.unapplied_amount}
          </td>
          <td>
            <AccountingBadge status={payment.status} />
          </td>
        </tr>
      ))}
    </Table>,
    "No payments for this vendor yet.",
    items.length > 0,
  );
}

function VendorDebitNotes({
  companyId,
  id,
}: {
  companyId: string;
  id: string;
}) {
  const query = useQuery({
    queryKey: ["tenant", companyId, "debit-notes", "list", "vendor", id],
    queryFn: ({ signal }) => api.debitNotes(1, signal, { vendor_id: id }),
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
        "Debit note",
        "Date",
        "Reason",
        { label: "Total", align: "right" },
        { label: "Unapplied", align: "right" },
        "Status",
      ]}
    >
      {items.map((note) => (
        <tr key={note.id}>
          <td className="font-semibold">
            <Link href={debitNotePath(note.id)} className={accountingLink}>
              {note.debit_note_number ?? "Draft debit note"}
            </Link>
          </td>
          <td className="whitespace-nowrap">
            {formatDate(note.debit_note_date)}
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
    "No debit notes for this vendor yet.",
    items.length > 0,
  );
}

function VendorStatementPanel({ id, code }: { id: string; code: string }) {
  const companyId = useWorkspace().company?.id ?? "";
  const today = new Date().toISOString().slice(0, 10);
  const [dates, setDates] = useState<{ from: string; to: string }>({
    from: "",
    to: "",
  });
  const query = useQuery({
    queryKey: ["tenant", companyId, "vendors", "statement", id, dates],
    queryFn: ({ signal }) => api.vendorStatement(id, dates, signal),
  });
  const download = useMutation({
    mutationFn: () => api.vendorStatementPDF(id, dates),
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
            <Field id={`vstmt-${id}-from`} label="From date">
              <Input
                id={`vstmt-${id}-from`}
                name="from"
                type="date"
                defaultValue={dates.from}
              />
            </Field>
          </div>
          <div className="w-44">
            <Field id={`vstmt-${id}-to`} label="Through date">
              <Input
                id={`vstmt-${id}-to`}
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
