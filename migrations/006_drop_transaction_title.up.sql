-- A transaction is now described by its category and its note, so the title is gone.
-- WARNING: the titles stored so far are deleted for good.
ALTER TABLE transactions
  DROP COLUMN title;
