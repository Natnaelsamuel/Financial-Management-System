BEGIN;

CREATE TABLE partners.receipts (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    company_id uuid NOT NULL REFERENCES company.companies(id),
    customer_id uuid NOT NULL,
    receipt_number text,
    number_seq bigint CHECK (number_seq > 0),
    receipt_date date NOT NULL CHECK (isfinite(receipt_date)),
    account_id uuid NOT NULL,
    payment_method text NOT NULL CHECK (payment_method IN ('cash', 'bank_transfer', 'cheque', 'mobile_money', 'other')),
    reference text NOT NULL DEFAULT '' CHECK (length(reference) <= 100),
    amount_received numeric(18,2) NOT NULL CHECK (amount_received >= 0 AND amount_received <> 'NaN'::numeric),
    withholding_amount numeric(18,2) NOT NULL DEFAULT 0 CHECK (withholding_amount >= 0 AND withholding_amount <> 'NaN'::numeric),
    total_settled numeric(18,2) NOT NULL CHECK (total_settled > 0 AND total_settled = amount_received + withholding_amount AND total_settled <> 'NaN'::numeric),
    force_withholding boolean NOT NULL DEFAULT false,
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
    UNIQUE (company_id, receipt_number),
    UNIQUE (company_id, number_seq),
    FOREIGN KEY (company_id, customer_id) REFERENCES partners.customers (company_id, id),
    FOREIGN KEY (company_id, account_id) REFERENCES accounting.accounts (company_id, id),
    FOREIGN KEY (company_id, journal_entry_id) REFERENCES accounting.journal_entries (company_id, id),
    FOREIGN KEY (company_id, void_entry_id) REFERENCES accounting.journal_entries (company_id, id),
    CHECK (
        (status = 'draft' AND receipt_number IS NULL AND number_seq IS NULL AND journal_entry_id IS NULL
            AND posted_by IS NULL AND posted_at IS NULL AND voided_by IS NULL AND voided_at IS NULL AND void_entry_id IS NULL)
        OR (status = 'posted' AND receipt_number IS NOT NULL AND number_seq IS NOT NULL AND journal_entry_id IS NOT NULL
            AND posted_by IS NOT NULL AND posted_at IS NOT NULL AND voided_by IS NULL AND voided_at IS NULL AND void_entry_id IS NULL)
        OR (status = 'void' AND receipt_number IS NOT NULL AND number_seq IS NOT NULL AND journal_entry_id IS NOT NULL
            AND posted_by IS NOT NULL AND posted_at IS NOT NULL AND voided_by IS NOT NULL AND voided_at IS NOT NULL
            AND void_reason IS NOT NULL AND void_entry_id IS NOT NULL)
    )
);

CREATE INDEX receipts_company_date_idx ON partners.receipts (company_id, receipt_date DESC, id DESC);
CREATE INDEX receipts_company_customer_idx ON partners.receipts (company_id, customer_id, status);
SELECT public.enable_company_rls('partners.receipts');

CREATE TABLE partners.allocations (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    company_id uuid NOT NULL,
    customer_id uuid NOT NULL,
    invoice_id uuid NOT NULL,
    receipt_id uuid,
    credit_note_id uuid,
    amount numeric(18,2) NOT NULL CHECK (amount > 0 AND amount <> 'NaN'::numeric),
    status text NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'active', 'reversed')),
    applied_on date NOT NULL CHECK (isfinite(applied_on)),
    reversed_on date CHECK (reversed_on IS NULL OR isfinite(reversed_on)),
    created_by uuid NOT NULL REFERENCES auth.users(id),
    created_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (company_id, id),
    FOREIGN KEY (company_id, customer_id) REFERENCES partners.customers (company_id, id),
    FOREIGN KEY (company_id, invoice_id) REFERENCES partners.sales_invoices (company_id, id),
    FOREIGN KEY (company_id, receipt_id) REFERENCES partners.receipts (company_id, id) ON DELETE CASCADE,
    CHECK ((receipt_id IS NOT NULL AND credit_note_id IS NULL) OR (receipt_id IS NULL AND credit_note_id IS NOT NULL)),
    CHECK ((status = 'reversed' AND reversed_on IS NOT NULL) OR (status <> 'reversed' AND reversed_on IS NULL))
);

CREATE INDEX allocations_company_invoice_idx ON partners.allocations (company_id, invoice_id, status);
CREATE INDEX allocations_company_receipt_idx ON partners.allocations (company_id, receipt_id, status) WHERE receipt_id IS NOT NULL;
SELECT public.enable_company_rls('partners.allocations');

CREATE FUNCTION partners.guard_receipt() RETURNS trigger
LANGUAGE plpgsql SET search_path = pg_catalog AS $$
BEGIN
    IF TG_OP = 'DELETE' THEN
        IF OLD.status <> 'draft' THEN
            RAISE EXCEPTION 'Posted or void receipts cannot be deleted' USING ERRCODE = '55000';
        END IF;
        RETURN OLD;
    END IF;

    IF TG_OP = 'UPDATE' THEN
        IF OLD.status = 'void' THEN
            RAISE EXCEPTION 'Void receipts cannot be changed' USING ERRCODE = '55000';
        END IF;
        IF OLD.status = 'posted' THEN
            IF NEW.status = 'void'
               AND (to_jsonb(NEW) - 'status' - 'voided_by' - 'voided_at' - 'void_reason' - 'void_entry_id' - 'updated_at')
                 = (to_jsonb(OLD) - 'status' - 'voided_by' - 'voided_at' - 'void_reason' - 'void_entry_id' - 'updated_at') THEN
                RETURN NEW;
            END IF;
            RAISE EXCEPTION 'Posted receipts cannot be changed' USING ERRCODE = '55000';
        END IF;
    END IF;

    RETURN NEW;
END;
$$;

REVOKE ALL ON FUNCTION partners.guard_receipt() FROM PUBLIC;
CREATE TRIGGER receipts_guard BEFORE UPDATE OR DELETE ON partners.receipts
    FOR EACH ROW EXECUTE FUNCTION partners.guard_receipt();

CREATE FUNCTION partners.guard_allocation_limits() RETURNS trigger
LANGUAGE plpgsql SET search_path = pg_catalog AS $$
DECLARE
    inv_total numeric;
    inv_status text;
    inv_allocated numeric;
    rct_total numeric;
    rct_status text;
    rct_allocated numeric;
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

        SELECT COALESCE(sum(amount), 0) INTO rct_allocated
        FROM partners.allocations
        WHERE company_id = NEW.company_id AND receipt_id = NEW.receipt_id AND status = 'active';
        IF rct_allocated > rct_total THEN
            RAISE EXCEPTION 'Active allocations exceed the receipt total settled'
                USING ERRCODE = '23514', CONSTRAINT = 'allocation_exceeds_receipt_total';
        END IF;
    END IF;

    RETURN NEW;
END;
$$;

REVOKE ALL ON FUNCTION partners.guard_allocation_limits() FROM PUBLIC;
CREATE CONSTRAINT TRIGGER allocations_balance_guard
    AFTER INSERT OR UPDATE ON partners.allocations
    DEFERRABLE INITIALLY DEFERRED
    FOR EACH ROW EXECUTE FUNCTION partners.guard_allocation_limits();

CREATE FUNCTION partners.guard_allocation_delete() RETURNS trigger
LANGUAGE plpgsql SET search_path = pg_catalog AS $$
BEGIN
    IF OLD.status <> 'pending' THEN
        RAISE EXCEPTION 'Active or reversed allocations cannot be deleted' USING ERRCODE = '55000';
    END IF;
    RETURN OLD;
END;
$$;

REVOKE ALL ON FUNCTION partners.guard_allocation_delete() FROM PUBLIC;
CREATE TRIGGER allocations_delete_guard BEFORE DELETE ON partners.allocations
    FOR EACH ROW EXECUTE FUNCTION partners.guard_allocation_delete();

GRANT SELECT, DELETE ON partners.receipts, partners.allocations TO fin_app;
GRANT INSERT (
    company_id, customer_id, receipt_date, account_id, payment_method, reference,
    amount_received, withholding_amount, total_settled, force_withholding, notes, created_by
) ON partners.receipts TO fin_app;
GRANT UPDATE (
    customer_id, receipt_date, account_id, payment_method, reference,
    amount_received, withholding_amount, total_settled, force_withholding, notes, version, updated_at,
    receipt_number, number_seq, status, journal_entry_id, posted_by, posted_at,
    voided_by, voided_at, void_reason, void_entry_id
) ON partners.receipts TO fin_app;
GRANT INSERT (
    company_id, customer_id, invoice_id, receipt_id, credit_note_id, amount, status, applied_on, created_by
) ON partners.allocations TO fin_app;
GRANT UPDATE (status, applied_on, reversed_on) ON partners.allocations TO fin_app;

COMMIT;
