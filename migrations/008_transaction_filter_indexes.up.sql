-- Serve the list filters (type, category_id). Every query filters by user_id first, so each index starts with it.
-- `date` comes next so the date range and the default sort (newest day first) can use the same index.
CREATE INDEX idx_transactions_user_type_date     ON transactions (user_id, type, `date`);
CREATE INDEX idx_transactions_user_category_date ON transactions (user_id, category_id, `date`);
