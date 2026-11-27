-- A separate, persistent boundary for laboratory/seed/provider test records.
-- Ordinary descriptions containing Lab/testing/contest are intentionally kept.
ALTER TABLE events ADD COLUMN is_test boolean NOT NULL DEFAULT false;

CREATE FUNCTION meeteam_is_test_event(event_id text, item jsonb) RETURNS boolean
LANGUAGE sql IMMUTABLE AS $$
 SELECT COALESCE(item->>'is_test','false')='true'
 OR lower(event_id) ~ '^(demo|qa|lab|test):'
 OR lower(COALESCE(item->>'source_id','')) ~ '^(demo|qa|lab|test)([-:]|$)'
 OR lower(COALESCE(item->>'source_event_id','')) ~ '^lab-'
 OR btrim(COALESCE(item->>'title','')) ~* '^(sandbox[[:space:]]+)?test([[:space:]]+[0-9]+)?$'
 OR COALESCE(item->>'official_url','') ~* '^https?://lab-demo[.]devfolio[.]co([/:]|$)'
 OR (COALESCE(item->>'official_url','')='https://example.org/event' AND
     (item->>'source_id'='control' OR item->>'source_event_id' IN ('baseline','untouched','new')))
$$;

CREATE FUNCTION meeteam_guard_test_event() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 NEW.is_test := NEW.is_test OR meeteam_is_test_event(NEW.id,NEW.data||NEW.overrides);
 IF TG_OP='UPDATE' THEN NEW.is_test:=NEW.is_test OR OLD.is_test; END IF;
 IF NEW.is_test THEN
  NEW.status:='hidden';
  NEW.status_override:=true;
 END IF;
 RETURN NEW;
END;
$$;
CREATE TRIGGER guard_test_event BEFORE INSERT OR UPDATE ON events
 FOR EACH ROW EXECUTE FUNCTION meeteam_guard_test_event();

UPDATE events SET is_test=true WHERE meeteam_is_test_event(id,data||overrides);
UPDATE event_sources SET data=data||'{"is_test":true}'::jsonb WHERE meeteam_is_test_event(id,data);
UPDATE staged_events SET data=data||'{"is_test":true}'::jsonb WHERE meeteam_is_test_event(id,data);
UPDATE duplicate_reviews SET candidate=candidate||'{"is_test":true}'::jsonb WHERE meeteam_is_test_event(candidate_id,candidate);
ALTER TABLE events ADD CONSTRAINT test_events_stay_hidden CHECK(NOT is_test OR status='hidden');
CREATE INDEX events_test_admin ON events(is_test,created_at DESC);
