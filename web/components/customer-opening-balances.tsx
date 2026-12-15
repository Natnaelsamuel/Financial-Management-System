"use client";

import Link from "next/link";
import { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { toast } from "sonner";
import { accountingLink, Totals } from "@/components/accounting-ui";
import { Loading } from "@/components/chrome";
import { ErrorNotice, Field, Panel, Table } from "@/components/feature-ui";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { ErrorState, useWorkspace } from "@/components/workspace";
import { PageHeading } from "@/components/workspace-pages";
import { api } from "@/lib/api";
import { formatDate } from "@/lib/dates";
import type { CustomerOpeningPreview } from "@/lib/partners";
import { routes, salesInvoicePath } from "@/lib/routes";

export function CustomerOpeningBalances() {
  const { company } = useWorkspace();
  return company ? (
    <CustomerOpeningBalancesBody companyId={company.id} />
  ) : null;
}

function CustomerOpeningBalancesBody({ companyId }: { companyId: string }) {
  const client = useQueryClient();
  const today = new Date().toISOString().slice(0, 10);
  const [openingDate, setOpeningDate] = useState(today);
  const [file, setFile] = useState<File | null>(null);
  const [preview, setPreview] = useState<CustomerOpeningPreview | null>(null);
  const [importedCount, setImportedCount] = useState<number | null>(null);
  const [formError, setFormError] = useState<Error | null>(null);

  const checkQuery = useQuery({
    queryKey: ["tenant", companyId, "customers", "opening-balances", "check"],
    queryFn: ({ signal }) => api.customerOpeningBalancesCheck(signal),
  });

  const previewMutation = useMutation({
    mutationFn: async () => {
      setFormError(null);
      if (!file) throw new Error("Choose a CSV file first.");
      return api.previewCustomerOpeningBalances(openingDate, file);
    },
    onSuccess: (res) => {
      setPreview(res);
      setImportedCount(null);
    },
    onError: (err) => setFormError(err),
  });

  const importMutation = useMutation({
    mutationFn: async () => {
      setFormError(null);
      if (!file) throw new Error("Choose a CSV file first.");
      return api.importCustomerOpeningBalances(openingDate, file);
    },
    onSuccess: async (res) => {
      setImportedCount(res.count);
      setPreview(null);
      await client.invalidateQueries({
        queryKey: [
          "tenant",
          companyId,
          "customers",
          "opening-balances",
          "check",
        ],
      });
      await client.invalidateQueries({
        queryKey: ["tenant", companyId, "sales-invoices"],
      });
      toast.success(`Imported ${res.count} opening invoice(s)`);
    },
    onError: (err) => setFormError(err),
  });

  return (
    <div className="space-y-6">
      <PageHeading
        title="Customer opening balances"
        description="Import unpaid opening customer invoices from CSV and reconcile them against the opening-balance accounts receivable entry."
        aside={
          <Button asChild variant="outline">
            <Link href={routes.salesInvoices}>View sales invoices</Link>
          </Button>
        }
      />

      <Panel>
        <h2 className="mb-3 text-base font-semibold">
          Ledger reconciliation check
        </h2>
        {checkQuery.isPending ? (
          <Loading />
        ) : checkQuery.isError ? (
          <ErrorState
            error={checkQuery.error}
            retry={() => void checkQuery.refetch()}
          />
        ) : (
          <div className="space-y-4">
            <div className="flex flex-wrap items-center gap-3">
              <span
                role="status"
                className={
                  checkQuery.data.matches
                    ? "inline-flex items-center rounded-full bg-emerald-100 px-2.5 py-0.5 text-xs font-medium text-emerald-800 dark:bg-emerald-950 dark:text-emerald-200"
                    : "inline-flex items-center rounded-full bg-amber-100 px-2.5 py-0.5 text-xs font-medium text-amber-800 dark:bg-amber-950 dark:text-amber-200"
                }
              >
                {checkQuery.data.matches ? "Matched" : "Difference found"}
              </span>
              {!checkQuery.data.has_posted_opening_entry && (
                <span className="text-sm text-muted-foreground">
                  No posted GL opening balance entry found yet.
                </span>
              )}
            </div>
            <Totals
              label="Opening balance check"
              values={[
                {
                  label: "Opening invoices total",
                  amount: checkQuery.data.opening_invoices_total,
                },
                {
                  label: "GL opening balance AR",
                  amount: checkQuery.data.opening_balance_ar,
                },
                { label: "Difference", amount: checkQuery.data.difference },
              ]}
            />
            {checkQuery.data.warnings.length > 0 && (
              <ul className="list-disc pl-5 text-sm text-amber-700 dark:text-amber-300">
                {checkQuery.data.warnings.map((w, i) => (
                  <li key={i}>{w}</li>
                ))}
              </ul>
            )}
          </div>
        )}
      </Panel>

      <Panel>
        <h2 className="mb-3 text-base font-semibold">
          Import customer opening invoices (CSV)
        </h2>
        <ErrorNotice error={formError} />
        <div className="space-y-4">
          <p className="text-sm text-muted-foreground">
            Required columns:{" "}
            <code>
              customer_code,external_number,invoice_date,due_date,amount
            </code>
            . Invoice dates must be on or before the opening date.
          </p>
          <div className="grid gap-4 sm:grid-cols-2">
            <Field id="cob-date" label="Opening date">
              <Input
                id="cob-date"
                type="date"
                value={openingDate}
                onChange={(e) => setOpeningDate(e.target.value)}
              />
            </Field>
            <Field id="cob-file" label="CSV file">
              <Input
                id="cob-file"
                type="file"
                accept=".csv,text/csv"
                onChange={(e) => {
                  setFile(e.target.files?.[0] ?? null);
                  setPreview(null);
                }}
              />
            </Field>
          </div>
          <div className="flex flex-wrap gap-3">
            <Button
              type="button"
              variant="outline"
              disabled={previewMutation.isPending || importMutation.isPending}
              onClick={() => previewMutation.mutate()}
            >
              Preview import
            </Button>
            <Button
              type="button"
              disabled={
                importMutation.isPending ||
                previewMutation.isPending ||
                (preview !== null && !preview.can_import)
              }
              onClick={() => importMutation.mutate()}
            >
              Confirm import
            </Button>
          </div>
          {importedCount !== null && (
            <p className="text-sm font-medium">
              Successfully imported {importedCount} opening invoice(s).{" "}
              <Link href={salesInvoicePath("")} className={accountingLink}>
                Review invoices
              </Link>
            </p>
          )}
        </div>
      </Panel>

      {preview && (
        <Panel>
          <h2 className="mb-3 text-base font-semibold">
            Dry-run preview (Total: {preview.total})
          </h2>
          <div className="mb-3 flex items-center gap-3 text-sm">
            <span
              className={
                preview.can_import
                  ? "inline-flex items-center rounded-full bg-emerald-100 px-2.5 py-0.5 text-xs font-medium text-emerald-800"
                  : "inline-flex items-center rounded-full bg-rose-100 px-2.5 py-0.5 text-xs font-medium text-rose-800"
              }
            >
              {preview.can_import ? "Ready to import" : "Fix row errors"}
            </span>
            <span>Opening date: {formatDate(preview.opening_date)}</span>
          </div>
          <Table
            columns={[
              "Line",
              "Customer",
              "External no.",
              "Invoice date",
              "Due date",
              { label: "Amount", align: "right" },
              "Errors",
            ]}
          >
            {preview.rows.map((r) => (
              <tr key={r.line}>
                <td>{r.line}</td>
                <td>{r.customer_code}</td>
                <td>{r.external_number}</td>
                <td>{r.invoice_date}</td>
                <td>{r.due_date}</td>
                <td className="text-right tabular-nums">{r.amount}</td>
                <td className="text-destructive">
                  {r.errors.length ? r.errors.join("; ") : "—"}
                </td>
              </tr>
            ))}
          </Table>
        </Panel>
      )}
    </div>
  );
}
