BEGIN;

CREATE TABLE partners.vendor_payments (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    company_id uuid NOT NULL REFERENCES company.companies(id),
    vendor_id uuid NOT NULL,
    payment_number text,
    number_seq bigint CHECK (number_seq > 0),
    payment_date date NOT NULL CHECK (isfinite(payment_date)),
    account_id uuid NOT NULL,
    payment_method text NOT NULL CHECK (payment_method IN ('cash', 'bank_transfer', 'cheque', 'mobile_money', 'other')),
    reference text NOT NULL DEFAULT '' CHECK (length(reference) <= 100),
    amount_paid numeric(18,2) NOT NULL CHECK (amount_paid >= 0 AND amount_paid <> 'NaN'::numeric),
    withholding_amount numeric(18,2) NOT NULL DEFAULT 0 CHECK (withholding_amount >= 0 AND withholding_amount <> 'NaN'::numeric),
    total_settled numeric(18,2) NOT NULL CHECK (total_settled > 0 AND total_settled = amount_paid + withholding_amount AND total_settled <> 'NaN'::numeric),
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
    UNIQUE (company_id, payment_number),
    UNIQUE (company_id, number_seq),
    FOREIGN KEY (company_id, vendor_id) REFERENCES partners.vendors (company_id, id),
    FOREIGN KEY (company_id, account_id) REFERENCES accounting.accounts (company_id, id),
    FOREIGN KEY (company_id, journal_entry_id) REFERENCES accounting.journal_entries (company_id, id),
    FOREIGN KEY (company_id, void_entry_id) REFERENCES accounting.journal_entries (company_id, id),
    CHECK (
        (status = 'draft' AND payment_number IS NULL AND number_seq IS NULL AND journal_entry_id IS NULL
            AND posted_by IS NULL AND posted_at IS NULL AND voided_by IS NULL AND voided_at IS NULL AND void_entry_id IS NULL)
        OR (status = 'posted' AND payment_number IS NOT NULL AND number_seq IS NOT NULL AND journal_entry_id IS NOT NULL
            AND posted_by IS NOT NULL AND posted_at IS NOT NULL AND voided_by IS NULL AND voided_at IS NULL AND void_entry_id IS NULL)
        OR (status = 'void' AND payment_number IS NOT NULL AND number_seq IS NOT NULL AND journal_entry_id IS NOT NULL
            AND posted_by IS NOT NULL AND posted_at IS NOT NULL AND voided_by IS NOT NULL AND voided_at IS NOT NULL
            AND void_reason IS NOT NULL AND void_entry_id IS NOT NULL)
    )
);

CREATE INDEX vendor_payments_company_date_idx ON partners.vendor_payments (company_id, payment_date DESC, id DESC);
CREATE INDEX vendor_payments_company_vendor_idx ON partners.vendor_payments (company_id, vendor_id, status);
SELECT public.enable_company_rls('partners.vendor_payments');

CREATE TABLE partners.payable_allocations (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    company_id uuid NOT NULL,
    vendor_id uuid NOT NULL,
    bill_id uuid NOT NULL,
    payment_id uuid,
    debit_note_id uuid,
    amount numeric(18,2) NOT NULL CHECK (amount > 0 AND amount <> 'NaN'::numeric),
    status text NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'active', 'reversed')),
    applied_on date NOT NULL CHECK (isfinite(applied_on)),
    reversed_on date CHECK (reversed_on IS NULL OR isfinite(reversed_on)),
    created_by uuid NOT NULL REFERENCES auth.users(id),
    created_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (company_id, id),
    FOREIGN KEY (company_id, vendor_id) REFERENCES partners.vendors (company_id, id),
    FOREIGN KEY (company_id, bill_id) REFERENCES partners.purchase_bills (company_id, id),
    FOREIGN KEY (company_id, payment_id) REFERENCES partners.vendor_payments (company_id, id) ON DELETE CASCADE,
    CHECK ((payment_id IS NOT NULL AND debit_note_id IS NULL) OR (payment_id IS NULL AND debit_note_id IS NOT NULL)),
    CHECK ((status = 'reversed' AND reversed_on IS NOT NULL) OR (status <> 'reversed' AND reversed_on IS NULL))
);

CREATE INDEX payable_allocations_company_bill_idx ON partners.payable_allocations (company_id, bill_id, status);
CREATE INDEX payable_allocations_company_payment_idx ON partners.payable_allocations (company_id, payment_id, status) WHERE payment_id IS NOT NULL;
SELECT public.enable_company_rls('partners.payable_allocations');

CREATE FUNCTION partners.guard_vendor_payment() RETURNS trigger
LANGUAGE plpgsql SET search_path = pg_catalog AS $$
BEGIN
    IF TG_OP = 'DELETE' THEN
        IF OLD.status <> 'draft' THEN
            RAISE EXCEPTION 'Posted or void vendor payments cannot be deleted' USING ERRCODE = '55000';
        END IF;
        RETURN OLD;
    END IF;

    IF TG_OP = 'UPDATE' THEN
        IF OLD.status = 'void' THEN
            RAISE EXCEPTION 'Void vendor payments cannot be changed' USING ERRCODE = '55000';
        END IF;
        IF OLD.status = 'posted' THEN
            IF NEW.status = 'void'
               AND (to_jsonb(NEW) - 'status' - 'voided_by' - 'voided_at' - 'void_reason' - 'void_entry_id' - 'updated_at')
                 = (to_jsonb(OLD) - 'status' - 'voided_by' - 'voided_at' - 'void_reason' - 'void_entry_id' - 'updated_at') THEN
                RETURN NEW;
            END IF;
            RAISE EXCEPTION 'Posted vendor payments cannot be changed' USING ERRCODE = '55000';
        END IF;
    END IF;

    RETURN NEW;
END;
$$;

REVOKE ALL ON FUNCTION partners.guard_vendor_payment() FROM PUBLIC;
CREATE TRIGGER vendor_payments_guard BEFORE UPDATE OR DELETE ON partners.vendor_payments
    FOR EACH ROW EXECUTE FUNCTION partners.guard_vendor_payment();

CREATE FUNCTION partners.guard_payable_allocation_limits() RETURNS trigger
LANGUAGE plpgsql SET search_path = pg_catalog AS $$
DECLARE
    bill_total numeric;
    bill_status text;
    bill_allocated numeric;
    pay_total numeric;
    pay_status text;
    pay_allocated numeric;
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

        SELECT COALESCE(sum(amount), 0) INTO pay_allocated
        FROM partners.payable_allocations
        WHERE company_id = NEW.company_id AND payment_id = NEW.payment_id AND status = 'active';
        IF pay_allocated > pay_total THEN
            RAISE EXCEPTION 'Active allocations exceed the vendor payment total settled'
                USING ERRCODE = '23514', CONSTRAINT = 'payable_allocation_exceeds_payment_total';
        END IF;
    END IF;

    RETURN NEW;
END;
$$;

REVOKE ALL ON FUNCTION partners.guard_payable_allocation_limits() FROM PUBLIC;
CREATE CONSTRAINT TRIGGER payable_allocations_balance_guard
    AFTER INSERT OR UPDATE ON partners.payable_allocations
    DEFERRABLE INITIALLY DEFERRED
    FOR EACH ROW EXECUTE FUNCTION partners.guard_payable_allocation_limits();

CREATE FUNCTION partners.guard_payable_allocation_delete() RETURNS trigger
LANGUAGE plpgsql SET search_path = pg_catalog AS $$
BEGIN
    IF OLD.status <> 'pending' THEN
        RAISE EXCEPTION 'Active or reversed payable allocations cannot be deleted' USING ERRCODE = '55000';
    END IF;
    RETURN OLD;
END;
$$;

REVOKE ALL ON FUNCTION partners.guard_payable_allocation_delete() FROM PUBLIC;
CREATE TRIGGER payable_allocations_delete_guard BEFORE DELETE ON partners.payable_allocations
    FOR EACH ROW EXECUTE FUNCTION partners.guard_payable_allocation_delete();

GRANT SELECT, DELETE ON partners.vendor_payments, partners.payable_allocations TO fin_app;
GRANT INSERT (
    company_id, vendor_id, payment_date, account_id, payment_method, reference,
    amount_paid, withholding_amount, total_settled, notes, created_by
) ON partners.vendor_payments TO fin_app;
GRANT UPDATE (
    vendor_id, payment_date, account_id, payment_method, reference,
    amount_paid, withholding_amount, total_settled, notes, version, updated_at,
    payment_number, number_seq, status, journal_entry_id, posted_by, posted_at,
    voided_by, voided_at, void_reason, void_entry_id
) ON partners.vendor_payments TO fin_app;
GRANT INSERT (
    company_id, vendor_id, bill_id, payment_id, debit_note_id, amount, status, applied_on, created_by
) ON partners.payable_allocations TO fin_app;
GRANT UPDATE (status, applied_on, reversed_on) ON partners.payable_allocations TO fin_app;

COMMIT;
