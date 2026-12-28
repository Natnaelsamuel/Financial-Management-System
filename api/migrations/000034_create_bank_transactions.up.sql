BEGIN;

ALTER TABLE accounting.journal_entries DROP CONSTRAINT journal_entries_source_type_check;
ALTER TABLE accounting.journal_entries ADD CONSTRAINT journal_entries_source_type_check
    CHECK (source_type IN (
        'manual', 'opening_balance', 'reversal',
        'sales_invoice', 'receipt', 'credit_note',
        'purchase_bill', 'vendor_payment', 'debit_note', 'refund',
        'bank_transaction'
    ));

CREATE TABLE banking.bank_transactions (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    company_id uuid NOT NULL REFERENCES company.companies(id),
    kind text NOT NULL CHECK (kind IN ('deposit', 'withdrawal', 'transfer')),
    bank_account_id uuid NOT NULL,
    counter_account_id uuid,
    to_bank_account_id uuid,
    txn_date date NOT NULL CHECK (isfinite(txn_date)),
    amount numeric(18,2) NOT NULL CHECK (amount > 0 AND amount <> 'NaN'::numeric),
    reference text NOT NULL DEFAULT '' CHECK (length(reference) <= 120),
    description text NOT NULL DEFAULT '' CHECK (length(description) <= 500),
    number text,
    number_seq bigint CHECK (number_seq > 0),
    status text NOT NULL DEFAULT 'draft' CHECK (status IN ('draft', 'posted', 'void')),
    journal_entry_id uuid,
    batch_id uuid,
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
    UNIQUE (company_id, number),
    UNIQUE (company_id, kind, number_seq),
    FOREIGN KEY (company_id, bank_account_id) REFERENCES banking.bank_accounts (company_id, id),
    FOREIGN KEY (company_id, to_bank_account_id) REFERENCES banking.bank_accounts (company_id, id),
    FOREIGN KEY (company_id, counter_account_id) REFERENCES accounting.accounts (company_id, id),
    FOREIGN KEY (company_id, journal_entry_id) REFERENCES accounting.journal_entries (company_id, id),
    FOREIGN KEY (company_id, void_entry_id) REFERENCES accounting.journal_entries (company_id, id),
    FOREIGN KEY (company_id, batch_id) REFERENCES accounting.journal_batches (company_id, id),
    CHECK (
        (kind IN ('deposit', 'withdrawal') AND counter_account_id IS NOT NULL AND to_bank_account_id IS NULL)
        OR (kind = 'transfer' AND to_bank_account_id IS NOT NULL AND to_bank_account_id <> bank_account_id AND counter_account_id IS NULL)
    ),
    CHECK (
        (status = 'draft' AND number IS NULL AND number_seq IS NULL AND journal_entry_id IS NULL
            AND posted_by IS NULL AND posted_at IS NULL AND voided_by IS NULL AND voided_at IS NULL
            AND void_reason IS NULL AND void_entry_id IS NULL)
        OR (status = 'posted' AND number IS NOT NULL AND number_seq IS NOT NULL AND journal_entry_id IS NOT NULL
            AND posted_by IS NOT NULL AND posted_at IS NOT NULL AND voided_by IS NULL AND voided_at IS NULL
            AND void_reason IS NULL AND void_entry_id IS NULL)
        OR (status = 'void' AND number IS NOT NULL AND number_seq IS NOT NULL AND journal_entry_id IS NOT NULL
            AND posted_by IS NOT NULL AND posted_at IS NOT NULL AND voided_by IS NOT NULL AND voided_at IS NOT NULL
            AND void_reason IS NOT NULL AND void_entry_id IS NOT NULL)
    )
);

CREATE INDEX bank_transactions_company_date_idx
    ON banking.bank_transactions (company_id, txn_date DESC, id DESC);
CREATE INDEX bank_transactions_company_account_status_idx
    ON banking.bank_transactions (company_id, bank_account_id, status);
CREATE INDEX bank_transactions_company_to_account_status_idx
    ON banking.bank_transactions (company_id, to_bank_account_id, status)
    WHERE to_bank_account_id IS NOT NULL;
CREATE INDEX bank_transactions_company_batch_idx
    ON banking.bank_transactions (company_id, batch_id, created_at, id)
    WHERE batch_id IS NOT NULL;

SELECT public.enable_company_rls('banking.bank_transactions');

CREATE FUNCTION banking.guard_bank_transaction() RETURNS trigger
LANGUAGE plpgsql SET search_path = pg_catalog AS $$
BEGIN
    IF TG_OP = 'DELETE' THEN
        IF OLD.status <> 'draft' THEN
            RAISE EXCEPTION 'Posted or void bank transactions cannot be deleted' USING ERRCODE = '55000';
        END IF;
        RETURN OLD;
    END IF;

    IF TG_OP = 'UPDATE' THEN
        IF OLD.status = 'void' THEN
            RAISE EXCEPTION 'Void bank transactions cannot be changed' USING ERRCODE = '55000';
        END IF;
        IF OLD.status = 'posted' THEN
            IF NEW.status = 'void'
               AND (to_jsonb(NEW) - 'status' - 'voided_by' - 'voided_at' - 'void_reason' - 'void_entry_id' - 'updated_at')
                 = (to_jsonb(OLD) - 'status' - 'voided_by' - 'voided_at' - 'void_reason' - 'void_entry_id' - 'updated_at') THEN
                RETURN NEW;
            END IF;
            RAISE EXCEPTION 'Posted bank transactions cannot be changed' USING ERRCODE = '55000';
        END IF;
    END IF;

    RETURN NEW;
END;
$$;

REVOKE ALL ON FUNCTION banking.guard_bank_transaction() FROM PUBLIC;
CREATE TRIGGER bank_transactions_guard
    BEFORE UPDATE OR DELETE ON banking.bank_transactions
    FOR EACH ROW EXECUTE FUNCTION banking.guard_bank_transaction();

CREATE FUNCTION banking.guard_bank_txn_batch_assignment() RETURNS trigger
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
            RAISE EXCEPTION 'Batch assignment requires a draft transaction and an open batch' USING ERRCODE = '55000';
        END IF;
    END IF;
    RETURN NEW;
END;
$$;

REVOKE ALL ON FUNCTION banking.guard_bank_txn_batch_assignment() FROM PUBLIC;
CREATE TRIGGER bank_transactions_batch_guard
    BEFORE INSERT OR UPDATE OF batch_id ON banking.bank_transactions
    FOR EACH ROW EXECUTE FUNCTION banking.guard_bank_txn_batch_assignment();

GRANT SELECT, DELETE ON banking.bank_transactions TO fin_app;
GRANT INSERT (
    company_id, kind, bank_account_id, counter_account_id, to_bank_account_id,
    txn_date, amount, reference, description, batch_id, created_by
) ON banking.bank_transactions TO fin_app;
GRANT UPDATE (
    kind, bank_account_id, counter_account_id, to_bank_account_id,
    txn_date, amount, reference, description, batch_id,
    number, number_seq, status, journal_entry_id,
    version, updated_at, posted_by, posted_at,
    voided_by, voided_at, void_reason, void_entry_id
) ON banking.bank_transactions TO fin_app;

COMMIT;
