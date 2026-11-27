-- Individual recruitment seats. The old role quotas remain a derived capacity
-- projection so existing availability and shared-roster checks stay compatible.
CREATE TABLE recruitment_vacancies (
 id text PRIMARY KEY,
 team_id text NOT NULL,
 event_id text NOT NULL,
 role text NOT NULL,
 tasks text NOT NULL DEFAULT '',
 skills jsonb NOT NULL DEFAULT '[]',
 filled_by text REFERENCES users(id) ON DELETE SET NULL,
 FOREIGN KEY(team_id,event_id) REFERENCES team_events ON DELETE CASCADE
);
CREATE INDEX recruitment_vacancies_binding ON recruitment_vacancies(team_id,event_id);
CREATE TABLE application_vacancies (
 application_id text NOT NULL REFERENCES applications(id) ON DELETE CASCADE,
 vacancy_id text NOT NULL REFERENCES recruitment_vacancies(id) ON DELETE CASCADE,
 PRIMARY KEY(application_id,vacancy_id)
);
-- Migrate free capacity and active role reservations without inventing tasks or
-- skills. Existing members (including the captain) are already in the roster.
INSERT INTO recruitment_vacancies(id,team_id,event_id,role)
 SELECT 'legacy:'||md5(te.team_id||':'||te.event_id||':'||(o->>'role')||':'||n),te.team_id,te.event_id,o->>'role'
 FROM team_events te CROSS JOIN LATERAL jsonb_array_elements(te.openings) o
 CROSS JOIN LATERAL generate_series(1,GREATEST(0,(o->>'places')::int-(SELECT count(*)::int FROM team_members m WHERE m.team_id=te.team_id AND m.role=o->>'role'))) n;
-- Keep occupied slots hidden from the editor; leaving or account deletion reopens them.
INSERT INTO recruitment_vacancies(id,team_id,event_id,role,filled_by)
 SELECT 'member:'||md5(te.team_id||':'||te.event_id||':'||m.user_id),te.team_id,te.event_id,m.role,m.user_id
 FROM team_events te JOIN teams t ON t.id=te.team_id JOIN team_members m ON m.team_id=t.id;
-- Reserve the same seat for repeated offers to the same person across events.
WITH candidates AS (
 SELECT DISTINCT a.team_id,te.event_id,a.selected_role,a.user_id
 FROM applications a JOIN team_events te ON te.team_id=a.team_id AND te.status='recruiting'
 WHERE a.status='offered' AND a.offered_until>now()
), ranked AS (
 SELECT *,row_number() OVER(PARTITION BY team_id,event_id,selected_role ORDER BY user_id) seat FROM candidates
), seats AS (
 SELECT *,row_number() OVER(PARTITION BY team_id,event_id,role ORDER BY id) seat FROM recruitment_vacancies WHERE filled_by IS NULL
)
INSERT INTO application_vacancies(application_id,vacancy_id)
 SELECT a.id,s.id FROM ranked r JOIN seats s ON s.team_id=r.team_id AND s.event_id=r.event_id AND s.role=r.selected_role AND s.seat=r.seat
 JOIN applications a ON a.team_id=r.team_id AND a.user_id=r.user_id AND a.selected_role=r.selected_role AND a.status='offered' AND a.offered_until>now();

-- A confirmed shared roster cannot accept any further candidates on other events.
UPDATE applications a SET status='closed',reason='Общий состав команды подтверждён',updated_at=now()
 WHERE a.status='pending' AND EXISTS(SELECT 1 FROM team_events te WHERE te.team_id=a.team_id AND te.status='finalized');
