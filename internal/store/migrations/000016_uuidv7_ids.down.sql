-- Only memberships change type. The other ids stay UUIDv7, because the previous
-- release accepts any text and the original values are gone.
CREATE TABLE band_members_old (
	id INTEGER PRIMARY KEY,
	user_id TEXT NOT NULL,
	band_id TEXT NOT NULL,
	role TEXT NOT NULL DEFAULT 'member',
	stage_name TEXT NOT NULL DEFAULT '',
	instrument TEXT NOT NULL DEFAULT '',
	created_at INTEGER NOT NULL DEFAULT (unixepoch()),
	updated_at INTEGER NOT NULL DEFAULT (unixepoch()),
	deleted_at INTEGER,
	FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE,
	FOREIGN KEY (band_id) REFERENCES bands(id) ON DELETE CASCADE
);

INSERT INTO band_members_old (user_id, band_id, role, stage_name, instrument, created_at, updated_at, deleted_at)
SELECT user_id, band_id, role, stage_name, instrument, created_at, updated_at, deleted_at
FROM band_members
ORDER BY id;

DROP TABLE band_members;
ALTER TABLE band_members_old RENAME TO band_members;

CREATE UNIQUE INDEX idx_band_members_active ON band_members(user_id, band_id) WHERE deleted_at IS NULL;
CREATE INDEX idx_band_members_band_id ON band_members(band_id);
