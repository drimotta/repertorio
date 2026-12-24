-- The previous schema holds one row per (user, band), so earlier memberships
-- are discarded: the active one is kept, or else the most recently ended.
CREATE TABLE band_members_old (
	user_id TEXT NOT NULL,
	band_id TEXT NOT NULL,
	role TEXT NOT NULL DEFAULT 'member',
	created_at INTEGER NOT NULL DEFAULT (unixepoch()),
	updated_at INTEGER NOT NULL DEFAULT (unixepoch()),
	deleted_at INTEGER,
	stage_name TEXT NOT NULL DEFAULT '',
	instrument TEXT NOT NULL DEFAULT '',
	PRIMARY KEY (user_id, band_id),
	FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE,
	FOREIGN KEY (band_id) REFERENCES bands(id) ON DELETE CASCADE
);

INSERT OR IGNORE INTO band_members_old (user_id, band_id, role, created_at, updated_at, deleted_at, stage_name, instrument)
SELECT user_id, band_id, role, created_at, updated_at, deleted_at, stage_name, instrument
FROM band_members
ORDER BY deleted_at IS NOT NULL, deleted_at DESC, id DESC;

DROP TABLE band_members;
ALTER TABLE band_members_old RENAME TO band_members;
