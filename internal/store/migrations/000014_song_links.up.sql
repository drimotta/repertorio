-- Links and files attached to a song, moved out of songs.attachments_json so
-- each one has its own identity and a checked category.
CREATE TABLE song_links (
	id TEXT PRIMARY KEY,
	song_id TEXT NOT NULL REFERENCES songs(id) ON DELETE CASCADE,
	category TEXT NOT NULL CHECK (category IN ('recordings', 'tabs', 'ideas', 'others')),
	name TEXT NOT NULL,
	url TEXT NOT NULL DEFAULT '',
	drive_file_id TEXT NOT NULL DEFAULT '',
	created_by TEXT REFERENCES users(id) ON DELETE SET NULL,
	created_at INTEGER NOT NULL DEFAULT (unixepoch()),
	updated_at INTEGER NOT NULL DEFAULT (unixepoch()),
	deleted_at INTEGER
);

CREATE INDEX idx_song_links_song_id ON song_links(song_id);

-- Old attachment IDs came from the browser clock and may repeat, so new ones
-- are built from the song and the position, which also keeps the list order.
-- The CASE guards json_each, which fails the whole migration on invalid JSON.
INSERT INTO song_links (id, song_id, category, name, url, created_at, updated_at)
SELECT
	s.id || '-' || printf('%04d', a.key),
	s.id,
	CASE json_extract(a.value, '$.category')
		WHEN 'gravação' THEN 'recordings'
		WHEN 'tab/partitura' THEN 'tabs'
		WHEN 'ideias' THEN 'ideas'
		ELSE 'others'
	END,
	COALESCE(NULLIF(trim(json_extract(a.value, '$.name')), ''), json_extract(a.value, '$.url'), ''),
	COALESCE(json_extract(a.value, '$.url'), ''),
	s.updated_at,
	s.updated_at
FROM songs s, json_each(
	CASE WHEN json_valid(s.attachments_json) THEN s.attachments_json ELSE '[]' END
) a
WHERE a.type = 'object';

ALTER TABLE songs DROP COLUMN attachments_json;
