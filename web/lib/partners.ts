import type { BatchItemSummary, JournalIssue } from "./accounting";

export type { BatchItemSummary, JournalIssue };

export type TaxRate = {
  id: string;
  company_id: string;
  name: string;
  rate: string;
  kind: string;
  applies_to: string;
  account_id: string | null;
  input_account_id: string | null;
  is_active: boolean;
  created_at: string;
  updated_at: string;
};

export type NewTaxRate = {
  name: string;
  rate: string;
  kind: string;
  applies_to: string;
  account_id?: string | null;
  input_account_id?: string | null;
};

export type TaxRatePatch = Partial<
  Pick<
    NewTaxRate,
    "name" | "rate" | "kind" | "applies_to" | "account_id" | "input_account_id"
  >
>;

export type AccountMapping = {
  key: string;
  account_id: string;
  account_code: string;
  account_name: string;
  account_type: string;
  account_subtype: string;
};

export type AccountMappingsList = {
  items: AccountMapping[];
  suggestions: {
    accounts_receivable?: string;
    withholding_receivable?: string;
    accounts_payable?: string;
    withholding_payable?: string;
  };
};

export const mappingExplanations: Record<string, string> = {
  accounts_receivable:
    "Receives the debit for every posted sales invoice and carries the customer sub-ledger balance. Control account: refuses manual journal lines.",
  withholding_receivable:
    "Holds withholding tax receivable withheld from customer receipts.",
  accounts_payable:
    "Receives the credit for every posted purchase bill and carries the vendor sub-ledger balance. Control account: refuses manual journal lines.",
  withholding_payable:
    "Holds withholding tax payable taken on vendor payments. Allows manual settlement journal lines.",
};

export const mappingTitles: Record<string, string> = {
  accounts_receivable: "Accounts receivable",
  withholding_receivable: "Withholding receivable",
  accounts_payable: "Accounts payable",
  withholding_payable: "Withholding payable",
};

export type Customer = {
  id: string;
  company_id: string;
  code: string;
  name: string;
  tin: string;
  vat_registration_number: string;
  contact_name: string;
  phone: string;
  email: string;
  address: string;
  payment_terms_days: number;
  credit_limit: string | null;
  is_withholding_agent: boolean;
  is_active: boolean;
  notes: string;
  created_by: string;
  created_at: string;
  updated_at: string;
  warnings: string[];
};

export type CustomerInput = {
  name: string;
  tin: string;
  vat_registration_number: string;
  contact_name: string;
  phone: string;
  email: string;
  address: string;
  payment_terms_days: number;
  credit_limit: string | null;
  is_withholding_agent: boolean;
  notes: string;
};

export type CustomerPatch = CustomerInput;

export type CustomerFilters = Partial<Record<"is_active" | "q", string>>;

export type CustomerBalance = {
  customer_id: string;
  invoices_outstanding: string;
  unapplied_credits: string;
  net_balance: string;
};

export type SalesInvoiceLineInput = {
  description: string;
  quantity: string;
  unit_price: string;
  account_id: string;
  tax_rate_id: string;
};

export type NewSalesInvoice = {
  customer_id: string;
  invoice_date: string;
  due_date?: string;
  reference: string;
  notes: string;
  lines: Array<
    Omit<SalesInvoiceLineInput, "tax_rate_id"> & {
      tax_rate_id?: string | null;
    }
  >;
};

export type SalesInvoiceLine = {
  id: string;
  line_number: number;
  description: string;
  quantity: string;
  unit_price: string;
  line_net: string;
  account_id: string;
  tax_rate_id: string | null;
  vat_amount: string;
  line_total: string;
};

export type SalesInvoice = Omit<NewSalesInvoice, "lines" | "due_date"> & {
  id: string;
  company_id: string;
  invoice_number: string | null;
  number_seq: number | null;
  due_date: string;
  status: "draft" | "posted" | "void";
  subtotal: string;
  vat_total: string;
  total: string;
  journal_entry_id: string | null;
  is_opening: boolean;
  external_number: string | null;
  version: number;
  created_by: string;
  created_at: string;
  updated_at: string;
  posted_at: string | null;
  voided_at: string | null;
  void_reason: string | null;
  void_entry_id: string | null;
  amount_allocated: string;
  balance_due: string;
  payment_status: "unpaid" | "paid" | "overdue" | "partially_paid";
  warnings: string[];
  lines?: SalesInvoiceLine[];
};

export type SalesInvoiceDetail = SalesInvoice & { lines: SalesInvoiceLine[] };

export type InvoiceFilters = Partial<
  Record<"status" | "customer_id" | "from" | "to" | "overdue" | "q", string>
>;

export type DocumentListFilters = Partial<
  Record<"status" | "customer_id" | "from" | "to" | "q", string>
>;

export type Allocation = {
  id: string;
  company_id: string;
  customer_id: string;
  receipt_id: string | null;
  credit_note_id: string | null;
  invoice_id: string;
  amount: string;
  status: "pending" | "active" | "reversed";
  applied_on: string;
  reversed_on: string | null;
  created_by: string;
  created_at: string;
};

export type ProposedAllocation = {
  invoice_id: string;
  amount: string;
};

export type Receipt = {
  id: string;
  company_id: string;
  customer_id: string;
  receipt_number: string | null;
  number_seq: number | null;
  receipt_date: string;
  account_id: string;
  payment_method: string;
  reference: string;
  notes: string;
  amount_received: string;
  withholding_amount: string;
  total_settled: string;
  force_withholding: boolean;
  status: "draft" | "posted" | "void";
  journal_entry_id: string | null;
  version: number;
  amount_allocated: string;
  unapplied_amount: string;
  voided_at: string | null;
  void_reason: string | null;
  void_entry_id: string | null;
};

export type ReceiptDetail = Receipt & {
  allocations: Allocation[];
};

export type NewReceipt = {
  customer_id: string;
  receipt_date: string;
  account_id: string;
  payment_method: string;
  reference: string;
  notes: string;
  amount_received: string;
  withholding_amount: string;
  force_withholding?: boolean;
  allocations: ProposedAllocation[];
};

export type CreditNote = {
  id: string;
  company_id: string;
  customer_id: string;
  original_invoice_id: string | null;
  credit_note_number: string | null;
  number_seq: number | null;
  credit_note_date: string;
  reason: string;
  reference: string;
  notes: string;
  subtotal: string;
  vat_total: string;
  total: string;
  status: "draft" | "posted" | "void";
  journal_entry_id: string | null;
  version: number;
  amount_allocated: string;
  unapplied_amount: string;
  voided_at: string | null;
  void_reason: string | null;
  void_entry_id: string | null;
};

export type CreditNoteDetail = CreditNote & {
  lines: SalesInvoiceLine[];
  allocations: Allocation[];
};

export type NewCreditNote = {
  customer_id: string;
  original_invoice_id?: string | null;
  credit_note_date: string;
  reason: string;
  reference: string;
  notes: string;
  lines: Array<
    Omit<SalesInvoiceLineInput, "tax_rate_id"> & {
      tax_rate_id?: string | null;
    }
  >;
  allocations: ProposedAllocation[];
};

export type CustomerOpeningPreviewRow = {
  line: number;
  customer_code: string;
  external_number: string;
  invoice_date: string;
  due_date: string;
  amount: string;
  errors: string[];
};

export type CustomerOpeningPreview = {
  opening_date: string;
  total: string;
  can_import: boolean;
  rows: CustomerOpeningPreviewRow[];
};

export type CustomerOpeningImportResult = {
  opening_date: string;
  count: number;
  total: string;
  invoices: SalesInvoice[];
};

export type CustomerOpeningCheck = {
  opening_invoices_total: string;
  opening_balance_ar: string;
  difference: string;
  matches: boolean;
  has_posted_opening_entry: boolean;
  warnings: string[];
};

export type AgingAmounts = {
  not_yet_due: string;
  days_1_to_30: string;
  days_31_to_60: string;
  days_61_to_90: string;
  days_over_90: string;
  balance_due: string;
  unapplied_credits: string;
  net_balance: string;
};

export type AgingCustomerRow = AgingAmounts & {
  customer_id: string;
  customer_code: string;
  customer_name: string;
};

export type ReceivablesAgingReport = {
  as_of: string;
  basis: "due_date" | "invoice_date";
  items: AgingCustomerRow[];
  totals: AgingAmounts;
};

export type ReconciliationCustomerRow = {
  customer_id: string;
  customer_code: string;
  customer_name: string;
  customer_balance: string;
  ledger_balance: string;
  difference: string;
};

export type ReceivablesReconciliationReport = {
  as_of: string;
  has_ar_mapping: boolean;
  ledger_ar_balance: string;
  customer_balances_total: string;
  difference: string;
  reconciled: boolean;
  unattributed_ledger_ar: string;
  items: ReconciliationCustomerRow[];
};

export type StatementLine = {
  type: string;
  document_id: string;
  document_number: string;
  date: string;
  due_date?: string | null;
  external_number?: string | null;
  reference: string;
  debit: string;
  credit: string;
  running_balance: string;
};

export type CustomerStatement = {
  customer_id: string;
  customer_code: string;
  customer_name: string;
  from: string;
  to: string;
  opening_balance: string;
  lines: StatementLine[];
  closing_balance: string;
};

const decimal4Pattern = /^[0-9]{1,14}(\.[0-9]{1,4})?$/;
const ratePattern = /^[0-9]{1,3}(\.[0-9]{1,4})?$/;
const rounding = BigInt(500000);
const million = BigInt(1000000);

function scaled4(value: string): bigint | null {
  const [whole, fraction = ""] = value.trim().split(".");
  if (!/^\d+$/.test(whole) || !/^\d*$/.test(fraction) || fraction.length > 4)
    return null;
  return BigInt(whole + fraction.padEnd(4, "0"));
}

export const quantityInputHint =
  "Use up to 14 whole digits and 4 decimal places.";

export function parseDecimal4(value: string): bigint | null {
  const amount = value.trim();
  if (!amount) return null;
  return decimal4Pattern.test(amount) ? scaled4(amount) : null;
}

export function parseTaxRate(value: string): bigint | null {
  const amount = value.trim();
  if (!amount) return null;
  return ratePattern.test(amount) ? scaled4(amount) : null;
}

// net cents = round half up(quantity * unit price), inputs scaled by 1e4.
export function invoiceLineCents(quantity4: bigint, price4: bigint): bigint {
  return (quantity4 * price4 + rounding) / million;
}

// vat cents = round half up(net cents * rate / 100), rate scaled by 1e4.
export function invoiceVatCents(netCents: bigint, rate4: bigint): bigint {
  return (netCents * rate4 + rounding) / million;
}

export function invoiceReference(invoice: SalesInvoice) {
  return invoice.invoice_number ?? "Draft invoice";
}

export type Vendor = {
  id: string;
  company_id: string;
  code: string;
  name: string;
  tin: string;
  vat_registration_number: string;
  contact_name: string;
  phone: string;
  email: string;
  address: string;
  bank_name: string;
  bank_account_number: string;
  payment_terms_days: number;
  default_withholding_rate_id: string | null;
  is_active: boolean;
  notes: string;
  created_by: string;
  created_at: string;
  updated_at: string;
  warnings: string[];
};

export type VendorInput = {
  name: string;
  tin: string;
  vat_registration_number: string;
  contact_name: string;
  phone: string;
  email: string;
  address: string;
  bank_name: string;
  bank_account_number: string;
  payment_terms_days: number;
  default_withholding_rate_id: string | null;
  notes: string;
};

export type VendorPatch = VendorInput;

export type VendorFilters = Partial<Record<"is_active" | "q", string>>;

export type VendorBalance = {
  vendor_id: string;
  bills_outstanding: string;
  unapplied_credits: string;
  net_balance: string;
};

export type VendorStatement = {
  vendor_id: string;
  vendor_code: string;
  vendor_name: string;
  from: string;
  to: string;
  opening_balance: string;
  lines: StatementLine[];
  closing_balance: string;
};

export type PurchaseBillLineInput = {
  description: string;
  quantity: string;
  unit_price: string;
  account_id: string;
  tax_rate_id: string;
};

export type NewPurchaseBill = {
  vendor_id: string;
  vendor_invoice_number: string;
  bill_date: string;
  due_date?: string;
  notes: string;
  lines: Array<
    Omit<PurchaseBillLineInput, "tax_rate_id"> & {
      tax_rate_id?: string | null;
    }
  >;
};

export type PurchaseBillLine = {
  id: string;
  line_number: number;
  description: string;
  quantity: string;
  unit_price: string;
  line_net: string;
  account_id: string;
  tax_rate_id: string | null;
  vat_amount: string;
  line_total: string;
};

export type PurchaseBill = Omit<NewPurchaseBill, "lines" | "due_date"> & {
  id: string;
  company_id: string;
  bill_number: string | null;
  number_seq: number | null;
  due_date: string;
  status: "draft" | "posted" | "void";
  subtotal: string;
  vat_total: string;
  total: string;
  journal_entry_id: string | null;
  is_opening: boolean;
  version: number;
  created_by: string;
  created_at: string;
  updated_at: string;
  posted_at: string | null;
  voided_at: string | null;
  void_reason: string | null;
  void_entry_id: string | null;
  amount_allocated: string;
  balance_due: string;
  payment_status: "unpaid" | "paid" | "overdue" | "partially_paid";
  lines?: PurchaseBillLine[];
};

export type PurchaseBillDetail = PurchaseBill & { lines: PurchaseBillLine[] };

export type BillFilters = Partial<
  Record<
    | "status"
    | "vendor_id"
    | "from"
    | "to"
    | "due_from"
    | "due_to"
    | "overdue"
    | "q",
    string
  >
>;

export type PayableListFilters = Partial<
  Record<"status" | "vendor_id" | "from" | "to" | "q", string>
>;

export type PayableAllocation = {
  id: string;
  company_id: string;
  vendor_id: string;
  bill_id: string;
  payment_id: string | null;
  debit_note_id: string | null;
  amount: string;
  status: "pending" | "active" | "reversed";
  applied_on: string;
  reversed_on: string | null;
  created_by: string;
  created_at: string;
};

export type ProposedBillAllocation = {
  bill_id: string;
  amount: string;
};

export type VendorPayment = {
  id: string;
  company_id: string;
  vendor_id: string;
  payment_number: string | null;
  number_seq: number | null;
  payment_date: string;
  account_id: string;
  payment_method: string;
  reference: string;
  amount_paid: string;
  withholding_amount: string;
  total_settled: string;
  status: "draft" | "posted" | "void";
  journal_entry_id: string | null;
  notes: string;
  version: number;
  amount_allocated: string;
  unapplied_amount: string;
  voided_at: string | null;
  void_reason: string | null;
  void_entry_id: string | null;
};

export type VendorPaymentDetail = VendorPayment & {
  allocations: PayableAllocation[];
};

export type NewVendorPayment = {
  vendor_id: string;
  payment_date: string;
  account_id: string;
  payment_method: string;
  reference: string;
  amount_paid: string;
  withholding_amount: string;
  notes: string;
  allocations: ProposedBillAllocation[];
};

export type DebitNote = {
  id: string;
  company_id: string;
  vendor_id: string;
  original_bill_id: string | null;
  debit_note_number: string | null;
  number_seq: number | null;
  debit_note_date: string;
  reason: string;
  status: "draft" | "posted" | "void";
  vendor_reference: string;
  notes: string;
  subtotal: string;
  vat_total: string;
  total: string;
  journal_entry_id: string | null;
  version: number;
  amount_allocated: string;
  unapplied_amount: string;
  voided_at: string | null;
  void_reason: string | null;
  void_entry_id: string | null;
};

export type DebitNoteDetail = DebitNote & {
  lines: PurchaseBillLine[];
  allocations: PayableAllocation[];
};

export type NewDebitNote = {
  vendor_id: string;
  original_bill_id?: string | null;
  debit_note_date: string;
  reason: string;
  vendor_reference: string;
  notes: string;
  lines: Array<
    Omit<PurchaseBillLineInput, "tax_rate_id"> & {
      tax_rate_id?: string | null;
    }
  >;
  allocations: ProposedBillAllocation[];
};

export type Refund = {
  id: string;
  company_id: string;
  direction: "customer" | "vendor";
  customer_id: string | null;
  vendor_id: string | null;
  refund_number: string | null;
  number_seq: number | null;
  refund_date: string;
  account_id: string;
  payment_method: string;
  reference: string;
  amount: string;
  source_receipt_id: string | null;
  source_credit_note_id: string | null;
  source_payment_id: string | null;
  source_debit_note_id: string | null;
  status: "draft" | "posted" | "void";
  journal_entry_id: string | null;
  notes: string;
  version: number;
  voided_at: string | null;
  void_reason: string | null;
  void_entry_id: string | null;
};

export type NewRefund = {
  direction: "customer" | "vendor";
  customer_id?: string | null;
  vendor_id?: string | null;
  refund_date: string;
  account_id: string;
  payment_method: string;
  reference: string;
  amount: string;
  source_receipt_id?: string | null;
  source_credit_note_id?: string | null;
  source_payment_id?: string | null;
  source_debit_note_id?: string | null;
  notes: string;
};

export type RefundFilters = Partial<
  Record<
    "direction" | "status" | "customer_id" | "vendor_id" | "from" | "to" | "q",
    string
  >
>;

export type VendorOpeningPreviewRow = {
  line: number;
  vendor_code: string;
  external_number: string;
  bill_date: string;
  due_date: string;
  amount: string;
  errors: string[];
};

export type VendorOpeningPreview = {
  opening_date: string;
  total: string;
  can_import: boolean;
  rows: VendorOpeningPreviewRow[];
};

export type VendorOpeningImportResult = {
  opening_date: string;
  count: number;
  total: string;
  bills: PurchaseBill[];
};

export type VendorOpeningCheck = {
  opening_bills_total: string;
  opening_balance_ap: string;
  difference: string;
  matches: boolean;
  has_posted_opening_entry: boolean;
  warnings: string[];
};

export type AgingVendorRow = AgingAmounts & {
  vendor_id: string;
  vendor_code: string;
  vendor_name: string;
};

export type PayablesAgingReport = {
  as_of: string;
  basis: "due_date" | "bill_date";
  items: AgingVendorRow[];
  totals: AgingAmounts;
};

export type ReconciliationVendorRow = {
  vendor_id: string;
  vendor_code: string;
  vendor_name: string;
  vendor_balance: string;
  ledger_balance: string;
  difference: string;
};

export type PayablesReconciliationReport = {
  as_of: string;
  has_ap_mapping: boolean;
  ledger_ap_balance: string;
  vendor_balances_total: string;
  difference: string;
  reconciled: boolean;
  unattributed_ledger_ap: string;
  items: ReconciliationVendorRow[];
};

export type VendorPaymentSummary = {
  id: string;
  vendor_id: string;
  payment_number: string | null;
  payment_date: string;
  amount_paid: string;
  withholding_amount: string;
  total_settled: string;
  unapplied_amount: string;
  status: "draft" | "posted" | "void";
};

export type DebitNoteSummary = {
  id: string;
  vendor_id: string;
  debit_note_number: string | null;
  debit_note_date: string;
  reason: string;
  total: string;
  unapplied_amount: string;
  status: "draft" | "posted" | "void";
};

export function billReference(bill: PurchaseBill) {
  return bill.bill_number ?? "Draft bill";
}

export function missingInputVATAccount(rate: TaxRate) {
  if (rate.kind !== "vat") return false;
  if (rate.applies_to !== "purchases" && rate.applies_to !== "both")
    return false;
  const parsed = parseTaxRate(rate.rate);
  return parsed !== null && parsed > BigInt(0) && !rate.input_account_id;
}
