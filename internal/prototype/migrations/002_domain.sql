ALTER TABLE teams ADD COLUMN IF NOT EXISTS draft_data jsonb NOT NULL DEFAULT '{}';
CREATE TABLE IF NOT EXISTS finalized_members (
 team_id text NOT NULL, event_id text NOT NULL, user_id text NOT NULL REFERENCES users ON DELETE CASCADE,
 role text NOT NULL, PRIMARY KEY(team_id,event_id,user_id),
 FOREIGN KEY(team_id,event_id) REFERENCES team_events ON DELETE CASCADE
);
CREATE TABLE IF NOT EXISTS deletion_receipts (
 user_hash text PRIMARY KEY, deleted_at timestamptz NOT NULL DEFAULT now()
);
