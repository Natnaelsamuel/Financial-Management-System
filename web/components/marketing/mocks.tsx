import { ArrowRight, CheckCircle2, Clock } from "lucide-react";
import { cn } from "@/lib/utils";

function MockFrame({
  title,
  children,
}: {
  title: string;
  children: React.ReactNode;
}) {
  return (
    <div className="overflow-hidden rounded-[var(--mk-radius-card)] border border-[var(--mk-border)] bg-[var(--mk-card)] shadow-[var(--mk-shadow-lg)]">
      <div className="flex items-center justify-between gap-3 border-b border-[var(--mk-border)] bg-[var(--mk-bg)] px-4 py-3">
        <div className="flex items-center gap-1.5" aria-hidden="true">
          <span className="size-2.5 rounded-full bg-[#cbd5e1]" />
          <span className="size-2.5 rounded-full bg-[#cbd5e1]" />
          <span className="size-2.5 rounded-full bg-[#cbd5e1]" />
        </div>
        <span className="mk-mono text-xs font-medium text-[var(--mk-text-muted)]">
          {title}
        </span>
        <span className="rounded-full border border-[var(--mk-border)] bg-white px-2.5 py-0.5 text-[10px] font-semibold tracking-wider text-[var(--mk-text-muted)] uppercase">
          Sample data
        </span>
      </div>
      <div className="overflow-x-auto">{children}</div>
    </div>
  );
}

const journalRows = [
  {
    number: "JE-000042",
    date: "Jan 18, 2027",
    description: "Office supplies reversal",
    debit: "14,200.00",
    credit: "14,200.00",
    status: "Posted",
  },
  {
    number: "JE-000041",
    date: "Jan 15, 2027",
    description: "Monthly rent allocation",
    debit: "45,000.00",
    credit: "45,000.00",
    status: "Reversed",
  },
  {
    number: "JE-000040",
    date: "Jan 12, 2027",
    description: "Sales invoice INV-000018",
    debit: "115,000.00",
    credit: "115,000.00",
    status: "Posted",
  },
  {
    number: "Draft",
    date: "Jan 20, 2027",
    description: "Utility accrual (pending review)",
    debit: "6,400.00",
    credit: "6,400.00",
    status: "Draft",
  },
];

export function MockJournalList() {
  return (
    <MockFrame title="Journal entries">
      <table className="w-full min-w-[560px] text-left text-sm">
        <thead className="border-b border-[var(--mk-border)] bg-[#fafbfc] text-[11px] font-semibold tracking-wider text-[var(--mk-text-muted)] uppercase">
          <tr>
            <th className="px-4 py-3">Entry</th>
            <th className="px-4 py-3">Date</th>
            <th className="px-4 py-3">Description</th>
            <th className="px-4 py-3 text-right">Debit</th>
            <th className="px-4 py-3 text-right">Credit</th>
            <th className="px-4 py-3">Status</th>
          </tr>
        </thead>
        <tbody className="divide-y divide-[var(--mk-border)]">
          {journalRows.map((row) => (
            <tr key={`${row.number}-${row.date}`}>
              <td className="mk-mono px-4 py-3 font-semibold text-[var(--mk-emerald)]">
                {row.number}
              </td>
              <td className="px-4 py-3 whitespace-nowrap text-[var(--mk-text-muted)]">
                {row.date}
              </td>
              <td className="px-4 py-3 text-[var(--mk-text)]">
                {row.description}
              </td>
              <td className="mk-mono px-4 py-3 text-right text-[var(--mk-text)]">
                {row.debit}
              </td>
              <td className="mk-mono px-4 py-3 text-right text-[var(--mk-text)]">
                {row.credit}
              </td>
              <td className="px-4 py-3">
                <span
                  className={cn(
                    "inline-flex items-center rounded-full px-2.5 py-0.5 text-xs font-semibold",
                    row.status === "Posted" &&
                      "bg-[var(--mk-emerald)]/10 text-[var(--mk-emerald)]",
                    row.status === "Reversed" &&
                      "bg-[var(--mk-warning-soft)] text-[var(--mk-warning-ink)]",
                    row.status === "Draft" &&
                      "bg-slate-100 text-[var(--mk-text-muted)]",
                  )}
                >
                  {row.status}
                </span>
              </td>
            </tr>
          ))}
        </tbody>
      </table>
    </MockFrame>
  );
}

const agingRows = [
  {
    customer: "C-000001 · Abebe Trading",
    notDue: "42,000.00",
    d1: "18,500.00",
    d31: "0.00",
    unapplied: "5,000.00",
    net: "55,500.00",
  },
  {
    customer: "C-000002 · Selam Retail PLC",
    notDue: "28,750.00",
    d1: "0.00",
    d31: "12,000.00",
    unapplied: "0.00",
    net: "40,750.00",
  },
  {
    customer: "C-000003 · Merkato Logistics",
    notDue: "15,000.00",
    d1: "9,200.00",
    d31: "0.00",
    unapplied: "2,200.00",
    net: "22,000.00",
  },
];

export function MockAgingTable() {
  return (
    <MockFrame title="Receivables aging">
      <table className="w-full min-w-[600px] text-left text-sm">
        <thead className="border-b border-[var(--mk-border)] bg-[#fafbfc] text-[11px] font-semibold tracking-wider text-[var(--mk-text-muted)] uppercase">
          <tr>
            <th className="px-4 py-3">Customer</th>
            <th className="px-4 py-3 text-right">Not due</th>
            <th className="px-4 py-3 text-right">1–30</th>
            <th className="px-4 py-3 text-right">31–60</th>
            <th className="px-4 py-3 text-right">Unapplied</th>
            <th className="px-4 py-3 text-right">Net balance</th>
          </tr>
        </thead>
        <tbody className="divide-y divide-[var(--mk-border)]">
          {agingRows.map((row) => (
            <tr key={row.customer}>
              <td className="px-4 py-3 font-medium text-[var(--mk-text)]">
                {row.customer}
              </td>
              <td className="mk-mono px-4 py-3 text-right text-[var(--mk-text-muted)]">
                {row.notDue}
              </td>
              <td className="mk-mono px-4 py-3 text-right text-[var(--mk-text-muted)]">
                {row.d1}
              </td>
              <td className="mk-mono px-4 py-3 text-right text-[var(--mk-text-muted)]">
                {row.d31}
              </td>
              <td className="mk-mono px-4 py-3 text-right text-[var(--mk-emerald)]">
                {row.unapplied}
              </td>
              <td className="mk-mono px-4 py-3 text-right font-semibold text-[var(--mk-text)]">
                {row.net}
              </td>
            </tr>
          ))}
        </tbody>
      </table>
    </MockFrame>
  );
}

const billRows = [
  {
    number: "BILL-000014",
    vendor: "Abay Supplies PLC",
    supplierRef: "SUP-1042",
    dueDate: "Feb 09, 2027",
    total: "23,000.00",
    paymentStatus: "Partially paid",
  },
  {
    number: "BILL-000013",
    vendor: "Addis Packaging",
    supplierRef: "INV-881",
    dueDate: "Jan 31, 2027",
    total: "11,500.00",
    paymentStatus: "Paid",
  },
  {
    number: "BILL-000012",
    vendor: "Zemen Transport",
    supplierRef: "ZT-209",
    dueDate: "Jan 28, 2027",
    total: "8,050.00",
    paymentStatus: "Unpaid",
  },
];

export function MockBillsList() {
  return (
    <MockFrame title="Purchase bills">
      <table className="w-full min-w-[580px] text-left text-sm">
        <thead className="border-b border-[var(--mk-border)] bg-[#fafbfc] text-[11px] font-semibold tracking-wider text-[var(--mk-text-muted)] uppercase">
          <tr>
            <th className="px-4 py-3">Bill</th>
            <th className="px-4 py-3">Vendor</th>
            <th className="px-4 py-3">Supplier ref</th>
            <th className="px-4 py-3">Due date</th>
            <th className="px-4 py-3 text-right">Total</th>
            <th className="px-4 py-3">Payment</th>
          </tr>
        </thead>
        <tbody className="divide-y divide-[var(--mk-border)]">
          {billRows.map((row) => (
            <tr key={row.number}>
              <td className="mk-mono px-4 py-3 font-semibold text-[var(--mk-emerald)]">
                {row.number}
              </td>
              <td className="px-4 py-3 text-[var(--mk-text)]">{row.vendor}</td>
              <td className="mk-mono px-4 py-3 text-xs text-[var(--mk-text-muted)]">
                {row.supplierRef}
              </td>
              <td className="px-4 py-3 whitespace-nowrap text-[var(--mk-text-muted)]">
                {row.dueDate}
              </td>
              <td className="mk-mono px-4 py-3 text-right font-medium text-[var(--mk-text)]">
                {row.total}
              </td>
              <td className="px-4 py-3">
                <span
                  className={cn(
                    "inline-flex items-center gap-1 rounded-full px-2.5 py-0.5 text-xs font-semibold",
                    row.paymentStatus === "Paid" &&
                      "bg-[var(--mk-emerald)]/10 text-[var(--mk-emerald)]",
                    row.paymentStatus === "Partially paid" &&
                      "bg-[var(--mk-warning-soft)] text-[var(--mk-warning-ink)]",
                    row.paymentStatus === "Unpaid" &&
                      "bg-slate-100 text-[var(--mk-text-muted)]",
                  )}
                >
                  {row.paymentStatus === "Paid" ? (
                    <CheckCircle2 className="size-3" aria-hidden="true" />
                  ) : (
                    <Clock className="size-3" aria-hidden="true" />
                  )}
                  {row.paymentStatus}
                </span>
              </td>
            </tr>
          ))}
        </tbody>
      </table>
    </MockFrame>
  );
}

const auditItems = [
  {
    id: "a1",
    actor: "Selam K. (Admin)",
    action: "Posted payment PAY-000008",
    time: "10:42 UTC",
    from: "draft",
    to: "posted",
  },
  {
    id: "a2",
    actor: "Dawit M. (Finance)",
    action: "Created draft bill BILL-000014",
    time: "10:15 UTC",
    from: "none",
    to: "23,000.00",
  },
  {
    id: "a3",
    actor: "Selam K. (Admin)",
    action: "Changed member role",
    time: "09:50 UTC",
    from: "finance",
    to: "admin",
  },
];

export function MockAuditFeed() {
  return (
    <MockFrame title="Audit log">
      <ul className="divide-y divide-[var(--mk-border)]">
        {auditItems.map((item) => (
          <li
            key={item.id}
            className="flex flex-col gap-2 px-4 py-4 sm:flex-row sm:items-center sm:justify-between"
          >
            <div>
              <p className="text-sm font-semibold text-[var(--mk-text)]">
                {item.action}
              </p>
              <p className="mt-0.5 text-xs text-[var(--mk-text-muted)]">
                {item.actor} · <span className="mk-mono">{item.time}</span>
              </p>
            </div>
            <div className="flex items-center gap-2 text-xs">
              <span className="mk-mono rounded-md bg-red-50 px-2 py-1 text-red-800">
                {item.from}
              </span>
              <ArrowRight
                className="size-3.5 text-[var(--mk-text-muted)]"
                aria-hidden="true"
              />
              <span className="mk-mono rounded-md bg-[var(--mk-emerald)]/10 px-2 py-1 font-semibold text-[var(--mk-emerald)]">
                {item.to}
              </span>
            </div>
          </li>
        ))}
      </ul>
    </MockFrame>
  );
}

export function MockTaxBreakdown() {
  return (
    <MockFrame title="Payment with VAT & WHT">
      <div className="divide-y divide-[var(--mk-border)] text-sm">
        <div className="flex items-center justify-between px-4 py-3">
          <span className="text-[var(--mk-text-muted)]">
            Purchase bill net amount
          </span>
          <span className="mk-mono font-medium text-[var(--mk-ink)]">
            20,000.00
          </span>
        </div>
        <div className="flex items-center justify-between px-4 py-3">
          <span className="text-[var(--mk-text-muted)]">
            Input VAT (15% recoverable)
          </span>
          <span className="mk-mono font-medium text-[var(--mk-ink)]">
            3,000.00
          </span>
        </div>
        <div className="flex items-center justify-between bg-[#f8f9f7] px-4 py-3">
          <span className="font-semibold text-[var(--mk-ink)]">Bill total</span>
          <span className="mk-mono font-bold text-[var(--mk-ink)]">
            23,000.00
          </span>
        </div>
        <div className="flex items-center justify-between px-4 py-3">
          <span className="text-[var(--mk-text-muted)]">
            Withholding tax (2% on net)
          </span>
          <span className="mk-mono font-medium text-[var(--mk-warning-ink)]">
            −400.00
          </span>
        </div>
        <div className="flex items-center justify-between border-t-2 border-double border-[var(--mk-ink)]/20 bg-[var(--mk-emerald)]/[0.06] px-4 py-3.5">
          <span className="font-semibold text-[var(--mk-ink)]">
            Cash paid to vendor
          </span>
          <span className="mk-mono font-bold text-[var(--mk-emerald)]">
            22,600.00
          </span>
        </div>
      </div>
    </MockFrame>
  );
}

const rolePermissions = [
  { capability: "Create & edit draft journals", admin: true, finance: true },
  { capability: "Post entries & documents", admin: true, finance: true },
  {
    capability: "View ledger, aging & trial balance",
    admin: true,
    finance: true,
  },
  {
    capability: "Reverse posted entries & void docs",
    admin: true,
    finance: false,
  },
  { capability: "Close or reopen fiscal periods", admin: true, finance: false },
  { capability: "Manage team, roles & settings", admin: true, finance: false },
];

export function MockRoleMatrix() {
  return (
    <MockFrame title="Server-enforced permissions">
      <table className="w-full min-w-[420px] text-left text-sm">
        <thead className="border-b border-[var(--mk-border)] bg-[#f8f9f7] text-[11px] font-semibold tracking-wider text-[var(--mk-text-muted)] uppercase">
          <tr>
            <th className="px-4 py-3">Action</th>
            <th className="px-4 py-3 text-center">Admin</th>
            <th className="px-4 py-3 text-center">Finance</th>
          </tr>
        </thead>
        <tbody className="divide-y divide-[var(--mk-border)]">
          {rolePermissions.map((row) => (
            <tr key={row.capability}>
              <td className="px-4 py-3 text-[var(--mk-ink)]">
                {row.capability}
              </td>
              <td className="px-4 py-3 text-center">
                <CheckCircle2
                  className="mx-auto size-4 text-[var(--mk-emerald)]"
                  aria-label="Allowed"
                />
              </td>
              <td className="px-4 py-3 text-center">
                {row.finance ? (
                  <CheckCircle2
                    className="mx-auto size-4 text-[var(--mk-emerald)]"
                    aria-label="Allowed"
                  />
                ) : (
                  <span
                    className="mk-mono text-xs text-[var(--mk-border-strong)]"
                    aria-label="Admin only"
                  >
                    —
                  </span>
                )}
              </td>
            </tr>
          ))}
        </tbody>
      </table>
    </MockFrame>
  );
}

const pdfOutputs = [
  "INV-000018.pdf",
  "RCT-000009.pdf",
  "CN-000004.pdf",
  "PAY-000008.pdf",
  "DN-000002.pdf",
  "statement-V-000001.pdf",
];

export function MockImportPdfCard() {
  return (
    <MockFrame title="CSV preview & PDF outputs">
      <div className="space-y-5 p-5">
        <div>
          <p className="mk-eyebrow mb-2.5 text-[var(--mk-emerald)]">
            Opening import check
          </p>
          <div className="grid grid-cols-3 divide-x divide-[var(--mk-border)] rounded-lg border border-[var(--mk-border)] bg-[#f8f9f7] text-center">
            <div className="px-3 py-3">
              <p className="text-[11px] text-[var(--mk-text-muted)]">
                Sub-ledger
              </p>
              <p className="mk-mono mt-0.5 text-sm font-bold text-[var(--mk-ink)]">
                50,000.00
              </p>
            </div>
            <div className="px-3 py-3">
              <p className="text-[11px] text-[var(--mk-text-muted)]">
                GL opening
              </p>
              <p className="mk-mono mt-0.5 text-sm font-bold text-[var(--mk-ink)]">
                50,000.00
              </p>
            </div>
            <div className="px-3 py-3">
              <p className="text-[11px] text-[var(--mk-text-muted)]">Status</p>
              <p className="mk-mono mt-0.5 text-sm font-bold text-[var(--mk-emerald)]">
                Matched
              </p>
            </div>
          </div>
        </div>
        <div>
          <p className="mk-eyebrow mb-2.5 text-[var(--mk-text-muted)]">
            Available PDF exports
          </p>
          <div className="grid grid-cols-2 gap-2 sm:grid-cols-3">
            {pdfOutputs.map((file) => (
              <span
                key={file}
                className="mk-mono truncate rounded-md border border-[var(--mk-border)] bg-white px-2.5 py-2 text-[11px] font-medium text-[var(--mk-ink)]"
              >
                {file}
              </span>
            ))}
          </div>
        </div>
      </div>
    </MockFrame>
  );
}
