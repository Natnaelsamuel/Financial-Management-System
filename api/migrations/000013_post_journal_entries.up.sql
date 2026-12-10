BEGIN;

CREATE TABLE accounting.number_sequences (
    company_id uuid NOT NULL REFERENCES company.companies(id),
    key text NOT NULL,
    next_value bigint NOT NULL CHECK (next_value > 0),
    PRIMARY KEY (company_id, key)
);

SELECT public.enable_company_rls('accounting.number_sequences');
GRANT SELECT ON accounting.number_sequences TO fin_app;
GRANT INSERT (company_id, key, next_value), UPDATE (next_value) ON accounting.number_sequences TO fin_app;

ALTER TABLE accounting.journal_entries
    ADD UNIQUE (company_id, entry_number),
    ADD UNIQUE (company_id, number_seq);

GRANT UPDATE (status, fiscal_period_id, entry_number, number_seq, posted_by, posted_at, reversed_by_entry_id)
    ON accounting.journal_entries TO fin_app;

-- The period lock requires owner privileges because fin_app can currently only read and create periods.
CREATE FUNCTION accounting.guard_journal_entry() RETURNS trigger
LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog AS $$
DECLARE
    line_count bigint;
    debit_total numeric;
    credit_total numeric;
    period_status text;
BEGIN
    IF TG_OP = 'DELETE' THEN
        IF OLD.status = 'posted' THEN
            RAISE EXCEPTION 'Posted journal entries cannot be deleted' USING ERRCODE = '55000';
        END IF;
        RETURN OLD;
    END IF;

    IF TG_OP = 'UPDATE' AND OLD.status = 'posted' THEN
        IF OLD.reversed_by_entry_id IS NULL AND NEW.reversed_by_entry_id IS NOT NULL
           AND (to_jsonb(NEW) - 'reversed_by_entry_id') = (to_jsonb(OLD) - 'reversed_by_entry_id') THEN
            RETURN NEW;
        END IF;
        RAISE EXCEPTION 'Posted journal entries cannot be changed' USING ERRCODE = '55000';
    END IF;

    IF NEW.status <> 'posted' THEN
        RETURN NEW;
    END IF;

    IF TG_OP = 'INSERT' THEN
        RAISE EXCEPTION 'Posting requires a draft with journal lines'
            USING ERRCODE = '23514', CONSTRAINT = 'journal_posting_balance';
    END IF;

    SELECT count(*), COALESCE(sum(l.debit), 0), COALESCE(sum(l.credit), 0)
    INTO line_count, debit_total, credit_total
    FROM accounting.journal_lines l WHERE l.company_id = NEW.company_id AND l.entry_id = NEW.id;

    IF line_count < 2 OR debit_total <= 0 OR debit_total <> credit_total THEN
        RAISE EXCEPTION 'Posting requires at least two lines with equal, positive debit and credit totals'
            USING ERRCODE = '23514', CONSTRAINT = 'journal_posting_balance';
    END IF;

    SELECT p.status INTO period_status FROM accounting.fiscal_periods p
    WHERE p.company_id = NEW.company_id AND p.id = NEW.fiscal_period_id
      AND NEW.entry_date BETWEEN p.start_date AND p.end_date
    FOR SHARE;

    IF NOT FOUND THEN
        RAISE EXCEPTION 'A fiscal period must contain the journal entry date'
            USING ERRCODE = '23514', CONSTRAINT = 'journal_posting_period';
    END IF;
    IF period_status <> 'open' THEN
        RAISE EXCEPTION 'The fiscal period is closed'
            USING ERRCODE = '23514', CONSTRAINT = 'journal_posting_period_closed';
    END IF;

    RETURN NEW;
END;
$$;

REVOKE ALL ON FUNCTION accounting.guard_journal_entry() FROM PUBLIC;
CREATE TRIGGER journal_entries_guard BEFORE INSERT OR UPDATE OR DELETE ON accounting.journal_entries
    FOR EACH ROW EXECUTE FUNCTION accounting.guard_journal_entry();

CREATE FUNCTION accounting.guard_journal_line_parent(parent_company uuid, parent_entry uuid) RETURNS void
LANGUAGE plpgsql SET search_path = pg_catalog AS $$
BEGIN
    -- Write a new row version so a repeatable-read transaction cannot post a stale set of lines.
    UPDATE accounting.journal_entries e SET updated_at = e.updated_at
    WHERE e.company_id = parent_company AND e.id = parent_entry AND e.status = 'draft';

    IF NOT FOUND AND EXISTS (
        SELECT FROM accounting.journal_entries e
        WHERE e.company_id = parent_company AND e.id = parent_entry AND e.status = 'posted'
    ) THEN
        RAISE EXCEPTION 'Lines of posted journal entries cannot be changed' USING ERRCODE = '55000';
    END IF;
END;
$$;

REVOKE ALL ON FUNCTION accounting.guard_journal_line_parent(uuid, uuid) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION accounting.guard_journal_line_parent(uuid, uuid) TO fin_app;

CREATE FUNCTION accounting.guard_journal_line() RETURNS trigger
LANGUAGE plpgsql SET search_path = pg_catalog AS $$
BEGIN
    IF TG_OP <> 'INSERT' THEN
        PERFORM accounting.guard_journal_line_parent(OLD.company_id, OLD.entry_id);
    END IF;
    IF TG_OP = 'INSERT' OR (TG_OP = 'UPDATE' AND (NEW.company_id, NEW.entry_id) IS DISTINCT FROM (OLD.company_id, OLD.entry_id)) THEN
        PERFORM accounting.guard_journal_line_parent(NEW.company_id, NEW.entry_id);
    END IF;
    IF TG_OP = 'DELETE' THEN
        RETURN OLD;
    END IF;
    RETURN NEW;
END;
$$;

REVOKE ALL ON FUNCTION accounting.guard_journal_line() FROM PUBLIC;
CREATE TRIGGER journal_lines_guard BEFORE INSERT OR UPDATE OR DELETE ON accounting.journal_lines
    FOR EACH ROW EXECUTE FUNCTION accounting.guard_journal_line();

COMMIT;
