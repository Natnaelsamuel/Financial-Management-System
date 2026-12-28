BEGIN;

GRANT UPDATE (
    reconcile_start_date, reconcile_start_balance, reconcile_activated_by, reconcile_activated_at
) ON banking.bank_accounts TO fin_app;

CREATE FUNCTION banking.guard_reconcile_activation() RETURNS trigger
LANGUAGE plpgsql SET search_path = pg_catalog AS $$
BEGIN
    IF OLD.reconcile_activated_at IS NOT NULL THEN
        IF NEW.reconcile_start_date IS DISTINCT FROM OLD.reconcile_start_date
           OR NEW.reconcile_start_balance IS DISTINCT FROM OLD.reconcile_start_balance
           OR NEW.reconcile_activated_by IS DISTINCT FROM OLD.reconcile_activated_by
           OR NEW.reconcile_activated_at IS DISTINCT FROM OLD.reconcile_activated_at THEN
            RAISE EXCEPTION 'Activated reconciliation setup cannot be changed' USING ERRCODE = '55000';
        END IF;
    END IF;
    RETURN NEW;
END;
$$;

REVOKE ALL ON FUNCTION banking.guard_reconcile_activation() FROM PUBLIC;
CREATE TRIGGER bank_accounts_reconcile_guard
    BEFORE UPDATE ON banking.bank_accounts
    FOR EACH ROW EXECUTE FUNCTION banking.guard_reconcile_activation();

CREATE TABLE banking.opening_items (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    company_id uuid NOT NULL REFERENCES company.companies(id),
    bank_account_id uuid NOT NULL,
    kind text NOT NULL CHECK (kind IN ('deposit_in_transit', 'outstanding_payment')),
    item_date date NOT NULL CHECK (isfinite(item_date)),
    reference text NOT NULL DEFAULT '' CHECK (length(reference) <= 120),
    description text NOT NULL DEFAULT '' CHECK (length(description) <= 500),
    amount numeric(18,2) NOT NULL CHECK (amount > 0 AND amount <> 'NaN'::numeric),
    cleared_in_reconciliation_id uuid,
    created_by uuid NOT NULL REFERENCES auth.users(id),
    created_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (company_id, id),
    FOREIGN KEY (company_id, bank_account_id) REFERENCES banking.bank_accounts (company_id, id)
);

CREATE INDEX opening_items_company_account_date_idx
    ON banking.opening_items (company_id, bank_account_id, item_date, id);

SELECT public.enable_company_rls('banking.opening_items');

GRANT SELECT, DELETE ON banking.opening_items TO fin_app;
GRANT INSERT (
    company_id, bank_account_id, kind, item_date, reference, description, amount, created_by
) ON banking.opening_items TO fin_app;

COMMIT;
