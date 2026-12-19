BEGIN;

CREATE TABLE partners.refunds (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    company_id uuid NOT NULL REFERENCES company.companies(id),
    direction text NOT NULL CHECK (direction IN ('customer', 'vendor')),
    customer_id uuid,
    vendor_id uuid,
    refund_number text,
    number_seq bigint CHECK (number_seq > 0),
    refund_date date NOT NULL CHECK (isfinite(refund_date)),
    account_id uuid NOT NULL,
    payment_method text NOT NULL CHECK (payment_method IN ('cash', 'bank_transfer', 'cheque', 'mobile_money', 'other')),
    reference text NOT NULL DEFAULT '' CHECK (length(reference) <= 100),
    amount numeric(18,2) NOT NULL CHECK (amount > 0 AND amount <> 'NaN'::numeric),
    source_receipt_id uuid,
    source_credit_note_id uuid,
    source_payment_id uuid,
    source_debit_note_id uuid,
    status text NOT NULL DEFAULT 'draft' CHECK (status IN ('draft', 'posted', 'void')),
    journal_entry_id uuid,
    notes text NOT NULL DEFAULT '' CHECK (length(notes) <= 2000),
    version integer NOT NULL DEFAULT 1 CHECK (version > 0),
    created_by uuid NOT NULL REFERENCES auth.users(id),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    posted_by uuid REFERENCES auth.users(id),
    posted_at timestamptz,
    voided_by uuid REFERENCES auth.users(id),
    voided_at timestamptz,
    void_reason text,
    void_entry_id uuid,
    UNIQUE (company_id, id),
    UNIQUE (company_id, refund_number),
    UNIQUE (company_id, number_seq),
    FOREIGN KEY (company_id, customer_id) REFERENCES partners.customers (company_id, id),
    FOREIGN KEY (company_id, vendor_id) REFERENCES partners.vendors (company_id, id),
    FOREIGN KEY (company_id, account_id) REFERENCES accounting.accounts (company_id, id),
    FOREIGN KEY (company_id, source_receipt_id) REFERENCES partners.receipts (company_id, id),
    FOREIGN KEY (company_id, source_credit_note_id) REFERENCES partners.credit_notes (company_id, id),
    FOREIGN KEY (company_id, source_payment_id) REFERENCES partners.vendor_payments (company_id, id),
    FOREIGN KEY (company_id, source_debit_note_id) REFERENCES partners.debit_notes (company_id, id),
    FOREIGN KEY (company_id, journal_entry_id) REFERENCES accounting.journal_entries (company_id, id),
    FOREIGN KEY (company_id, void_entry_id) REFERENCES accounting.journal_entries (company_id, id),
    CHECK (
        (direction = 'customer' AND customer_id IS NOT NULL AND vendor_id IS NULL
            AND ((source_receipt_id IS NOT NULL AND source_credit_note_id IS NULL)
                 OR (source_receipt_id IS NULL AND source_credit_note_id IS NOT NULL))
            AND source_payment_id IS NULL AND source_debit_note_id IS NULL)
        OR (direction = 'vendor' AND vendor_id IS NOT NULL AND customer_id IS NULL
            AND ((source_payment_id IS NOT NULL AND source_debit_note_id IS NULL)
                 OR (source_payment_id IS NULL AND source_debit_note_id IS NOT NULL))
            AND source_receipt_id IS NULL AND source_credit_note_id IS NULL)
    ),
    CHECK (
        (status = 'draft' AND refund_number IS NULL AND number_seq IS NULL AND journal_entry_id IS NULL
            AND posted_by IS NULL AND posted_at IS NULL AND voided_by IS NULL AND voided_at IS NULL AND void_entry_id IS NULL)
        OR (status = 'posted' AND refund_number IS NOT NULL AND number_seq IS NOT NULL AND journal_entry_id IS NOT NULL
            AND posted_by IS NOT NULL AND posted_at IS NOT NULL AND voided_by IS NULL AND voided_at IS NULL AND void_entry_id IS NULL)
        OR (status = 'void' AND refund_number IS NOT NULL AND number_seq IS NOT NULL AND journal_entry_id IS NOT NULL
            AND posted_by IS NOT NULL AND posted_at IS NOT NULL AND voided_by IS NOT NULL AND voided_at IS NOT NULL
            AND void_reason IS NOT NULL AND void_entry_id IS NOT NULL)
    )
);

CREATE INDEX refunds_company_date_idx ON partners.refunds (company_id, refund_date DESC, id DESC);
CREATE INDEX refunds_company_customer_idx ON partners.refunds (company_id, customer_id, status) WHERE customer_id IS NOT NULL;
CREATE INDEX refunds_company_vendor_idx ON partners.refunds (company_id, vendor_id, status) WHERE vendor_id IS NOT NULL;
CREATE INDEX refunds_company_receipt_idx ON partners.refunds (company_id, source_receipt_id, status) WHERE source_receipt_id IS NOT NULL;
CREATE INDEX refunds_company_cn_idx ON partners.refunds (company_id, source_credit_note_id, status) WHERE source_credit_note_id IS NOT NULL;
CREATE INDEX refunds_company_payment_idx ON partners.refunds (company_id, source_payment_id, status) WHERE source_payment_id IS NOT NULL;
CREATE INDEX refunds_company_dn_idx ON partners.refunds (company_id, source_debit_note_id, status) WHERE source_debit_note_id IS NOT NULL;
SELECT public.enable_company_rls('partners.refunds');

CREATE FUNCTION partners.guard_refund() RETURNS trigger
LANGUAGE plpgsql SET search_path = pg_catalog AS $$
BEGIN
    IF TG_OP = 'DELETE' THEN
        IF OLD.status <> 'draft' THEN
            RAISE EXCEPTION 'Posted or void refunds cannot be deleted' USING ERRCODE = '55000';
        END IF;
        RETURN OLD;
    END IF;

    IF TG_OP = 'UPDATE' THEN
        IF OLD.status = 'void' THEN
            RAISE EXCEPTION 'Void refunds cannot be changed' USING ERRCODE = '55000';
        END IF;
        IF OLD.status = 'posted' THEN
            IF NEW.status = 'void'
               AND (to_jsonb(NEW) - 'status' - 'voided_by' - 'voided_at' - 'void_reason' - 'void_entry_id' - 'updated_at')
                 = (to_jsonb(OLD) - 'status' - 'voided_by' - 'voided_at' - 'void_reason' - 'void_entry_id' - 'updated_at') THEN
                RETURN NEW;
            END IF;
            RAISE EXCEPTION 'Posted refunds cannot be changed' USING ERRCODE = '55000';
        END IF;
    END IF;

    RETURN NEW;
END;
$$;

REVOKE ALL ON FUNCTION partners.guard_refund() FROM PUBLIC;
CREATE TRIGGER refunds_guard BEFORE UPDATE OR DELETE ON partners.refunds
    FOR EACH ROW EXECUTE FUNCTION partners.guard_refund();

CREATE FUNCTION partners.guard_refund_limits() RETURNS trigger
LANGUAGE plpgsql SET search_path = pg_catalog AS $$
DECLARE
    src_total numeric;
    src_status text;
    src_partner uuid;
    used_alloc numeric;
    used_refund numeric;
BEGIN
    IF NEW.status <> 'posted' THEN
        RETURN NEW;
    END IF;

    IF NEW.source_receipt_id IS NOT NULL THEN
        SELECT total_settled, status, customer_id INTO src_total, src_status, src_partner
        FROM partners.receipts
        WHERE company_id = NEW.company_id AND id = NEW.source_receipt_id;
        IF NOT FOUND OR src_status <> 'posted' OR src_partner <> NEW.customer_id THEN
            RAISE EXCEPTION 'Customer refund requires a posted receipt of the same customer'
                USING ERRCODE = '23514', CONSTRAINT = 'refund_requires_posted_receipt';
        END IF;
        SELECT COALESCE(sum(amount), 0) INTO used_alloc
        FROM partners.allocations
        WHERE company_id = NEW.company_id AND receipt_id = NEW.source_receipt_id AND status = 'active';
        SELECT COALESCE(sum(amount), 0) INTO used_refund
        FROM partners.refunds
        WHERE company_id = NEW.company_id AND source_receipt_id = NEW.source_receipt_id AND status = 'posted';
        IF used_alloc + used_refund > src_total THEN
            RAISE EXCEPTION 'Allocations plus refunds exceed the receipt total settled'
                USING ERRCODE = '23514', CONSTRAINT = 'refund_exceeds_receipt_remainder';
        END IF;
    ELSIF NEW.source_credit_note_id IS NOT NULL THEN
        SELECT total, status, customer_id INTO src_total, src_status, src_partner
        FROM partners.credit_notes
        WHERE company_id = NEW.company_id AND id = NEW.source_credit_note_id;
        IF NOT FOUND OR src_status <> 'posted' OR src_partner <> NEW.customer_id THEN
            RAISE EXCEPTION 'Customer refund requires a posted credit note of the same customer'
                USING ERRCODE = '23514', CONSTRAINT = 'refund_requires_posted_credit_note';
        END IF;
        SELECT COALESCE(sum(amount), 0) INTO used_alloc
        FROM partners.allocations
        WHERE company_id = NEW.company_id AND credit_note_id = NEW.source_credit_note_id AND status = 'active';
        SELECT COALESCE(sum(amount), 0) INTO used_refund
        FROM partners.refunds
        WHERE company_id = NEW.company_id AND source_credit_note_id = NEW.source_credit_note_id AND status = 'posted';
        IF used_alloc + used_refund > src_total THEN
            RAISE EXCEPTION 'Allocations plus refunds exceed the credit note total'
                USING ERRCODE = '23514', CONSTRAINT = 'refund_exceeds_credit_note_remainder';
        END IF;
    ELSIF NEW.source_payment_id IS NOT NULL THEN
        SELECT total_settled, status, vendor_id INTO src_total, src_status, src_partner
        FROM partners.vendor_payments
        WHERE company_id = NEW.company_id AND id = NEW.source_payment_id;
        IF NOT FOUND OR src_status <> 'posted' OR src_partner <> NEW.vendor_id THEN
            RAISE EXCEPTION 'Vendor refund requires a posted vendor payment of the same vendor'
                USING ERRCODE = '23514', CONSTRAINT = 'refund_requires_posted_payment';
        END IF;
        SELECT COALESCE(sum(amount), 0) INTO used_alloc
        FROM partners.payable_allocations
        WHERE company_id = NEW.company_id AND payment_id = NEW.source_payment_id AND status = 'active';
        SELECT COALESCE(sum(amount), 0) INTO used_refund
        FROM partners.refunds
        WHERE company_id = NEW.company_id AND source_payment_id = NEW.source_payment_id AND status = 'posted';
        IF used_alloc + used_refund > src_total THEN
            RAISE EXCEPTION 'Allocations plus refunds exceed the vendor payment total settled'
                USING ERRCODE = '23514', CONSTRAINT = 'refund_exceeds_payment_remainder';
        END IF;
    ELSIF NEW.source_debit_note_id IS NOT NULL THEN
        SELECT total, status, vendor_id INTO src_total, src_status, src_partner
        FROM partners.debit_notes
        WHERE company_id = NEW.company_id AND id = NEW.source_debit_note_id;
        IF NOT FOUND OR src_status <> 'posted' OR src_partner <> NEW.vendor_id THEN
            RAISE EXCEPTION 'Vendor refund requires a posted debit note of the same vendor'
                USING ERRCODE = '23514', CONSTRAINT = 'refund_requires_posted_debit_note';
        END IF;
        SELECT COALESCE(sum(amount), 0) INTO used_alloc
        FROM partners.payable_allocations
        WHERE company_id = NEW.company_id AND debit_note_id = NEW.source_debit_note_id AND status = 'active';
        SELECT COALESCE(sum(amount), 0) INTO used_refund
        FROM partners.refunds
        WHERE company_id = NEW.company_id AND source_debit_note_id = NEW.source_debit_note_id AND status = 'posted';
        IF used_alloc + used_refund > src_total THEN
            RAISE EXCEPTION 'Allocations plus refunds exceed the debit note total'
                USING ERRCODE = '23514', CONSTRAINT = 'refund_exceeds_debit_note_remainder';
        END IF;
    END IF;

    RETURN NEW;
END;
$$;

REVOKE ALL ON FUNCTION partners.guard_refund_limits() FROM PUBLIC;
CREATE CONSTRAINT TRIGGER refunds_balance_guard
    AFTER INSERT OR UPDATE ON partners.refunds
    DEFERRABLE INITIALLY DEFERRED
    FOR EACH ROW EXECUTE FUNCTION partners.guard_refund_limits();

-- Also include posted refunds in allocation balance guards so allocations + refunds <= source total.
CREATE OR REPLACE FUNCTION partners.guard_allocation_limits() RETURNS trigger
LANGUAGE plpgsql SET search_path = pg_catalog AS $$
DECLARE
    inv_total numeric;
    inv_status text;
    inv_allocated numeric;
    rct_total numeric;
    rct_status text;
    rct_used numeric;
    cn_total numeric;
    cn_status text;
    cn_used numeric;
BEGIN
    IF NEW.status <> 'active' THEN
        RETURN NEW;
    END IF;

    SELECT total, status INTO inv_total, inv_status
    FROM partners.sales_invoices
    WHERE company_id = NEW.company_id AND id = NEW.invoice_id;
    IF NOT FOUND OR inv_status <> 'posted' THEN
        RAISE EXCEPTION 'Allocations require a posted sales invoice'
            USING ERRCODE = '23514', CONSTRAINT = 'allocation_requires_posted_invoice';
    END IF;

    SELECT COALESCE(sum(amount), 0) INTO inv_allocated
    FROM partners.allocations
    WHERE company_id = NEW.company_id AND invoice_id = NEW.invoice_id AND status = 'active';
    IF inv_allocated > inv_total THEN
        RAISE EXCEPTION 'Active allocations exceed the sales invoice total'
            USING ERRCODE = '23514', CONSTRAINT = 'allocation_exceeds_invoice_total';
    END IF;

    IF NEW.receipt_id IS NOT NULL THEN
        SELECT total_settled, status INTO rct_total, rct_status
        FROM partners.receipts
        WHERE company_id = NEW.company_id AND id = NEW.receipt_id;
        IF NOT FOUND OR rct_status <> 'posted' THEN
            RAISE EXCEPTION 'Active receipt allocations require a posted receipt'
                USING ERRCODE = '23514', CONSTRAINT = 'allocation_requires_posted_receipt';
        END IF;

        SELECT COALESCE(sum(amount), 0) INTO rct_used
        FROM partners.allocations
        WHERE company_id = NEW.company_id AND receipt_id = NEW.receipt_id AND status = 'active';
        rct_used := rct_used + COALESCE((
            SELECT sum(amount) FROM partners.refunds
            WHERE company_id = NEW.company_id AND source_receipt_id = NEW.receipt_id AND status = 'posted'
        ), 0);
        IF rct_used > rct_total THEN
            RAISE EXCEPTION 'Active allocations plus refunds exceed the receipt total settled'
                USING ERRCODE = '23514', CONSTRAINT = 'allocation_exceeds_receipt_total';
        END IF;
    END IF;

    IF NEW.credit_note_id IS NOT NULL THEN
        SELECT total, status INTO cn_total, cn_status
        FROM partners.credit_notes
        WHERE company_id = NEW.company_id AND id = NEW.credit_note_id;
        IF NOT FOUND OR cn_status <> 'posted' THEN
            RAISE EXCEPTION 'Active credit note allocations require a posted credit note'
                USING ERRCODE = '23514', CONSTRAINT = 'allocation_requires_posted_credit_note';
        END IF;

        SELECT COALESCE(sum(amount), 0) INTO cn_used
        FROM partners.allocations
        WHERE company_id = NEW.company_id AND credit_note_id = NEW.credit_note_id AND status = 'active';
        cn_used := cn_used + COALESCE((
            SELECT sum(amount) FROM partners.refunds
            WHERE company_id = NEW.company_id AND source_credit_note_id = NEW.credit_note_id AND status = 'posted'
        ), 0);
        IF cn_used > cn_total THEN
            RAISE EXCEPTION 'Active allocations plus refunds exceed the credit note total'
                USING ERRCODE = '23514', CONSTRAINT = 'allocation_exceeds_credit_note_total';
        END IF;
    END IF;

    RETURN NEW;
END;
$$;

CREATE OR REPLACE FUNCTION partners.guard_payable_allocation_limits() RETURNS trigger
LANGUAGE plpgsql SET search_path = pg_catalog AS $$
DECLARE
    bill_total numeric;
    bill_status text;
    bill_allocated numeric;
    pay_total numeric;
    pay_status text;
    pay_used numeric;
    dn_total numeric;
    dn_status text;
    dn_used numeric;
BEGIN
    IF NEW.status <> 'active' THEN
        RETURN NEW;
    END IF;

    SELECT total, status INTO bill_total, bill_status
    FROM partners.purchase_bills
    WHERE company_id = NEW.company_id AND id = NEW.bill_id;
    IF NOT FOUND OR bill_status <> 'posted' THEN
        RAISE EXCEPTION 'Payable allocations require a posted purchase bill'
            USING ERRCODE = '23514', CONSTRAINT = 'payable_allocation_requires_posted_bill';
    END IF;

    SELECT COALESCE(sum(amount), 0) INTO bill_allocated
    FROM partners.payable_allocations
    WHERE company_id = NEW.company_id AND bill_id = NEW.bill_id AND status = 'active';
    IF bill_allocated > bill_total THEN
        RAISE EXCEPTION 'Active allocations exceed the purchase bill total'
            USING ERRCODE = '23514', CONSTRAINT = 'payable_allocation_exceeds_bill_total';
    END IF;

    IF NEW.payment_id IS NOT NULL THEN
        SELECT total_settled, status INTO pay_total, pay_status
        FROM partners.vendor_payments
        WHERE company_id = NEW.company_id AND id = NEW.payment_id;
        IF NOT FOUND OR pay_status <> 'posted' THEN
            RAISE EXCEPTION 'Active payment allocations require a posted vendor payment'
                USING ERRCODE = '23514', CONSTRAINT = 'payable_allocation_requires_posted_payment';
        END IF;

        SELECT COALESCE(sum(amount), 0) INTO pay_used
        FROM partners.payable_allocations
        WHERE company_id = NEW.company_id AND payment_id = NEW.payment_id AND status = 'active';
        pay_used := pay_used + COALESCE((
            SELECT sum(amount) FROM partners.refunds
            WHERE company_id = NEW.company_id AND source_payment_id = NEW.payment_id AND status = 'posted'
        ), 0);
        IF pay_used > pay_total THEN
            RAISE EXCEPTION 'Active allocations plus refunds exceed the vendor payment total settled'
                USING ERRCODE = '23514', CONSTRAINT = 'payable_allocation_exceeds_payment_total';
        END IF;
    END IF;

    IF NEW.debit_note_id IS NOT NULL THEN
        SELECT total, status INTO dn_total, dn_status
        FROM partners.debit_notes
        WHERE company_id = NEW.company_id AND id = NEW.debit_note_id;
        IF NOT FOUND OR dn_status <> 'posted' THEN
            RAISE EXCEPTION 'Active debit note allocations require a posted debit note'
                USING ERRCODE = '23514', CONSTRAINT = 'payable_allocation_requires_posted_debit_note';
        END IF;

        SELECT COALESCE(sum(amount), 0) INTO dn_used
        FROM partners.payable_allocations
        WHERE company_id = NEW.company_id AND debit_note_id = NEW.debit_note_id AND status = 'active';
        dn_used := dn_used + COALESCE((
            SELECT sum(amount) FROM partners.refunds
            WHERE company_id = NEW.company_id AND source_debit_note_id = NEW.debit_note_id AND status = 'posted'
        ), 0);
        IF dn_used > dn_total THEN
            RAISE EXCEPTION 'Active allocations plus refunds exceed the debit note total'
                USING ERRCODE = '23514', CONSTRAINT = 'payable_allocation_exceeds_debit_note_total';
        END IF;
    END IF;

    RETURN NEW;
END;
$$;

GRANT SELECT, DELETE ON partners.refunds TO fin_app;
GRANT INSERT (
    company_id, direction, customer_id, vendor_id, refund_date, account_id, payment_method, reference,
    amount, source_receipt_id, source_credit_note_id, source_payment_id, source_debit_note_id, notes, created_by
) ON partners.refunds TO fin_app;
GRANT UPDATE (
    direction, customer_id, vendor_id, refund_date, account_id, payment_method, reference,
    amount, source_receipt_id, source_credit_note_id, source_payment_id, source_debit_note_id, notes,
    version, updated_at, refund_number, number_seq, status, journal_entry_id, posted_by, posted_at,
    voided_by, voided_at, void_reason, void_entry_id
) ON partners.refunds TO fin_app;

COMMIT;
