-- Rehearsals, shows, and tours share one table so a setlist can belong to any
-- of them through a single foreign key. The CHECK keeps the kinds honest: only
-- rehearsals and shows have a date, a venue, and optionally a tour.
--
-- starts_at is a wall-clock 'YYYY-MM-DDTHH:MM' at the venue, not a unix time.
CREATE TABLE projects (
	id TEXT PRIMARY KEY,
	band_id TEXT NOT NULL REFERENCES bands(id) ON DELETE CASCADE,
	kind TEXT NOT NULL CHECK (kind IN ('rehearsal', 'show', 'tour')),
	name TEXT NOT NULL DEFAULT '',
	starts_at TEXT,
	venue_id TEXT REFERENCES venues(id),
	tour_id TEXT REFERENCES projects(id) ON DELETE SET NULL,
	created_at INTEGER NOT NULL DEFAULT (unixepoch()),
	updated_at INTEGER NOT NULL DEFAULT (unixepoch()),
	deleted_at INTEGER,
	CHECK (
		(kind = 'tour' AND starts_at IS NULL AND venue_id IS NULL AND tour_id IS NULL)
		OR (kind <> 'tour' AND starts_at IS NOT NULL AND venue_id IS NOT NULL)
	)
);

CREATE INDEX idx_projects_band_id ON projects(band_id);
CREATE INDEX idx_projects_tour_id ON projects(tour_id);
