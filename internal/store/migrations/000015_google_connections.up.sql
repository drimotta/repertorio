-- Google Drive account connected by a user. The refresh token is encrypted by
-- the server before it gets here.
CREATE TABLE google_connections (
	user_id TEXT PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
	email TEXT NOT NULL DEFAULT '',
	sealed_token TEXT NOT NULL,
	needs_reconnect INTEGER NOT NULL DEFAULT 0,
	created_at INTEGER NOT NULL DEFAULT (unixepoch()),
	updated_at INTEGER NOT NULL DEFAULT (unixepoch())
);
