-- The old titles cannot come back: every row gets an empty title.
-- (The column is added with a default so existing rows are accepted, then the default is removed,
-- so the column is the same as in 001_init.)
ALTER TABLE transactions
  ADD COLUMN title VARCHAR(255) NOT NULL DEFAULT '' AFTER category_id;

ALTER TABLE transactions
  ALTER COLUMN title DROP DEFAULT;
