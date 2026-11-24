-- Labels belong to one money direction. Existing labels keep spending.
ALTER TABLE labels ADD COLUMN kind TEXT NOT NULL DEFAULT 'out'
    CHECK (kind IN ('out', 'in'));

CREATE INDEX idx_labels_user_kind ON labels(user_id, kind, name);
