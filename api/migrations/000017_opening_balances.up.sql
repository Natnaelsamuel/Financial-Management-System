BEGIN;

CREATE UNIQUE INDEX journal_entries_company_opening_balance_key
    ON accounting.journal_entries (company_id)
    WHERE source_type = 'opening_balance' AND reversed_by_entry_id IS NULL;

COMMIT;
