BEGIN;

ALTER TABLE partners.purchase_bills
    ADD COLUMN batch_id uuid,
    ADD FOREIGN KEY (company_id, batch_id) REFERENCES accounting.journal_batches (company_id, id);
CREATE INDEX purchase_bills_company_batch_idx
    ON partners.purchase_bills (company_id, batch_id, created_at, id)
    WHERE batch_id IS NOT NULL;
GRANT INSERT (batch_id), UPDATE (batch_id) ON partners.purchase_bills TO fin_app;
CREATE TRIGGER purchase_bills_batch_guard
    BEFORE INSERT OR UPDATE OF batch_id ON partners.purchase_bills
    FOR EACH ROW EXECUTE FUNCTION partners.guard_document_batch_assignment();

ALTER TABLE partners.vendor_payments
    ADD COLUMN batch_id uuid,
    ADD FOREIGN KEY (company_id, batch_id) REFERENCES accounting.journal_batches (company_id, id);
CREATE INDEX vendor_payments_company_batch_idx
    ON partners.vendor_payments (company_id, batch_id, created_at, id)
    WHERE batch_id IS NOT NULL;
GRANT INSERT (batch_id), UPDATE (batch_id) ON partners.vendor_payments TO fin_app;
CREATE TRIGGER vendor_payments_batch_guard
    BEFORE INSERT OR UPDATE OF batch_id ON partners.vendor_payments
    FOR EACH ROW EXECUTE FUNCTION partners.guard_document_batch_assignment();

ALTER TABLE partners.debit_notes
    ADD COLUMN batch_id uuid,
    ADD FOREIGN KEY (company_id, batch_id) REFERENCES accounting.journal_batches (company_id, id);
CREATE INDEX debit_notes_company_batch_idx
    ON partners.debit_notes (company_id, batch_id, created_at, id)
    WHERE batch_id IS NOT NULL;
GRANT INSERT (batch_id), UPDATE (batch_id) ON partners.debit_notes TO fin_app;
CREATE TRIGGER debit_notes_batch_guard
    BEFORE INSERT OR UPDATE OF batch_id ON partners.debit_notes
    FOR EACH ROW EXECUTE FUNCTION partners.guard_document_batch_assignment();

ALTER TABLE partners.refunds
    ADD COLUMN batch_id uuid,
    ADD FOREIGN KEY (company_id, batch_id) REFERENCES accounting.journal_batches (company_id, id);
CREATE INDEX refunds_company_batch_idx
    ON partners.refunds (company_id, batch_id, created_at, id)
    WHERE batch_id IS NOT NULL;
GRANT INSERT (batch_id), UPDATE (batch_id) ON partners.refunds TO fin_app;
CREATE TRIGGER refunds_batch_guard
    BEFORE INSERT OR UPDATE OF batch_id ON partners.refunds
    FOR EACH ROW EXECUTE FUNCTION partners.guard_document_batch_assignment();

COMMIT;
