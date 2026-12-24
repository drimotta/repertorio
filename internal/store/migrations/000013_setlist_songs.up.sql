-- Ordered songs of a rehearsal, show, or tour. Rows point at the repertoire
-- instead of copying it, so renaming a song updates every setlist.
CREATE TABLE setlist_songs (
	project_id TEXT NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
	song_id TEXT NOT NULL REFERENCES songs(id) ON DELETE CASCADE,
	position INTEGER NOT NULL,
	PRIMARY KEY (project_id, song_id)
);

CREATE INDEX idx_setlist_songs_song_id ON setlist_songs(song_id);
