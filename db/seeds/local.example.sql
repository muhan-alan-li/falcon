-- Example seed file. Copy this file to db/seeds/local.sql, fill in the real
-- names and emails, and run "make seed" or
-- "budget seed --file db/seeds/local.sql".
-- Git ignores db/seeds/local.sql. Never commit real names or emails.
INSERT INTO users (id, name, created_at) VALUES
    (1, 'Alex', strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
    (2, 'Sam',  strftime('%Y-%m-%dT%H:%M:%SZ', 'now'));

-- One user can have more than one email. Each email on the allow-list needs
-- a row here. The app never creates a user on a request.
INSERT INTO user_emails (email, user_id, created_at) VALUES
    ('alex.other@example.com', 1, strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
    ('alex.work@example.com',  1, strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
    ('sam.other@example.com',  2, strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
    ('sam.work@example.com',   2, strftime('%Y-%m-%dT%H:%M:%SZ', 'now'));
