ALTER TABLE transactions
  DROP FOREIGN KEY fk_transactions_category,
  DROP COLUMN category_id;

DROP TABLE categories;
