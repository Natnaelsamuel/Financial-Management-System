BEGIN;

CREATE TABLE accounting.account_templates (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    key text NOT NULL UNIQUE,
    name text NOT NULL,
    description text NOT NULL,
    is_draft boolean NOT NULL DEFAULT true
);

CREATE TABLE accounting.account_template_lines (
    template_id uuid NOT NULL REFERENCES accounting.account_templates(id),
    code text COLLATE "C" NOT NULL CHECK (code ~ '^[A-Za-z0-9]{1,20}$'),
    name text NOT NULL CHECK (length(btrim(name)) BETWEEN 1 AND 200),
    type text NOT NULL CHECK (type IN ('asset', 'liability', 'equity', 'revenue', 'expense')),
    subtype text CHECK (subtype ~ '^[a-z][a-z0-9_]{0,63}$'),
    parent_code text COLLATE "C" CHECK (parent_code <> code),
    is_postable boolean NOT NULL,
    is_system boolean NOT NULL DEFAULT false,
    PRIMARY KEY (template_id, code),
    FOREIGN KEY (template_id, parent_code) REFERENCES accounting.account_template_lines (template_id, code)
);

INSERT INTO accounting.account_templates (key, name, description) VALUES
    ('service', 'Service business', 'Starter accounts for a company that provides services.'),
    ('trading', 'Trading business', 'Starter accounts for a company that buys and sells goods.');

INSERT INTO accounting.account_template_lines (template_id, code, name, type, subtype, parent_code, is_postable, is_system)
SELECT t.id, line.code, line.name, line.type, line.subtype, line.parent_code, line.is_postable, line.is_system
FROM accounting.account_templates t
CROSS JOIN (VALUES
    ('1000', 'Assets', 'asset', NULL, NULL, false, false),
    ('1010', 'Cash', 'asset', 'cash', '1000', true, false),
    ('1020', 'Bank', 'asset', 'bank', '1000', true, false),
    ('1200', 'Accounts receivable', 'asset', 'accounts_receivable', '1000', true, false),
    ('2000', 'Liabilities', 'liability', NULL, NULL, false, false),
    ('2010', 'Accounts payable', 'liability', 'accounts_payable', '2000', true, false),
    ('3000', 'Equity', 'equity', NULL, NULL, false, false),
    ('3010', 'Owner''s equity', 'equity', NULL, '3000', true, false),
    ('3100', 'Retained earnings', 'equity', 'retained_earnings', '3000', true, true),
    ('4000', 'Revenue', 'revenue', NULL, NULL, false, false),
    ('5000', 'Expenses', 'expense', NULL, NULL, false, false),
    ('5200', 'Operating expenses', 'expense', NULL, '5000', true, false)
) AS line(code, name, type, subtype, parent_code, is_postable, is_system);

INSERT INTO accounting.account_template_lines (template_id, code, name, type, parent_code, is_postable)
SELECT t.id, line.code, line.name, line.type, line.parent_code, true
FROM (VALUES
    ('service', '4010', 'Service revenue', 'revenue', '4000'),
    ('service', '5010', 'Contractor fees', 'expense', '5000'),
    ('trading', '1300', 'Inventory', 'asset', '1000'),
    ('trading', '4010', 'Sales', 'revenue', '4000'),
    ('trading', '5010', 'Cost of goods sold', 'expense', '5000')
) AS line(template_key, code, name, type, parent_code)
JOIN accounting.account_templates t ON t.key = line.template_key;

GRANT SELECT ON accounting.account_templates, accounting.account_template_lines TO fin_app;
GRANT INSERT (is_system) ON accounting.accounts TO fin_app;

COMMIT;
