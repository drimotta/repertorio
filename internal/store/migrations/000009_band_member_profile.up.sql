-- Add per-band artist persona fields to band_members so a user can carry
-- distinct stage names and instruments across different bands.
ALTER TABLE band_members ADD COLUMN stage_name TEXT NOT NULL DEFAULT '';
ALTER TABLE band_members ADD COLUMN instrument TEXT NOT NULL DEFAULT '';
