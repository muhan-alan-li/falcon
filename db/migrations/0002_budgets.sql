-- One monthly budget per label.

CREATE TABLE budgets (
    label_id     INTEGER PRIMARY KEY REFERENCES labels(id) ON DELETE CASCADE,
    amount_minor INTEGER NOT NULL CHECK (amount_minor >= 0),
    updated_at   TEXT NOT NULL
);
