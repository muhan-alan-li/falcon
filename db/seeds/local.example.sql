-- Example seed file. Copy this file to db/seeds/local.sql, fill in the real
-- names and emails, and run "make seed" or
-- "budget seed --file db/seeds/local.sql".
-- Git ignores db/seeds/local.sql. Never commit real names or emails.
-- The migration moves existing accounts to the first personal space.

INSERT INTO users (id, name, created_at) VALUES
    (1, 'Alex', strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
    (2, 'Sam',  strftime('%Y-%m-%dT%H:%M:%SZ', 'now'));

-- One user can have more than one email.
INSERT INTO user_emails (email, user_id, created_at) VALUES
    ('alex.other@example.com', 1, strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
    ('alex.work@example.com',  1, strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
    ('sam@example.com',        2, strftime('%Y-%m-%dT%H:%M:%SZ', 'now'));

INSERT INTO spaces (id, kind, name, created_at) VALUES
    (1, 'personal', 'Alex',   strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
    (2, 'personal', 'Sam',    strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
    (3, 'shared',   'Shared', strftime('%Y-%m-%dT%H:%M:%SZ', 'now'));

INSERT INTO space_members (space_id, user_id) VALUES
    (1, 1), (3, 1),
    (2, 2), (3, 2);
