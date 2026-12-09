-- Categories: system ones (user_id IS NULL, shared by everybody, read-only)
-- and custom ones (user_id = owner).
-- Every category is either an income or an expense category, and a transaction
-- must use a category of its own type. The type never changes after creation.
-- archived_at IS NOT NULL means soft-deleted: hidden from pickers, but old
-- transactions keep pointing at it.
CREATE TABLE categories (
  id          BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
  user_id     BIGINT UNSIGNED NULL,
  type        ENUM('income', 'expense') NOT NULL,
  name        VARCHAR(50) NOT NULL,
  archived_at DATETIME NULL,
  created_at  DATETIME NOT NULL DEFAULT (UTC_TIMESTAMP()),
  -- Names are unique per user and type. The default collation is
  -- case-insensitive, so "gym" and "Gym" clash. System rows (user_id NULL) are
  -- not covered because MySQL treats NULLs as distinct
  UNIQUE KEY uq_categories_user_type_name (user_id, type, name),
  CONSTRAINT fk_categories_user
    FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE
);

INSERT INTO categories (user_id, type, name) VALUES
  (NULL, 'expense', 'Food & Dining'),
  (NULL, 'expense', 'Groceries'),
  (NULL, 'expense', 'Transport'),
  (NULL, 'expense', 'Housing & Rent'),
  (NULL, 'expense', 'Utilities'),
  (NULL, 'expense', 'Health'),
  (NULL, 'expense', 'Insurance'),
  (NULL, 'expense', 'Education'),
  (NULL, 'expense', 'Entertainment'),
  (NULL, 'expense', 'Shopping'),
  (NULL, 'expense', 'Personal Care'),
  (NULL, 'expense', 'Travel'),
  (NULL, 'expense', 'Subscriptions'),
  (NULL, 'expense', 'Gifts & Donations'),
  (NULL, 'expense', 'Loan Repayment'),
  (NULL, 'expense', 'Money Lent'),
  (NULL, 'expense', 'Other'),
  (NULL, 'income', 'Salary'),
  (NULL, 'income', 'Freelance'),
  (NULL, 'income', 'Business'),
  (NULL, 'income', 'Investments'),
  (NULL, 'income', 'Gifts'),
  (NULL, 'income', 'Refunds'),
  (NULL, 'income', 'Loan Received'),
  (NULL, 'income', 'Lent Money Returned'),
  (NULL, 'income', 'Other');

-- Existing transactions go to the "Other" category of their own type,
-- then the column becomes required.
ALTER TABLE transactions
  ADD COLUMN category_id BIGINT UNSIGNED NULL AFTER user_id;

UPDATE transactions t
JOIN categories c
  ON c.user_id IS NULL AND c.name = 'Other' AND c.type = t.type
SET t.category_id = c.id;

-- RESTRICT: a category that transactions use can never be hard-deleted.
-- The repository relies on this error to fall back to archiving.
ALTER TABLE transactions
  MODIFY category_id BIGINT UNSIGNED NOT NULL,
  ADD CONSTRAINT fk_transactions_category
    FOREIGN KEY (category_id) REFERENCES categories(id) ON DELETE RESTRICT;
