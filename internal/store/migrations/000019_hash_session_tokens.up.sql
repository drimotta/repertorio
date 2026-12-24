-- Only the hash of a session token is stored from now on, as in
-- password_resets, so a copy of the database cannot be used to sign in. SQLite
-- cannot compute the hash, so existing sessions end and users sign in again.
DELETE FROM sessions;
ALTER TABLE sessions RENAME COLUMN token TO token_hash;
