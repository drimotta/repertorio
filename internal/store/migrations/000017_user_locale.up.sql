-- Default language chosen by the user. Empty means they have not chosen one, so
-- each browser keeps following its own language.
ALTER TABLE users ADD COLUMN locale TEXT NOT NULL DEFAULT '';
