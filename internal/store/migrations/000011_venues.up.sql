-- Places a band reuses across rehearsals and shows.
CREATE TABLE venues (
	id TEXT PRIMARY KEY,
	band_id TEXT NOT NULL REFERENCES bands(id) ON DELETE CASCADE,
	name TEXT NOT NULL,
	address TEXT NOT NULL DEFAULT '',
	city TEXT NOT NULL DEFAULT '',
	created_at INTEGER NOT NULL DEFAULT (unixepoch()),
	updated_at INTEGER NOT NULL DEFAULT (unixepoch()),
	deleted_at INTEGER
);

CREATE INDEX idx_venues_band_id ON venues(band_id);
