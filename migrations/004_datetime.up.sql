-- TIMESTAMP -> DATETIME: no time zone conversion, and no year 2038 limit.
-- All times are UTC: the Go driver writes UTC, so the defaults use UTC_TIMESTAMP()
-- (CURRENT_TIMESTAMP would give the session's local time, and DATETIME does not convert it).
ALTER TABLE transactions
  MODIFY created_at DATETIME NOT NULL DEFAULT (UTC_TIMESTAMP());

ALTER TABLE users
  MODIFY created_at DATETIME NOT NULL DEFAULT (UTC_TIMESTAMP());

ALTER TABLE refresh_tokens
  MODIFY expires_at DATETIME NOT NULL,
  MODIFY revoked_at DATETIME NULL,
  MODIFY created_at DATETIME NOT NULL DEFAULT (UTC_TIMESTAMP());
