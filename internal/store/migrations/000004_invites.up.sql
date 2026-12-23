CREATE TABLE IF NOT EXISTS invites (
	token TEXT PRIMARY KEY,
	band_id TEXT,
	email TEXT NOT NULL DEFAULT '',
	expires_at TEXT NOT NULL,
	used_at TEXT,
	created_at TEXT NOT NULL,
	FOREIGN KEY (band_id) REFERENCES bands(id) ON DELETE CASCADE
);

CREATE INDEX IF NOT EXISTS idx_invites_band_id ON invites(band_id);
