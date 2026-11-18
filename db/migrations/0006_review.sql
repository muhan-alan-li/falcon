ALTER TABLE transactions ADD COLUMN reviewed INTEGER NOT NULL DEFAULT 0
    CHECK (reviewed IN (0, 1));

CREATE INDEX idx_transactions_reviewed ON transactions(account_id)
    WHERE reviewed = 0;
