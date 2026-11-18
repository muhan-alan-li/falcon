-- Replace spaces with user ownership. Labels and budgets become per user.
-- A personal space maps to its member. Shared space data moves to the lowest
-- member user id. A duplicate account name gets the old account id as a suffix.
-- A duplicate label name merges into the label with the lowest id.

CREATE TEMP TABLE space_owner AS
SELECT s.id AS space_id,
       COALESCE(
           (SELECT MIN(m.user_id) FROM space_members m WHERE m.space_id = s.id),
           (SELECT MIN(u.id) FROM users u)
       ) AS user_id
FROM spaces s;

CREATE TEMP TABLE account_owner AS
SELECT a.id,
       a.name,
       so.user_id,
       a.type,
       a.currency,
       a.format,
       a.created_at,
       ROW_NUMBER() OVER (
           PARTITION BY so.user_id, a.name COLLATE NOCASE
           ORDER BY a.id
       ) AS name_rank
FROM accounts a
JOIN space_owner so ON so.space_id = a.space_id;

CREATE TABLE accounts_new (
    id         INTEGER PRIMARY KEY,
    user_id    INTEGER NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    name       TEXT NOT NULL COLLATE NOCASE,
    type       TEXT NOT NULL CHECK (type IN ('chequing', 'savings', 'credit_card')),
    currency   TEXT NOT NULL CHECK (length(currency) = 3),
    format     TEXT NOT NULL DEFAULT '',
    created_at TEXT NOT NULL,
    UNIQUE (user_id, name)
);

INSERT INTO accounts_new (id, user_id, name, type, currency, format, created_at)
SELECT id,
       user_id,
       CASE WHEN name_rank = 1 THEN name ELSE name || ' (' || id || ')' END,
       type,
       currency,
       format,
       created_at
FROM account_owner;

DROP TABLE accounts;
ALTER TABLE accounts_new RENAME TO accounts;
CREATE INDEX idx_accounts_user ON accounts(user_id, name);

CREATE TEMP TABLE label_owner AS
SELECT l.id,
       l.name,
       l.created_at,
       so.user_id,
       MIN(l.id) OVER (
           PARTITION BY so.user_id, l.name COLLATE NOCASE
       ) AS canonical_id
FROM labels l
JOIN space_owner so ON so.space_id = l.space_id;

CREATE TABLE labels_new (
    id         INTEGER PRIMARY KEY,
    user_id    INTEGER NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    name       TEXT NOT NULL COLLATE NOCASE,
    created_at TEXT NOT NULL,
    UNIQUE (user_id, name)
);

INSERT INTO labels_new (id, user_id, name, created_at)
SELECT canonical_id, user_id, name, created_at
FROM label_owner
WHERE id = canonical_id;

CREATE TEMP TABLE label_map AS
SELECT id AS old_id, canonical_id AS new_id FROM label_owner;

UPDATE transactions
SET label_id = (SELECT lm.new_id FROM label_map lm WHERE lm.old_id = transactions.label_id)
WHERE label_id IS NOT NULL;

CREATE TEMP TABLE budget_map AS
SELECT lm.new_id AS label_id, b.amount_minor, b.updated_at
FROM budgets b
JOIN label_map lm ON lm.old_id = b.label_id;

DROP TABLE budgets;
DROP TABLE labels;
ALTER TABLE labels_new RENAME TO labels;
CREATE INDEX idx_labels_user ON labels(user_id, name);

CREATE TABLE budgets (
    label_id     INTEGER PRIMARY KEY REFERENCES labels(id) ON DELETE CASCADE,
    amount_minor INTEGER NOT NULL CHECK (amount_minor >= 0),
    updated_at   TEXT NOT NULL
);

INSERT INTO budgets (label_id, amount_minor, updated_at)
SELECT label_id, amount_minor, updated_at
FROM (
    SELECT label_id,
           amount_minor,
           updated_at,
           ROW_NUMBER() OVER (
               PARTITION BY label_id
               ORDER BY updated_at DESC, amount_minor DESC
           ) AS budget_rank
    FROM budget_map
)
WHERE budget_rank = 1;

DROP INDEX idx_plaid_items_space;
ALTER TABLE plaid_items DROP COLUMN space_id;

DROP TABLE space_members;
DROP TABLE spaces;

DROP TABLE account_owner;
DROP TABLE label_owner;
DROP TABLE label_map;
DROP TABLE budget_map;
DROP TABLE space_owner;
