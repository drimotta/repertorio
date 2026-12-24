-- Tokens cannot be recovered from their hashes, so users sign in again.
DELETE FROM sessions;
ALTER TABLE sessions RENAME COLUMN token_hash TO token;
