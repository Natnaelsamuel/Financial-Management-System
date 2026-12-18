BEGIN;

CREATE TABLE partners.purchase_bills (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    company_id uuid NOT NULL REFERENCES company.companies(id),
    vendor_id uuid NOT NULL,
    bill_number text,
    number_seq bigint CHECK (number_seq > 0),
    vendor_invoice_number text NOT NULL CHECK (length(btrim(vendor_invoice_number)) BETWEEN 1 AND 100),
    bill_date date NOT NULL CHECK (isfinite(bill_date)),
    due_date date NOT NULL CHECK (isfinite(due_date) AND due_date >= bill_date),
    status text NOT NULL DEFAULT 'draft' CHECK (status IN ('draft', 'posted', 'void')),
    notes text NOT NULL DEFAULT '' CHECK (length(notes) <= 2000),
    subtotal numeric(18,2) NOT NULL DEFAULT 0 CHECK (subtotal >= 0 AND subtotal <> 'NaN'::numeric),
    vat_total numeric(18,2) NOT NULL DEFAULT 0 CHECK (vat_total >= 0 AND vat_total <> 'NaN'::numeric),
    total numeric(18,2) NOT NULL DEFAULT 0 CHECK (total >= 0 AND total <> 'NaN'::numeric),
    journal_entry_id uuid,
    is_opening boolean NOT NULL DEFAULT false,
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
    UNIQUE (company_id, bill_number),
    UNIQUE (company_id, number_seq),
    FOREIGN KEY (company_id, vendor_id) REFERENCES partners.vendors (company_id, id),
    FOREIGN KEY (company_id, journal_entry_id) REFERENCES accounting.journal_entries (company_id, id),
    FOREIGN KEY (company_id, void_entry_id) REFERENCES accounting.journal_entries (company_id, id),
    CHECK (
        (status = 'draft' AND bill_number IS NULL AND number_seq IS NULL AND journal_entry_id IS NULL
            AND posted_by IS NULL AND posted_at IS NULL AND voided_by IS NULL AND voided_at IS NULL AND void_entry_id IS NULL)
        OR (status = 'posted' AND bill_number IS NOT NULL AND number_seq IS NOT NULL AND (journal_entry_id IS NOT NULL OR is_opening = true)
            AND posted_by IS NOT NULL AND posted_at IS NOT NULL AND voided_by IS NULL AND voided_at IS NULL AND void_entry_id IS NULL)
        OR (status = 'void' AND bill_number IS NOT NULL AND number_seq IS NOT NULL AND journal_entry_id IS NOT NULL
            AND posted_by IS NOT NULL AND posted_at IS NOT NULL AND voided_by IS NOT NULL AND voided_at IS NOT NULL
            AND void_reason IS NOT NULL AND void_entry_id IS NOT NULL)
    )
);

CREATE INDEX purchase_bills_company_date_idx ON partners.purchase_bills (company_id, bill_date DESC, id DESC);
CREATE INDEX purchase_bills_company_vendor_idx ON partners.purchase_bills (company_id, vendor_id, status);
CREATE UNIQUE INDEX purchase_bills_vendor_invoice_key
    ON partners.purchase_bills (company_id, vendor_id, lower(btrim(vendor_invoice_number)))
    WHERE status <> 'void';
SELECT public.enable_company_rls('partners.purchase_bills');

CREATE TABLE partners.purchase_bill_lines (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    company_id uuid NOT NULL,
    bill_id uuid NOT NULL,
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
    UNIQUE (bill_id, line_number),
    FOREIGN KEY (company_id, bill_id) REFERENCES partners.purchase_bills (company_id, id) ON DELETE CASCADE,
    FOREIGN KEY (company_id, account_id) REFERENCES accounting.accounts (company_id, id),
    FOREIGN KEY (company_id, tax_rate_id) REFERENCES accounting.tax_rates (company_id, id)
);

CREATE INDEX purchase_bill_lines_company_bill_idx ON partners.purchase_bill_lines (company_id, bill_id);
SELECT public.enable_company_rls('partners.purchase_bill_lines');

CREATE FUNCTION partners.guard_purchase_bill() RETURNS trigger
LANGUAGE plpgsql SET search_path = pg_catalog AS $$
BEGIN
    IF TG_OP = 'DELETE' THEN
        IF OLD.status <> 'draft' THEN
            RAISE EXCEPTION 'Posted or void purchase bills cannot be deleted' USING ERRCODE = '55000';
        END IF;
        RETURN OLD;
    END IF;

    IF TG_OP = 'UPDATE' THEN
        IF OLD.status = 'void' THEN
            RAISE EXCEPTION 'Void purchase bills cannot be changed' USING ERRCODE = '55000';
        END IF;
        IF OLD.status = 'posted' THEN
            IF NEW.status = 'void'
               AND (to_jsonb(NEW) - 'status' - 'voided_by' - 'voided_at' - 'void_reason' - 'void_entry_id' - 'updated_at')
                 = (to_jsonb(OLD) - 'status' - 'voided_by' - 'voided_at' - 'void_reason' - 'void_entry_id' - 'updated_at') THEN
                RETURN NEW;
            END IF;
            RAISE EXCEPTION 'Posted purchase bills cannot be changed' USING ERRCODE = '55000';
        END IF;
    END IF;

    RETURN NEW;
END;
$$;

REVOKE ALL ON FUNCTION partners.guard_purchase_bill() FROM PUBLIC;
CREATE TRIGGER purchase_bills_guard BEFORE UPDATE OR DELETE ON partners.purchase_bills
    FOR EACH ROW EXECUTE FUNCTION partners.guard_purchase_bill();

CREATE FUNCTION partners.guard_purchase_bill_line() RETURNS trigger
LANGUAGE plpgsql SET search_path = pg_catalog AS $$
DECLARE
    bill_status text;
    bill_company uuid;
    b_id uuid;
BEGIN
    IF TG_OP = 'DELETE' THEN
        bill_company := OLD.company_id;
        b_id := OLD.bill_id;
    ELSE
        bill_company := NEW.company_id;
        b_id := NEW.bill_id;
    END IF;

    SELECT status INTO bill_status FROM partners.purchase_bills
    WHERE company_id = bill_company AND id = b_id;
    IF FOUND AND bill_status <> 'draft' THEN
        RAISE EXCEPTION 'Lines of posted or void purchase bills cannot be changed' USING ERRCODE = '55000';
    END IF;

    IF TG_OP = 'DELETE' THEN
        RETURN OLD;
    END IF;
    RETURN NEW;
END;
$$;

REVOKE ALL ON FUNCTION partners.guard_purchase_bill_line() FROM PUBLIC;
CREATE TRIGGER purchase_bill_lines_guard BEFORE INSERT OR UPDATE OR DELETE ON partners.purchase_bill_lines
    FOR EACH ROW EXECUTE FUNCTION partners.guard_purchase_bill_line();

GRANT SELECT, DELETE ON partners.purchase_bills, partners.purchase_bill_lines TO fin_app;
GRANT INSERT (
    company_id, vendor_id, vendor_invoice_number, bill_date, due_date, notes, subtotal, vat_total, total, is_opening, created_by
) ON partners.purchase_bills TO fin_app;
GRANT UPDATE (
    vendor_id, vendor_invoice_number, bill_date, due_date, notes, subtotal, vat_total, total, version, updated_at,
    bill_number, number_seq, status, journal_entry_id, posted_by, posted_at,
    voided_by, voided_at, void_reason, void_entry_id
) ON partners.purchase_bills TO fin_app;
GRANT INSERT (
    company_id, bill_id, line_number, description, quantity, unit_price, line_net, account_id, tax_rate_id, vat_amount, line_total
) ON partners.purchase_bill_lines TO fin_app;

COMMIT;
