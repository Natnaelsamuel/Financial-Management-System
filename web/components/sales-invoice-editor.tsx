"use client";

import Link from "next/link";
import { useRouter } from "next/navigation";
import { useId, useState, type KeyboardEvent } from "react";
import { zodResolver } from "@hookform/resolvers/zod";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Controller, useFieldArray, useForm, useWatch } from "react-hook-form";
import { ArrowLeft, Plus, Trash2 } from "lucide-react";
import { z } from "zod";
import {
  accountingLink,
  refreshJournal,
  salesInvoiceKey,
  Totals,
  useChartAccounts,
} from "@/components/accounting-ui";
import { Loading } from "@/components/chrome";
import {
  ErrorNotice,
  Field,
  Panel,
  Select,
  Textarea,
} from "@/components/feature-ui";
import { JournalAccountPicker } from "@/components/journal-account-picker";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { ErrorState, useWorkspace } from "@/components/workspace";
import { PageHeading } from "@/components/workspace-pages";
import {
  invoiceLineCents,
  invoiceReference,
  invoiceVatCents,
  parseDecimal4,
  parseTaxRate,
  quantityInputHint,
  type NewSalesInvoice,
  type SalesInvoiceDetail,
  type SalesInvoiceLineInput,
  type TaxRate,
} from "@/lib/partners";
import { api, ApiError, type Account, type Company } from "@/lib/api";
import { formatCents } from "@/lib/accounting";
import { journalBatchPath, routes, salesInvoicePath } from "@/lib/routes";

const zero = BigInt(0);
export const maxInvoiceLines = 200;
const emptyLine = {
  description: "",
  quantity: "1",
  unit_price: "",
  account_id: "",
  tax_rate_id: "",
};
const lineGrid =
  "grid items-start gap-3 sm:grid-cols-2 xl:grid-cols-[minmax(12rem,1.6fr)_minmax(6rem,0.7fr)_minmax(7rem,0.8fr)_minmax(12rem,1.4fr)_minmax(11rem,1.1fr)_auto]";

const editorSchema = z.object({
  customer_id: z.string(),
  invoice_date: z.iso.date("Enter a valid invoice date."),
  due_date: z.union([z.literal(""), z.iso.date("Enter a valid due date.")]),
  reference: z.string(),
  notes: z.string(),
  batch_id: z.string(),
  lines: z
    .array(
      z.object({
        description: z.string(),
        quantity: z.string(),
        unit_price: z.string(),
        account_id: z.string(),
        tax_rate_id: z.string(),
      }),
    )
    .max(maxInvoiceLines),
});
type EditorValues = z.infer<typeof editorSchema>;

type LineTotals = {
  subtotal: bigint;
  vat: bigint;
  total: bigint;
  count: number;
  valid: boolean;
};

function hasContent(line: SalesInvoiceLineInput) {
  return Boolean(
    line.description.trim() ||
    line.quantity.trim() ||
    line.unit_price.trim() ||
    line.account_id ||
    line.tax_rate_id,
  );
}

function inspectLine(
  line: SalesInvoiceLineInput,
  revenue: Set<string>,
): {
  subtotal: bigint;
  vat: bigint;
  errors: Partial<Record<keyof SalesInvoiceLineInput, string>>;
} {
  const quantity = parseDecimal4(line.quantity);
  const price = parseDecimal4(line.unit_price);
  const errors: Partial<Record<keyof SalesInvoiceLineInput, string>> = {};
  if (!line.account_id || !revenue.has(line.account_id))
    errors.account_id = "Select an active postable revenue account.";
  if (quantity === null || quantity <= zero)
    errors.quantity = "Enter a quantity above zero.";
  if (price === null) errors.unit_price = quantityInputHint;
  if ([...line.description].length > 500)
    errors.description = "Use up to 500 characters.";
  const subtotal =
    quantity !== null && price !== null
      ? invoiceLineCents(quantity, price)
      : zero;
  return { subtotal, vat: zero, errors };
}

function summarize(
  lines: SalesInvoiceLineInput[],
  revenue: Set<string>,
  rateById: Map<string, bigint>,
): LineTotals {
  let subtotal = zero;
  let vat = zero;
  let count = 0;
  let valid = true;
  for (const line of lines) {
    if (!hasContent(line)) continue;
    const current = inspectLine(line, revenue);
    subtotal += current.subtotal;
    const rate =
      line.tax_rate_id && rateById.has(line.tax_rate_id)
        ? rateById.get(line.tax_rate_id)!
        : null;
    vat += rate ? invoiceVatCents(current.subtotal, rate) : zero;
    count++;
    if (Object.keys(current.errors).length) valid = false;
  }
  return {
    subtotal,
    vat,
    total: subtotal + vat,
    count,
    valid: valid && count >= 1 && subtotal + vat > zero,
  };
}

function valuesFrom(
  invoice?: SalesInvoiceDetail,
  copyFrom?: SalesInvoiceDetail,
): EditorValues {
  const source = invoice ?? copyFrom;
  return {
    customer_id: source?.customer_id ?? "",
    invoice_date: source?.invoice_date ?? new Date().toISOString().slice(0, 10),
    due_date: "",
    reference: source?.reference ?? "",
    notes: source?.notes ?? "",
    batch_id: "",
    lines: source?.lines?.length
      ? source.lines.map(
          ({ description, quantity, unit_price, account_id, tax_rate_id }) => ({
            description,
            quantity,
            unit_price,
            account_id,
            tax_rate_id: tax_rate_id ?? "",
          }),
        )
      : [emptyLine],
  };
}

export function SalesInvoiceEditor({
  id,
  copyFrom,
}: {
  id?: string;
  copyFrom?: string;
}) {
  const { company } = useWorkspace();
  return company ? (
    <EditorData
      key={`${company.id}-${id ?? ""}-${copyFrom ?? ""}`}
      company={company}
      id={id}
      copyFrom={copyFrom}
    />
  ) : null;
}

function EditorData({
  company,
  id,
  copyFrom,
}: {
  company: Company;
  id?: string;
  copyFrom?: string;
}) {
  const accounts = useChartAccounts(company.id);
  const draft = useQuery({
    queryKey: salesInvoiceKey(company.id, id ?? ""),
    queryFn: ({ signal }) => api.salesInvoice(id!, signal),
    enabled: !!id,
  });
  const source = useQuery({
    queryKey: salesInvoiceKey(company.id, copyFrom ?? ""),
    queryFn: ({ signal }) => api.salesInvoice(copyFrom!, signal),
    enabled: !id && !!copyFrom,
  });
  if (accounts.isPending || (id && draft.isPending)) return <Loading />;
  if (accounts.isError)
    return (
      <ErrorState
        error={accounts.error}
        retry={() => void accounts.refetch()}
      />
    );
  if (draft.isError)
    return (
      <ErrorState error={draft.error} retry={() => void draft.refetch()} />
    );
  if (copyFrom && source.isPending) return <Loading />;
  if (copyFrom && source.isError)
    return (
      <ErrorState error={source.error} retry={() => void source.refetch()} />
    );
  if (draft.data && draft.data.status !== "draft") {
    return (
      <Panel>
        <p className="mb-3 text-sm">This invoice has been posted.</p>
        <Link href={salesInvoicePath(draft.data.id)} className={accountingLink}>
          View invoice
        </Link>
      </Panel>
    );
  }
  return (
    <Editor
      company={company}
      accounts={accounts.data}
      invoice={draft.data ?? source.data}
      editing={!!draft.data}
    />
  );
}

function Editor({
  company,
  accounts,
  invoice,
  editing,
}: {
  company: Company;
  accounts: Account[];
  invoice?: SalesInvoiceDetail;
  editing: boolean;
}) {
  const client = useQueryClient();
  const router = useRouter();
  const prefix = useId();
  const [version, setVersion] = useState(invoice?.version);
  const rates = useQuery({
    queryKey: ["tenant", company.id, "tax-rates", "all"],
    queryFn: ({ signal }) => api.allTaxRates(signal),
  });
  const customers = useQuery({
    queryKey: ["tenant", company.id, "customers", "all"],
    queryFn: ({ signal }) => api.allCustomers(signal),
  });
  const newBatchInvoice = !editing && company.posting_mode === "batch";
  const batches = useQuery({
    queryKey: ["tenant", company.id, "journal-batches", "open"],
    queryFn: ({ signal }) => api.openJournalBatches(signal),
    enabled: newBatchInvoice,
  });
  const revenueAccounts = accounts.filter(
    (account) =>
      account.is_active && account.is_postable && account.type === "revenue",
  );
  const revenue = new Set(revenueAccounts.map((account) => account.id));
  const salesRates = (rates.data ?? []).filter(
    (rate: TaxRate) =>
      rate.is_active &&
      rate.kind === "vat" &&
      (rate.applies_to === "sales" || rate.applies_to === "both"),
  );
  const rateById = new Map(
    salesRates
      .map((rate) => [rate.id, parseTaxRate(rate.rate)] as const)
      .filter((entry): entry is readonly [string, bigint] => entry[1] !== null),
  );
  const form = useForm<EditorValues>({
    resolver: zodResolver(
      editorSchema.superRefine((values, ctx) => {
        if (!values.customer_id) {
          ctx.addIssue({
            code: "custom",
            path: ["customer_id"],
            message: "Select a customer.",
          });
        }
        if (
          newBatchInvoice &&
          !batches.data?.some((batch) => batch.id === values.batch_id)
        ) {
          ctx.addIssue({
            code: "custom",
            path: ["batch_id"],
            message: "Select an open batch.",
          });
        }
        const lines = values.lines.filter(hasContent);
        if (!lines.length) {
          ctx.addIssue({
            code: "custom",
            path: ["lines"],
            message: "Add at least one invoice line.",
          });
        }
        for (const [index, line] of values.lines.entries()) {
          if (!hasContent(line)) continue;
          for (const [field, message] of Object.entries(
            inspectLine(line, revenue).errors,
          )) {
            ctx.addIssue({
              code: "custom",
              path: ["lines", index, field],
              message,
            });
          }
        }
        const totals = summarize(lines, revenue, rateById);
        if (lines.length && totals.total <= zero) {
          ctx.addIssue({
            code: "custom",
            path: ["lines"],
            message: "Enter amounts that make the invoice total above zero.",
          });
        }
      }),
    ),
    defaultValues: valuesFrom(invoice),
  });
  const lines = useFieldArray({ control: form.control, name: "lines" });
  const currentLines = useWatch({ control: form.control, name: "lines" });
  const totals = summarize(currentLines, revenue, rateById);
  const canSubmit = totals.valid;

  function showSavedDraft(saved: SalesInvoiceDetail) {
    client.setQueryData(salesInvoiceKey(company.id, saved.id), saved);
    setVersion(saved.version);
    form.reset(valuesFrom(saved));
  }

  const save = useMutation({
    mutationFn: async ({
      values,
      post,
    }: {
      values: EditorValues;
      post: boolean;
    }) => {
      const body: NewSalesInvoice = {
        customer_id: values.customer_id,
        invoice_date: values.invoice_date,
        due_date: values.due_date || undefined,
        reference: values.reference,
        notes: values.notes,
        lines: values.lines.filter(hasContent).map((line) => ({
          description: line.description,
          quantity: line.quantity.trim(),
          unit_price: line.unit_price.trim(),
          account_id: line.account_id,
          tax_rate_id: line.tax_rate_id || null,
        })),
      };
      if (!editing) {
        const saved = await api.createSalesInvoice(body);
        if (post) {
          try {
            return api.postSalesInvoice(saved.id);
          } catch (error) {
            void refreshJournal(client, company.id);
            throw error;
          }
        }
        if (newBatchInvoice) {
          await api.addJournalBatchItem(
            values.batch_id,
            "sales_invoice",
            saved.id,
          );
          return saved;
        }
        return saved;
      }
      const saved = await api.replaceSalesInvoice(invoice!.id, {
        ...body,
        version: version ?? invoice!.version,
      });
      showSavedDraft(saved);
      if (!post) return saved;
      try {
        return api.postSalesInvoice(saved.id);
      } catch (error) {
        void refreshJournal(client, company.id);
        throw error;
      }
    },
    onSuccess: (saved) => {
      client.setQueryData(salesInvoiceKey(company.id, saved.id), saved);
      void refreshJournal(client, company.id);
      if (newBatchInvoice) {
        router.push(journalBatchPath(form.getValues("batch_id")));
        return;
      }
      router.push(salesInvoicePath(saved.id));
    },
    meta: { inlineError: true },
  });
  const reload = useMutation({
    mutationFn: (invoiceId: string) => api.salesInvoice(invoiceId),
    onSuccess: (latest) => {
      showSavedDraft(latest);
      save.reset();
      if (latest.status !== "draft")
        router.replace(salesInvoicePath(latest.id));
    },
    meta: { inlineError: true },
  });

  function addLine() {
    lines.append(emptyLine, {
      focusName: `lines.${lines.fields.length}.description`,
    });
  }

  function advance(event: KeyboardEvent<HTMLInputElement>, index: number) {
    const last = index === lines.fields.length - 1;
    const enter = event.key === "Enter";
    const canAppend =
      last &&
      lines.fields.length < maxInvoiceLines &&
      hasContent(form.getValues(`lines.${index}`));
    if (enter || (canAppend && event.key === "Tab" && !event.shiftKey)) {
      event.preventDefault();
      if (canAppend) addLine();
      else if (!last && enter) form.setFocus(`lines.${index + 1}.description`);
    }
  }

  const busy = save.isPending || reload.isPending;
  const conflict =
    save.error instanceof ApiError && save.error.code === "version_conflict";
  const errors = form.formState.errors;
  const dateId = `${prefix}-invoice-date`;
  const back = editing ? salesInvoicePath(invoice!.id) : routes.salesInvoices;
  return (
    <>
      <Link
        href={back}
        className={`${accountingLink} mb-3 inline-flex items-center gap-2 text-sm`}
      >
        <ArrowLeft className="size-4" aria-hidden="true" />
        {editing ? invoiceReference(invoice!) : "Sales invoices"}
      </Link>
      <PageHeading
        title={editing ? "Edit sales invoice" : "New invoice"}
        description="Every posted invoice writes a balanced journal entry through the accounting poster."
      />
      <form
        noValidate
        onSubmit={form.handleSubmit((values) =>
          save.mutate({ values, post: false }),
        )}
      >
        <fieldset disabled={busy} className="min-w-0 space-y-5">
          <Panel className="grid gap-4 sm:grid-cols-[minmax(14rem,1fr)_minmax(11rem,1fr)_minmax(11rem,1fr)_minmax(11rem,1fr)]">
            <Field
              id={`${prefix}-customer`}
              label="Customer"
              error={errors.customer_id?.message}
            >
              <Select
                id={`${prefix}-customer`}
                disabled={customers.isPending}
                aria-invalid={!!errors.customer_id}
                aria-describedby={
                  errors.customer_id ? `${prefix}-customer-error` : undefined
                }
                {...form.register("customer_id")}
              >
                <option value="">
                  {customers.isPending
                    ? "Loading customers…"
                    : "Select a customer"}
                </option>
                {(customers.data ?? [])
                  .filter((customer) => customer.is_active)
                  .map((customer) => (
                    <option key={customer.id} value={customer.id}>
                      {customer.code} · {customer.name}
                    </option>
                  ))}
              </Select>
            </Field>
            <Field
              id={dateId}
              label="Invoice date"
              error={errors.invoice_date?.message}
            >
              <Input
                id={dateId}
                type="date"
                aria-invalid={!!errors.invoice_date}
                aria-describedby={
                  errors.invoice_date ? `${dateId}-error` : undefined
                }
                {...form.register("invoice_date")}
              />
            </Field>
            <Field
              id={`${prefix}-due`}
              label="Due date"
              error={errors.due_date?.message}
            >
              <Input
                id={`${prefix}-due`}
                type="date"
                aria-describedby={`${prefix}-due-hint`}
                {...form.register("due_date")}
              />
              <p
                id={`${prefix}-due-hint`}
                className="text-xs text-muted-foreground"
              >
                Leave blank to follow the customer&apos;s payment terms.
              </p>
            </Field>
            <Field id={`${prefix}-reference`} label="Reference">
              <Input
                id={`${prefix}-reference`}
                {...form.register("reference")}
              />
            </Field>
            <Field id={`${prefix}-notes`} label="Notes">
              <Textarea
                id={`${prefix}-notes`}
                rows={2}
                className="min-h-11 sm:col-span-2 xl:col-span-4"
                {...form.register("notes")}
              />
            </Field>
            {newBatchInvoice && (
              <div className="space-y-2 sm:col-span-2 xl:col-span-4">
                <Field
                  id={`${prefix}-batch`}
                  label="Batch"
                  error={errors.batch_id?.message}
                >
                  <Select
                    id={`${prefix}-batch`}
                    className="max-w-xl"
                    disabled={batches.isPending || batches.isError}
                    {...form.register("batch_id")}
                  >
                    <option value="">
                      {batches.isPending
                        ? "Loading batches…"
                        : "Select an open batch"}
                    </option>
                    {batches.data?.map((batch) => (
                      <option key={batch.id} value={batch.id}>
                        {batch.batch_number} · {batch.name}
                      </option>
                    ))}
                  </Select>
                </Field>
                {batches.isError && (
                  <ErrorState
                    error={batches.error}
                    retry={() => void batches.refetch()}
                  />
                )}
                {batches.data?.length === 0 && (
                  <p className="text-sm text-muted-foreground">
                    <Link
                      href={routes.journalBatches}
                      className={accountingLink}
                    >
                      Create a batch
                    </Link>{" "}
                    to save this invoice.
                  </p>
                )}
              </div>
            )}
          </Panel>
          <Panel className="space-y-4">
            <div className="flex flex-wrap items-start justify-between gap-3">
              <div>
                <h2 className="text-lg font-semibold">Invoice lines</h2>
                <p className="mt-1 text-xs text-muted-foreground">
                  Press Tab or Enter in the last description to add a line.
                </p>
              </div>
              <Button
                variant="outline"
                size="sm"
                disabled={lines.fields.length >= maxInvoiceLines}
                onClick={addLine}
              >
                <Plus aria-hidden="true" />
                Add line
              </Button>
            </div>
            {errors.lines?.root?.message ? (
              <p className="text-xs text-destructive" role="alert">
                {errors.lines.root.message}
              </p>
            ) : errors.lines?.message ? (
              <p className="text-xs text-destructive" role="alert">
                {errors.lines.message}
              </p>
            ) : null}
            <div
              className={`hidden xl:grid ${lineGrid} text-xs font-medium text-muted-foreground`}
              aria-hidden="true"
            >
              <span>Description</span>
              <span>Quantity</span>
              <span>Unit price</span>
              <span>Revenue account</span>
              <span>Tax rate</span>
              <span className="w-9" />
            </div>
            {lines.fields.map((line, index) => {
              const rowId = `${prefix}-line-${index}`;
              const rowErrors = errors.lines?.[index];
              return (
                <div
                  key={line.id}
                  className={`${lineGrid} border-b border-border pb-3`}
                >
                  <Field
                    id={`${rowId}-description`}
                    label={`Description ${index + 1}`}
                    labelClassName="xl:sr-only"
                    error={rowErrors?.description?.message}
                  >
                    <Input
                      id={`${rowId}-description`}
                      placeholder="Line description"
                      aria-label={`Description ${index + 1}`}
                      onKeyDown={(event) => advance(event, index)}
                      {...form.register(`lines.${index}.description`)}
                    />
                  </Field>
                  <Field
                    id={`${rowId}-quantity`}
                    label={`Quantity ${index + 1}`}
                    labelClassName="xl:sr-only"
                    error={rowErrors?.quantity?.message}
                  >
                    <Input
                      id={`${rowId}-quantity`}
                      inputMode="decimal"
                      placeholder="Quantity"
                      aria-label={`Quantity ${index + 1}`}
                      {...form.register(`lines.${index}.quantity`)}
                    />
                  </Field>
                  <Field
                    id={`${rowId}-price`}
                    label={`Unit price ${index + 1}`}
                    labelClassName="xl:sr-only"
                    error={rowErrors?.unit_price?.message}
                  >
                    <Input
                      id={`${rowId}-price`}
                      inputMode="decimal"
                      placeholder="Unit price"
                      aria-label={`Unit price ${index + 1}`}
                      {...form.register(`lines.${index}.unit_price`)}
                    />
                  </Field>
                  <Field
                    id={`${rowId}-account`}
                    label={`Revenue account ${index + 1}`}
                    labelClassName="xl:sr-only"
                    error={rowErrors?.account_id?.message}
                  >
                    <Controller
                      name={`lines.${index}.account_id`}
                      control={form.control}
                      render={({ field }) => (
                        <JournalAccountPicker
                          id={`${rowId}-account`}
                          label={`Revenue account ${index + 1}`}
                          accounts={revenueAccounts}
                          value={field.value}
                          change={field.onChange}
                          blur={field.onBlur}
                          inputRef={field.ref}
                        />
                      )}
                    />
                  </Field>
                  <Field
                    id={`${rowId}-tax`}
                    label={`Tax rate ${index + 1}`}
                    labelClassName="xl:sr-only"
                    error={rowErrors?.tax_rate_id?.message}
                  >
                    <Select
                      id={`${rowId}-tax`}
                      aria-label={`Tax rate ${index + 1}`}
                      {...form.register(`lines.${index}.tax_rate_id`)}
                    >
                      <option value="">No tax</option>
                      {salesRates.map((rate) => (
                        <option key={rate.id} value={rate.id}>
                          {rate.name}
                        </option>
                      ))}
                    </Select>
                  </Field>
                  <Button
                    variant="ghost"
                    size="icon"
                    className="text-destructive"
                    aria-label={`Remove line ${index + 1}`}
                    disabled={busy || lines.fields.length <= 1}
                    onClick={() => lines.remove(index)}
                  >
                    <Trash2 aria-hidden="true" />
                  </Button>
                </div>
              );
            })}
            <Totals
              label="Invoice totals"
              live
              values={[
                { label: "Subtotal", amount: formatCents(totals.subtotal) },
                { label: "VAT", amount: formatCents(totals.vat) },
                { label: "Total", amount: formatCents(totals.total) },
              ]}
            />
          </Panel>
          {conflict && (
            <Panel className="border-destructive">
              <p className="text-sm font-semibold">
                This invoice has changed since you loaded it.
              </p>
              <div className="mt-3 flex gap-2">
                <Button
                  variant="outline"
                  disabled={busy}
                  onClick={() => reload.mutate(invoice!.id)}
                >
                  Reload invoice
                </Button>
              </div>
            </Panel>
          )}
          <ErrorNotice error={save.error} />
          <div className="flex flex-wrap justify-end gap-2">
            <Button type="submit" disabled={busy || !canSubmit}>
              Save draft
            </Button>
            {!editing && !newBatchInvoice && (
              <Button
                type="button"
                disabled={busy || !canSubmit}
                onClick={() =>
                  save.mutate({ values: form.getValues(), post: true })
                }
              >
                Save and post
              </Button>
            )}
            {!editing && newBatchInvoice && (
              <Button
                type="button"
                disabled={busy || !canSubmit || !form.getValues("batch_id")}
                onClick={() =>
                  save.mutate({ values: form.getValues(), post: false })
                }
              >
                Add to batch
              </Button>
            )}
          </div>
        </fieldset>
      </form>
    </>
  );
}
