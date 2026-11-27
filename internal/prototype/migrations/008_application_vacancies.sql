-- One request belongs to one explicit vacancy. Keep historical IDs/snapshots
-- even if a captain later removes that vacancy from recruitment.
ALTER TABLE applications ADD COLUMN IF NOT EXISTS requested_vacancy_id text;
ALTER TABLE applications ADD COLUMN IF NOT EXISTS vacancy_role text NOT NULL DEFAULT '';
ALTER TABLE applications ADD COLUMN IF NOT EXISTS vacancy_tasks text NOT NULL DEFAULT '';
ALTER TABLE applications ADD COLUMN IF NOT EXISTS hidden_by_applicant boolean NOT NULL DEFAULT false;
ALTER TABLE applications DROP CONSTRAINT IF EXISTS applications_team_id_event_id_user_id_key;

CREATE TEMP TABLE split_application_roles ON COMMIT DROP AS
 SELECT a.id original_id,a.team_id,a.event_id,a.user_id,a.message,a.status,a.selected_role,a.offered_until,a.reason,a.created_at,a.updated_at,r.role,
 row_number() OVER(PARTITION BY a.id ORDER BY (r.role=COALESCE(a.selected_role,'')) DESC,r.ord) position
 FROM applications a CROSS JOIN LATERAL
 (SELECT value role,min(ordinality) ord FROM jsonb_array_elements_text(a.roles) WITH ORDINALITY GROUP BY value) r;

UPDATE applications a SET roles=jsonb_build_array(s.role),vacancy_role=s.role
 FROM split_application_roles s WHERE a.id=s.original_id AND s.position=1;
INSERT INTO applications(id,team_id,event_id,user_id,roles,message,status,reason,created_at,updated_at,vacancy_role)
 SELECT 'split:'||md5(original_id||':'||role),team_id,event_id,user_id,jsonb_build_array(role),message,
 CASE WHEN status IN ('offered','accepted') THEN 'closed' ELSE status END,
 CASE WHEN status IN ('offered','accepted') THEN 'Выбрана другая вакансия в исторической заявке' ELSE reason END,
 created_at,updated_at,role FROM split_application_roles WHERE position>1 ON CONFLICT(id) DO NOTHING;

UPDATE applications a SET requested_vacancy_id=COALESCE(a.requested_vacancy_id,
 (SELECT v.id FROM recruitment_vacancies v JOIN application_vacancies av ON av.vacancy_id=v.id WHERE av.application_id=a.id AND v.event_id=a.event_id AND v.role=a.vacancy_role ORDER BY v.id LIMIT 1),
 (SELECT v.id FROM recruitment_vacancies v WHERE v.team_id=a.team_id AND v.event_id=a.event_id AND v.role=a.vacancy_role
 AND ((a.status='accepted' AND v.filled_by=a.user_id) OR (a.status<>'accepted' AND v.filled_by IS NULL AND v.id NOT LIKE 'member:%'))
 ORDER BY (v.filled_by=a.user_id) DESC NULLS LAST,v.id LIMIT 1));
UPDATE applications a SET vacancy_tasks=v.tasks FROM recruitment_vacancies v WHERE v.id=a.requested_vacancy_id;
UPDATE applications SET status='closed',reason='Вакансия больше недоступна',updated_at=now() WHERE requested_vacancy_id IS NULL AND status IN ('pending','offered');
CREATE UNIQUE INDEX IF NOT EXISTS applications_one_live_vacancy ON applications(team_id,event_id,user_id,requested_vacancy_id) WHERE status IN ('pending','offered');

-- Old private drafts are retained as cancelled records, never auto-published.
UPDATE teams SET status='cancelled' WHERE status='draft';
UPDATE team_events SET status='cancelled' WHERE team_id IN (SELECT id FROM teams WHERE status='cancelled');
DELETE FROM event_memberships WHERE team_id IN (SELECT id FROM teams WHERE status='cancelled');
UPDATE applications SET status='closed',reason='Команда расформирована',updated_at=now() WHERE team_id IN (SELECT id FROM teams WHERE status='cancelled') AND status IN ('pending','offered','accepted');
ALTER TABLE teams ALTER COLUMN status SET DEFAULT 'active';
ALTER TABLE teams DROP CONSTRAINT IF EXISTS teams_status_check;
ALTER TABLE teams ADD CONSTRAINT teams_status_check CHECK(status IN ('active','cancelled'));
