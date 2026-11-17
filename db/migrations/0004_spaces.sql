-- Add users and spaces. An account and a label belong to one space.

CREATE TABLE users (
    id         INTEGER PRIMARY KEY,
    name       TEXT NOT NULL,
    created_at TEXT NOT NULL
);

CREATE TABLE user_emails (
    email      TEXT PRIMARY KEY COLLATE NOCASE,
    user_id    INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    created_at TEXT NOT NULL
);

CREATE INDEX idx_user_emails_user ON user_emails(user_id);

CREATE TABLE spaces (
    id         INTEGER PRIMARY KEY,
    kind       TEXT NOT NULL CHECK (kind IN ('personal', 'shared')),
    name       TEXT NOT NULL COLLATE NOCASE UNIQUE,
    created_at TEXT NOT NULL
);

CREATE TABLE space_members (
    space_id INTEGER NOT NULL REFERENCES spaces(id) ON DELETE CASCADE,
    user_id  INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    PRIMARY KEY (space_id, user_id)
);

-- Seed users, emails, spaces, and memberships from a local seed file. Copy
-- db/seeds/local.example.sql to db/seeds/local.sql, fill in the real values,
-- and run "budget seed --file db/seeds/local.sql". Git does not track the
-- local file. The migration moves existing accounts to space 1, the first
-- personal space of the seed. "budget seed" applies the seed before this
-- migration when the database still has the old schema. A fresh install can
-- also skip the seed and sign in first; the server then creates the user and
-- a personal space.

-- Accounts and labels get a space. The unique name is now per space.
CREATE TABLE accounts_new (
    id         INTEGER PRIMARY KEY,
    space_id   INTEGER NOT NULL REFERENCES spaces(id) ON DELETE RESTRICT,
    name       TEXT NOT NULL COLLATE NOCASE,
    type       TEXT NOT NULL CHECK (type IN ('chequing', 'savings', 'credit_card')),
    currency   TEXT NOT NULL CHECK (length(currency) = 3),
    format     TEXT NOT NULL DEFAULT '',
    created_at TEXT NOT NULL,
    UNIQUE (space_id, name)
);

-- The current data moves to the personal space of the first seeded user.
INSERT INTO accounts_new (id, space_id, name, type, currency, format, created_at)
SELECT id, 1, name, type, currency, format, created_at FROM accounts;

CREATE TABLE labels_new (
    id         INTEGER PRIMARY KEY,
    space_id   INTEGER NOT NULL REFERENCES spaces(id) ON DELETE RESTRICT,
    name       TEXT NOT NULL COLLATE NOCASE,
    created_at TEXT NOT NULL,
    UNIQUE (space_id, name)
);

INSERT INTO labels_new (id, space_id, name, created_at)
SELECT id, 1, name, created_at FROM labels;

DROP TABLE accounts;
DROP TABLE labels;

ALTER TABLE accounts_new RENAME TO accounts;
ALTER TABLE labels_new RENAME TO labels;
