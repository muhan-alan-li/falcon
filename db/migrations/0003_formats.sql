-- Add the statement format to accounts and imports.

ALTER TABLE accounts ADD COLUMN format TEXT NOT NULL DEFAULT '';

ALTER TABLE imports ADD COLUMN format TEXT NOT NULL DEFAULT '';

UPDATE accounts SET format = 'amex_ca' WHERE format = '';

UPDATE imports SET format = 'amex_ca' WHERE format = '';
