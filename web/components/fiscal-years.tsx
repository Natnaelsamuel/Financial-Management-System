"use client";

import { useId, useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { zodResolver } from "@hookform/resolvers/zod";
import { useFieldArray, useForm, useWatch } from "react-hook-form";
import { ChevronDown, Plus, Trash2 } from "lucide-react";
import { z } from "zod";
import {
  AccountingBadge,
  accountingLink,
  fiscalYearKey,
} from "@/components/accounting-ui";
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
import {
  FiscalStatusDialog,
  type FiscalStatusTarget,
} from "@/components/fiscal-status-dialog";
import { Input } from "@/components/ui/input";
import { ErrorState, useWorkspace } from "@/components/workspace";
import { PageHeading } from "@/components/workspace-pages";
import type { FiscalPeriod, FiscalYearDetail } from "@/lib/accounting";
import { api } from "@/lib/api";
import { formatDate } from "@/lib/dates";
import { cn } from "@/lib/utils";

const emptyPeriod = { name: "", start_date: "", end_date: "" };
const periodSchema = z.object({
  name: z
    .string()
    .trim()
    .min(1, "Enter a name.")
    .refine((value) => [...value].length <= 200, "Use up to 200 characters."),
  start_date: z.iso.date("Enter a start date."),
  end_date: z.iso.date("Enter an end date."),
});
const fiscalSchema = periodSchema
  .extend({
    mode: z.enum(["monthly", "custom"]),
    periods: z.array(
      z.object({
        name: z.string(),
        start_date: z.string(),
        end_date: z.string(),
      }),
    ),
  })
  .superRefine((values, ctx) => {
    if (values.end_date < values.start_date) {
      ctx.addIssue({
        code: "custom",
        path: ["end_date"],
        message: "End date must be on or after the start date.",
      });
    }
    if (values.mode === "monthly" && !values.start_date.endsWith("-01")) {
      ctx.addIssue({
        code: "custom",
        path: ["start_date"],
        message: "A monthly fiscal year must start on the first of a month.",
      });
    }
    if (values.mode === "custom") {
      for (const [index, period] of values.periods.entries()) {
        const result = periodSchema.safeParse(period);
        if (!result.success) {
          for (const issue of result.error.issues) {
            ctx.addIssue({
              code: "custom",
              path: ["periods", index, ...issue.path],
              message: issue.message,
            });
          }
        }
      }
    }
  });

function FiscalYearForm({
  close,
  created,
}: {
  close: () => void;
  created: (year: FiscalYearDetail) => void;
}) {
  const prefix = useId();
  const form = useForm<z.infer<typeof fiscalSchema>>({
    resolver: zodResolver(fiscalSchema),
    defaultValues: { ...emptyPeriod, mode: "monthly", periods: [emptyPeriod] },
  });
  const periods = useFieldArray({ control: form.control, name: "periods" });
  const custom = useWatch({ control: form.control, name: "mode" }) === "custom";
  const mutation = useMutation({
    mutationFn: api.createFiscalYear,
    onSuccess: created,
    meta: { inlineError: true },
  });
  const fields = [
    ["name", "Fiscal year name", "text"],
    ["start_date", "Start date", "date"],
    ["end_date", "End date", "date"],
  ] as const;
  const errors = form.formState.errors;

  return (
    <Modal title="New fiscal year" close={close} busy={mutation.isPending} wide>
      <form
        noValidate
        className="space-y-5"
        onSubmit={form.handleSubmit(({ periods, ...year }) =>
          mutation.mutate({
            ...year,
            periods:
              year.mode === "custom"
                ? periods.map((period) => ({
                    ...period,
                    name: period.name.trim(),
                  }))
                : undefined,
          }),
        )}
      >
        <fieldset disabled={mutation.isPending} className="space-y-4">
          <div className="grid gap-4 sm:grid-cols-2">
            {fields.map(([name, label, type]) => (
              <Field
                key={name}
                id={`${prefix}-${name}`}
                label={label}
                error={errors[name]?.message}
              >
                <Input
                  id={`${prefix}-${name}`}
                  type={type}
                  aria-invalid={!!errors[name]}
                  aria-describedby={
                    errors[name] ? `${prefix}-${name}-error` : undefined
                  }
                  {...form.register(name)}
                />
              </Field>
            ))}
            <Field id={`${prefix}-mode`} label="Period schedule">
              <Select id={`${prefix}-mode`} {...form.register("mode")}>
                <option value="monthly">Gregorian months</option>
                <option value="custom">Custom periods</option>
              </Select>
            </Field>
          </div>
          {custom && (
            <div className="space-y-3 border-t border-border pt-4">
              <p className="text-sm text-muted-foreground">
                Enter periods in date order and cover the full fiscal year
                without gaps.
              </p>
              {periods.fields.map((period, index) => (
                <div
                  key={period.id}
                  className="grid items-start gap-3 rounded-lg bg-canvas p-3 sm:grid-cols-[minmax(0,1fr)_minmax(0,1fr)_minmax(0,1fr)_auto]"
                >
                  {(
                    [
                      ["name", "Period name", "text"],
                      ["start_date", "Period start date", "date"],
                      ["end_date", "Period end date", "date"],
                    ] as const
                  ).map(([name, label, type]) => {
                    const id = `${prefix}-period-${index}-${name}`;
                    const error = errors.periods?.[index]?.[name]?.message;
                    return (
                      <Field
                        key={name}
                        id={id}
                        label={`${label} ${index + 1}`}
                        error={error}
                      >
                        <Input
                          id={id}
                          type={type}
                          aria-invalid={!!error}
                          aria-describedby={error ? `${id}-error` : undefined}
                          {...form.register(`periods.${index}.${name}`)}
                        />
                      </Field>
                    );
                  })}
                  <Button
                    variant="ghost"
                    size="icon"
                    className="sm:mt-6"
                    aria-label={`Remove period ${index + 1}`}
                    disabled={periods.fields.length === 1}
                    onClick={() => periods.remove(index)}
                  >
                    <Trash2 aria-hidden="true" />
                  </Button>
                </div>
              ))}
              <Button
                variant="outline"
                size="sm"
                onClick={() => periods.append(emptyPeriod)}
              >
                <Plus aria-hidden="true" />
                Add period
              </Button>
            </div>
          )}
        </fieldset>
        <ErrorNotice error={mutation.error} />
        <div className="flex justify-end gap-2">
          <Button
            variant="outline"
            onClick={close}
            disabled={mutation.isPending}
          >
            Cancel
          </Button>
          <Button type="submit" disabled={mutation.isPending}>
            Create fiscal year
          </Button>
        </div>
      </form>
    </Modal>
  );
}

function FiscalPeriods({
  companyId,
  id,
  canManage,
  transition,
}: {
  companyId: string;
  id: string;
  canManage: boolean;
  transition: (period: FiscalPeriod) => void;
}) {
  const query = useQuery({
    queryKey: fiscalYearKey(companyId, id),
    queryFn: ({ signal }) => api.fiscalYear(id, signal),
  });
  if (query.isPending) return <Loading />;
  if (query.isError)
    return (
      <ErrorState error={query.error} retry={() => void query.refetch()} />
    );
  return (
    <section className="overflow-hidden rounded-xl border border-border bg-card shadow-xs">
      <h2 className="px-4 py-4 text-lg font-semibold">
        Periods in {query.data.name}
      </h2>
      {canManage && query.data.status === "closed" && (
        <p className="px-4 pb-3 text-sm text-muted-foreground">
          Reopen the fiscal year before reopening a period.
        </p>
      )}
      <Table
        columns={[
          "Period",
          "Start date",
          "End date",
          "Status",
          ...(canManage ? ["Actions"] : []),
        ]}
      >
        {query.data.periods.map((period) => (
          <tr key={period.id}>
            <td className="font-medium">
              <span className="mr-2 text-xs text-muted-foreground">
                {period.number}.
              </span>
              {period.name}
            </td>
            <td className="whitespace-nowrap">
              {formatDate(period.start_date)}
            </td>
            <td className="whitespace-nowrap">{formatDate(period.end_date)}</td>
            <td>
              <AccountingBadge status={period.status} />
            </td>
            {canManage && (
              <td>
                <Button
                  variant="outline"
                  size="sm"
                  disabled={query.data.status === "closed"}
                  onClick={() => transition(period)}
                >
                  {period.status === "open" ? "Close period" : "Reopen period"}
                </Button>
              </td>
            )}
          </tr>
        ))}
      </Table>
    </section>
  );
}

export function FiscalYears() {
  const { company, role } = useWorkspace();
  return company ? (
    <FiscalYearsContent
      key={company.id}
      companyId={company.id}
      canManage={role === "admin"}
    />
  ) : null;
}

function FiscalYearsContent({
  companyId,
  canManage,
}: {
  companyId: string;
  canManage: boolean;
}) {
  const client = useQueryClient();
  const [page, setPage] = useState(1);
  const [selected, setSelected] = useState<string | null>(null);
  const [creating, setCreating] = useState(false);
  const [target, setTarget] = useState<FiscalStatusTarget | null>(null);
  const listKey = ["tenant", companyId, "fiscal-years", "list"] as const;
  const query = useQuery({
    queryKey: [...listKey, page],
    queryFn: ({ signal }) => api.fiscalYears(page, signal),
  });

  return (
    <>
      <PageHeading
        title="Fiscal years"
        aside={
          canManage && (
            <Button onClick={() => setCreating(true)}>
              <Plus aria-hidden="true" />
              New fiscal year
            </Button>
          )
        }
      />
      <div className="space-y-5">
        {query.isPending ? (
          <Loading />
        ) : query.isError ? (
          <ErrorState error={query.error} retry={() => void query.refetch()} />
        ) : (
          <div className="overflow-hidden rounded-xl border border-border bg-card shadow-xs">
            {query.data.items.length ? (
              <Table
                columns={[
                  "Fiscal year",
                  "Start date",
                  "End date",
                  "Status",
                  ...(canManage ? ["Actions"] : []),
                ]}
              >
                {query.data.items.map((year) => (
                  <tr
                    key={year.id}
                    className={cn(selected === year.id && "bg-accent/45")}
                  >
                    <td>
                      <button
                        type="button"
                        aria-expanded={selected === year.id}
                        className={cn(
                          "inline-flex items-center gap-1.5 text-left",
                          accountingLink,
                        )}
                        onClick={() =>
                          setSelected(selected === year.id ? null : year.id)
                        }
                      >
                        {year.name}
                        <ChevronDown
                          className={cn(
                            "size-4",
                            selected === year.id && "rotate-180",
                          )}
                          aria-hidden="true"
                        />
                      </button>
                    </td>
                    <td className="whitespace-nowrap">
                      {formatDate(year.start_date)}
                    </td>
                    <td className="whitespace-nowrap">
                      {formatDate(year.end_date)}
                    </td>
                    <td>
                      <AccountingBadge status={year.status} />
                    </td>
                    {canManage && (
                      <td>
                        <Button
                          variant="outline"
                          size="sm"
                          onClick={() =>
                            setTarget({
                              kind: "year",
                              item: year,
                              yearId: year.id,
                            })
                          }
                        >
                          {year.status === "open"
                            ? "Close year"
                            : "Reopen year"}
                        </Button>
                      </td>
                    )}
                  </tr>
                ))}
              </Table>
            ) : (
              <p className="p-8 text-center text-sm text-muted-foreground">
                No fiscal years on this page.
              </p>
            )}
            <Pagination
              page={page}
              size={query.data.page_size}
              length={query.data.items.length}
              change={(next) => {
                setSelected(null);
                setPage(next);
              }}
            />
          </div>
        )}
        {selected && (
          <FiscalPeriods
            companyId={companyId}
            id={selected}
            canManage={canManage}
            transition={(period) =>
              setTarget({ kind: "period", item: period, yearId: selected })
            }
          />
        )}
      </div>
      {creating && (
        <FiscalYearForm
          close={() => setCreating(false)}
          created={(year) => {
            client.setQueryData(fiscalYearKey(companyId, year.id), year);
            setSelected(year.id);
            setCreating(false);
            void client.invalidateQueries({ queryKey: listKey });
            void client.invalidateQueries({
              queryKey: ["tenant", companyId, "audit"],
            });
          }}
        />
      )}
      {target && (
        <FiscalStatusDialog
          companyId={companyId}
          target={target}
          close={() => setTarget(null)}
        />
      )}
    </>
  );
}
