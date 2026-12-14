BEGIN;

CREATE TABLE partners.sales_invoices (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    company_id uuid NOT NULL REFERENCES company.companies(id),
    customer_id uuid NOT NULL,
    invoice_number text,
    number_seq bigint CHECK (number_seq > 0),
    invoice_date date NOT NULL CHECK (isfinite(invoice_date)),
    due_date date NOT NULL CHECK (isfinite(due_date) AND due_date >= invoice_date),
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
    UNIQUE (company_id, invoice_number),
    UNIQUE (company_id, number_seq),
    FOREIGN KEY (company_id, customer_id) REFERENCES partners.customers (company_id, id),
    FOREIGN KEY (company_id, journal_entry_id) REFERENCES accounting.journal_entries (company_id, id),
    FOREIGN KEY (company_id, void_entry_id) REFERENCES accounting.journal_entries (company_id, id),
    CHECK (
        (status = 'draft' AND invoice_number IS NULL AND number_seq IS NULL AND journal_entry_id IS NULL
            AND posted_by IS NULL AND posted_at IS NULL AND voided_by IS NULL AND voided_at IS NULL AND void_entry_id IS NULL)
        OR (status = 'posted' AND invoice_number IS NOT NULL AND number_seq IS NOT NULL AND journal_entry_id IS NOT NULL
            AND posted_by IS NOT NULL AND posted_at IS NOT NULL AND voided_by IS NULL AND voided_at IS NULL AND void_entry_id IS NULL)
        OR (status = 'void' AND invoice_number IS NOT NULL AND number_seq IS NOT NULL AND journal_entry_id IS NOT NULL
            AND posted_by IS NOT NULL AND posted_at IS NOT NULL AND voided_by IS NOT NULL AND voided_at IS NOT NULL
            AND void_reason IS NOT NULL AND void_entry_id IS NOT NULL)
    )
);

CREATE INDEX sales_invoices_company_date_idx ON partners.sales_invoices (company_id, invoice_date DESC, id DESC);
CREATE INDEX sales_invoices_company_customer_idx ON partners.sales_invoices (company_id, customer_id, status);
SELECT public.enable_company_rls('partners.sales_invoices');

CREATE TABLE partners.sales_invoice_lines (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    company_id uuid NOT NULL,
    invoice_id uuid NOT NULL,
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
    UNIQUE (invoice_id, line_number),
    FOREIGN KEY (company_id, invoice_id) REFERENCES partners.sales_invoices (company_id, id) ON DELETE CASCADE,
    FOREIGN KEY (company_id, account_id) REFERENCES accounting.accounts (company_id, id),
    FOREIGN KEY (company_id, tax_rate_id) REFERENCES accounting.tax_rates (company_id, id)
);

CREATE INDEX sales_invoice_lines_company_invoice_idx ON partners.sales_invoice_lines (company_id, invoice_id);
SELECT public.enable_company_rls('partners.sales_invoice_lines');

CREATE FUNCTION partners.guard_sales_invoice() RETURNS trigger
LANGUAGE plpgsql SET search_path = pg_catalog AS $$
BEGIN
    IF TG_OP = 'DELETE' THEN
        IF OLD.status <> 'draft' THEN
            RAISE EXCEPTION 'Posted or void sales invoices cannot be deleted' USING ERRCODE = '55000';
        END IF;
        RETURN OLD;
    END IF;

    IF TG_OP = 'UPDATE' THEN
        IF OLD.status = 'void' THEN
            RAISE EXCEPTION 'Void sales invoices cannot be changed' USING ERRCODE = '55000';
        END IF;
        IF OLD.status = 'posted' THEN
            IF NEW.status = 'void'
               AND (to_jsonb(NEW) - 'status' - 'voided_by' - 'voided_at' - 'void_reason' - 'void_entry_id' - 'updated_at')
                 = (to_jsonb(OLD) - 'status' - 'voided_by' - 'voided_at' - 'void_reason' - 'void_entry_id' - 'updated_at') THEN
                RETURN NEW;
            END IF;
            RAISE EXCEPTION 'Posted sales invoices cannot be changed' USING ERRCODE = '55000';
        END IF;
    END IF;

    RETURN NEW;
END;
$$;

REVOKE ALL ON FUNCTION partners.guard_sales_invoice() FROM PUBLIC;
CREATE TRIGGER sales_invoices_guard BEFORE UPDATE OR DELETE ON partners.sales_invoices
    FOR EACH ROW EXECUTE FUNCTION partners.guard_sales_invoice();

CREATE FUNCTION partners.guard_sales_invoice_line() RETURNS trigger
LANGUAGE plpgsql SET search_path = pg_catalog AS $$
DECLARE
    inv_status text;
    inv_company uuid;
    inv_id uuid;
BEGIN
    IF TG_OP = 'DELETE' THEN
        inv_company := OLD.company_id;
        inv_id := OLD.invoice_id;
    ELSE
        inv_company := NEW.company_id;
        inv_id := NEW.invoice_id;
    END IF;

    SELECT status INTO inv_status FROM partners.sales_invoices
    WHERE company_id = inv_company AND id = inv_id;
    IF FOUND AND inv_status <> 'draft' THEN
        RAISE EXCEPTION 'Lines of posted or void sales invoices cannot be changed' USING ERRCODE = '55000';
    END IF;

    IF TG_OP = 'DELETE' THEN
        RETURN OLD;
    END IF;
    RETURN NEW;
END;
$$;

REVOKE ALL ON FUNCTION partners.guard_sales_invoice_line() FROM PUBLIC;
CREATE TRIGGER sales_invoice_lines_guard BEFORE INSERT OR UPDATE OR DELETE ON partners.sales_invoice_lines
    FOR EACH ROW EXECUTE FUNCTION partners.guard_sales_invoice_line();

GRANT SELECT, DELETE ON partners.sales_invoices, partners.sales_invoice_lines TO fin_app;
GRANT INSERT (
    company_id, customer_id, invoice_date, due_date, reference, notes, subtotal, vat_total, total, created_by
) ON partners.sales_invoices TO fin_app;
GRANT UPDATE (
    customer_id, invoice_date, due_date, reference, notes, subtotal, vat_total, total, version, updated_at,
    invoice_number, number_seq, status, journal_entry_id, posted_by, posted_at,
    voided_by, voided_at, void_reason, void_entry_id
) ON partners.sales_invoices TO fin_app;
GRANT INSERT (
    company_id, invoice_id, line_number, description, quantity, unit_price, line_net, account_id, tax_rate_id, vat_amount, line_total
) ON partners.sales_invoice_lines TO fin_app;
GRANT INSERT (source_id) ON accounting.journal_entries TO fin_app;

COMMIT;
