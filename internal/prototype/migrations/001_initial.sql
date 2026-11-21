CREATE TABLE IF NOT EXISTS users (
 id text PRIMARY KEY, email text UNIQUE NOT NULL, password_hash text NOT NULL,
 verified boolean NOT NULL DEFAULT false, role text NOT NULL DEFAULT 'user' CHECK(role IN ('user','admin')),
 profile jsonb NOT NULL DEFAULT '{}', avatar bytea, avatar_type text,
 created_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE IF NOT EXISTS sessions (
 token_hash text PRIMARY KEY, user_id text NOT NULL REFERENCES users ON DELETE CASCADE,
 csrf text NOT NULL, expires_at timestamptz NOT NULL
);
CREATE TABLE IF NOT EXISTS auth_tokens (
 token_hash text PRIMARY KEY, user_id text NOT NULL REFERENCES users ON DELETE CASCADE,
 kind text NOT NULL CHECK(kind IN ('verify','reset')), expires_at timestamptz NOT NULL
);
CREATE TABLE IF NOT EXISTS mail_outbox (
 id text PRIMARY KEY, user_id text REFERENCES users ON DELETE CASCADE, recipient text NOT NULL,
 subject text NOT NULL, body text NOT NULL, attempts int NOT NULL DEFAULT 0,
 sent_at timestamptz, next_attempt_at timestamptz NOT NULL DEFAULT now(), last_error text NOT NULL DEFAULT ''
);
CREATE TABLE IF NOT EXISTS events (
 id text PRIMARY KEY, data jsonb NOT NULL, overrides jsonb NOT NULL DEFAULT '{}',
 status text NOT NULL DEFAULT 'published' CHECK(status IN ('published','hidden','archived')),
 created_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE IF NOT EXISTS event_sources (
 id text PRIMARY KEY, event_id text REFERENCES events(id), source_id text NOT NULL,
 data jsonb NOT NULL, missing_count int NOT NULL DEFAULT 0, last_seen_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE IF NOT EXISTS sources (id text PRIMARY KEY, data jsonb NOT NULL);
CREATE TABLE IF NOT EXISTS import_cycles (
 id text PRIMARY KEY, status text NOT NULL DEFAULT 'queued' CHECK(status IN ('queued','running','completed','partial','failed')),
 requested_source text NOT NULL DEFAULT '', started_at timestamptz, finished_at timestamptz,
 created_at timestamptz NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX IF NOT EXISTS one_active_cycle ON import_cycles ((true)) WHERE status IN ('queued','running');
CREATE TABLE IF NOT EXISTS import_runs (
 id text PRIMARY KEY, cycle_id text REFERENCES import_cycles ON DELETE CASCADE, source_id text NOT NULL,
 status text NOT NULL, data jsonb NOT NULL, complete boolean NOT NULL DEFAULT false
);
CREATE TABLE IF NOT EXISTS staged_events (
 cycle_id text NOT NULL REFERENCES import_cycles ON DELETE CASCADE, id text NOT NULL,
 source_id text NOT NULL, data jsonb NOT NULL, PRIMARY KEY(cycle_id,id)
);
CREATE TABLE IF NOT EXISTS duplicate_reviews (
 id text PRIMARY KEY, cycle_id text REFERENCES import_cycles, candidate_id text NOT NULL,
 candidate jsonb NOT NULL, matches jsonb NOT NULL, status text NOT NULL DEFAULT 'pending',
 resolved_by text REFERENCES users ON DELETE SET NULL, created_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE IF NOT EXISTS distinct_pairs (a text NOT NULL,b text NOT NULL,PRIMARY KEY(a,b));
CREATE TABLE IF NOT EXISTS moderation_actions (
 id text PRIMARY KEY, actor_id text REFERENCES users ON DELETE SET NULL,
 event_id text REFERENCES events, action text NOT NULL, created_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE IF NOT EXISTS teams (
 id text PRIMARY KEY, captain_id text NOT NULL REFERENCES users ON DELETE RESTRICT,
 name text NOT NULL, description text NOT NULL DEFAULT '', requirements text NOT NULL DEFAULT '',
 status text NOT NULL DEFAULT 'draft' CHECK(status IN ('draft','active','cancelled')),
 created_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE IF NOT EXISTS team_members (
 team_id text NOT NULL REFERENCES teams ON DELETE CASCADE,
 user_id text NOT NULL REFERENCES users ON DELETE CASCADE, role text NOT NULL,
 PRIMARY KEY(team_id,user_id)
);
CREATE TABLE IF NOT EXISTS team_events (
 team_id text NOT NULL REFERENCES teams ON DELETE CASCADE, event_id text NOT NULL REFERENCES events,
 status text NOT NULL DEFAULT 'recruiting' CHECK(status IN ('recruiting','finalized','cancelled')),
 deadline timestamptz NOT NULL, openings jsonb NOT NULL DEFAULT '[]',
 PRIMARY KEY(team_id,event_id)
);
CREATE TABLE IF NOT EXISTS event_memberships (
 event_id text NOT NULL REFERENCES events, user_id text NOT NULL REFERENCES users ON DELETE CASCADE,
 team_id text NOT NULL REFERENCES teams ON DELETE CASCADE,
 PRIMARY KEY(event_id,user_id), FOREIGN KEY(team_id,user_id) REFERENCES team_members ON DELETE CASCADE
);
CREATE TABLE IF NOT EXISTS applications (
 id text PRIMARY KEY, team_id text NOT NULL, event_id text NOT NULL,
 user_id text NOT NULL REFERENCES users ON DELETE CASCADE, roles jsonb NOT NULL,
 message text NOT NULL, status text NOT NULL DEFAULT 'pending'
 CHECK(status IN ('pending','offered','accepted','rejected','withdrawn','expired','closed')),
 selected_role text, offered_until timestamptz, reason text NOT NULL DEFAULT '',
 created_at timestamptz NOT NULL DEFAULT now(), updated_at timestamptz NOT NULL DEFAULT now(),
 UNIQUE(team_id,event_id,user_id), FOREIGN KEY(team_id,event_id) REFERENCES team_events ON DELETE CASCADE
);
CREATE INDEX IF NOT EXISTS applications_offers ON applications(offered_until) WHERE status='offered';
CREATE INDEX IF NOT EXISTS sessions_expiry ON sessions(expires_at);
CREATE TABLE IF NOT EXISTS schema_migrations (version text PRIMARY KEY, applied_at timestamptz NOT NULL DEFAULT now());
