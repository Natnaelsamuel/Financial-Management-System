BEGIN;

CREATE TABLE banking.reconciliations (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    company_id uuid NOT NULL REFERENCES company.companies(id),
    bank_account_id uuid NOT NULL,
    reconciliation_number text,
    number_seq bigint CHECK (number_seq IS NULL OR number_seq > 0),
    statement_id uuid,
    statement_date date NOT NULL CHECK (isfinite(statement_date)),
    statement_ending_balance numeric(18,2) NOT NULL CHECK (statement_ending_balance <> 'NaN'::numeric),
    beginning_balance numeric(18,2) NOT NULL CHECK (beginning_balance <> 'NaN'::numeric),
    status text NOT NULL DEFAULT 'draft' CHECK (status IN ('draft', 'completed', 'undone')),
    version integer NOT NULL DEFAULT 1 CHECK (version > 0),
    created_by uuid NOT NULL REFERENCES auth.users(id),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    completed_by uuid REFERENCES auth.users(id),
    completed_at timestamptz,
    undone_by uuid REFERENCES auth.users(id),
    undone_at timestamptz,
    undo_reason text NOT NULL DEFAULT '' CHECK (length(undo_reason) <= 500),
    UNIQUE (company_id, id),
    UNIQUE (company_id, reconciliation_number),
    UNIQUE (company_id, number_seq),
    FOREIGN KEY (company_id, bank_account_id) REFERENCES banking.bank_accounts (company_id, id),
    FOREIGN KEY (company_id, statement_id) REFERENCES banking.bank_statements (company_id, id),
    CHECK (
        (status = 'draft'
            AND reconciliation_number IS NULL AND number_seq IS NULL
            AND completed_by IS NULL AND completed_at IS NULL
            AND undone_by IS NULL AND undone_at IS NULL AND undo_reason = '')
        OR (status = 'completed'
            AND reconciliation_number IS NOT NULL AND number_seq IS NOT NULL
            AND completed_by IS NOT NULL AND completed_at IS NOT NULL
            AND undone_by IS NULL AND undone_at IS NULL AND undo_reason = '')
        OR (status = 'undone'
            AND reconciliation_number IS NOT NULL AND number_seq IS NOT NULL
            AND completed_by IS NOT NULL AND completed_at IS NOT NULL
            AND undone_by IS NOT NULL AND undone_at IS NOT NULL
            AND length(btrim(undo_reason)) > 0)
    )
);

CREATE UNIQUE INDEX reconciliations_one_draft_idx
    ON banking.reconciliations (company_id, bank_account_id)
    WHERE status = 'draft';

CREATE INDEX reconciliations_company_account_date_idx
    ON banking.reconciliations (company_id, bank_account_id, statement_date DESC, id DESC);

SELECT public.enable_company_rls('banking.reconciliations');

ALTER TABLE banking.opening_items
    ADD CONSTRAINT opening_items_cleared_rec_fk
    FOREIGN KEY (company_id, cleared_in_reconciliation_id)
    REFERENCES banking.reconciliations (company_id, id);

GRANT UPDATE (cleared_in_reconciliation_id) ON banking.opening_items TO fin_app;

CREATE TABLE banking.reconciliation_items (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    company_id uuid NOT NULL REFERENCES company.companies(id),
    reconciliation_id uuid NOT NULL,
    bank_account_id uuid NOT NULL,
    journal_line_id uuid,
    opening_item_id uuid,
    signed_amount numeric(18,2) NOT NULL CHECK (signed_amount <> 'NaN'::numeric),
    statement_line_id uuid,
    is_active boolean NOT NULL DEFAULT true,
    UNIQUE (company_id, id),
    FOREIGN KEY (company_id, reconciliation_id) REFERENCES banking.reconciliations (company_id, id) ON DELETE CASCADE,
    FOREIGN KEY (company_id, bank_account_id) REFERENCES banking.bank_accounts (company_id, id),
    FOREIGN KEY (company_id, journal_line_id) REFERENCES accounting.journal_lines (company_id, id),
    FOREIGN KEY (company_id, opening_item_id) REFERENCES banking.opening_items (company_id, id),
    FOREIGN KEY (company_id, statement_line_id) REFERENCES banking.bank_statement_lines (company_id, id),
    CHECK ((journal_line_id IS NOT NULL) <> (opening_item_id IS NOT NULL))
);

CREATE UNIQUE INDEX reconciliation_items_active_journal_line_idx
    ON banking.reconciliation_items (company_id, journal_line_id)
    WHERE is_active AND journal_line_id IS NOT NULL;

CREATE UNIQUE INDEX reconciliation_items_active_opening_item_idx
    ON banking.reconciliation_items (company_id, opening_item_id)
    WHERE is_active AND opening_item_id IS NOT NULL;

CREATE INDEX reconciliation_items_reconciliation_idx
    ON banking.reconciliation_items (company_id, reconciliation_id);

SELECT public.enable_company_rls('banking.reconciliation_items');

CREATE FUNCTION banking.guard_reconciliation() RETURNS trigger
LANGUAGE plpgsql SET search_path = pg_catalog AS $$
DECLARE
    v_sum numeric(18,2);
BEGIN
    IF TG_OP = 'DELETE' THEN
        IF OLD.status <> 'draft' THEN
            RAISE EXCEPTION 'Only draft reconciliations can be deleted' USING ERRCODE = '55000';
        END IF;
        RETURN OLD;
    END IF;

    IF OLD.status = 'undone' THEN
        RAISE EXCEPTION 'Undone reconciliations are immutable' USING ERRCODE = '55000';
    END IF;

    IF OLD.status = 'completed' THEN
        IF NEW.status <> 'undone'
           OR NEW.bank_account_id IS DISTINCT FROM OLD.bank_account_id
           OR NEW.reconciliation_number IS DISTINCT FROM OLD.reconciliation_number
           OR NEW.number_seq IS DISTINCT FROM OLD.number_seq
           OR NEW.statement_id IS DISTINCT FROM OLD.statement_id
           OR NEW.statement_date IS DISTINCT FROM OLD.statement_date
           OR NEW.statement_ending_balance IS DISTINCT FROM OLD.statement_ending_balance
           OR NEW.beginning_balance IS DISTINCT FROM OLD.beginning_balance
           OR NEW.created_by IS DISTINCT FROM OLD.created_by
           OR NEW.created_at IS DISTINCT FROM OLD.created_at
           OR NEW.completed_by IS DISTINCT FROM OLD.completed_by
           OR NEW.completed_at IS DISTINCT FROM OLD.completed_at THEN
            RAISE EXCEPTION 'Completed reconciliations are immutable except for undo' USING ERRCODE = '55000';
        END IF;
        RETURN NEW;
    END IF;

    IF OLD.status = 'draft' AND NEW.status = 'completed' THEN
        SELECT COALESCE(sum(signed_amount), 0)
        INTO v_sum
        FROM banking.reconciliation_items
        WHERE company_id = NEW.company_id
          AND reconciliation_id = NEW.id
          AND is_active = true;

        IF NEW.statement_ending_balance <> NEW.beginning_balance + v_sum THEN
            RAISE EXCEPTION 'Reconciliation ending balance (%) must equal beginning balance (%) plus active items (%)',
                NEW.statement_ending_balance, NEW.beginning_balance, v_sum
                USING ERRCODE = '23514', CONSTRAINT = 'reconciliation_balance_check';
        END IF;
    END IF;

    RETURN NEW;
END;
$$;

REVOKE ALL ON FUNCTION banking.guard_reconciliation() FROM PUBLIC;
CREATE TRIGGER reconciliations_guard
    BEFORE UPDATE OR DELETE ON banking.reconciliations
    FOR EACH ROW EXECUTE FUNCTION banking.guard_reconciliation();

CREATE FUNCTION banking.guard_reconciliation_item() RETURNS trigger
LANGUAGE plpgsql SET search_path = pg_catalog AS $$
DECLARE
    v_status text;
    v_company uuid;
    v_rec_id uuid;
BEGIN
    IF TG_OP = 'DELETE' THEN
        v_company := OLD.company_id;
        v_rec_id := OLD.reconciliation_id;
    ELSE
        v_company := NEW.company_id;
        v_rec_id := NEW.reconciliation_id;
    END IF;

    SELECT status INTO v_status
    FROM banking.reconciliations
    WHERE company_id = v_company AND id = v_rec_id;

    IF TG_OP = 'INSERT' THEN
        IF v_status IS DISTINCT FROM 'draft' THEN
            RAISE EXCEPTION 'Items can only be added to draft reconciliations' USING ERRCODE = '55000';
        END IF;
        RETURN NEW;
    END IF;

    IF TG_OP = 'DELETE' THEN
        IF v_status IS NOT NULL AND v_status <> 'draft' THEN
            RAISE EXCEPTION 'Items can only be removed from draft reconciliations' USING ERRCODE = '55000';
        END IF;
        RETURN OLD;
    END IF;

    -- TG_OP = 'UPDATE'
    IF v_status = 'draft' THEN
        RETURN NEW;
    END IF;

    IF v_status = 'undone'
       AND OLD.is_active = true
       AND NEW.is_active = false
       AND (to_jsonb(NEW) - 'is_active') = (to_jsonb(OLD) - 'is_active') THEN
        RETURN NEW;
    END IF;

    RAISE EXCEPTION 'Items of completed or undone reconciliations are immutable' USING ERRCODE = '55000';
END;
$$;

REVOKE ALL ON FUNCTION banking.guard_reconciliation_item() FROM PUBLIC;
CREATE TRIGGER reconciliation_items_guard
    BEFORE INSERT OR UPDATE OR DELETE ON banking.reconciliation_items
    FOR EACH ROW EXECUTE FUNCTION banking.guard_reconciliation_item();

CREATE FUNCTION accounting.guard_journal_entry_cleared_bank() RETURNS trigger
LANGUAGE plpgsql SET search_path = pg_catalog AS $$
BEGIN
    IF OLD.reversed_by_entry_id IS NULL AND NEW.reversed_by_entry_id IS NOT NULL THEN
        IF EXISTS (
            SELECT 1
            FROM accounting.journal_lines jl
            JOIN banking.reconciliation_items ri
              ON ri.company_id = jl.company_id AND ri.journal_line_id = jl.id
            WHERE jl.company_id = NEW.company_id
              AND jl.entry_id = NEW.id
              AND ri.is_active = true
        ) THEN
            RAISE EXCEPTION 'Cannot reverse a journal entry with actively cleared bank lines'
                USING ERRCODE = '55000', CONSTRAINT = 'journal_entry_cleared_bank_lines';
        END IF;
    END IF;
    RETURN NEW;
END;
$$;

REVOKE ALL ON FUNCTION accounting.guard_journal_entry_cleared_bank() FROM PUBLIC;
CREATE TRIGGER journal_entries_cleared_bank_guard
    BEFORE UPDATE ON accounting.journal_entries
    FOR EACH ROW EXECUTE FUNCTION accounting.guard_journal_entry_cleared_bank();

GRANT SELECT, DELETE ON banking.reconciliations TO fin_app;
GRANT INSERT (
    company_id, bank_account_id, statement_id, statement_date,
    statement_ending_balance, beginning_balance, created_by
) ON banking.reconciliations TO fin_app;
GRANT UPDATE (
    statement_date, statement_ending_balance, status, reconciliation_number,
    number_seq, version, updated_at, completed_by, completed_at,
    undone_by, undone_at, undo_reason
) ON banking.reconciliations TO fin_app;

GRANT SELECT, DELETE ON banking.reconciliation_items TO fin_app;
GRANT INSERT (
    company_id, reconciliation_id, bank_account_id, journal_line_id,
    opening_item_id, signed_amount, statement_line_id, is_active
) ON banking.reconciliation_items TO fin_app;
GRANT UPDATE (signed_amount, statement_line_id, is_active) ON banking.reconciliation_items TO fin_app;

COMMIT;
