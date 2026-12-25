-- Tags are JSON-encoded text; filtering is applied with the shared store rules.
ALTER TABLE contracts ADD COLUMN tags TEXT NOT NULL DEFAULT '[]';
