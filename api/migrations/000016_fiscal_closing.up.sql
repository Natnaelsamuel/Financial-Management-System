BEGIN;

GRANT UPDATE (status, closed_by, closed_at, updated_at)
    ON accounting.fiscal_years, accounting.fiscal_periods TO fin_app;

COMMIT;
