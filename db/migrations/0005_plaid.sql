CREATE TABLE plaid_items (
    id                     INTEGER PRIMARY KEY,
    user_id                INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    space_id               INTEGER NOT NULL REFERENCES spaces(id) ON DELETE RESTRICT,
    plaid_item_id          TEXT NOT NULL UNIQUE,
    institution_id         TEXT NOT NULL DEFAULT '',
    institution_name       TEXT NOT NULL DEFAULT '',
    access_token_enc       BLOB,
    access_token_key_version INTEGER NOT NULL DEFAULT 1,
    cursor                 TEXT NOT NULL DEFAULT '',
    sync_loop_cursor       TEXT,
    resync_requested       INTEGER NOT NULL DEFAULT 0
        CHECK (resync_requested IN (0, 1)),
    initial_update_complete    INTEGER NOT NULL DEFAULT 0
        CHECK (initial_update_complete IN (0, 1)),
    historical_update_complete INTEGER NOT NULL DEFAULT 0
        CHECK (historical_update_complete IN (0, 1)),
    status                 TEXT NOT NULL DEFAULT 'active'
        CHECK (status IN ('active', 'login_required', 'error', 'revoked')),
    consent_expiration_time TEXT,
    last_synced_at         TEXT,
    last_checked_at        TEXT,
    last_accounts_check_at TEXT,
    last_failed_update     TEXT,
    last_error             TEXT NOT NULL DEFAULT '',
    created_at             TEXT NOT NULL,
    updated_at             TEXT NOT NULL
);

CREATE INDEX idx_plaid_items_space ON plaid_items(space_id);
CREATE INDEX idx_plaid_items_user ON plaid_items(user_id);

CREATE TABLE plaid_accounts (
    plaid_account_id  TEXT PRIMARY KEY,
    item_id           INTEGER NOT NULL REFERENCES plaid_items(id) ON DELETE CASCADE,
    account_id        INTEGER UNIQUE REFERENCES accounts(id) ON DELETE RESTRICT,
    name              TEXT NOT NULL,
    official_name     TEXT NOT NULL DEFAULT '',
    mask              TEXT NOT NULL DEFAULT '',
    type              TEXT NOT NULL,
    subtype           TEXT NOT NULL DEFAULT '',
    currency          TEXT NOT NULL DEFAULT '',
    supported         INTEGER NOT NULL DEFAULT 1
        CHECK (supported IN (0, 1)),
    unsupported_reason TEXT NOT NULL DEFAULT '',
    import_from       TEXT,
    mapped_at         TEXT,
    created_at        TEXT NOT NULL,
    updated_at        TEXT NOT NULL
);

CREATE INDEX idx_plaid_accounts_item ON plaid_accounts(item_id);

CREATE TABLE plaid_sync_jobs (
    id             INTEGER PRIMARY KEY,
    item_id        INTEGER NOT NULL REFERENCES plaid_items(id) ON DELETE CASCADE,
    state          TEXT NOT NULL CHECK (state IN ('queued', 'running', 'done', 'failed')),
    attempts       INTEGER NOT NULL DEFAULT 0,
    run_after      TEXT NOT NULL,
    started_at     TEXT,
    finished_at    TEXT,
    added_count    INTEGER NOT NULL DEFAULT 0,
    modified_count INTEGER NOT NULL DEFAULT 0,
    removed_count  INTEGER NOT NULL DEFAULT 0,
    skipped_count  INTEGER NOT NULL DEFAULT 0,
    last_error     TEXT NOT NULL DEFAULT '',
    created_at     TEXT NOT NULL
);

CREATE UNIQUE INDEX ux_plaid_sync_running
    ON plaid_sync_jobs(item_id)
    WHERE state = 'running';

CREATE UNIQUE INDEX ux_plaid_sync_queued
    ON plaid_sync_jobs(item_id)
    WHERE state = 'queued';

CREATE INDEX idx_plaid_sync_run_after ON plaid_sync_jobs(state, run_after);

ALTER TABLE transactions ADD COLUMN plaid_transaction_id TEXT;
ALTER TABLE transactions ADD COLUMN source TEXT NOT NULL DEFAULT 'manual'
    CHECK (source IN ('manual', 'csv', 'plaid'));
ALTER TABLE transactions ADD COLUMN pending INTEGER NOT NULL DEFAULT 0
    CHECK (pending IN (0, 1));
ALTER TABLE transactions ADD COLUMN original_amount_minor INTEGER;
ALTER TABLE transactions ADD COLUMN original_currency TEXT NOT NULL DEFAULT '';
ALTER TABLE transactions ADD COLUMN fx_rate TEXT NOT NULL DEFAULT '';
ALTER TABLE transactions ADD COLUMN user_edited_fields TEXT NOT NULL DEFAULT '';
ALTER TABLE transactions ADD COLUMN needs_review INTEGER NOT NULL DEFAULT 0
    CHECK (needs_review IN (0, 1));
ALTER TABLE transactions ADD COLUMN review_reason TEXT NOT NULL DEFAULT '';
ALTER TABLE transactions ADD COLUMN deleted_by TEXT NOT NULL DEFAULT ''
    CHECK (deleted_by IN ('', 'user', 'bank'));

UPDATE transactions SET source = 'csv' WHERE source_import_id IS NOT NULL;
UPDATE transactions SET deleted_by = 'user' WHERE deleted_at IS NOT NULL;

CREATE UNIQUE INDEX ux_transactions_plaid
    ON transactions(account_id, plaid_transaction_id)
    WHERE plaid_transaction_id IS NOT NULL;

CREATE INDEX idx_transactions_pending ON transactions(account_id)
    WHERE pending = 1;

CREATE INDEX idx_transactions_needs_review ON transactions(account_id)
    WHERE needs_review = 1;
