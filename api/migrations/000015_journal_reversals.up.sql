BEGIN;

GRANT INSERT (source_type, reverses_entry_id) ON accounting.journal_entries TO fin_app;

CREATE UNIQUE INDEX journal_entries_company_reversal_key
    ON accounting.journal_entries (company_id, reverses_entry_id)
    WHERE reverses_entry_id IS NOT NULL;

COMMIT;
