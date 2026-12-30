"use client";

import {
  matchQuery,
  useQuery,
  type QueryClient,
  type QueryKey,
} from "@tanstack/react-query";
import type { JournalEntry } from "@/lib/accounting";
import { api, type Account } from "@/lib/api";
import { cn } from "@/lib/utils";

const statuses = {
  open: "Open",
  closed: "Closed",
  draft: "Draft",
  posted: "Posted",
  reversed: "Reversed",
  reversal: "Reversal",
  void: "Void",
  unpaid: "Unpaid",
  paid: "Paid",
  overdue: "Overdue",
  partially_paid: "Partially paid",
} as const;

export function AccountingBadge({ status }: { status: keyof typeof statuses }) {
  return (
    <span
      className={cn(
        "inline-flex rounded-full px-2.5 py-1 text-xs leading-none font-semibold",
        status === "open" ||
          status === "posted" ||
          status === "paid" ||
          status === "partially_paid"
          ? "bg-accent text-accent-foreground"
          : status === "reversed" ||
              status === "reversal" ||
              status === "overdue" ||
              status === "void"
            ? "bg-warning text-warning-foreground"
            : "bg-muted text-muted-foreground",
      )}
    >
      {statuses[status]}
    </span>
  );
}

export function JournalBadges({ entry }: { entry: JournalEntry }) {
  return (
    <div className="flex flex-wrap gap-1.5">
      <AccountingBadge
        status={entry.reversed_by_entry_id ? "reversed" : entry.status}
      />
      {entry.source_type === "reversal" && (
        <AccountingBadge status="reversal" />
      )}
    </div>
  );
}

export function Totals({
  label,
  values,
  live,
}: {
  label: string;
  values: { label: string; amount: string }[];
  live?: boolean;
}) {
  return (
    <div
      role="group"
      aria-label={label}
      aria-live={live ? "polite" : undefined}
    >
      <dl className="grid grid-cols-2 gap-3 md:flex md:flex-wrap">
        {values.map(({ label, amount }) => (
          <div
            key={label}
            className="min-w-0 flex-1 rounded-lg border border-border bg-canvas px-4 py-3"
          >
            <dt className="text-xs font-medium text-muted-foreground">
              {label}
            </dt>
            <dd className="mt-1 wrap-break-word text-lg font-semibold tabular-nums">
              {amount}
            </dd>
          </div>
        ))}
      </dl>
    </div>
  );
}

export function useChartAccounts(companyId: string) {
  return useQuery({
    queryKey: ["tenant", companyId, "accounts", "all"],
    queryFn: ({ signal }) => api.allAccounts(signal),
  });
}

export function accountLabel(account: Pick<Account, "code" | "name">) {
  return `${account.code} · ${account.name}`;
}

export function journalEntryKey(companyId: string, entryId: string) {
  return ["tenant", companyId, "journal-entries", "detail", entryId] as const;
}

export function fiscalYearKey(companyId: string, id: string) {
  return ["tenant", companyId, "fiscal-years", "detail", id] as const;
}

export function customerKey(companyId: string, customerId: string) {
  return ["tenant", companyId, "customers", "detail", customerId] as const;
}

export function vendorKey(companyId: string, vendorId: string) {
  return ["tenant", companyId, "vendors", "detail", vendorId] as const;
}

export function purchaseBillKey(companyId: string, billId: string) {
  return ["tenant", companyId, "purchase-bills", "detail", billId] as const;
}

export function vendorPaymentKey(companyId: string, paymentId: string) {
  return ["tenant", companyId, "vendor-payments", "detail", paymentId] as const;
}

export function debitNoteKey(companyId: string, noteId: string) {
  return ["tenant", companyId, "debit-notes", "detail", noteId] as const;
}

export function refundKey(companyId: string, refundId: string) {
  return ["tenant", companyId, "refunds", "detail", refundId] as const;
}

export function bankTransactionKey(companyId: string, id: string) {
  return ["tenant", companyId, "bank-transactions", "detail", id] as const;
}

export function salesInvoiceKey(companyId: string, invoiceId: string) {
  return ["tenant", companyId, "sales-invoices", "detail", invoiceId] as const;
}

export async function refreshJournal(
  client: QueryClient,
  companyId: string,
  deletedDetail?: QueryKey,
) {
  const deleted = deletedDetail && { queryKey: deletedDetail, exact: true };
  if (deleted) {
    await client.cancelQueries(deleted);
    // The deleted detail can still be mounted while the list opens.
    await client.invalidateQueries({ ...deleted, refetchType: "none" });
  }
  return Promise.all(
    [
      "journal-entries",
      "journal-batches",
      "audit",
      "reports",
      "opening-balances",
      "customers",
      "sales-invoices",
      "vendors",
      "purchase-bills",
      "vendor-payments",
      "debit-notes",
      "refunds",
      "bank-accounts",
      "bank-transactions",
      "tax-rates",
      "account-mappings",
    ].map((resource) =>
      client.invalidateQueries({
        queryKey: ["tenant", companyId, resource],
        predicate: deleted ? (query) => !matchQuery(deleted, query) : undefined,
      }),
    ),
  );
}

export const accountingLink =
  "font-semibold text-primary hover:underline focus-visible:underline";
