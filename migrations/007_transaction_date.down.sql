-- The days chosen by users are lost (every transaction goes back to having only created_at).

-- The foreign key on user_id needs an index that starts with user_id. When the composite index was
-- created, MySQL dropped the old one (fk_transactions_user), because the new one covers it. Give the
-- foreign key its own index back first, otherwise the composite one cannot be dropped.
CREATE INDEX fk_transactions_user ON transactions (user_id);

DROP INDEX idx_transactions_user_date ON transactions;

ALTER TABLE transactions
  DROP COLUMN `date`;
