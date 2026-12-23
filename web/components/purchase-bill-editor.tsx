"use client";

import Link from "next/link";
import { useRouter } from "next/navigation";
import { useEffect, useId, useState, type KeyboardEvent } from "react";
import { zodResolver } from "@hookform/resolvers/zod";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Controller, useFieldArray, useForm, useWatch } from "react-hook-form";
import { ArrowLeft, Plus, Trash2 } from "lucide-react";
import { z } from "zod";
import {
  accountingLink,
  purchaseBillKey,
  refreshJournal,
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
  billReference,
  invoiceLineCents,
  invoiceVatCents,
  missingInputVATAccount,
  parseDecimal4,
  parseTaxRate,
  quantityInputHint,
  type NewPurchaseBill,
  type PurchaseBillDetail,
  type PurchaseBillLineInput,
  type TaxRate,
} from "@/lib/partners";
import { api, ApiError, type Account, type Company } from "@/lib/api";
import { formatCents } from "@/lib/accounting";
import { journalBatchPath, purchaseBillPath, routes } from "@/lib/routes";

const zero = BigInt(0);
const maxBillLines = 200;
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
  vendor_id: z.string(),
  vendor_invoice_number: z.string(),
  bill_date: z.iso.date("Enter a valid bill date."),
  due_date: z.union([z.literal(""), z.iso.date("Enter a valid due date.")]),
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
    .max(maxBillLines),
});
type EditorValues = z.infer<typeof editorSchema>;

function addDays(dateStr: string, days: number) {
  const d = new Date(`${dateStr}T00:00:00Z`);
  if (Number.isNaN(d.getTime())) return "";
  d.setUTCDate(d.getUTCDate() + days);
  return d.toISOString().slice(0, 10);
}

function hasContent(line: PurchaseBillLineInput) {
  return Boolean(
    line.description.trim() ||
    line.quantity.trim() ||
    line.unit_price.trim() ||
    line.account_id ||
    line.tax_rate_id,
  );
}

function inspectLine(
  line: PurchaseBillLineInput,
  allowedAccounts: Set<string>,
): {
  subtotal: bigint;
  errors: Partial<Record<keyof PurchaseBillLineInput, string>>;
} {
  const quantity = parseDecimal4(line.quantity);
  const price = parseDecimal4(line.unit_price);
  const errors: Partial<Record<keyof PurchaseBillLineInput, string>> = {};
  if (!line.account_id || !allowedAccounts.has(line.account_id))
    errors.account_id = "Select an active postable expense or asset account.";
  if (quantity === null || quantity <= zero)
    errors.quantity = "Enter a quantity above zero.";
  if (price === null) errors.unit_price = quantityInputHint;
  if ([...line.description].length > 500)
    errors.description = "Use up to 500 characters.";
  const subtotal =
    quantity !== null && price !== null
      ? invoiceLineCents(quantity, price)
      : zero;
  return { subtotal, errors };
}

function summarize(
  lines: PurchaseBillLineInput[],
  allowedAccounts: Set<string>,
  rateById: Map<string, bigint>,
) {
  let subtotal = zero;
  let vat = zero;
  let count = 0;
  let valid = true;
  for (const line of lines) {
    if (!hasContent(line)) continue;
    const current = inspectLine(line, allowedAccounts);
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
  bill?: PurchaseBillDetail,
  copying?: boolean,
): EditorValues {
  return {
    vendor_id: bill?.vendor_id ?? "",
    vendor_invoice_number: copying ? "" : (bill?.vendor_invoice_number ?? ""),
    bill_date: bill?.bill_date ?? new Date().toISOString().slice(0, 10),
    due_date: copying ? "" : (bill?.due_date ?? ""),
    notes: bill?.notes ?? "",
    batch_id: "",
    lines: bill?.lines?.length
      ? bill.lines.map(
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

export function PurchaseBillEditor({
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
    queryKey: purchaseBillKey(company.id, id ?? ""),
    queryFn: ({ signal }) => api.purchaseBill(id!, signal),
    enabled: !!id,
  });
  const source = useQuery({
    queryKey: purchaseBillKey(company.id, copyFrom ?? ""),
    queryFn: ({ signal }) => api.purchaseBill(copyFrom!, signal),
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
        <p className="mb-3 text-sm">This bill has been posted.</p>
        <Link href={purchaseBillPath(draft.data.id)} className={accountingLink}>
          View bill
        </Link>
      </Panel>
    );
  }
  return (
    <Editor
      company={company}
      accounts={accounts.data}
      bill={draft.data ?? source.data}
      editing={!!draft.data}
      copying={!draft.data && !!source.data}
    />
  );
}

function Editor({
  company,
  accounts,
  bill,
  editing,
  copying,
}: {
  company: Company;
  accounts: Account[];
  bill?: PurchaseBillDetail;
  editing: boolean;
  copying: boolean;
}) {
  const client = useQueryClient();
  const router = useRouter();
  const prefix = useId();
  const [version, setVersion] = useState(bill?.version);
  const [dueManual, setDueManual] = useState(editing);
  const rates = useQuery({
    queryKey: ["tenant", company.id, "tax-rates", "all"],
    queryFn: ({ signal }) => api.allTaxRates(signal),
  });
  const vendors = useQuery({
    queryKey: ["tenant", company.id, "vendors", "all"],
    queryFn: ({ signal }) => api.allVendors(signal),
  });
  const mappings = useQuery({
    queryKey: ["tenant", company.id, "account-mappings"],
    queryFn: ({ signal }) => api.accountMappings(signal),
  });
  const newBatchBill = !editing && company.posting_mode === "batch";
  const batches = useQuery({
    queryKey: ["tenant", company.id, "journal-batches", "open"],
    queryFn: ({ signal }) => api.openJournalBatches(signal),
    enabled: newBatchBill,
  });

  const arAccountId = mappings.data?.items.find(
    (m) => m.key === "accounts_receivable",
  )?.account_id;
  const lineAccounts = accounts.filter(
    (account) =>
      account.is_active &&
      account.is_postable &&
      (account.type === "expense" || account.type === "asset") &&
      account.id !== arAccountId,
  );
  const allowedAccountIds = new Set(lineAccounts.map((a) => a.id));
  const purchaseRates = (rates.data ?? []).filter(
    (rate: TaxRate) =>
      rate.is_active &&
      rate.kind === "vat" &&
      (rate.applies_to === "purchases" || rate.applies_to === "both"),
  );
  const rateById = new Map(
    purchaseRates
      .map((rate) => [rate.id, parseTaxRate(rate.rate)] as const)
      .filter((entry): entry is readonly [string, bigint] => entry[1] !== null),
  );
  const form = useForm<EditorValues>({
    resolver: zodResolver(
      editorSchema.superRefine((values, ctx) => {
        if (!values.vendor_id) {
          ctx.addIssue({
            code: "custom",
            path: ["vendor_id"],
            message: "Select a vendor.",
          });
        }
        if (
          newBatchBill &&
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
            message: "Add at least one bill line.",
          });
        }
        for (const [index, line] of values.lines.entries()) {
          if (!hasContent(line)) continue;
          for (const [field, message] of Object.entries(
            inspectLine(line, allowedAccountIds).errors,
          )) {
            ctx.addIssue({
              code: "custom",
              path: ["lines", index, field],
              message,
            });
          }
        }
        const totals = summarize(lines, allowedAccountIds, rateById);
        if (lines.length && totals.total <= zero) {
          ctx.addIssue({
            code: "custom",
            path: ["lines"],
            message: "Enter amounts that make the bill total above zero.",
          });
        }
      }),
    ),
    defaultValues: valuesFrom(bill, copying),
  });
  const lines = useFieldArray({ control: form.control, name: "lines" });
  const currentLines = useWatch({ control: form.control, name: "lines" });
  const selectedVendorId = useWatch({
    control: form.control,
    name: "vendor_id",
  });
  const watchedBillDate = useWatch({
    control: form.control,
    name: "bill_date",
  });
  const watchedSupplierNo = useWatch({
    control: form.control,
    name: "vendor_invoice_number",
  });

  // Follow the vendor's payment terms whenever vendor or bill date changes unless manually overridden.
  const selectedVendor = (vendors.data ?? []).find(
    (v) => v.id === selectedVendorId,
  );
  useEffect(() => {
    if (dueManual || !selectedVendor || !watchedBillDate) return;
    const computed = addDays(
      watchedBillDate,
      selectedVendor.payment_terms_days,
    );
    if (computed) form.setValue("due_date", computed);
  }, [dueManual, selectedVendor, watchedBillDate, form]);

  // Inline duplicate supplier invoice warning.
  const vendorBills = useQuery({
    queryKey: [
      "tenant",
      company.id,
      "purchase-bills",
      "dup-check",
      selectedVendorId,
    ],
    queryFn: ({ signal }) =>
      api.allPurchaseBills(signal, { vendor_id: selectedVendorId }),
    enabled: !!selectedVendorId,
    staleTime: 0,
  });
  const normalizedSupplierNo = (watchedSupplierNo ?? "").trim().toLowerCase();
  const duplicateBill =
    normalizedSupplierNo && vendorBills.data
      ? vendorBills.data.find(
          (b) =>
            b.status !== "void" &&
            (!editing || b.id !== bill?.id) &&
            b.vendor_invoice_number.trim().toLowerCase() ===
              normalizedSupplierNo,
        )
      : undefined;

  const totals = summarize(currentLines, allowedAccountIds, rateById);
  const canSubmit = totals.valid;

  function showSavedDraft(saved: PurchaseBillDetail) {
    client.setQueryData(purchaseBillKey(company.id, saved.id), saved);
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
      const body: NewPurchaseBill = {
        vendor_id: values.vendor_id,
        vendor_invoice_number: values.vendor_invoice_number.trim(),
        bill_date: values.bill_date,
        due_date: values.due_date || undefined,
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
        const saved = await api.createPurchaseBill(body);
        if (post) {
          try {
            return await api.postPurchaseBill(saved.id);
          } catch (error) {
            void refreshJournal(client, company.id);
            throw error;
          }
        }
        if (newBatchBill) {
          await api.addJournalBatchItem(
            values.batch_id,
            "purchase_bill",
            saved.id,
          );
          return saved;
        }
        return saved;
      }
      const saved = await api.replacePurchaseBill(bill!.id, {
        ...body,
        version: version ?? bill!.version,
      });
      showSavedDraft(saved);
      if (!post) return saved;
      try {
        return await api.postPurchaseBill(saved.id);
      } catch (error) {
        void refreshJournal(client, company.id);
        throw error;
      }
    },
    onSuccess: (saved) => {
      client.setQueryData(purchaseBillKey(company.id, saved.id), saved);
      void refreshJournal(client, company.id);
      if (newBatchBill) {
        router.push(journalBatchPath(form.getValues("batch_id")));
        return;
      }
      router.push(purchaseBillPath(saved.id));
    },
    meta: { inlineError: true },
  });
  const reload = useMutation({
    mutationFn: (billId: string) => api.purchaseBill(billId),
    onSuccess: (latest) => {
      showSavedDraft(latest);
      save.reset();
      if (latest.status !== "draft")
        router.replace(purchaseBillPath(latest.id));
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
      lines.fields.length < maxBillLines &&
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
  const dateId = `${prefix}-bill-date`;
  const back = editing ? purchaseBillPath(bill!.id) : routes.purchaseBills;
  const selectedMissingInput = currentLines.some((l) => {
    const rate = purchaseRates.find((r) => r.id === l.tax_rate_id);
    return rate ? missingInputVATAccount(rate) : false;
  });

  return (
    <>
      <Link
        href={back}
        className={`${accountingLink} mb-3 inline-flex items-center gap-2 text-sm`}
      >
        <ArrowLeft className="size-4" aria-hidden="true" />
        {editing ? billReference(bill!) : "Purchase bills"}
      </Link>
      <PageHeading
        title={editing ? "Edit purchase bill" : "New bill"}
        description="Every posted bill writes a balanced journal entry through the accounting poster."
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
              id={`${prefix}-vendor`}
              label="Vendor"
              error={errors.vendor_id?.message}
            >
              <Controller
                name="vendor_id"
                control={form.control}
                render={({ field }) => (
                  <Select
                    id={`${prefix}-vendor`}
                    disabled={vendors.isPending}
                    aria-invalid={!!errors.vendor_id}
                    aria-describedby={
                      errors.vendor_id ? `${prefix}-vendor-error` : undefined
                    }
                    name={field.name}
                    ref={field.ref}
                    value={field.value}
                    onBlur={field.onBlur}
                    onChange={(event) => field.onChange(event.target.value)}
                  >
                    <option value="">
                      {vendors.isPending
                        ? "Loading vendors…"
                        : "Select a vendor"}
                    </option>
                    {(vendors.data ?? [])
                      .filter((vendor) => vendor.is_active)
                      .map((vendor) => (
                        <option key={vendor.id} value={vendor.id}>
                          {vendor.code} · {vendor.name}
                        </option>
                      ))}
                  </Select>
                )}
              />
            </Field>
            <Field
              id={`${prefix}-supplier-invoice`}
              label="Supplier invoice number"
              error={errors.vendor_invoice_number?.message}
            >
              <Input
                id={`${prefix}-supplier-invoice`}
                {...form.register("vendor_invoice_number")}
              />
              {duplicateBill && (
                <p
                  role="status"
                  className="mt-1 rounded-md bg-warning px-2.5 py-1.5 text-xs font-medium text-warning-foreground"
                >
                  Duplicate supplier invoice number for this vendor (
                  {duplicateBill.bill_number ?? "Draft bill"}).
                </p>
              )}
            </Field>
            <Field
              id={dateId}
              label="Bill date"
              error={errors.bill_date?.message}
            >
              <Input
                id={dateId}
                type="date"
                aria-invalid={!!errors.bill_date}
                aria-describedby={
                  errors.bill_date ? `${dateId}-error` : undefined
                }
                {...form.register("bill_date")}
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
                {...form.register("due_date", {
                  onChange: () => setDueManual(true),
                })}
              />
              <p
                id={`${prefix}-due-hint`}
                className="text-xs text-muted-foreground"
              >
                Follows the vendor&apos;s payment terms by default.
              </p>
            </Field>
            <Field id={`${prefix}-notes`} label="Notes">
              <Textarea
                id={`${prefix}-notes`}
                rows={2}
                className="min-h-11 sm:col-span-2 xl:col-span-4"
                {...form.register("notes")}
              />
            </Field>
            {newBatchBill && (
              <div className="space-y-2 sm:col-span-2 xl:col-span-4">
                <Field
                  id={`${prefix}-batch`}
                  label="Batch"
                  error={errors.batch_id?.message}
                >
                  <Controller
                    name="batch_id"
                    control={form.control}
                    render={({ field }) => (
                      <Select
                        id={`${prefix}-batch`}
                        className="max-w-xl"
                        disabled={batches.isPending || batches.isError}
                        name={field.name}
                        ref={field.ref}
                        value={field.value}
                        onBlur={field.onBlur}
                        onChange={(event) => field.onChange(event.target.value)}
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
                    )}
                  />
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
                    to save this bill.
                  </p>
                )}
              </div>
            )}
          </Panel>
          <Panel className="space-y-4">
            <div className="flex flex-wrap items-start justify-between gap-3">
              <div>
                <h2 className="text-lg font-semibold">Bill lines</h2>
                <p className="mt-1 text-xs text-muted-foreground">
                  Press Tab or Enter in the last description to add a line.
                </p>
              </div>
              <Button
                variant="outline"
                size="sm"
                disabled={lines.fields.length >= maxBillLines}
                onClick={addLine}
              >
                <Plus aria-hidden="true" />
                Add line
              </Button>
            </div>
            {selectedMissingInput && (
              <p
                role="status"
                className="rounded-md bg-warning px-3 py-2 text-xs font-medium text-warning-foreground"
              >
                A selected tax rate is missing an input VAT account. You can
                save a draft, but posting requires configuring its input VAT
                account in Tax rates.
              </p>
            )}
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
              <span>Expense or asset account</span>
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
                    label={`Expense or asset account ${index + 1}`}
                    labelClassName="xl:sr-only"
                    error={rowErrors?.account_id?.message}
                  >
                    <Controller
                      name={`lines.${index}.account_id`}
                      control={form.control}
                      render={({ field }) => (
                        <JournalAccountPicker
                          id={`${rowId}-account`}
                          label={`Expense or asset account ${index + 1}`}
                          accounts={lineAccounts}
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
                      {purchaseRates.map((rate) => (
                        <option key={rate.id} value={rate.id}>
                          {missingInputVATAccount(rate)
                            ? `${rate.name} (missing input VAT account)`
                            : rate.name}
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
              label="Bill totals"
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
                This bill has changed since you loaded it.
              </p>
              <div className="mt-3 flex gap-2">
                <Button
                  variant="outline"
                  disabled={busy}
                  onClick={() => reload.mutate(bill!.id)}
                >
                  Reload bill
                </Button>
              </div>
            </Panel>
          )}
          <ErrorNotice error={save.error} />
          <div className="flex flex-wrap justify-end gap-2">
            <Button type="submit" disabled={busy || !canSubmit}>
              Save draft
            </Button>
            {!editing && !newBatchBill && (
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
            {!editing && newBatchBill && (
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
