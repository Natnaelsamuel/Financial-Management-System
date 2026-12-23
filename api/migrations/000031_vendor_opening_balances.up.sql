BEGIN;

GRANT INSERT (bill_number, number_seq, status, posted_by, posted_at)
    ON partners.purchase_bills TO fin_app;

COMMIT;
