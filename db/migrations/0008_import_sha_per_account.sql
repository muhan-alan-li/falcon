-- Scope import de-duplication to one account.
--
-- Before this migration sha256 was unique for the whole database. Two users
-- could not import the same file, even into different accounts. Two people who
-- download the same statement hit a false conflict.
--
-- SQLite cannot drop a table-level UNIQUE constraint. Rebuild the table.

CREATE TABLE imports_new (
    id           INTEGER PRIMARY KEY,
    account_id   INTEGER NOT NULL REFERENCES accounts(id) ON DELETE RESTRICT,
    file_name    TEXT NOT NULL,
    stored_path  TEXT NOT NULL,
    sha256       TEXT NOT NULL,
    period_start TEXT,
    period_end   TEXT,
    row_count    INTEGER NOT NULL CHECK (row_count >= 0),
    imported_at  TEXT NOT NULL,
    format       TEXT NOT NULL DEFAULT ''
);

INSERT INTO imports_new (id, account_id, file_name, stored_path, sha256,
                         period_start, period_end, row_count, imported_at, format)
SELECT id, account_id, file_name, stored_path, sha256,
       period_start, period_end, row_count, imported_at, format
FROM imports;

DROP TABLE imports;

ALTER TABLE imports_new RENAME TO imports;

CREATE INDEX idx_imports_account ON imports(account_id);

-- The same file is a duplicate only in the same account.
CREATE UNIQUE INDEX idx_imports_account_sha ON imports(account_id, sha256);
