-- Initial schema for Budget v0.1.

CREATE TABLE accounts (
    id         INTEGER PRIMARY KEY,
    name       TEXT NOT NULL COLLATE NOCASE UNIQUE,
    type       TEXT NOT NULL CHECK (type IN ('chequing', 'savings', 'credit_card')),
    currency   TEXT NOT NULL CHECK (length(currency) = 3),
    created_at TEXT NOT NULL
);

CREATE TABLE imports (
    id           INTEGER PRIMARY KEY,
    account_id   INTEGER NOT NULL REFERENCES accounts(id) ON DELETE RESTRICT,
    file_name    TEXT NOT NULL,
    stored_path  TEXT NOT NULL,
    sha256       TEXT NOT NULL UNIQUE,
    period_start TEXT,
    period_end   TEXT,
    row_count    INTEGER NOT NULL CHECK (row_count >= 0),
    imported_at  TEXT NOT NULL
);

CREATE INDEX idx_imports_account ON imports(account_id);

CREATE TABLE labels (
    id         INTEGER PRIMARY KEY,
    name       TEXT NOT NULL COLLATE NOCASE UNIQUE,
    created_at TEXT NOT NULL
);

CREATE TABLE transactions (
    id               INTEGER PRIMARY KEY,
    account_id       INTEGER NOT NULL REFERENCES accounts(id) ON DELETE RESTRICT,
    external_id      TEXT,
    posted_on        TEXT NOT NULL,
    transacted_on    TEXT,
    amount_minor     INTEGER NOT NULL,
    currency         TEXT NOT NULL CHECK (length(currency) = 3),
    payee            TEXT NOT NULL,
    memo             TEXT NOT NULL DEFAULT '',
    label_id         INTEGER REFERENCES labels(id) ON DELETE SET NULL,
    excluded         INTEGER NOT NULL DEFAULT 0 CHECK (excluded IN (0, 1)),
    deleted_at       TEXT,
    source_import_id INTEGER REFERENCES imports(id) ON DELETE SET NULL,
    created_at       TEXT NOT NULL,
    updated_at       TEXT NOT NULL
);

CREATE INDEX idx_transactions_posted ON transactions(posted_on DESC, id DESC);
CREATE INDEX idx_transactions_account_posted ON transactions(account_id, posted_on DESC);
CREATE INDEX idx_transactions_label ON transactions(label_id);
CREATE INDEX idx_transactions_import ON transactions(source_import_id);
