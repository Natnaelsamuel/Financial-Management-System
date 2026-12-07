"use client";

import Link from "next/link";
import type { ReactNode } from "react";
import {
  ArrowRight,
  BookOpen,
  Building2,
  CalendarDays,
  CircleX,
  Clock3,
  Coins,
  LockKeyhole,
  Plus,
  RefreshCw,
  ShieldCheck,
  SlidersHorizontal,
} from "lucide-react";
import { useMutation } from "@tanstack/react-query";
import { useForm } from "react-hook-form";
import { zodResolver } from "@hookform/resolvers/zod";
import { z } from "zod";
import { useWorkspace } from "@/components/workspace";
import { Button } from "@/components/ui/button";
import { fieldClass, Input, Label } from "@/components/ui/input";
import { api, type CompanyStatus, type Registration } from "@/lib/api";
import { formatDate, formatMonth } from "@/lib/dates";
import { statusLabel, text } from "@/lib/i18n";
import { routes } from "@/lib/routes";
import { cn } from "@/lib/utils";

export function StatusBadge({
  status,
}: {
  status: CompanyStatus | "disabled";
}) {
  return (
    <span
      className={cn(
        "inline-flex w-fit items-center gap-1.5 whitespace-nowrap rounded-full px-2.5 py-1 text-xs font-semibold",
        status === "active" || status === "trial"
          ? "bg-accent text-accent-foreground"
          : status === "pending_approval"
            ? "bg-warning text-warning-foreground"
            : status === "disabled"
              ? "bg-muted text-muted-foreground"
              : "bg-danger text-destructive",
      )}
    >
      <span aria-hidden="true" className="size-1.5 rounded-full bg-current" />
      {statusLabel(status)}
    </span>
  );
}

export function PageHeading({
  title,
  description,
  aside,
}: {
  title: string;
  description?: string;
  aside?: ReactNode;
}) {
  return (
    <div className="mb-7 flex flex-wrap items-end justify-between gap-3">
      <div className="min-w-0">
        <h1 className="text-3xl leading-tight font-semibold tracking-[-0.045em] sm:text-[2.25rem]">
          {title}
        </h1>
        {description && (
          <p className="mt-1.5 text-sm leading-relaxed text-muted-foreground">
            {description}
          </p>
        )}
      </div>
      {aside}
    </div>
  );
}

export function Dashboard() {
  const { company, role, memberships, selectCompany, switching } =
    useWorkspace();
  if (!company) {
    return (
      <>
        <PageHeading title={text.nav.overview} />
        {memberships.length ? (
          <section className="rounded-xl border border-border bg-card p-6 sm:p-8">
            <h2 className="text-xl font-semibold tracking-tight">
              {text.nav.chooseCompany}
            </h2>
            <p className="mt-1 text-sm text-muted-foreground">
              {text.nav.chooseCompanyDescription}
            </p>
            <div className="mt-6 grid gap-3 sm:grid-cols-2">
              {memberships.map((item) => (
                <button
                  key={item.id}
                  type="button"
                  disabled={switching}
                  onClick={() => selectCompany(item.id)}
                  className="flex min-w-0 items-center gap-3 rounded-lg border border-border p-4 text-left outline-none hover:bg-muted focus-visible:ring-2 focus-visible:ring-ring disabled:opacity-50"
                >
                  <Building2
                    className="size-5 shrink-0 text-accent-foreground"
                    aria-hidden="true"
                  />
                  <span className="min-w-0 flex-1 truncate text-sm font-semibold">
                    {item.name}
                  </span>
                  <StatusBadge status={item.status} />
                </button>
              ))}
            </div>
          </section>
        ) : (
          <section className="rounded-xl border border-border bg-card px-6 py-14 text-center sm:py-20">
            <div className="mx-auto mb-5 grid size-12 place-items-center rounded-xl bg-accent text-accent-foreground">
              <Building2 className="size-[22px]" aria-hidden="true" />
            </div>
            <h2 className="text-2xl font-semibold tracking-tight">
              {text.emptyWorkspace}
            </h2>
            <p className="mx-auto mt-2 max-w-md text-sm leading-relaxed text-muted-foreground">
              {text.emptyWorkspaceDescription}
            </p>
            <Button asChild className="mt-6">
              <Link href={routes.register} prefetch={false}>
                <Plus aria-hidden="true" />
                {text.nav.register}
              </Link>
            </Button>
          </section>
        )}
      </>
    );
  }

  const details = [
    { label: text.currency, value: company.base_currency, icon: Coins },
    {
      label: text.accountingMethod,
      value: text.methods[company.accounting_method],
      icon: SlidersHorizontal,
    },
    {
      label: text.fiscalYear,
      value: formatMonth(company.fiscal_year_start_month),
      icon: CalendarDays,
    },
  ];
  return (
    <>
      <PageHeading
        title={text.nav.overview}
        description={text.overviewDescription}
      />
      <section className="workspace-banner relative flex min-h-[220px] flex-col items-start justify-between gap-7 overflow-hidden rounded-2xl px-6 py-7 text-white shadow-sm sm:flex-row sm:items-end sm:p-8">
        <div className="min-w-0">
          <div className="mb-4 flex items-center gap-3">
            <Building2 className="size-5 text-[#cce8d8]" aria-hidden="true" />
            <StatusBadge status={company.status} />
          </div>
          <h2 className="wrap-break-word text-3xl leading-tight font-semibold tracking-[-0.045em] sm:text-[2.75rem]">
            {company.name}
          </h2>
          {role && (
            <p className="mt-2 flex items-center gap-2 text-sm text-[#d3e7da]">
              <ShieldCheck className="size-4" aria-hidden="true" />
              {text.roles[role]}
            </p>
          )}
        </div>
        <Button
          asChild
          variant="outline"
          className="border-white/30 bg-white/[0.1] text-white hover:bg-white/[0.2]"
        >
          <Link href={routes.accounts} prefetch={false}>
            <BookOpen aria-hidden="true" />
            {text.nav.accounts}
            <ArrowRight aria-hidden="true" />
          </Link>
        </Button>
      </section>
      <dl className="mt-5 grid gap-4 sm:grid-cols-3">
        {details.map(({ label, value, icon: Icon }) => (
          <div
            key={label}
            className="rounded-xl border border-border bg-card p-5 shadow-xs"
          >
            <div className="mb-4 grid size-9 place-items-center rounded-lg bg-accent text-accent-foreground">
              <Icon className="size-4" aria-hidden="true" />
            </div>
            <dt className="text-xs font-medium text-muted-foreground">
              {label}
            </dt>
            <dd className="mt-1 text-2xl font-semibold tracking-tight">
              {value}
            </dd>
          </div>
        ))}
      </dl>
    </>
  );
}

export function ApprovalStatus() {
  const { company, checkStatus, checking } = useWorkspace();
  if (!company || company.status === "trial" || company.status === "active")
    return null;
  const message = text.approval[company.status];
  const Icon =
    company.status === "pending_approval"
      ? Clock3
      : company.status === "rejected"
        ? CircleX
        : LockKeyhole;
  return (
    <div className="mx-auto w-full max-w-[700px] pt-2 sm:pt-7">
      <section className="rounded-2xl border border-border bg-card p-6 shadow-sm sm:p-10">
        <div
          className={cn(
            "mb-6 grid size-12 place-items-center rounded-xl",
            company.status === "pending_approval"
              ? "bg-warning text-warning-foreground"
              : "bg-danger text-destructive",
          )}
        >
          <Icon className="size-[22px]" aria-hidden="true" />
        </div>
        <PageHeading title={message.title} description={message.description} />
        <dl className="grid gap-4 rounded-xl border border-border bg-canvas p-4 sm:grid-cols-2 sm:p-5">
          <div>
            <dt className="text-xs text-muted-foreground">
              {text.companyName}
            </dt>
            <dd className="mt-1 wrap-break-word text-sm font-semibold">
              {company.name}
            </dd>
          </div>
          <div>
            <dt className="text-xs text-muted-foreground">{text.submitted}</dt>
            <dd className="mt-1 text-sm font-semibold">
              {formatDate(company.created_at)}
            </dd>
          </div>
        </dl>
        {company.rejection_reason && (
          <div className="mt-4 rounded-lg bg-danger p-4 text-destructive">
            <h2 className="text-sm font-semibold">{text.approval.reason}</h2>
            <p className="mt-1 text-sm wrap-break-word whitespace-pre-wrap">
              {company.rejection_reason}
            </p>
          </div>
        )}
        <div className="mt-6 flex flex-wrap gap-3">
          <Button variant="outline" onClick={checkStatus} disabled={checking}>
            <RefreshCw
              aria-hidden="true"
              className={checking ? "animate-spin" : undefined}
            />
            {text.approval.refresh}
          </Button>
          {company.status === "rejected" && (
            <Button asChild>
              <Link href={routes.register} prefetch={false}>
                {text.approval.registerAgain}
                <ArrowRight aria-hidden="true" />
              </Link>
            </Button>
          )}
        </div>
      </section>
    </div>
  );
}

const registrationSchema = z.object({
  name: z
    .string()
    .trim()
    .min(1, text.validation.companyName)
    .max(200, text.validation.companyName),
  tin: z.string().trim().max(50, text.validation.fieldLength),
  address: z.string().trim().max(500, text.validation.fieldLength),
  contact_phone: z.string().trim().max(50, text.validation.fieldLength),
  registration_notes: z.string().trim().max(2000, text.validation.fieldLength),
});
const registrationFields = [
  { name: "name", label: text.companyName, autocomplete: "organization" },
  { name: "tin", label: text.tin, autocomplete: "off" },
  { name: "address", label: text.address, autocomplete: "street-address" },
  { name: "contact_phone", label: text.contactPhone, autocomplete: "tel" },
  { name: "registration_notes", label: text.notes, autocomplete: "off" },
] as const;

export function RegisterCompany() {
  const { selectCompany, switching, checkStatus } = useWorkspace();
  const form = useForm<Registration>({
    resolver: zodResolver(registrationSchema),
    defaultValues: {
      name: "",
      tin: "",
      address: "",
      contact_phone: "",
      registration_notes: "",
    },
  });
  const mutation = useMutation({
    mutationFn: api.register,
    onSuccess: (company) => {
      selectCompany(company.id);
      checkStatus();
    },
  });
  return (
    <div className="max-w-2xl">
      <PageHeading
        title={text.nav.register}
        description={text.registerDescription}
      />
      <form
        className="space-y-5 rounded-xl border border-border bg-card p-6 sm:p-8"
        noValidate
        onSubmit={form.handleSubmit((value) => mutation.mutate(value))}
      >
        {registrationFields.map(({ name, label, autocomplete }) => {
          const error = form.formState.errors[name]?.message;
          const field = {
            id: name,
            autoComplete: autocomplete,
            "aria-invalid": Boolean(error),
            "aria-describedby": error ? `${name}-error` : undefined,
            ...form.register(name),
          };
          return (
            <div key={name} className="space-y-2">
              <Label htmlFor={name}>{label}</Label>
              {name === "registration_notes" ? (
                <textarea
                  className={cn(fieldClass, "min-h-24 py-3")}
                  {...field}
                />
              ) : (
                <Input
                  {...field}
                  type={name === "contact_phone" ? "tel" : "text"}
                />
              )}
              {error && (
                <p
                  className="text-xs text-destructive"
                  id={`${name}-error`}
                  role="alert"
                >
                  {error}
                </p>
              )}
            </div>
          );
        })}
        <Button
          type="submit"
          disabled={mutation.isPending || mutation.isSuccess || switching}
        >
          {text.submitRegistration}
          <ArrowRight aria-hidden="true" />
        </Button>
      </form>
    </div>
  );
}

export function CompanySettings() {
  const { company } = useWorkspace();
  if (!company) return null;
  const fields = [
    { label: text.companyName, value: company.name },
    { label: text.tin, value: company.tin },
    { label: text.address, value: company.address },
    { label: text.contactPhone, value: company.contact_phone },
    { label: text.currency, value: company.base_currency },
    {
      label: text.fiscalYear,
      value: formatMonth(company.fiscal_year_start_month),
    },
    {
      label: text.accountingMethod,
      value: text.methods[company.accounting_method],
    },
    { label: text.calendar, value: text.calendars[company.calendar_type] },
  ];
  return (
    <>
      <PageHeading
        title={text.nav.settings}
        description={text.directory.settingsDescription}
      />
      <dl className="grid gap-x-8 gap-y-6 rounded-xl border border-border bg-card p-6 sm:grid-cols-2 sm:p-8">
        {fields.map(({ label, value }) => (
          <div key={label}>
            <dt className="text-xs font-medium text-muted-foreground">
              {label}
            </dt>
            <dd className="mt-1 text-sm font-semibold wrap-break-word">
              {value || text.none}
            </dd>
          </div>
        ))}
      </dl>
    </>
  );
}
