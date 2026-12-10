-- name: GetReportWarnings :one
SELECT (SELECT count(*) FROM accounting.journal_entries e
        WHERE e.company_id = sqlc.arg(company_id) AND e.status = 'draft') AS unposted_draft_count,
       (SELECT count(*) FROM accounting.journal_batches b
        WHERE b.company_id = sqlc.arg(company_id) AND b.status = 'open') AS open_batch_count;

-- name: GetAccountLedgerBalances :one
SELECT (COALESCE(sum(l.debit - l.credit) FILTER (WHERE e.entry_date < sqlc.narg(from_date)::date), 0.00)
        * sqlc.arg(direction)::integer)::text AS opening_balance,
       (COALESCE(sum(l.debit - l.credit), 0.00) * sqlc.arg(direction)::integer)::text AS closing_balance
FROM accounting.journal_lines l
JOIN accounting.journal_entries e ON e.company_id = l.company_id AND e.id = l.entry_id
WHERE l.company_id = sqlc.arg(company_id) AND l.account_id = sqlc.arg(account_id)
    AND e.status = 'posted'
    AND (sqlc.narg(to_date)::date IS NULL OR e.entry_date <= sqlc.narg(to_date));

-- name: ListAccountLedgerLines :many
SELECT e.id AS entry_id, e.entry_number::text AS entry_number, e.entry_date, l.line_number, e.description, l.memo,
       l.debit::text AS debit, l.credit::text AS credit,
       (sqlc.arg(opening_balance)::text::numeric + sqlc.arg(direction)::integer * sum(l.debit - l.credit) OVER (
           ORDER BY e.entry_date, e.number_seq, l.line_number ROWS UNBOUNDED PRECEDING
       ))::text AS running_balance
FROM accounting.journal_lines l
JOIN accounting.journal_entries e ON e.company_id = l.company_id AND e.id = l.entry_id
WHERE l.company_id = sqlc.arg(company_id) AND l.account_id = sqlc.arg(account_id)
    AND e.status = 'posted'
    AND (sqlc.narg(from_date)::date IS NULL OR e.entry_date >= sqlc.narg(from_date))
    AND (sqlc.narg(to_date)::date IS NULL OR e.entry_date <= sqlc.narg(to_date))
ORDER BY e.entry_date, e.number_seq, l.line_number
LIMIT sqlc.arg(page_size)::integer OFFSET sqlc.arg(page_offset)::bigint;

-- name: GetTrialBalance :one
WITH RECURSIVE activity AS (
    SELECT l.account_id,
           COALESCE(sum(l.debit - l.credit) FILTER (WHERE e.entry_date < sqlc.narg(from_date)::date), 0.00) AS opening,
           COALESCE(sum(l.debit) FILTER (WHERE sqlc.narg(from_date)::date IS NULL OR e.entry_date >= sqlc.narg(from_date)), 0.00) AS period_debit,
           COALESCE(sum(l.credit) FILTER (WHERE sqlc.narg(from_date)::date IS NULL OR e.entry_date >= sqlc.narg(from_date)), 0.00) AS period_credit
    FROM accounting.journal_lines l
    JOIN accounting.journal_entries e ON e.company_id = l.company_id AND e.id = l.entry_id
    WHERE l.company_id = sqlc.arg(company_id) AND e.status = 'posted'
        AND (sqlc.narg(to_date)::date IS NULL OR e.entry_date <= sqlc.narg(to_date))
    GROUP BY l.account_id
), ancestors AS (
    SELECT a.id AS account_id, a.parent_id AS header_id
    FROM accounting.accounts a
    JOIN activity m ON m.account_id = a.id
    WHERE a.company_id = sqlc.arg(company_id) AND a.parent_id IS NOT NULL AND sqlc.arg(rollup)::boolean
    UNION
    SELECT r.account_id, a.parent_id
    FROM ancestors r
    JOIN accounting.accounts a ON a.company_id = sqlc.arg(company_id) AND a.id = r.header_id
    WHERE a.parent_id IS NOT NULL
), rolled_activity AS (
    SELECT r.header_id, sum(m.opening) AS opening, sum(m.period_debit) AS period_debit, sum(m.period_credit) AS period_credit
    FROM ancestors r JOIN activity m ON m.account_id = r.account_id
    GROUP BY r.header_id
), amounts AS (
    SELECT a.id AS account_id, a.code, a.name, a.type, a.parent_id, a.is_postable,
           COALESCE(r.opening, m.opening, 0.00) AS opening,
           COALESCE(r.period_debit, m.period_debit, 0.00) AS period_debit,
           COALESCE(r.period_credit, m.period_credit, 0.00) AS period_credit
    FROM accounting.accounts a
    LEFT JOIN activity m ON m.account_id = a.id
    LEFT JOIN rolled_activity r ON r.header_id = a.id AND NOT a.is_postable
    WHERE a.company_id = sqlc.arg(company_id) AND (a.is_postable OR sqlc.arg(rollup))
), balance_columns AS (
    SELECT account_id, code, name, type, parent_id, is_postable,
           greatest(opening, 0.00) AS opening_debit, greatest(-opening, 0.00) AS opening_credit,
           period_debit, period_credit,
           greatest(closing, 0.00) AS closing_debit, greatest(-closing, 0.00) AS closing_credit
    FROM amounts
    CROSS JOIN LATERAL (SELECT opening + period_debit - period_credit AS closing) c
)
SELECT COALESCE(jsonb_agg(jsonb_build_object(
           'account_id', account_id, 'code', code, 'name', name, 'type', type, 'parent_id', parent_id,
           'is_postable', is_postable,
           'opening_debit', opening_debit::text, 'opening_credit', opening_credit::text,
           'period_debit', period_debit::text, 'period_credit', period_credit::text,
           'closing_debit', closing_debit::text, 'closing_credit', closing_credit::text
       ) ORDER BY code) FILTER (WHERE sqlc.arg(include_zero)::boolean OR opening_debit <> 0
           OR opening_credit <> 0 OR period_debit <> 0 OR period_credit <> 0), '[]'::jsonb)::jsonb AS items,
       COALESCE(sum(opening_debit) FILTER (WHERE is_postable), 0.00)::text AS opening_debit,
       COALESCE(sum(opening_credit) FILTER (WHERE is_postable), 0.00)::text AS opening_credit,
       COALESCE(sum(period_debit) FILTER (WHERE is_postable), 0.00)::text AS period_debit,
       COALESCE(sum(period_credit) FILTER (WHERE is_postable), 0.00)::text AS period_credit,
       COALESCE(sum(closing_debit) FILTER (WHERE is_postable), 0.00)::text AS closing_debit,
       COALESCE(sum(closing_credit) FILTER (WHERE is_postable), 0.00)::text AS closing_credit
FROM balance_columns;
