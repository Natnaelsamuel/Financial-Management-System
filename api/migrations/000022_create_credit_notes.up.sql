BEGIN;

CREATE TABLE partners.credit_notes (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    company_id uuid NOT NULL REFERENCES company.companies(id),
    customer_id uuid NOT NULL,
    original_invoice_id uuid,
    credit_note_number text,
    number_seq bigint CHECK (number_seq > 0),
    credit_note_date date NOT NULL CHECK (isfinite(credit_note_date)),
    reason text NOT NULL CHECK (length(btrim(reason)) BETWEEN 1 AND 500),
    status text NOT NULL DEFAULT 'draft' CHECK (status IN ('draft', 'posted', 'void')),
    reference text NOT NULL DEFAULT '' CHECK (length(reference) <= 100),
    notes text NOT NULL DEFAULT '' CHECK (length(notes) <= 2000),
    subtotal numeric(18,2) NOT NULL DEFAULT 0 CHECK (subtotal >= 0 AND subtotal <> 'NaN'::numeric),
    vat_total numeric(18,2) NOT NULL DEFAULT 0 CHECK (vat_total >= 0 AND vat_total <> 'NaN'::numeric),
    total numeric(18,2) NOT NULL DEFAULT 0 CHECK (total >= 0 AND total <> 'NaN'::numeric),
    journal_entry_id uuid,
    is_opening boolean NOT NULL DEFAULT false,
    external_number text,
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
    UNIQUE (company_id, credit_note_number),
    UNIQUE (company_id, number_seq),
    FOREIGN KEY (company_id, customer_id) REFERENCES partners.customers (company_id, id),
    FOREIGN KEY (company_id, original_invoice_id) REFERENCES partners.sales_invoices (company_id, id),
    FOREIGN KEY (company_id, journal_entry_id) REFERENCES accounting.journal_entries (company_id, id),
    FOREIGN KEY (company_id, void_entry_id) REFERENCES accounting.journal_entries (company_id, id),
    CHECK (
        (status = 'draft' AND credit_note_number IS NULL AND number_seq IS NULL AND journal_entry_id IS NULL
            AND posted_by IS NULL AND posted_at IS NULL AND voided_by IS NULL AND voided_at IS NULL AND void_entry_id IS NULL)
        OR (status = 'posted' AND credit_note_number IS NOT NULL AND number_seq IS NOT NULL AND journal_entry_id IS NOT NULL
            AND posted_by IS NOT NULL AND posted_at IS NOT NULL AND voided_by IS NULL AND voided_at IS NULL AND void_entry_id IS NULL)
        OR (status = 'void' AND credit_note_number IS NOT NULL AND number_seq IS NOT NULL AND journal_entry_id IS NOT NULL
            AND posted_by IS NOT NULL AND posted_at IS NOT NULL AND voided_by IS NOT NULL AND voided_at IS NOT NULL
            AND void_reason IS NOT NULL AND void_entry_id IS NOT NULL)
    )
);

CREATE INDEX credit_notes_company_date_idx ON partners.credit_notes (company_id, credit_note_date DESC, id DESC);
CREATE INDEX credit_notes_company_customer_idx ON partners.credit_notes (company_id, customer_id, status);
CREATE INDEX credit_notes_company_invoice_idx ON partners.credit_notes (company_id, original_invoice_id) WHERE original_invoice_id IS NOT NULL;
SELECT public.enable_company_rls('partners.credit_notes');

CREATE TABLE partners.credit_note_lines (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    company_id uuid NOT NULL,
    credit_note_id uuid NOT NULL,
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
    UNIQUE (credit_note_id, line_number),
    FOREIGN KEY (company_id, credit_note_id) REFERENCES partners.credit_notes (company_id, id) ON DELETE CASCADE,
    FOREIGN KEY (company_id, account_id) REFERENCES accounting.accounts (company_id, id),
    FOREIGN KEY (company_id, tax_rate_id) REFERENCES accounting.tax_rates (company_id, id)
);

CREATE INDEX credit_note_lines_company_cn_idx ON partners.credit_note_lines (company_id, credit_note_id);
SELECT public.enable_company_rls('partners.credit_note_lines');

ALTER TABLE partners.allocations
    ADD FOREIGN KEY (company_id, credit_note_id) REFERENCES partners.credit_notes (company_id, id) ON DELETE CASCADE;
CREATE INDEX allocations_company_credit_note_idx ON partners.allocations (company_id, credit_note_id, status)
    WHERE credit_note_id IS NOT NULL;

CREATE FUNCTION partners.guard_credit_note() RETURNS trigger
LANGUAGE plpgsql SET search_path = pg_catalog AS $$
BEGIN
    IF TG_OP = 'DELETE' THEN
        IF OLD.status <> 'draft' THEN
            RAISE EXCEPTION 'Posted or void credit notes cannot be deleted' USING ERRCODE = '55000';
        END IF;
        RETURN OLD;
    END IF;

    IF TG_OP = 'UPDATE' THEN
        IF OLD.status = 'void' THEN
            RAISE EXCEPTION 'Void credit notes cannot be changed' USING ERRCODE = '55000';
        END IF;
        IF OLD.status = 'posted' THEN
            IF NEW.status = 'void'
               AND (to_jsonb(NEW) - 'status' - 'voided_by' - 'voided_at' - 'void_reason' - 'void_entry_id' - 'updated_at')
                 = (to_jsonb(OLD) - 'status' - 'voided_by' - 'voided_at' - 'void_reason' - 'void_entry_id' - 'updated_at') THEN
                RETURN NEW;
            END IF;
            RAISE EXCEPTION 'Posted credit notes cannot be changed' USING ERRCODE = '55000';
        END IF;
    END IF;

    RETURN NEW;
END;
$$;

REVOKE ALL ON FUNCTION partners.guard_credit_note() FROM PUBLIC;
CREATE TRIGGER credit_notes_guard BEFORE UPDATE OR DELETE ON partners.credit_notes
    FOR EACH ROW EXECUTE FUNCTION partners.guard_credit_note();

CREATE FUNCTION partners.guard_credit_note_line() RETURNS trigger
LANGUAGE plpgsql SET search_path = pg_catalog AS $$
DECLARE
    cn_status text;
    cn_company uuid;
    cn_id uuid;
BEGIN
    IF TG_OP = 'DELETE' THEN
        cn_company := OLD.company_id;
        cn_id := OLD.credit_note_id;
    ELSE
        cn_company := NEW.company_id;
        cn_id := NEW.credit_note_id;
    END IF;

    SELECT status INTO cn_status FROM partners.credit_notes
    WHERE company_id = cn_company AND id = cn_id;
    IF FOUND AND cn_status <> 'draft' THEN
        RAISE EXCEPTION 'Lines of posted or void credit notes cannot be changed' USING ERRCODE = '55000';
    END IF;

    IF TG_OP = 'DELETE' THEN
        RETURN OLD;
    END IF;
    RETURN NEW;
END;
$$;

REVOKE ALL ON FUNCTION partners.guard_credit_note_line() FROM PUBLIC;
CREATE TRIGGER credit_note_lines_guard BEFORE INSERT OR UPDATE OR DELETE ON partners.credit_note_lines
    FOR EACH ROW EXECUTE FUNCTION partners.guard_credit_note_line();

CREATE OR REPLACE FUNCTION partners.guard_allocation_limits() RETURNS trigger
LANGUAGE plpgsql SET search_path = pg_catalog AS $$
DECLARE
    inv_total numeric;
    inv_status text;
    inv_allocated numeric;
    rct_total numeric;
    rct_status text;
    rct_allocated numeric;
    cn_total numeric;
    cn_status text;
    cn_allocated numeric;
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

    IF NEW.credit_note_id IS NOT NULL THEN
        SELECT total, status INTO cn_total, cn_status
        FROM partners.credit_notes
        WHERE company_id = NEW.company_id AND id = NEW.credit_note_id;
        IF NOT FOUND OR cn_status <> 'posted' THEN
            RAISE EXCEPTION 'Active credit note allocations require a posted credit note'
                USING ERRCODE = '23514', CONSTRAINT = 'allocation_requires_posted_credit_note';
        END IF;

        SELECT COALESCE(sum(amount), 0) INTO cn_allocated
        FROM partners.allocations
        WHERE company_id = NEW.company_id AND credit_note_id = NEW.credit_note_id AND status = 'active';
        IF cn_allocated > cn_total THEN
            RAISE EXCEPTION 'Active allocations exceed the credit note total'
                USING ERRCODE = '23514', CONSTRAINT = 'allocation_exceeds_credit_note_total';
        END IF;
    END IF;

    RETURN NEW;
END;
$$;

GRANT SELECT, DELETE ON partners.credit_notes, partners.credit_note_lines TO fin_app;
GRANT INSERT (
    company_id, customer_id, original_invoice_id, credit_note_date, reason, reference, notes,
    subtotal, vat_total, total, created_by
) ON partners.credit_notes TO fin_app;
GRANT UPDATE (
    customer_id, original_invoice_id, credit_note_date, reason, reference, notes,
    subtotal, vat_total, total, version, updated_at,
    credit_note_number, number_seq, status, journal_entry_id, posted_by, posted_at,
    voided_by, voided_at, void_reason, void_entry_id
) ON partners.credit_notes TO fin_app;
GRANT INSERT (
    company_id, credit_note_id, line_number, description, quantity, unit_price, line_net,
    account_id, tax_rate_id, vat_amount, line_total
) ON partners.credit_note_lines TO fin_app;

COMMIT;
