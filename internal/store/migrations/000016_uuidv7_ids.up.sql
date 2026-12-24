-- Give every row a UUIDv7 id. Earlier releases wrote 'seed-1' style ids, random
-- hex, '<song>-0000' for migrated links, and integers for memberships. Ids that
-- already are UUIDv7 stay the same, so links to those songs keep working.
--
-- Session, invite, and password reset tokens are secrets rather than ids, and
-- are left alone.
PRAGMA defer_foreign_keys = ON;

CREATE TABLE uuid_map (
	kind TEXT NOT NULL,
	old_id TEXT NOT NULL,
	new_id TEXT NOT NULL UNIQUE,
	PRIMARY KEY (kind, old_id)
);

-- Listings break ties between rows of the same second by id. The new ids keep
-- that order: they hold the creation time followed by a counter, which carries
-- into the milliseconds after 4096 rows, and random bits.
INSERT INTO uuid_map (kind, old_id, new_id)
WITH ids (kind, id, sort_key, created_at) AS (
	SELECT 'user', id, id, created_at FROM users
	UNION ALL SELECT 'band', id, id, created_at FROM bands
	UNION ALL SELECT 'member', CAST(id AS TEXT), printf('%020d', id), created_at FROM band_members
	UNION ALL SELECT 'song', id, id, created_at FROM songs
	UNION ALL SELECT 'link', id, id, created_at FROM song_links
	UNION ALL SELECT 'venue', id, id, created_at FROM venues
	UNION ALL SELECT 'project', id, id, created_at FROM projects
),
numbered AS (
	SELECT
		kind,
		id,
		max(created_at, 0) * 1000 AS ms,
		row_number() OVER (PARTITION BY created_at ORDER BY kind, sort_key) - 1 AS n
	FROM ids
	WHERE id NOT GLOB '????????-????-7???-[89ab]???-????????????'
	   OR id GLOB '*[^0-9a-f-]*'
)
SELECT
	kind,
	id,
	printf(
		'%08x-%04x-7%03x-%s%s-%s',
		(ms + n / 4096) >> 16,
		(ms + n / 4096) & 65535,
		n % 4096,
		substr('89ab', (random() & 3) + 1, 1),
		substr(lower(hex(randomblob(2))), 1, 3),
		lower(hex(randomblob(6)))
	)
FROM numbered;

-- Google Drive tokens are encrypted for one user id, so they cannot be read
-- under a new one. This asks the user to connect again.
UPDATE google_connections SET needs_reconnect = 1
WHERE user_id IN (SELECT old_id FROM uuid_map WHERE kind = 'user');

-- Users and everything that points to them.
UPDATE users SET id = m.new_id FROM uuid_map m WHERE m.kind = 'user' AND m.old_id = users.id;
UPDATE sessions SET user_id = m.new_id FROM uuid_map m WHERE m.kind = 'user' AND m.old_id = sessions.user_id;
UPDATE invites SET created_by = m.new_id FROM uuid_map m WHERE m.kind = 'user' AND m.old_id = invites.created_by;
UPDATE password_resets SET user_id = m.new_id FROM uuid_map m WHERE m.kind = 'user' AND m.old_id = password_resets.user_id;
UPDATE song_links SET created_by = m.new_id FROM uuid_map m WHERE m.kind = 'user' AND m.old_id = song_links.created_by;
UPDATE google_connections SET user_id = m.new_id FROM uuid_map m WHERE m.kind = 'user' AND m.old_id = google_connections.user_id;

-- Bands and everything that points to them.
UPDATE bands SET id = m.new_id FROM uuid_map m WHERE m.kind = 'band' AND m.old_id = bands.id;
UPDATE sessions SET current_band_id = m.new_id FROM uuid_map m WHERE m.kind = 'band' AND m.old_id = sessions.current_band_id;
UPDATE invites SET band_id = m.new_id FROM uuid_map m WHERE m.kind = 'band' AND m.old_id = invites.band_id;
UPDATE songs SET band_id = m.new_id FROM uuid_map m WHERE m.kind = 'band' AND m.old_id = songs.band_id;
UPDATE venues SET band_id = m.new_id FROM uuid_map m WHERE m.kind = 'band' AND m.old_id = venues.band_id;
UPDATE projects SET band_id = m.new_id FROM uuid_map m WHERE m.kind = 'band' AND m.old_id = projects.band_id;

-- Songs, links, venues, and projects.
UPDATE songs SET id = m.new_id FROM uuid_map m WHERE m.kind = 'song' AND m.old_id = songs.id;
UPDATE song_links SET song_id = m.new_id FROM uuid_map m WHERE m.kind = 'song' AND m.old_id = song_links.song_id;
UPDATE setlist_songs SET song_id = m.new_id FROM uuid_map m WHERE m.kind = 'song' AND m.old_id = setlist_songs.song_id;
UPDATE song_links SET id = m.new_id FROM uuid_map m WHERE m.kind = 'link' AND m.old_id = song_links.id;
UPDATE venues SET id = m.new_id FROM uuid_map m WHERE m.kind = 'venue' AND m.old_id = venues.id;
UPDATE projects SET venue_id = m.new_id FROM uuid_map m WHERE m.kind = 'venue' AND m.old_id = projects.venue_id;
UPDATE projects SET id = m.new_id FROM uuid_map m WHERE m.kind = 'project' AND m.old_id = projects.id;
UPDATE projects SET tour_id = m.new_id FROM uuid_map m WHERE m.kind = 'project' AND m.old_id = projects.tour_id;
UPDATE setlist_songs SET project_id = m.new_id FROM uuid_map m WHERE m.kind = 'project' AND m.old_id = setlist_songs.project_id;

-- An INTEGER PRIMARY KEY cannot hold text, so memberships are rebuilt.
CREATE TABLE band_members_new (
	id TEXT PRIMARY KEY NOT NULL,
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

INSERT INTO band_members_new (id, user_id, band_id, role, stage_name, instrument, created_at, updated_at, deleted_at)
SELECT
	m.new_id,
	COALESCE(u.new_id, bm.user_id),
	COALESCE(b.new_id, bm.band_id),
	bm.role, bm.stage_name, bm.instrument, bm.created_at, bm.updated_at, bm.deleted_at
FROM band_members bm
JOIN uuid_map m ON m.kind = 'member' AND m.old_id = CAST(bm.id AS TEXT)
LEFT JOIN uuid_map u ON u.kind = 'user' AND u.old_id = bm.user_id
LEFT JOIN uuid_map b ON b.kind = 'band' AND b.old_id = bm.band_id;

DROP TABLE band_members;
ALTER TABLE band_members_new RENAME TO band_members;

CREATE UNIQUE INDEX idx_band_members_active ON band_members(user_id, band_id) WHERE deleted_at IS NULL;
CREATE INDEX idx_band_members_band_id ON band_members(band_id);

DROP TABLE uuid_map;
