ALTER TABLE events ADD COLUMN IF NOT EXISTS status_override boolean NOT NULL DEFAULT false;
