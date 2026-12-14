BEGIN;

CREATE FUNCTION partners.guard_document_batch_assignment() RETURNS trigger
LANGUAGE plpgsql SET search_path = pg_catalog AS $$
DECLARE
    batch_status text;
BEGIN
    IF NEW.batch_id IS NOT NULL AND (TG_OP = 'INSERT' OR OLD.batch_id IS DISTINCT FROM NEW.batch_id) THEN
        SELECT b.status INTO batch_status
        FROM accounting.journal_batches b
        WHERE b.company_id = NEW.company_id AND b.id = NEW.batch_id
        FOR SHARE;
        IF FOUND AND (batch_status <> 'open' OR NEW.status <> 'draft') THEN
            RAISE EXCEPTION 'Batch assignment requires a draft document and an open batch' USING ERRCODE = '55000';
        END IF;
    END IF;
    RETURN NEW;
END;
$$;

REVOKE ALL ON FUNCTION partners.guard_document_batch_assignment() FROM PUBLIC;

ALTER TABLE partners.sales_invoices
    ADD COLUMN batch_id uuid,
    ADD FOREIGN KEY (company_id, batch_id) REFERENCES accounting.journal_batches (company_id, id);
CREATE INDEX sales_invoices_company_batch_idx
    ON partners.sales_invoices (company_id, batch_id, created_at, id)
    WHERE batch_id IS NOT NULL;
GRANT INSERT (batch_id), UPDATE (batch_id) ON partners.sales_invoices TO fin_app;
CREATE TRIGGER sales_invoices_batch_guard
    BEFORE INSERT OR UPDATE OF batch_id ON partners.sales_invoices
    FOR EACH ROW EXECUTE FUNCTION partners.guard_document_batch_assignment();

ALTER TABLE partners.receipts
    ADD COLUMN batch_id uuid,
    ADD FOREIGN KEY (company_id, batch_id) REFERENCES accounting.journal_batches (company_id, id);
CREATE INDEX receipts_company_batch_idx
    ON partners.receipts (company_id, batch_id, created_at, id)
    WHERE batch_id IS NOT NULL;
GRANT INSERT (batch_id), UPDATE (batch_id) ON partners.receipts TO fin_app;
CREATE TRIGGER receipts_batch_guard
    BEFORE INSERT OR UPDATE OF batch_id ON partners.receipts
    FOR EACH ROW EXECUTE FUNCTION partners.guard_document_batch_assignment();

ALTER TABLE partners.credit_notes
    ADD COLUMN batch_id uuid,
    ADD FOREIGN KEY (company_id, batch_id) REFERENCES accounting.journal_batches (company_id, id);
CREATE INDEX credit_notes_company_batch_idx
    ON partners.credit_notes (company_id, batch_id, created_at, id)
    WHERE batch_id IS NOT NULL;
GRANT INSERT (batch_id), UPDATE (batch_id) ON partners.credit_notes TO fin_app;
CREATE TRIGGER credit_notes_batch_guard
    BEFORE INSERT OR UPDATE OF batch_id ON partners.credit_notes
    FOR EACH ROW EXECUTE FUNCTION partners.guard_document_batch_assignment();

COMMIT;
