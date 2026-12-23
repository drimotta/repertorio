-- Rebuild user-facing entity tables so created_at and updated_at carry SQLite
-- RFC3339 UTC defaults and deleted_at supports soft deletion.
CREATE TABLE users_new (
	id TEXT PRIMARY KEY,
	email TEXT NOT NULL,
	phone TEXT NOT NULL DEFAULT '',
	name TEXT NOT NULL,
	password_hash TEXT NOT NULL,
	is_admin INTEGER NOT NULL DEFAULT 0,
	created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now')),
	updated_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now')),
	deleted_at TEXT
);

INSERT INTO users_new (id, email, phone, name, password_hash, is_admin, created_at, updated_at, deleted_at)
SELECT
	id,
	email,
	phone,
	name,
	password_hash,
	is_admin,
	COALESCE(NULLIF(created_at, ''), strftime('%Y-%m-%dT%H:%M:%fZ', 'now')),
	COALESCE(NULLIF(created_at, ''), strftime('%Y-%m-%dT%H:%M:%fZ', 'now')),
	NULL
FROM users;

CREATE TABLE bands_new (
	id TEXT PRIMARY KEY,
	name TEXT NOT NULL,
	created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now')),
	updated_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now')),
	deleted_at TEXT
);

INSERT INTO bands_new (id, name, created_at, updated_at, deleted_at)
SELECT
	id,
	name,
	COALESCE(NULLIF(created_at, ''), strftime('%Y-%m-%dT%H:%M:%fZ', 'now')),
	COALESCE(NULLIF(created_at, ''), strftime('%Y-%m-%dT%H:%M:%fZ', 'now')),
	NULL
FROM bands;

CREATE TABLE band_members_new (
	user_id TEXT NOT NULL,
	band_id TEXT NOT NULL,
	role TEXT NOT NULL DEFAULT 'member',
	created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now')),
	updated_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now')),
	deleted_at TEXT,
	PRIMARY KEY (user_id, band_id),
	FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE,
	FOREIGN KEY (band_id) REFERENCES bands(id) ON DELETE CASCADE
);

INSERT INTO band_members_new (user_id, band_id, role, created_at, updated_at, deleted_at)
SELECT
	user_id,
	band_id,
	role,
	strftime('%Y-%m-%dT%H:%M:%fZ', 'now'),
	strftime('%Y-%m-%dT%H:%M:%fZ', 'now'),
	NULL
FROM band_members;

CREATE TABLE songs_new (
	id TEXT PRIMARY KEY,
	band_id TEXT NOT NULL CHECK (length(trim(band_id)) > 0),
	name TEXT NOT NULL,
	duration TEXT NOT NULL DEFAULT '',
	key_sig TEXT NOT NULL DEFAULT '',
	position INTEGER NOT NULL,
	is_cover INTEGER NOT NULL DEFAULT 0,
	cover_artist TEXT NOT NULL DEFAULT '',
	bpm TEXT NOT NULL DEFAULT '',
	tuning TEXT NOT NULL DEFAULT '',
	streaming_url TEXT NOT NULL DEFAULT '',
	lyrics TEXT NOT NULL DEFAULT '',
	notes TEXT NOT NULL DEFAULT '',
	attachments_json TEXT NOT NULL DEFAULT '[]',
	created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now')),
	updated_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now')),
	deleted_at TEXT,
	FOREIGN KEY (band_id) REFERENCES bands(id) ON DELETE CASCADE
);

INSERT INTO songs_new (
	id, band_id, name, duration, key_sig, position,
	is_cover, cover_artist, bpm, tuning, streaming_url, lyrics, notes, attachments_json,
	created_at, updated_at, deleted_at
)
SELECT
	id, band_id, name, duration, key_sig, position,
	is_cover, cover_artist, bpm, tuning, streaming_url, lyrics, notes, attachments_json,
	COALESCE(NULLIF(created_at, ''), strftime('%Y-%m-%dT%H:%M:%fZ', 'now')),
	COALESCE(NULLIF(created_at, ''), strftime('%Y-%m-%dT%H:%M:%fZ', 'now')),
	NULL
FROM songs;

-- Rebuild ephemeral token tables with SQLite created_at and expires_at defaults
-- (and without updated_at or deleted_at).
CREATE TABLE sessions_new (
	token TEXT PRIMARY KEY,
	user_id TEXT NOT NULL,
	current_band_id TEXT REFERENCES bands(id) ON DELETE SET NULL,
	created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now')),
	expires_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now', '+7 days')),
	FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE
);

INSERT INTO sessions_new (token, user_id, current_band_id, created_at, expires_at)
SELECT
	token,
	user_id,
	current_band_id,
	COALESCE(strftime('%Y-%m-%dT%H:%M:%fZ', expires_at, '-7 days'), strftime('%Y-%m-%dT%H:%M:%fZ', 'now')),
	expires_at
FROM sessions;

CREATE TABLE invites_new (
	token TEXT PRIMARY KEY,
	band_id TEXT,
	email TEXT NOT NULL DEFAULT '',
	created_by TEXT REFERENCES users(id) ON DELETE SET NULL,
	used_at TEXT,
	created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now')),
	expires_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now', '+7 days')),
	FOREIGN KEY (band_id) REFERENCES bands(id) ON DELETE CASCADE
);

INSERT INTO invites_new (token, band_id, email, created_by, used_at, created_at, expires_at)
SELECT
	token,
	band_id,
	email,
	created_by,
	used_at,
	COALESCE(NULLIF(created_at, ''), strftime('%Y-%m-%dT%H:%M:%fZ', 'now')),
	expires_at
FROM invites;

CREATE TABLE password_resets_new (
	token_hash TEXT PRIMARY KEY,
	user_id TEXT NOT NULL,
	used_at TEXT NOT NULL DEFAULT '',
	created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now')),
	expires_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now', '+1 hour')),
	FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE
);

INSERT INTO password_resets_new (token_hash, user_id, used_at, created_at, expires_at)
SELECT
	token_hash,
	user_id,
	used_at,
	COALESCE(NULLIF(created_at, ''), strftime('%Y-%m-%dT%H:%M:%fZ', 'now')),
	expires_at
FROM password_resets;

-- Drop dependent child tables before parent tables, then rename parents first.
DROP TABLE band_members;
DROP TABLE songs;
DROP TABLE sessions;
DROP TABLE invites;
DROP TABLE password_resets;
DROP TABLE bands;
DROP TABLE users;

ALTER TABLE users_new RENAME TO users;
ALTER TABLE bands_new RENAME TO bands;
ALTER TABLE band_members_new RENAME TO band_members;
ALTER TABLE songs_new RENAME TO songs;
ALTER TABLE sessions_new RENAME TO sessions;
ALTER TABLE invites_new RENAME TO invites;
ALTER TABLE password_resets_new RENAME TO password_resets;

CREATE UNIQUE INDEX IF NOT EXISTS idx_users_email_active ON users(email) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_songs_position ON songs(position);
CREATE INDEX IF NOT EXISTS idx_songs_band_id ON songs(band_id);
CREATE INDEX IF NOT EXISTS idx_invites_band_id ON invites(band_id);
CREATE INDEX IF NOT EXISTS idx_password_resets_user_id ON password_resets(user_id);
