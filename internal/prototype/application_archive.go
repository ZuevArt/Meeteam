package prototype

const eventEndedExpr = `COALESCE(((e.data||e.overrides)->>'end_at')::timestamptz<=now(),false)`
const applicationArchivedExpr = `(t.status<>'active' OR ` + eventEndedExpr + ` OR a.status NOT IN ('pending','offered','accepted') OR (a.status='offered' AND a.offered_until<=now()))`
const effectiveApplicationStatusExpr = `CASE WHEN t.status='cancelled' THEN 'team_cancelled' WHEN ` + eventEndedExpr + ` AND (a.status IN ('pending','offered','accepted') OR a.reason='Мероприятие завершилось') THEN 'event_ended' WHEN a.status='offered' AND a.offered_until<=now() THEN 'expired' ELSE a.status END`
const closeEndedApplicationsSQL = `UPDATE applications a SET status='closed',reason='Мероприятие завершилось',updated_at=now() WHERE a.status IN ('pending','offered') AND EXISTS(SELECT 1 FROM events e WHERE e.id=a.event_id AND ` + eventEndedExpr + `)`

func listMyApplications(q *request) (any, error) {
	return list(q, `SELECT (to_jsonb(a)-'user_id'-'hidden_by_applicant')||jsonb_build_object('team_name',t.name,'event_title',COALESCE(e.overrides->>'title',e.data->>'title'),'vacancy_id',a.requested_vacancy_id,'archived',`+applicationArchivedExpr+`,'status',`+effectiveApplicationStatusExpr+`,'team_url',CASE WHEN t.status='active' THEN '/teams/'||t.id ELSE NULL END,'can_withdraw',a.status IN ('pending','offered') AND NOT `+applicationArchivedExpr+`,'archive_reason',CASE WHEN t.status='cancelled' THEN 'Команда расформирована' WHEN `+eventEndedExpr+` THEN 'Мероприятие завершилось' ELSE a.reason END) FROM applications a JOIN teams t ON t.id=a.team_id JOIN events e ON e.id=a.event_id WHERE a.user_id=$1 AND NOT a.hidden_by_applicant ORDER BY a.created_at DESC,a.id`, q.user.ID)
}
func (a *App) applicationArchiveRoutes() {
	a.route("DELETE /api/applications/{id}", "session", func(q *request) (any, error) {
		id := q.r.PathValue("id")
		var archived bool
		if e := q.tx.QueryRow(q, `SELECT `+applicationArchivedExpr+` FROM applications a JOIN teams t ON t.id=a.team_id JOIN events e ON e.id=a.event_id WHERE a.id=$1 AND a.user_id=$2 AND NOT a.hidden_by_applicant`, id, q.user.ID).Scan(&archived); e != nil {
			return nil, e
		}
		if !archived {
			return nil, conflict("Сначала отзовите активную заявку")
		}
		_, e := q.tx.Exec(q, "UPDATE applications SET hidden_by_applicant=true,updated_at=now() WHERE id=$1 AND user_id=$2", id, q.user.ID)
		return map[string]bool{"ok": true}, e
	})
}
