"use client";

import Link from "next/link";
import { useRouter } from "next/navigation";
import { useId, useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { zodResolver } from "@hookform/resolvers/zod";
import { useForm } from "react-hook-form";
import { z } from "zod";
import { ArrowRight, Check, FileSpreadsheet } from "lucide-react";
import { toast } from "sonner";
import { Loading } from "@/components/chrome";
import { ImportDialog, TemplatePicker } from "@/components/chart-sources";
import {
  ErrorNotice,
  Field,
  Panel,
  Select,
  Textarea,
} from "@/components/feature-ui";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { PostingSettingsForm } from "@/components/posting-settings";
import { useWorkspace } from "@/components/workspace";
import { PageHeading } from "@/components/workspace-pages";
import { api, type Company, type Settings } from "@/lib/api";
import { formatMonth } from "@/lib/dates";
import { text } from "@/lib/i18n";
import { routes } from "@/lib/routes";
import { cn } from "@/lib/utils";

const copy = text.features;
const length = (max: number) =>
  z.string().trim().max(max, text.validation.fieldLength);
const settingsSchema = z.object({
  name: length(200).min(1, text.validation.companyName),
  tin: length(50),
  address: length(500),
  contact_phone: length(50),
  registration_notes: length(2000),
  base_currency: z
    .string()
    .trim()
    .toUpperCase()
    .regex(/^[A-Z]{3}$/, copy.currencyValidation),
  fiscal_year_start_month: z.number().int().min(1).max(12),
  calendar_type: z.enum(["gregorian", "ethiopian"]),
  accounting_method: z.enum(["accrual", "cash"]),
  finance_can_view_all_activity: z.boolean(),
});

type Section = "profile" | "preferences" | "all";
const profileFields = [
  ["name", text.companyName, "organization"],
  ["tin", text.tin, "off"],
  ["address", text.address, "street-address"],
  ["contact_phone", text.contactPhone, "tel"],
] as const;

function SettingsForm({
  company,
  section,
  onSaved,
}: {
  company: Company;
  section: Section;
  onSaved?: () => void;
}) {
  const prefix = useId();
  const client = useQueryClient();
  const form = useForm<Settings>({
    resolver: zodResolver(
      settingsSchema.superRefine((values, ctx) => {
        if (section !== "profile") return;
        if (!values.tin)
          ctx.addIssue({
            code: "custom",
            path: ["tin"],
            message: copy.requiredTin,
          });
        if (!values.address)
          ctx.addIssue({
            code: "custom",
            path: ["address"],
            message: copy.requiredAddress,
          });
      }),
    ),
    defaultValues: {
      name: company.name,
      tin: company.tin,
      address: company.address,
      contact_phone: company.contact_phone,
      registration_notes: company.registration_notes,
      base_currency: company.base_currency,
      fiscal_year_start_month: company.fiscal_year_start_month,
      calendar_type: company.calendar_type,
      accounting_method: company.accounting_method,
      finance_can_view_all_activity: company.finance_can_view_all_activity,
    },
  });
  const mutation = useMutation({
    mutationFn: (values: Settings) => {
      if (section === "all") return api.settings(values);
      if (section === "profile")
        return api.settings({
          name: values.name,
          tin: values.tin,
          address: values.address,
          contact_phone: values.contact_phone,
          registration_notes: values.registration_notes,
        });
      return api.settings({
        base_currency: values.base_currency,
        fiscal_year_start_month: values.fiscal_year_start_month,
        calendar_type: values.calendar_type,
        accounting_method: values.accounting_method,
      });
    },
    meta: { inlineError: true },
    onSuccess: async (saved) => {
      form.reset(saved);
      await Promise.all([
        client.invalidateQueries({ queryKey: ["workspace"] }),
        client.invalidateQueries({ queryKey: ["tenant", company.id, "setup"] }),
        client.invalidateQueries({ queryKey: ["tenant", company.id, "audit"] }),
      ]);
      if (section === "all") toast.success(copy.saved);
      onSaved?.();
    },
  });
  const errors = form.formState.errors;
  const id = (name: string) => `${prefix}-${name}`;
  const controls = (name: keyof Settings) => ({
    id: id(name),
    "aria-invalid": !!errors[name],
    "aria-describedby": errors[name] ? `${id(name)}-error` : undefined,
  });
  return (
    <form
      noValidate
      onSubmit={form.handleSubmit((values) => mutation.mutate(values))}
      className="space-y-5"
    >
      {section !== "preferences" && (
        <div className="space-y-4">
          {section === "all" && (
            <div>
              <h2 className="text-base font-semibold">Company profile</h2>
              <p className="mt-1 text-sm text-muted-foreground">
                Legal name, tax registration, and contact details shown on
                documents.
              </p>
            </div>
          )}
          <div className="grid gap-4 sm:grid-cols-2">
            {profileFields.map(([name, label, autocomplete]) => (
              <Field
                key={name}
                id={id(name)}
                label={label}
                error={errors[name]?.message}
              >
                <Input
                  {...controls(name)}
                  {...form.register(name)}
                  autoComplete={autocomplete}
                  type={name === "contact_phone" ? "tel" : "text"}
                />
              </Field>
            ))}
            <div className="sm:col-span-2">
              <Field
                id={id("registration_notes")}
                label={text.notes}
                error={errors.registration_notes?.message}
              >
                <Textarea
                  {...controls("registration_notes")}
                  {...form.register("registration_notes")}
                />
              </Field>
            </div>
          </div>
        </div>
      )}
      {section !== "profile" && (
        <div
          className={cn(
            "space-y-4",
            section === "all" && "border-t border-border pt-6",
          )}
        >
          {section === "all" && (
            <div>
              <h2 className="text-base font-semibold">
                Accounting preferences
              </h2>
              <p className="mt-1 text-sm text-muted-foreground">
                Fiscal calendar, accounting basis, and base currency for ledger
                postings.
              </p>
            </div>
          )}
          <div className="grid gap-4 sm:grid-cols-2">
            <Field
              id={id("fiscal_year_start_month")}
              label={text.fiscalYear}
              error={errors.fiscal_year_start_month?.message}
            >
              <Select
                {...controls("fiscal_year_start_month")}
                {...form.register("fiscal_year_start_month", {
                  valueAsNumber: true,
                })}
              >
                {Array.from({ length: 12 }, (_, i) => i + 1).map((month) => (
                  <option key={month} value={month}>
                    {formatMonth(month)}
                  </option>
                ))}
              </Select>
            </Field>
            <Field
              id={id("calendar_type")}
              label={text.calendar}
              error={errors.calendar_type?.message}
            >
              <Select
                {...controls("calendar_type")}
                {...form.register("calendar_type")}
              >
                {Object.entries(text.calendars).map(([key, label]) => (
                  <option key={key} value={key}>
                    {label}
                  </option>
                ))}
              </Select>
            </Field>
            <Field
              id={id("accounting_method")}
              label={text.accountingMethod}
              error={errors.accounting_method?.message}
            >
              <Select
                {...controls("accounting_method")}
                {...form.register("accounting_method")}
              >
                {Object.entries(text.methods).map(([key, label]) => (
                  <option key={key} value={key}>
                    {label}
                  </option>
                ))}
              </Select>
            </Field>
            <Field
              id={id("base_currency")}
              label={text.currency}
              error={errors.base_currency?.message}
            >
              <Input
                {...controls("base_currency")}
                {...form.register("base_currency")}
                maxLength={3}
                autoCapitalize="characters"
              />
            </Field>
          </div>
        </div>
      )}
      {section === "all" && (
        <label className="flex items-start gap-3 rounded-lg border border-border bg-canvas p-4 text-sm">
          <input
            type="checkbox"
            className="mt-0.5 size-4 accent-primary"
            {...form.register("finance_can_view_all_activity")}
          />
          <span>
            <strong className="block">{copy.financeAuditAccess}</strong>
            <span className="text-muted-foreground">
              {copy.financeAuditDescription}
            </span>
          </span>
        </label>
      )}
      <ErrorNotice error={mutation.error} />
      <Button type="submit" disabled={mutation.isPending}>
        {section === "all" ? copy.save : copy.saveAndContinue}
        <ArrowRight aria-hidden="true" />
      </Button>
    </form>
  );
}

function useSetupProgress(company: Company) {
  const status = useQuery({
    queryKey: ["tenant", company.id, "setup"],
    queryFn: ({ signal }) => api.setupStatus(signal),
  });
  const accounts = useQuery({
    queryKey: ["tenant", company.id, "accounts", "setup"],
    queryFn: ({ signal }) => api.accounts(1, signal),
  });
  return { status, accounts, ready: !!accounts.data?.items.length };
}

export function SetupPrompt() {
  const { company, role } = useWorkspace();
  return company && role === "admin" ? (
    <SetupPromptContent company={company} />
  ) : null;
}

function SetupPromptContent({ company }: { company: Company }) {
  const { status, ready } = useSetupProgress(company);
  if (!status.data || (status.data.complete && ready)) return null;
  return (
    <Panel className="mt-5 flex flex-wrap items-center justify-between gap-3">
      <div>
        <h2 className="font-semibold">{copy.setup}</h2>
        <p className="mt-1 text-sm text-muted-foreground">
          {copy.setupDescription}
        </p>
      </div>
      <Button asChild variant="outline">
        <Link href={routes.setup}>
          {copy.continueSetup}
          <ArrowRight aria-hidden="true" />
        </Link>
      </Button>
    </Panel>
  );
}

export function CompanySetup() {
  const { company } = useWorkspace();
  return company ? <Wizard key={company.id} company={company} /> : null;
}

const steps = [copy.setupProfile, copy.setupPreferences, copy.setupChart];
function Wizard({ company }: { company: Company }) {
  const [step, setStep] = useState(0);
  const [importing, setImporting] = useState(false);
  const router = useRouter();
  const { status, accounts, ready } = useSetupProgress(company);
  const done = [
    status.data?.steps.company_details,
    status.data?.steps.accounting_settings,
    ready,
  ];
  return (
    <div className="max-w-4xl">
      <PageHeading title={copy.setup} description={copy.setupDescription} />
      <ol className="mb-5 grid gap-2 sm:grid-cols-3">
        {steps.map((label, index) => (
          <li key={label}>
            <button
              type="button"
              aria-current={index === step ? "step" : undefined}
              disabled={index > step && !done.slice(0, index).every(Boolean)}
              onClick={() => setStep(index)}
              className={cn(
                "flex min-h-11 w-full items-center gap-2 rounded-lg border border-border bg-card px-3 text-left text-sm font-medium disabled:opacity-60",
                step === index &&
                  "border-primary bg-accent text-accent-foreground",
              )}
            >
              <span className="grid size-6 shrink-0 place-items-center rounded-full bg-muted text-xs">
                {done[index] ? (
                  <Check className="size-3" aria-hidden="true" />
                ) : (
                  index + 1
                )}
              </span>
              {label}
            </button>
          </li>
        ))}
      </ol>
      <Panel>
        <h2 className="mb-4 text-lg font-semibold">{steps[step]}</h2>
        {step < 2 ? (
          <SettingsForm
            key={step}
            company={company}
            section={step === 0 ? "profile" : "preferences"}
            onSaved={() => setStep(step + 1)}
          />
        ) : (
          <div className="space-y-5">
            {ready ? (
              <p className="flex items-center gap-2 text-sm font-semibold text-accent-foreground">
                <Check className="size-4" aria-hidden="true" />
                {copy.setupComplete}
              </p>
            ) : (
              <>
                <p className="text-sm text-muted-foreground">
                  {copy.setupChartDescription}
                </p>
                <TemplatePicker />
                <Button variant="outline" onClick={() => setImporting(true)}>
                  <FileSpreadsheet aria-hidden="true" />
                  {copy.import}
                </Button>
              </>
            )}
            {accounts.isPending && <Loading />}
            <ErrorNotice error={accounts.error ?? status.error} />
            <Button
              disabled={!ready || !status.data?.complete}
              onClick={() => router.replace(routes.dashboard)}
            >
              {copy.finishSetup}
              <ArrowRight aria-hidden="true" />
            </Button>
          </div>
        )}
      </Panel>
      {importing && <ImportDialog close={() => setImporting(false)} />}
    </div>
  );
}

export function EditableCompanySettings() {
  const { company } = useWorkspace();
  if (!company) return null;
  return (
    <div className="max-w-5xl space-y-6">
      <PageHeading
        title={text.nav.settings}
        description={text.directory.settingsDescription}
      />
      <div className="space-y-6">
        <Panel>
          <SettingsForm key={company.id} company={company} section="all" />
        </Panel>
        <PostingSettingsForm key={company.id} company={company} />
      </div>
    </div>
  );
}
