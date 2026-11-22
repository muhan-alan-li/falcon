-- Record when an Item status changed and when the app last checked the Item.
-- Without these columns every write overwrites updated_at, so the app cannot
-- tell how long a bank session lasted.

ALTER TABLE plaid_items ADD COLUMN status_changed_at TEXT;
ALTER TABLE plaid_items ADD COLUMN last_item_check_at TEXT;

UPDATE plaid_items SET status_changed_at = updated_at WHERE status_changed_at IS NULL;
