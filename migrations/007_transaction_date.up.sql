-- The day a transaction belongs to, chosen by the user (a calendar day: no time, no time zone).
-- created_at stays: it is only the moment the row was recorded.
ALTER TABLE transactions
  ADD COLUMN `date` DATE NULL AFTER type;

-- Existing rows belong to the (UTC) day they were recorded on.
UPDATE transactions SET `date` = DATE(created_at);

ALTER TABLE transactions
  MODIFY `date` DATE NOT NULL;

-- Serves the default order of the list: newest day first, then newest recorded, then newest id.
-- It also serves a date range, because `date` comes right after user_id.
CREATE INDEX idx_transactions_user_date ON transactions (user_id, `date`, created_at, id);
