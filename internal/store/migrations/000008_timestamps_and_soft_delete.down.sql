-- Restore the v7 schema, converting unix seconds back to the RFC3339 UTC text
-- that v7 code parses. Soft-deleted rows have no v7 equivalent and are dropped.
CREATE TABLE users_old (
	id TEXT PRIMARY KEY,
	email TEXT NOT NULL UNIQUE,
	phone TEXT NOT NULL DEFAULT '',
	name TEXT NOT NULL,
	password_hash TEXT NOT NULL,
	created_at TEXT NOT NULL,
	is_admin INTEGER NOT NULL DEFAULT 0
);

INSERT INTO users_old (id, email, phone, name, password_hash, created_at, is_admin)
SELECT id, email, phone, name, password_hash, strftime('%Y-%m-%dT%H:%M:%SZ', created_at, 'unixepoch'), is_admin
FROM users
WHERE deleted_at IS NULL;

CREATE TABLE bands_old (
	id TEXT PRIMARY KEY,
	name TEXT NOT NULL,
	created_at TEXT NOT NULL
);

INSERT INTO bands_old (id, name, created_at)
SELECT id, name, strftime('%Y-%m-%dT%H:%M:%SZ', created_at, 'unixepoch')
FROM bands
WHERE deleted_at IS NULL;

CREATE TABLE band_members_old (
	user_id TEXT NOT NULL,
	band_id TEXT NOT NULL,
	role TEXT NOT NULL DEFAULT 'member',
	PRIMARY KEY (user_id, band_id),
	FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE,
	FOREIGN KEY (band_id) REFERENCES bands(id) ON DELETE CASCADE
);

INSERT INTO band_members_old (user_id, band_id, role)
SELECT bm.user_id, bm.band_id, bm.role
FROM band_members bm
JOIN users_old u ON u.id = bm.user_id
JOIN bands_old b ON b.id = bm.band_id
WHERE bm.deleted_at IS NULL;

CREATE TABLE songs_old (
	id TEXT PRIMARY KEY,
	band_id TEXT NOT NULL CHECK (length(trim(band_id)) > 0),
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
	attachments_json TEXT NOT NULL DEFAULT '[]',
	FOREIGN KEY (band_id) REFERENCES bands(id) ON DELETE CASCADE
);

INSERT INTO songs_old (
	id, band_id, name, duration, key_sig, position, created_at,
	is_cover, cover_artist, bpm, tuning, streaming_url, lyrics, notes, attachments_json
)
SELECT
	s.id, s.band_id, s.name, s.duration, s.key_sig, s.position, strftime('%Y-%m-%dT%H:%M:%SZ', s.created_at, 'unixepoch'),
	s.is_cover, s.cover_artist, s.bpm, s.tuning, s.streaming_url, s.lyrics, s.notes, s.attachments_json
FROM songs s
JOIN bands_old b ON b.id = s.band_id
WHERE s.deleted_at IS NULL;

CREATE TABLE sessions_old (
	token TEXT PRIMARY KEY,
	user_id TEXT NOT NULL,
	expires_at TEXT NOT NULL,
	current_band_id TEXT REFERENCES bands(id) ON DELETE SET NULL,
	FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE
);

INSERT INTO sessions_old (token, user_id, expires_at, current_band_id)
SELECT s.token, s.user_id, strftime('%Y-%m-%dT%H:%M:%SZ', s.expires_at, 'unixepoch'), CASE WHEN b.id IS NOT NULL THEN s.current_band_id ELSE NULL END
FROM sessions s
JOIN users_old u ON u.id = s.user_id
LEFT JOIN bands_old b ON b.id = s.current_band_id;

CREATE TABLE invites_old (
	token TEXT PRIMARY KEY,
	band_id TEXT,
	email TEXT NOT NULL DEFAULT '',
	expires_at TEXT NOT NULL,
	used_at TEXT,
	created_at TEXT NOT NULL,
	created_by TEXT REFERENCES users(id) ON DELETE SET NULL,
	FOREIGN KEY (band_id) REFERENCES bands(id) ON DELETE CASCADE
);

INSERT INTO invites_old (token, band_id, email, expires_at, used_at, created_at, created_by)
SELECT
	i.token,
	i.band_id,
	i.email,
	strftime('%Y-%m-%dT%H:%M:%SZ', i.expires_at, 'unixepoch'),
	strftime('%Y-%m-%dT%H:%M:%SZ', i.used_at, 'unixepoch'),
	strftime('%Y-%m-%dT%H:%M:%SZ', i.created_at, 'unixepoch'),
	CASE WHEN u.id IS NOT NULL THEN i.created_by ELSE NULL END
FROM invites i
LEFT JOIN bands_old b ON b.id = i.band_id
LEFT JOIN users_old u ON u.id = i.created_by
WHERE i.band_id IS NULL OR b.id IS NOT NULL;

CREATE TABLE password_resets_old (
	token_hash TEXT PRIMARY KEY,
	user_id TEXT NOT NULL,
	expires_at TEXT NOT NULL,
	used_at TEXT NOT NULL DEFAULT '',
	created_at TEXT NOT NULL,
	FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE
);

INSERT INTO password_resets_old (token_hash, user_id, expires_at, used_at, created_at)
SELECT r.token_hash, r.user_id, strftime('%Y-%m-%dT%H:%M:%SZ', r.expires_at, 'unixepoch'), COALESCE(strftime('%Y-%m-%dT%H:%M:%SZ', r.used_at, 'unixepoch'), ''), strftime('%Y-%m-%dT%H:%M:%SZ', r.created_at, 'unixepoch')
FROM password_resets r
JOIN users_old u ON u.id = r.user_id;

DROP TABLE band_members;
DROP TABLE songs;
DROP TABLE sessions;
DROP TABLE invites;
DROP TABLE password_resets;
DROP TABLE bands;
DROP TABLE users;

ALTER TABLE users_old RENAME TO users;
ALTER TABLE bands_old RENAME TO bands;
ALTER TABLE band_members_old RENAME TO band_members;
ALTER TABLE songs_old RENAME TO songs;
ALTER TABLE sessions_old RENAME TO sessions;
ALTER TABLE invites_old RENAME TO invites;
ALTER TABLE password_resets_old RENAME TO password_resets;

CREATE INDEX IF NOT EXISTS idx_songs_position ON songs(position);
CREATE INDEX IF NOT EXISTS idx_songs_band_id ON songs(band_id);
CREATE INDEX IF NOT EXISTS idx_invites_band_id ON invites(band_id);
CREATE INDEX IF NOT EXISTS idx_password_resets_user_id ON password_resets(user_id);
