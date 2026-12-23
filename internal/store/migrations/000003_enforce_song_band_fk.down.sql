CREATE TABLE songs_old (
	id TEXT PRIMARY KEY,
	band_id TEXT NOT NULL DEFAULT '',
	name TEXT NOT NULL,
	duration TEXT NOT NULL DEFAULT '',
	key_sig TEXT NOT NULL DEFAULT '',
	position INTEGER NOT NULL,
	created_at TEXT NOT NULL,
	is_cover INTEGER NOT NULL DEFAULT 0,
	cover_artist TEXT NOT NULL DEFAULT '',
	bpm TEXT NOT NULL DEFAULT '',
	tuning TEXT NOT NULL DEFAULT '',
	streaming_url TEXT NOT NULL DEFAULT '',
	lyrics TEXT NOT NULL DEFAULT '',
	notes TEXT NOT NULL DEFAULT '',
	attachments_json TEXT NOT NULL DEFAULT '[]'
);

INSERT INTO songs_old (
	id, band_id, name, duration, key_sig, position, created_at,
	is_cover, cover_artist, bpm, tuning, streaming_url, lyrics, notes, attachments_json
)
SELECT
	id, band_id, name, duration, key_sig, position, created_at,
	is_cover, cover_artist, bpm, tuning, streaming_url, lyrics, notes, attachments_json
FROM songs;

DROP TABLE songs;
ALTER TABLE songs_old RENAME TO songs;

CREATE INDEX IF NOT EXISTS idx_songs_position ON songs(position);
