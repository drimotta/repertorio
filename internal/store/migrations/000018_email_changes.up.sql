-- Email addresses waiting to be confirmed by their owner. The account keeps its
-- current email until the link sent to new_email is opened. Only the hash of
-- the link's token is stored, as in password_resets.
CREATE TABLE email_changes (
	token_hash TEXT PRIMARY KEY,
	user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
	new_email TEXT NOT NULL,
	created_at INTEGER NOT NULL DEFAULT (unixepoch()),
	expires_at INTEGER NOT NULL DEFAULT (unixepoch() + 86400)
);

CREATE INDEX idx_email_changes_user_id ON email_changes(user_id);
