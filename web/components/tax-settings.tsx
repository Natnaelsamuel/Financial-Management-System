"use client";

import { useId, useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { zodResolver } from "@hookform/resolvers/zod";
import { useForm, useWatch } from "react-hook-form";
import { Plus, Sparkles } from "lucide-react";
import { toast } from "sonner";
import { z } from "zod";
import { accountLabel, useChartAccounts } from "@/components/accounting-ui";
import { Loading } from "@/components/chrome";
import {
  ErrorNotice,
  Field,
  Modal,
  Pagination,
  Select,
  Table,
} from "@/components/feature-ui";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { ErrorState, useWorkspace } from "@/components/workspace";
import { PageHeading } from "@/components/workspace-pages";
import {
  mappingExplanations,
  mappingTitles,
  missingInputVATAccount,
  parseTaxRate,
  type AccountMapping,
  type TaxRate,
} from "@/lib/partners";
import { api, ApiError, type Account } from "@/lib/api";
import { text } from "@/lib/i18n";
import { cn } from "@/lib/utils";

const rateHint = "Use a percentage with up to 3 whole digits and 4 decimals.";

const taxSchema = z.object({
  name: z
    .string()
    .trim()
    .min(1, "Enter a tax rate name.")
    .refine((value) => [...value].length <= 200, "Use up to 200 characters."),
  rate: z
    .string()
    .trim()
    .min(1, rateHint)
    .refine((value) => parseTaxRate(value) !== null, rateHint),
  kind: z.enum(["vat", "withholding"]),
  applies_to: z.enum(["sales", "purchases", "both"]),
  account_id: z.string(),
  input_account_id: z.string(),
});
type TaxValues = z.infer<typeof taxSchema>;

function taxFormValues(rate?: TaxRate) {
  return {
    name: rate?.name ?? "",
    rate: rate ? rate.rate.replace(/0+$/, "").replace(/\.$/, "") : "",
    kind: (rate?.kind as "vat") ?? "vat",
    applies_to: (rate?.applies_to as "sales") ?? "sales",
    account_id: rate?.account_id ?? "",
    input_account_id: rate?.input_account_id ?? "",
  };
}

function TaxRateForm({ rate, close }: { rate?: TaxRate; close: () => void }) {
  const id = useId();
  const client = useQueryClient();
  const { company } = useWorkspace();
  const accounts = useChartAccounts(company?.id ?? "");
  const form = useForm<TaxValues>({
    resolver: zodResolver(taxSchema),
    defaultValues: taxFormValues(rate),
  });
  const watchKind = useWatch({ control: form.control, name: "kind" });
  const watchApplies = useWatch({ control: form.control, name: "applies_to" });
  const watchRate = useWatch({ control: form.control, name: "rate" });
  const watchInputAcct = useWatch({
    control: form.control,
    name: "input_account_id",
  });
  const save = useMutation({
    mutationFn: (values: TaxValues) => {
      const body = {
        name: values.name,
        rate: values.rate,
        kind: values.kind,
        applies_to: values.applies_to,
        ...(values.account_id ? { account_id: values.account_id } : {}),
        ...(values.input_account_id
          ? { input_account_id: values.input_account_id }
          : {}),
      };
      return rate
        ? api.updateTaxRate(rate.id, body)
        : api.createTaxRate({
            ...body,
            account_id: values.account_id || null,
            input_account_id: values.input_account_id || null,
          });
    },
    meta: { inlineError: true },
    onError: (error) => {
      if (!(error instanceof ApiError)) return;
      for (const { field, message } of error.details) {
        if (field && field in taxSchema.shape && message) {
          form.setError(
            field as keyof TaxValues,
            { type: "server", message },
            { shouldFocus: true },
          );
        }
      }
    },
    onSuccess: async () => {
      if (company)
        await client.invalidateQueries({
          queryKey: ["tenant", company.id, "tax-rates"],
        });
      close();
    },
  });
  const errors = form.formState.errors;
  const eligible = (accounts.data ?? []).filter(
    (account) => account.is_active && account.is_postable,
  );
  const inputEligible = eligible.filter((account) => account.type === "asset");
  const isPurchaseVAT =
    watchKind === "vat" &&
    (watchApplies === "purchases" || watchApplies === "both");
  const parsedWatchRate = parseTaxRate(watchRate);
  const warnMissingInput =
    isPurchaseVAT &&
    parsedWatchRate !== null &&
    parsedWatchRate > BigInt(0) &&
    !watchInputAcct;
  return (
    <Modal
      title={rate ? "Edit tax rate" : "New tax rate"}
      close={close}
      busy={save.isPending}
    >
      <form
        noValidate
        className="space-y-4"
        onSubmit={form.handleSubmit((values) => save.mutate(values))}
      >
        <fieldset disabled={save.isPending} className="space-y-4">
          <Field id={`${id}-name`} label="Name" error={errors.name?.message}>
            <Input
              id={`${id}-name`}
              aria-invalid={!!errors.name}
              aria-describedby={errors.name ? `${id}-name-error` : undefined}
              {...form.register("name")}
            />
          </Field>
          <Field id={`${id}-rate`} label="Rate" error={errors.rate?.message}>
            <Input
              id={`${id}-rate`}
              inputMode="decimal"
              placeholder="15"
              aria-describedby={`${id}-rate-hint${errors.rate ? ` ${id}-rate-error` : ""}`}
              aria-invalid={!!errors.rate}
              {...form.register("rate")}
            />
            <p id={`${id}-rate-hint`} className="text-xs text-muted-foreground">
              {rateHint}
            </p>
          </Field>
          <div className="grid gap-4 sm:grid-cols-2">
            <Field id={`${id}-kind`} label="Kind" error={errors.kind?.message}>
              <Select id={`${id}-kind`} {...form.register("kind")}>
                <option value="vat">VAT</option>
                <option value="withholding">Withholding</option>
              </Select>
            </Field>
            <Field
              id={`${id}-applies`}
              label="Applies to"
              error={errors.applies_to?.message}
            >
              <Select id={`${id}-applies`} {...form.register("applies_to")}>
                <option value="sales">Sales</option>
                <option value="purchases">Purchases</option>
                <option value="both">Sales and purchases</option>
              </Select>
            </Field>
          </div>
          <Field
            id={`${id}-account`}
            label="Account"
            error={errors.account_id?.message}
          >
            <Select
              id={`${id}-account`}
              disabled={accounts.isPending}
              {...form.register("account_id")}
            >
              <option value="">No account</option>
              {eligible.map((account) => (
                <option key={account.id} value={account.id}>
                  {accountLabel(account)}
                </option>
              ))}
            </Select>
            <p className="text-xs text-muted-foreground">
              Sales VAT rates need a liability account once the rate is above
              zero.
            </p>
          </Field>
          {isPurchaseVAT && (
            <Field
              id={`${id}-input-account`}
              label="Input VAT account"
              error={errors.input_account_id?.message}
            >
              <Select
                id={`${id}-input-account`}
                disabled={accounts.isPending}
                {...form.register("input_account_id")}
              >
                <option value="">No input VAT account</option>
                {inputEligible.map((account) => (
                  <option key={account.id} value={account.id}>
                    {accountLabel(account)}
                  </option>
                ))}
              </Select>
              <p className="text-xs text-muted-foreground">
                Purchase VAT rates above zero require an active postable asset
                account before posting purchase bills.
              </p>
              {warnMissingInput && (
                <p
                  role="status"
                  className="rounded-md bg-warning px-3 py-2 text-xs font-medium text-warning-foreground"
                >
                  Missing input VAT account — this rate cannot be posted on
                  purchase bills until an asset account is assigned.
                </p>
              )}
            </Field>
          )}
        </fieldset>
        <ErrorNotice
          error={
            save.error instanceof ApiError &&
            save.error.details.some(({ field }) =>
              [
                "name",
                "rate",
                "kind",
                "applies_to",
                "account_id",
                "input_account_id",
              ].includes(field ?? ""),
            )
              ? null
              : save.error
          }
        />
        <div className="flex justify-end gap-2">
          <Button variant="outline" disabled={save.isPending} onClick={close}>
            Cancel
          </Button>
          <Button type="submit" disabled={save.isPending || accounts.isPending}>
            {rate ? "Save tax rate" : "Create tax rate"}
          </Button>
        </div>
      </form>
    </Modal>
  );
}

export function TaxRatesSettings() {
  const { company } = useWorkspace();
  const client = useQueryClient();
  const [page, setPage] = useState(1);
  const [editing, setEditing] = useState<"new" | TaxRate | null>(null);
  const accounts = useChartAccounts(company?.id ?? "");
  const accountNames = new Map(
    (accounts.data ?? []).map((account) => [account.id, accountLabel(account)]),
  );
  const query = useQuery({
    queryKey: ["tenant", company?.id, "tax-rates", "list", page],
    queryFn: ({ signal }) => api.taxRates(page, signal),
    enabled: !!company,
  });
  const defaults = useMutation({
    mutationFn: api.createDefaultTaxRates,
    onSuccess: async () => {
      toast.success("Default tax rates are ready.");
      if (company)
        await client.invalidateQueries({
          queryKey: ["tenant", company.id, "tax-rates"],
        });
    },
    meta: { inlineError: true },
  });
  const deactivate = useMutation({
    mutationFn: (rate: TaxRate) => api.deactivateTaxRate(rate.id),
    onSuccess: async () => {
      toast.success("Tax rate deactivated.");
      if (company)
        await client.invalidateQueries({
          queryKey: ["tenant", company.id, "tax-rates"],
        });
    },
    meta: { inlineError: true },
  });
  const close = () => setEditing(null);
  return (
    <>
      <PageHeading
        title="Tax rates"
        description="Manage the VAT and withholding rates available on sales and purchase documents."
        aside={
          <div className="flex flex-wrap gap-2">
            <Button
              variant="outline"
              disabled={defaults.isPending}
              onClick={() => defaults.mutate()}
            >
              <Sparkles aria-hidden="true" />
              Add default rates
            </Button>
            <Button onClick={() => setEditing("new")}>
              <Plus aria-hidden="true" />
              New tax rate
            </Button>
          </div>
        }
      />
      {!editing && <ErrorNotice error={defaults.error ?? deactivate.error} />}
      {query.isPending ? (
        <Loading />
      ) : query.isError ? (
        <ErrorState error={query.error} retry={() => void query.refetch()} />
      ) : (
        <div className="overflow-hidden rounded-xl border border-border bg-card shadow-xs">
          {query.data.items.length ? (
            <Table
              columns={[
                "Name",
                "Rate",
                "Kind",
                "Applies to",
                "Account",
                "Input VAT account",
                "Status",
                "Actions",
              ]}
            >
              {query.data.items.map((rate) => (
                <tr key={rate.id} className="hover:bg-muted/40">
                  <td className="font-semibold">{rate.name}</td>
                  <td className="tabular-nums">
                    {rate.rate.replace(/\.?0+$/, "")}%
                  </td>
                  <td className="capitalize">{rate.kind}</td>
                  <td className="capitalize">{rate.applies_to}</td>
                  <td className="min-w-32">
                    {rate.account_id
                      ? (accountNames.get(rate.account_id) ?? text.none)
                      : text.none}
                  </td>
                  <td className="min-w-40">
                    {rate.input_account_id ? (
                      (accountNames.get(rate.input_account_id) ?? text.none)
                    ) : missingInputVATAccount(rate) ? (
                      <span className="inline-flex rounded-md bg-warning px-2 py-1 text-xs font-medium text-warning-foreground">
                        Missing input VAT account
                      </span>
                    ) : (
                      text.none
                    )}
                  </td>
                  <td>
                    <span
                      className={cn(
                        "inline-flex rounded-full px-2.5 py-1 text-xs font-semibold",
                        rate.is_active
                          ? "bg-accent text-accent-foreground"
                          : "bg-muted text-muted-foreground",
                      )}
                    >
                      {rate.is_active ? "Active" : "Inactive"}
                    </span>
                  </td>
                  <td>
                    <div className="flex flex-wrap gap-1">
                      <Button
                        size="sm"
                        variant="ghost"
                        onClick={() => setEditing(rate)}
                      >
                        Edit
                      </Button>
                      {rate.is_active && (
                        <Button
                          size="sm"
                          variant="ghost"
                          disabled={deactivate.isPending}
                          onClick={() => deactivate.mutate(rate)}
                        >
                          Deactivate
                        </Button>
                      )}
                    </div>
                  </td>
                </tr>
              ))}
            </Table>
          ) : (
            <p className="p-8 text-center text-sm text-muted-foreground">
              No tax rates yet. Add the defaults to start invoicing.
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
      {editing && (
        <TaxRateForm
          rate={editing === "new" ? undefined : editing}
          close={close}
        />
      )}
    </>
  );
}

function MappingRow({
  mappingKey,
  mapping,
  suggestion,
  accounts,
}: {
  mappingKey: string;
  mapping?: AccountMapping;
  suggestion?: string;
  accounts: Account[];
}) {
  const id = useId();
  const client = useQueryClient();
  const { company } = useWorkspace();
  const title = mappingTitles[mappingKey] ?? mappingKey;
  const expectedType =
    mappingKey === "accounts_payable" || mappingKey === "withholding_payable"
      ? "liability"
      : "asset";
  const candidates = accounts.filter(
    (account) =>
      account.is_active && account.is_postable && account.type === expectedType,
  );
  const [selected, setSelected] = useState(
    mapping?.account_id ?? suggestion ?? "",
  );
  const save = useMutation({
    mutationFn: () => api.putAccountMapping(mappingKey, selected),
    onSuccess: async () => {
      toast.success("Mapping saved.");
      if (company)
        await client.invalidateQueries({
          queryKey: ["tenant", company.id, "account-mappings"],
        });
    },
    meta: { inlineError: true },
  });
  return (
    <section
      aria-label={title}
      className="rounded-xl border border-border bg-card p-5 shadow-xs sm:p-6"
    >
      <h2 className="text-lg font-semibold">{title}</h2>
      <p className="mt-1 text-sm text-muted-foreground">
        {mappingExplanations[mappingKey] ??
          "Controls which account this document key posts to."}
      </p>
      <p className="mt-3 text-sm">
        {mapping
          ? `Mapped to ${mapping.account_code} · ${mapping.account_name}`
          : suggestion
            ? "Not configured yet. A suggested account is selected below."
            : "Not configured yet."}
      </p>
      <form
        className="mt-4 flex flex-wrap items-end gap-3"
        onSubmit={(event) => {
          event.preventDefault();
          if (selected) save.mutate();
        }}
      >
        <div className="min-w-64">
          <Field id={`${id}-account`} label={`${title} account`}>
            <Select
              id={`${id}-account`}
              value={selected}
              disabled={save.isPending}
              onChange={(event) => setSelected(event.target.value)}
            >
              <option value="">
                Select {expectedType === "asset" ? "an" : "a"} {expectedType}{" "}
                account
              </option>
              {candidates.map((account) => (
                <option key={account.id} value={account.id}>
                  {accountLabel(account)}
                </option>
              ))}
            </Select>
          </Field>
        </div>
        <Button type="submit" disabled={save.isPending || !selected}>
          Save mapping
        </Button>
      </form>
      <ErrorNotice error={save.error} />
    </section>
  );
}

export function AccountMappingsSettings() {
  const { company } = useWorkspace();
  const accounts = useChartAccounts(company?.id ?? "");
  const query = useQuery({
    queryKey: ["tenant", company?.id, "account-mappings"],
    queryFn: ({ signal }) => api.accountMappings(signal),
    enabled: !!company,
  });
  if (accounts.isPending || query.isPending) return <Loading />;
  if (accounts.isError)
    return (
      <ErrorState
        error={accounts.error}
        retry={() => void accounts.refetch()}
      />
    );
  if (query.isError)
    return (
      <ErrorState error={query.error} retry={() => void query.refetch()} />
    );
  const mapped = new Map(query.data.items.map((item) => [item.key, item]));
  const keys = [
    ...new Set([
      "accounts_receivable",
      "withholding_receivable",
      "accounts_payable",
      "withholding_payable",
      ...query.data.items.map((item) => item.key),
    ]),
  ];
  return (
    <>
      <PageHeading
        title="Account mappings"
        description="Choose the accounts documents post to. Accounts receivable and accounts payable are control accounts that refuse manual journal lines."
      />
      <div className="grid gap-5">
        {keys.map((key) => (
          <MappingRow
            key={key}
            mappingKey={key}
            mapping={mapped.get(key)}
            suggestion={query.data.suggestions[key as "accounts_receivable"]}
            accounts={accounts.data}
          />
        ))}
      </div>
    </>
  );
}
