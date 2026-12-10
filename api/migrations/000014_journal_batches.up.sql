BEGIN;

ALTER TABLE company.companies
    ADD COLUMN posting_mode text NOT NULL DEFAULT 'realtime' CHECK (posting_mode IN ('realtime', 'batch')),
    ADD COLUMN batch_requires_second_poster boolean NOT NULL DEFAULT false;

GRANT UPDATE (posting_mode, batch_requires_second_poster) ON company.companies TO fin_app;

CREATE TABLE accounting.journal_batches (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    company_id uuid NOT NULL REFERENCES company.companies(id),
    batch_number text NOT NULL,
    name text NOT NULL CHECK (length(btrim(name)) BETWEEN 1 AND 200),
    description text NOT NULL DEFAULT '',
    status text NOT NULL DEFAULT 'open',
    control_total numeric(18,2) CHECK (control_total >= 0 AND control_total <> 'NaN'::numeric),
    version integer NOT NULL DEFAULT 1 CHECK (version > 0),
    created_by uuid NOT NULL REFERENCES auth.users(id),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    posted_by uuid REFERENCES auth.users(id),
    posted_at timestamptz,
    UNIQUE (company_id, id),
    UNIQUE (company_id, batch_number),
    CHECK ((status = 'open' AND posted_by IS NULL AND posted_at IS NULL)
        OR (status = 'posted' AND posted_by IS NOT NULL AND posted_at IS NOT NULL))
);

SELECT public.enable_company_rls('accounting.journal_batches');
CREATE INDEX journal_batches_company_status_idx ON accounting.journal_batches (company_id, status);
GRANT SELECT, DELETE ON accounting.journal_batches TO fin_app;
GRANT INSERT (company_id, batch_number, name, description, control_total, created_by) ON accounting.journal_batches TO fin_app;
GRANT UPDATE (name, description, control_total, version, updated_at, status, posted_by, posted_at) ON accounting.journal_batches TO fin_app;

ALTER TABLE accounting.journal_entries ADD COLUMN batch_id uuid,
    ADD FOREIGN KEY (company_id, batch_id) REFERENCES accounting.journal_batches (company_id, id);
CREATE INDEX journal_entries_company_batch_idx ON accounting.journal_entries (company_id, batch_id, created_at, id)
    WHERE batch_id IS NOT NULL;
GRANT INSERT (batch_id), UPDATE (batch_id) ON accounting.journal_entries TO fin_app;

CREATE FUNCTION company.guard_posting_mode() RETURNS trigger
LANGUAGE plpgsql SET search_path = pg_catalog AS $$
BEGIN
    IF EXISTS (SELECT FROM accounting.journal_batches WHERE company_id = OLD.id AND status = 'open') THEN
        RAISE EXCEPTION 'Close or delete the open journal batches before switching to real-time posting'
            USING ERRCODE = '23514', CONSTRAINT = 'company_open_journal_batches';
    END IF;
    RETURN NEW;
END;
$$;

REVOKE ALL ON FUNCTION company.guard_posting_mode() FROM PUBLIC;
CREATE TRIGGER companies_posting_mode_guard BEFORE UPDATE OF posting_mode ON company.companies
    FOR EACH ROW WHEN (OLD.posting_mode = 'batch' AND NEW.posting_mode = 'realtime')
    EXECUTE FUNCTION company.guard_posting_mode();

CREATE FUNCTION accounting.guard_journal_batch() RETURNS trigger
LANGUAGE plpgsql SET search_path = pg_catalog AS $$
BEGIN
    IF OLD.status = 'posted' THEN
        RAISE EXCEPTION 'Posted journal batches cannot be changed or deleted' USING ERRCODE = '55000';
    END IF;
    IF TG_OP = 'DELETE' THEN
        RETURN OLD;
    END IF;
    IF NEW.status = 'posted' AND (
        NOT EXISTS (SELECT FROM accounting.journal_entries WHERE company_id = NEW.company_id AND batch_id = NEW.id)
        OR EXISTS (SELECT FROM accounting.journal_entries WHERE company_id = NEW.company_id AND batch_id = NEW.id AND status <> 'posted')
    ) THEN
        RAISE EXCEPTION 'Posting a batch requires at least one entry and all members to be posted'
            USING ERRCODE = '23514';
    END IF;
    RETURN NEW;
END;
$$;

REVOKE ALL ON FUNCTION accounting.guard_journal_batch() FROM PUBLIC;
CREATE TRIGGER journal_batches_guard BEFORE UPDATE OR DELETE ON accounting.journal_batches
    FOR EACH ROW EXECUTE FUNCTION accounting.guard_journal_batch();

CREATE FUNCTION accounting.guard_journal_batch_assignment() RETURNS trigger
LANGUAGE plpgsql SET search_path = pg_catalog AS $$
DECLARE
    batch_status text;
BEGIN
    IF NEW.batch_id IS NOT NULL AND (TG_OP = 'INSERT' OR OLD.batch_id IS DISTINCT FROM NEW.batch_id) THEN
        SELECT b.status INTO batch_status FROM accounting.journal_batches b
        WHERE b.company_id = NEW.company_id AND b.id = NEW.batch_id FOR SHARE;
        IF FOUND AND (batch_status <> 'open' OR NEW.status <> 'draft') THEN
            RAISE EXCEPTION 'Batch assignment requires a draft entry and an open batch' USING ERRCODE = '55000';
        END IF;
    END IF;
    RETURN NEW;
END;
$$;

REVOKE ALL ON FUNCTION accounting.guard_journal_batch_assignment() FROM PUBLIC;
CREATE TRIGGER journal_entries_batch_assignment_guard BEFORE INSERT OR UPDATE OF batch_id ON accounting.journal_entries
    FOR EACH ROW EXECUTE FUNCTION accounting.guard_journal_batch_assignment();

COMMIT;
