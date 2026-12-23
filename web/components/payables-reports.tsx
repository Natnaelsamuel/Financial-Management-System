"use client";

import Link from "next/link";
import { useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { Download } from "lucide-react";
import { accountingLink, Totals } from "@/components/accounting-ui";
import { Loading } from "@/components/chrome";
import { Field, Panel, Select, Table } from "@/components/feature-ui";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { ErrorState, useWorkspace } from "@/components/workspace";
import { PageHeading } from "@/components/workspace-pages";
import { api } from "@/lib/api";
import { routes, vendorPath } from "@/lib/routes";
import { downloadFile } from "@/lib/utils";

function csvCell(value: string) {
  const safe = /^[=+\-@\t\r]/.test(value) ? `'${value}` : value;
  return `"${safe.replaceAll('"', '""')}"`;
}

export function PayablesAgingReport() {
  const { company } = useWorkspace();
  return company ? <PayablesAgingBody companyId={company.id} /> : null;
}

function PayablesAgingBody({ companyId }: { companyId: string }) {
  const today = new Date().toISOString().slice(0, 10);
  const [params, setParams] = useState<{
    as_of: string;
    vendor_id: string;
    basis: "due_date" | "bill_date";
  }>({ as_of: today, vendor_id: "", basis: "due_date" });

  const vendorsQuery = useQuery({
    queryKey: ["tenant", companyId, "vendors", "picker"],
    queryFn: ({ signal }) => api.allVendors(signal),
  });
  const query = useQuery({
    queryKey: ["tenant", companyId, "reports", "payables-aging", params],
    queryFn: ({ signal }) => api.payablesAging(params, signal),
  });

  const exportCSV = () => {
    if (!query.data) return;
    const header = [
      "Vendor code",
      "Vendor name",
      "Not yet due",
      "1-30 days",
      "31-60 days",
      "61-90 days",
      ">90 days",
      "Balance due",
      "Unapplied credits",
      "Net balance",
    ];
    const rows = query.data.items.map((r) => [
      r.vendor_code,
      r.vendor_name,
      r.not_yet_due,
      r.days_1_to_30,
      r.days_31_to_60,
      r.days_61_to_90,
      r.days_over_90,
      r.balance_due,
      r.unapplied_credits,
      r.net_balance,
    ]);
    rows.push([
      "TOTAL",
      "",
      query.data.totals.not_yet_due,
      query.data.totals.days_1_to_30,
      query.data.totals.days_31_to_60,
      query.data.totals.days_61_to_90,
      query.data.totals.days_over_90,
      query.data.totals.balance_due,
      query.data.totals.unapplied_credits,
      query.data.totals.net_balance,
    ]);
    const csv = [header, ...rows]
      .map((line) => line.map(csvCell).join(","))
      .join("\r\n");
    downloadFile(
      new Blob([csv], { type: "text/csv;charset=utf-8" }),
      `payables-aging-${query.data.as_of}.csv`,
    );
  };

  return (
    <div className="space-y-6">
      <PageHeading
        title="Payables aging"
        description="Aged vendor payables by due date or bill date with unapplied credits shown separately."
        aside={
          <div className="flex flex-wrap gap-2">
            <Button
              type="button"
              variant="outline"
              disabled={!query.data}
              onClick={exportCSV}
            >
              <Download aria-hidden="true" />
              Export CSV
            </Button>
            <Button asChild variant="outline">
              <Link href={routes.payablesReconciliation}>Reconciliation</Link>
            </Button>
          </div>
        }
      />

      <Panel>
        <form
          className="flex flex-wrap items-end gap-3"
          onSubmit={(e) => {
            e.preventDefault();
            const fd = new FormData(e.currentTarget);
            setParams({
              as_of: String(fd.get("as_of") ?? today),
              vendor_id: String(fd.get("vendor_id") ?? ""),
              basis:
                String(fd.get("basis") ?? "due_date") === "bill_date"
                  ? "bill_date"
                  : "due_date",
            });
          }}
        >
          <div className="w-44">
            <Field id="p-aging-asof" label="As of">
              <Input
                id="p-aging-asof"
                name="as_of"
                type="date"
                defaultValue={params.as_of}
              />
            </Field>
          </div>
          <div className="w-44">
            <Field id="p-aging-basis" label="Basis">
              <Select
                id="p-aging-basis"
                name="basis"
                defaultValue={params.basis}
              >
                <option value="due_date">Due date</option>
                <option value="bill_date">Bill date</option>
              </Select>
            </Field>
          </div>
          <div className="w-56">
            <Field id="p-aging-vend" label="Vendor">
              <Select
                id="p-aging-vend"
                name="vendor_id"
                defaultValue={params.vendor_id}
              >
                <option value="">All vendors</option>
                {(vendorsQuery.data ?? []).map((v) => (
                  <option key={v.id} value={v.id}>
                    {v.code} · {v.name}
                  </option>
                ))}
              </Select>
            </Field>
          </div>
          <Button type="submit" variant="outline">
            Apply
          </Button>
        </form>
      </Panel>

      {query.isPending ? (
        <Loading />
      ) : query.isError ? (
        <ErrorState error={query.error} retry={() => void query.refetch()} />
      ) : (
        <div className="space-y-4">
          <Totals
            label="Aging totals"
            values={[
              { label: "Balance due", amount: query.data.totals.balance_due },
              {
                label: "Unapplied credits",
                amount: query.data.totals.unapplied_credits,
              },
              { label: "Net balance", amount: query.data.totals.net_balance },
            ]}
          />
          <div className="overflow-hidden rounded-xl border border-border bg-card shadow-xs">
            {query.data.items.length === 0 ? (
              <p className="p-8 text-center text-sm text-muted-foreground">
                No open payables as of {query.data.as_of}.
              </p>
            ) : (
              <Table
                columns={[
                  "Vendor",
                  { label: "Not due", align: "right" },
                  { label: "1–30", align: "right" },
                  { label: "31–60", align: "right" },
                  { label: "61–90", align: "right" },
                  { label: ">90", align: "right" },
                  { label: "Balance due", align: "right" },
                  { label: "Unapplied", align: "right" },
                  { label: "Net balance", align: "right" },
                  "Open bills",
                ]}
              >
                {query.data.items.map((r) => (
                  <tr key={r.vendor_id} className="hover:bg-muted/40">
                    <td>
                      <Link
                        href={vendorPath(r.vendor_id)}
                        className={accountingLink}
                      >
                        {r.vendor_code} · {r.vendor_name}
                      </Link>
                    </td>
                    <td className="text-right tabular-nums">{r.not_yet_due}</td>
                    <td className="text-right tabular-nums">
                      {r.days_1_to_30}
                    </td>
                    <td className="text-right tabular-nums">
                      {r.days_31_to_60}
                    </td>
                    <td className="text-right tabular-nums">
                      {r.days_61_to_90}
                    </td>
                    <td className="text-right tabular-nums">
                      {r.days_over_90}
                    </td>
                    <td className="text-right tabular-nums font-medium">
                      {r.balance_due}
                    </td>
                    <td className="text-right tabular-nums">
                      {r.unapplied_credits}
                    </td>
                    <td className="text-right tabular-nums font-medium">
                      {r.net_balance}
                    </td>
                    <td>
                      <Link
                        href={`${routes.purchaseBills}?vendor_id=${encodeURIComponent(r.vendor_id)}&status=posted`}
                        className={`${accountingLink} text-xs`}
                      >
                        View bills
                      </Link>
                    </td>
                  </tr>
                ))}
              </Table>
            )}
          </div>
        </div>
      )}
    </div>
  );
}

export function PayablesReconciliationReport() {
  const { company } = useWorkspace();
  return company ? <PayablesReconciliationBody companyId={company.id} /> : null;
}

function PayablesReconciliationBody({ companyId }: { companyId: string }) {
  const today = new Date().toISOString().slice(0, 10);
  const [asOf, setAsOf] = useState(today);

  const query = useQuery({
    queryKey: ["tenant", companyId, "reports", "payables-reconciliation", asOf],
    queryFn: ({ signal }) => api.payablesReconciliation(asOf, signal),
  });

  return (
    <div className="space-y-6">
      <PageHeading
        title="Payables reconciliation"
        description="Compare the accounts payable general ledger balance against the vendor sub-ledger."
        aside={
          <Button asChild variant="outline">
            <Link href={routes.payablesAging}>Payables aging</Link>
          </Button>
        }
      />

      <Panel>
        <form
          className="flex flex-wrap items-end gap-3"
          onSubmit={(e) => {
            e.preventDefault();
            const fd = new FormData(e.currentTarget);
            setAsOf(String(fd.get("as_of") ?? today));
          }}
        >
          <div className="w-44">
            <Field id="prec-asof" label="As of">
              <Input
                id="prec-asof"
                name="as_of"
                type="date"
                defaultValue={asOf}
              />
            </Field>
          </div>
          <Button type="submit" variant="outline">
            Apply
          </Button>
        </form>
      </Panel>

      {query.isPending ? (
        <Loading />
      ) : query.isError ? (
        <ErrorState error={query.error} retry={() => void query.refetch()} />
      ) : (
        <div className="space-y-4">
          <div className="flex items-center gap-3">
            <span
              role="status"
              className={
                query.data.reconciled
                  ? "inline-flex items-center rounded-full bg-emerald-100 px-2.5 py-0.5 text-xs font-medium text-emerald-800 dark:bg-emerald-950 dark:text-emerald-200"
                  : "inline-flex items-center rounded-full bg-amber-100 px-2.5 py-0.5 text-xs font-medium text-amber-800 dark:bg-amber-950 dark:text-amber-200"
              }
            >
              {query.data.reconciled ? "Reconciled" : "Difference found"}
            </span>
            {!query.data.has_ap_mapping && (
              <span className="text-sm text-muted-foreground">
                Accounts payable mapping is not configured yet.
              </span>
            )}
          </div>
          <Totals
            label="Reconciliation summary"
            values={[
              {
                label: "Ledger AP balance",
                amount: query.data.ledger_ap_balance,
              },
              {
                label: "Vendor balances total",
                amount: query.data.vendor_balances_total,
              },
              { label: "Difference", amount: query.data.difference },
              {
                label: "Unattributed ledger AP",
                amount: query.data.unattributed_ledger_ap,
              },
            ]}
          />
          <div className="overflow-hidden rounded-xl border border-border bg-card shadow-xs">
            {query.data.items.length === 0 ? (
              <p className="p-8 text-center text-sm text-muted-foreground">
                No vendor payables activity as of {query.data.as_of}.
              </p>
            ) : (
              <Table
                columns={[
                  "Vendor",
                  { label: "Sub-ledger balance", align: "right" },
                  { label: "Ledger partner balance", align: "right" },
                  { label: "Difference", align: "right" },
                ]}
              >
                {query.data.items.map((r) => (
                  <tr key={r.vendor_id} className="hover:bg-muted/40">
                    <td>
                      <Link
                        href={vendorPath(r.vendor_id)}
                        className={accountingLink}
                      >
                        {r.vendor_code} · {r.vendor_name}
                      </Link>
                    </td>
                    <td className="text-right tabular-nums">
                      {r.vendor_balance}
                    </td>
                    <td className="text-right tabular-nums">
                      {r.ledger_balance}
                    </td>
                    <td className="text-right tabular-nums font-medium">
                      {r.difference}
                    </td>
                  </tr>
                ))}
              </Table>
            )}
          </div>
        </div>
      )}
    </div>
  );
}
