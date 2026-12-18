BEGIN;

CREATE TABLE partners.debit_notes (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    company_id uuid NOT NULL REFERENCES company.companies(id),
    vendor_id uuid NOT NULL,
    original_bill_id uuid,
    debit_note_number text,
    number_seq bigint CHECK (number_seq > 0),
    debit_note_date date NOT NULL CHECK (isfinite(debit_note_date)),
    reason text NOT NULL CHECK (length(btrim(reason)) BETWEEN 1 AND 500),
    status text NOT NULL DEFAULT 'draft' CHECK (status IN ('draft', 'posted', 'void')),
    vendor_reference text NOT NULL DEFAULT '' CHECK (length(vendor_reference) <= 100),
    notes text NOT NULL DEFAULT '' CHECK (length(notes) <= 2000),
    subtotal numeric(18,2) NOT NULL DEFAULT 0 CHECK (subtotal >= 0 AND subtotal <> 'NaN'::numeric),
    vat_total numeric(18,2) NOT NULL DEFAULT 0 CHECK (vat_total >= 0 AND vat_total <> 'NaN'::numeric),
    total numeric(18,2) NOT NULL DEFAULT 0 CHECK (total >= 0 AND total <> 'NaN'::numeric),
    journal_entry_id uuid,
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
    UNIQUE (company_id, debit_note_number),
    UNIQUE (company_id, number_seq),
    FOREIGN KEY (company_id, vendor_id) REFERENCES partners.vendors (company_id, id),
    FOREIGN KEY (company_id, original_bill_id) REFERENCES partners.purchase_bills (company_id, id),
    FOREIGN KEY (company_id, journal_entry_id) REFERENCES accounting.journal_entries (company_id, id),
    FOREIGN KEY (company_id, void_entry_id) REFERENCES accounting.journal_entries (company_id, id),
    CHECK (
        (status = 'draft' AND debit_note_number IS NULL AND number_seq IS NULL AND journal_entry_id IS NULL
            AND posted_by IS NULL AND posted_at IS NULL AND voided_by IS NULL AND voided_at IS NULL AND void_entry_id IS NULL)
        OR (status = 'posted' AND debit_note_number IS NOT NULL AND number_seq IS NOT NULL AND journal_entry_id IS NOT NULL
            AND posted_by IS NOT NULL AND posted_at IS NOT NULL AND voided_by IS NULL AND voided_at IS NULL AND void_entry_id IS NULL)
        OR (status = 'void' AND debit_note_number IS NOT NULL AND number_seq IS NOT NULL AND journal_entry_id IS NOT NULL
            AND posted_by IS NOT NULL AND posted_at IS NOT NULL AND voided_by IS NOT NULL AND voided_at IS NOT NULL
            AND void_reason IS NOT NULL AND void_entry_id IS NOT NULL)
    )
);

CREATE INDEX debit_notes_company_date_idx ON partners.debit_notes (company_id, debit_note_date DESC, id DESC);
CREATE INDEX debit_notes_company_vendor_idx ON partners.debit_notes (company_id, vendor_id, status);
CREATE INDEX debit_notes_company_bill_idx ON partners.debit_notes (company_id, original_bill_id) WHERE original_bill_id IS NOT NULL;
SELECT public.enable_company_rls('partners.debit_notes');

CREATE TABLE partners.debit_note_lines (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    company_id uuid NOT NULL,
    debit_note_id uuid NOT NULL,
    line_number integer NOT NULL CHECK (line_number BETWEEN 1 AND 200),
    description text NOT NULL DEFAULT '' CHECK (length(description) <= 500),
    quantity numeric(18,4) NOT NULL CHECK (quantity > 0 AND quantity <> 'NaN'::numeric),
    unit_price numeric(18,4) NOT NULL CHECK (unit_price >= 0 AND unit_price <> 'NaN'::numeric),
    line_net numeric(18,2) NOT NULL CHECK (line_net >= 0 AND line_net <> 'NaN'::numeric),
    account_id uuid NOT NULL,
    tax_rate_id uuid,
    vat_amount numeric(18,2) NOT NULL DEFAULT 0 CHECK (vat_amount >= 0 AND vat_amount <> 'NaN'::numeric),
    line_total numeric(18,2) NOT NULL CHECK (line_total >= 0 AND line_total <> 'NaN'::numeric),
    UNIQUE (company_id, id),
    UNIQUE (debit_note_id, line_number),
    FOREIGN KEY (company_id, debit_note_id) REFERENCES partners.debit_notes (company_id, id) ON DELETE CASCADE,
    FOREIGN KEY (company_id, account_id) REFERENCES accounting.accounts (company_id, id),
    FOREIGN KEY (company_id, tax_rate_id) REFERENCES accounting.tax_rates (company_id, id)
);

CREATE INDEX debit_note_lines_company_dn_idx ON partners.debit_note_lines (company_id, debit_note_id);
SELECT public.enable_company_rls('partners.debit_note_lines');

ALTER TABLE partners.payable_allocations
    ADD FOREIGN KEY (company_id, debit_note_id) REFERENCES partners.debit_notes (company_id, id) ON DELETE CASCADE;
CREATE INDEX payable_allocations_company_debit_note_idx ON partners.payable_allocations (company_id, debit_note_id, status)
    WHERE debit_note_id IS NOT NULL;

CREATE FUNCTION partners.guard_debit_note() RETURNS trigger
LANGUAGE plpgsql SET search_path = pg_catalog AS $$
BEGIN
    IF TG_OP = 'DELETE' THEN
        IF OLD.status <> 'draft' THEN
            RAISE EXCEPTION 'Posted or void debit notes cannot be deleted' USING ERRCODE = '55000';
        END IF;
        RETURN OLD;
    END IF;

    IF TG_OP = 'UPDATE' THEN
        IF OLD.status = 'void' THEN
            RAISE EXCEPTION 'Void debit notes cannot be changed' USING ERRCODE = '55000';
        END IF;
        IF OLD.status = 'posted' THEN
            IF NEW.status = 'void'
               AND (to_jsonb(NEW) - 'status' - 'voided_by' - 'voided_at' - 'void_reason' - 'void_entry_id' - 'updated_at')
                 = (to_jsonb(OLD) - 'status' - 'voided_by' - 'voided_at' - 'void_reason' - 'void_entry_id' - 'updated_at') THEN
                RETURN NEW;
            END IF;
            RAISE EXCEPTION 'Posted debit notes cannot be changed' USING ERRCODE = '55000';
        END IF;
    END IF;

    RETURN NEW;
END;
$$;

REVOKE ALL ON FUNCTION partners.guard_debit_note() FROM PUBLIC;
CREATE TRIGGER debit_notes_guard BEFORE UPDATE OR DELETE ON partners.debit_notes
    FOR EACH ROW EXECUTE FUNCTION partners.guard_debit_note();

CREATE FUNCTION partners.guard_debit_note_line() RETURNS trigger
LANGUAGE plpgsql SET search_path = pg_catalog AS $$
DECLARE
    dn_status text;
    dn_company uuid;
    dn_id uuid;
BEGIN
    IF TG_OP = 'DELETE' THEN
        dn_company := OLD.company_id;
        dn_id := OLD.debit_note_id;
    ELSE
        dn_company := NEW.company_id;
        dn_id := NEW.debit_note_id;
    END IF;

    SELECT status INTO dn_status FROM partners.debit_notes
    WHERE company_id = dn_company AND id = dn_id;
    IF FOUND AND dn_status <> 'draft' THEN
        RAISE EXCEPTION 'Lines of posted or void debit notes cannot be changed' USING ERRCODE = '55000';
    END IF;

    IF TG_OP = 'DELETE' THEN
        RETURN OLD;
    END IF;
    RETURN NEW;
END;
$$;

REVOKE ALL ON FUNCTION partners.guard_debit_note_line() FROM PUBLIC;
CREATE TRIGGER debit_note_lines_guard BEFORE INSERT OR UPDATE OR DELETE ON partners.debit_note_lines
    FOR EACH ROW EXECUTE FUNCTION partners.guard_debit_note_line();

CREATE OR REPLACE FUNCTION partners.guard_payable_allocation_limits() RETURNS trigger
LANGUAGE plpgsql SET search_path = pg_catalog AS $$
DECLARE
    bill_total numeric;
    bill_status text;
    bill_allocated numeric;
    pay_total numeric;
    pay_status text;
    pay_allocated numeric;
    dn_total numeric;
    dn_status text;
    dn_allocated numeric;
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

    IF NEW.debit_note_id IS NOT NULL THEN
        SELECT total, status INTO dn_total, dn_status
        FROM partners.debit_notes
        WHERE company_id = NEW.company_id AND id = NEW.debit_note_id;
        IF NOT FOUND OR dn_status <> 'posted' THEN
            RAISE EXCEPTION 'Active debit note allocations require a posted debit note'
                USING ERRCODE = '23514', CONSTRAINT = 'payable_allocation_requires_posted_debit_note';
        END IF;

        SELECT COALESCE(sum(amount), 0) INTO dn_allocated
        FROM partners.payable_allocations
        WHERE company_id = NEW.company_id AND debit_note_id = NEW.debit_note_id AND status = 'active';
        IF dn_allocated > dn_total THEN
            RAISE EXCEPTION 'Active allocations exceed the debit note total'
                USING ERRCODE = '23514', CONSTRAINT = 'payable_allocation_exceeds_debit_note_total';
        END IF;
    END IF;

    RETURN NEW;
END;
$$;

GRANT SELECT, DELETE ON partners.debit_notes, partners.debit_note_lines TO fin_app;
GRANT INSERT (
    company_id, vendor_id, original_bill_id, debit_note_date, reason, vendor_reference, notes,
    subtotal, vat_total, total, created_by
) ON partners.debit_notes TO fin_app;
GRANT UPDATE (
    vendor_id, original_bill_id, debit_note_date, reason, vendor_reference, notes,
    subtotal, vat_total, total, version, updated_at,
    debit_note_number, number_seq, status, journal_entry_id, posted_by, posted_at,
    voided_by, voided_at, void_reason, void_entry_id
) ON partners.debit_notes TO fin_app;
GRANT INSERT (
    company_id, debit_note_id, line_number, description, quantity, unit_price, line_net,
    account_id, tax_rate_id, vat_amount, line_total
) ON partners.debit_note_lines TO fin_app;

COMMIT;
