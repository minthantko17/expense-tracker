ALTER TABLE transactions
  DROP FOREIGN KEY fk_transactions_user,
  DROP COLUMN user_id;

DROP TABLE users;