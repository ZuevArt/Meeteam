package prototype

import (
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

func jsonUnmarshal(b []byte, v any) error { return json.Unmarshal(b, v) }

type Opening struct {
	Role   string `json:"role"`
	Places int    `json:"places"`
}
type TeamInput struct {
	Name         string               `json:"name"`
	Description  string               `json:"description"`
	Requirements string               `json:"requirements"`
	CaptainRole  string               `json:"captain_role"`
	EventID      string               `json:"event_id"`
	Deadline     time.Time            `json:"deadline"`
	Openings     []Opening            `json:"openings"`
	Vacancies    []RecruitmentVacancy `json:"vacancies"`
	Publish      bool                 `json:"publish"`
	TeamAllowed  bool                 `json:"team_allowed"`
}

func validOpenings(o []Opening) bool {
	if len(o) == 0 || len(o) > 20 {
		return false
	}
	seen := map[string]bool{}
	for _, v := range o {
		if !slices.Contains(Roles, v.Role) || v.Places < 1 || v.Places > 100 || seen[v.Role] {
			return false
		}
		seen[v.Role] = true
	}
	return true
}
func captain(q *request, id string) error {
	var owner, state string
	if e := q.tx.QueryRow(q, "SELECT captain_id,status FROM teams WHERE id=$1", id).Scan(&owner, &state); e != nil {
		return e
	}
	if owner != q.user.ID {
		return forbidden()
	}
	if state == "cancelled" {
		return conflict("Команда отменена")
	}
	return nil
}

// All events share one roster; the first finalization freezes structural changes.
func mutableRoster(q *request, id string) error {
	var frozen bool
	if e := q.tx.QueryRow(q, "SELECT EXISTS(SELECT 1 FROM team_events WHERE team_id=$1 AND status='finalized')", id).Scan(&frozen); e != nil {
		return e
	}
	if frozen {
		return conflict("Общий состав и условия набора зафиксированы. Можно менять только описание команды")
	}
	return nil
}
func eventOpen(q *request, id string) error {
	var allowed bool
	e := q.tx.QueryRow(q, `SELECT status='published' AND NOT is_test AND COALESCE(((data||overrides)->>'end_at')::timestamptz>now(),true) AND COALESCE(((data||overrides)->>'registration_deadline_at')::timestamptz>now(),true) FROM events WHERE id=$1`, id).Scan(&allowed)
	if e != nil {
		return e
	}
	if !allowed {
		return conflict("Событие недоступно для нового набора")
	}
	return nil
}
func expire(q *request) error {
	_, e := q.tx.Exec(q, `UPDATE applications SET status='expired',reason='Срок подтверждения истёк',updated_at=now() WHERE status='offered' AND offered_until<=now()`)
	return e
}
func teamDetail(q *request, id string) (any, error) {
	t, e := one(q, `SELECT to_jsonb(t)-'draft_data' FROM teams t WHERE id=$1 AND (status<>'draft' OR captain_id=$2) AND (NOT EXISTS(SELECT 1 FROM team_events x JOIN events e ON e.id=x.event_id WHERE x.team_id=t.id AND e.is_test) OR EXISTS(SELECT 1 FROM team_events x JOIN events e ON e.id=x.event_id WHERE x.team_id=t.id AND NOT e.is_test))`, id, q.user.ID)
	if e != nil {
		return nil, e
	}
	members, e := list(q, `SELECT jsonb_build_object('id',u.id,'name',u.profile->>'name','role',m.role,'has_avatar',u.avatar IS NOT NULL,'contact',CASE WHEN $2=t.captain_id OR (u.id=t.captain_id AND EXISTS(SELECT 1 FROM team_members WHERE team_id=t.id AND user_id=$2)) THEN u.profile->>'contact' ELSE NULL END) FROM team_members m JOIN users u ON u.id=m.user_id JOIN teams t ON t.id=m.team_id WHERE m.team_id=$1 ORDER BY (u.id=t.captain_id) DESC`, id, q.user.ID)
	if e != nil {
		return nil, e
	}
	events, e := list(q, `SELECT to_jsonb(te)||jsonb_build_object('event_title',COALESCE(e.overrides->>'title',e.data->>'title'),'confirmed_roster',COALESCE((SELECT jsonb_agg(jsonb_build_object('id',u.id,'name',u.profile->>'name','role',f.role)) FROM finalized_members f JOIN users u ON u.id=f.user_id WHERE f.team_id=te.team_id AND f.event_id=te.event_id),'[]'::jsonb)) FROM team_events te JOIN events e ON e.id=te.event_id WHERE team_id=$1 AND NOT e.is_test`, id)
	if t["captain_id"] == q.user.ID {
		var raw []byte
		if er := q.tx.QueryRow(q, "SELECT draft_data FROM teams WHERE id=$1", id).Scan(&raw); er != nil {
			return nil, er
		}
		var draft any
		_ = json.Unmarshal(raw, &draft)
		t["draft_data"] = draft
	}
	if e != nil {
		return nil, e
	}
	if e = enrichTeamEvents(q, id, events); e != nil {
		return nil, e
	}
	t["members"], t["events"] = members, events
	return t, e
}
func validateCapacity(q *request, team string, o []Opening) error {
	counts, e := list(q, `SELECT jsonb_build_object('role',role,'count',count(*)) FROM team_members WHERE team_id=$1 GROUP BY role`, team)
	if e != nil {
		return e
	}
	for _, c := range counts {
		found := false
		for _, v := range o {
			if v.Role == c["role"] && float64(v.Places) >= c["count"].(float64) {
				found = true
			}
		}
		if !found {
			return conflict("Сначала явно исключите участников: мест не может быть меньше занятого состава")
		}
	}
	stats, err := vacancyStats(q, team, o)
	if err != nil {
		return err
	}
	for _, v := range stats {
		if v.Occupied+v.Reserved > v.Places {
			return conflict("Нельзя уменьшить количество мест ниже занятого и зарезервированного")
		}
	}
	var reservedRoles []string
	rows, err := q.tx.Query(q, "SELECT DISTINCT selected_role FROM applications WHERE team_id=$1 AND status='offered' AND offered_until>now()", team)
	if err != nil {
		return err
	}
	for rows.Next() {
		var role string
		if err = rows.Scan(&role); err != nil {
			rows.Close()
			return err
		}
		reservedRoles = append(reservedRoles, role)
	}
	rows.Close()
	if err = rows.Err(); err != nil {
		return err
	}
	for _, role := range reservedRoles {
		found := false
		for _, v := range o {
			found = found || v.Role == role
		}
		if !found {
			return conflict("Роль имеет действующие резервы")
		}
	}
	return nil
}
func bindEvent(q *request, team, event string, deadline time.Time, o []Opening, seats ...[]RecruitmentVacancy) error {
	var input []RecruitmentVacancy
	if len(seats) > 0 {
		input = seats[0]
	}
	if input != nil {
		if e := validateVacancies(input); e != nil {
			return e
		}
		var e error
		o, e = capacityForVacancies(q, team, input)
		if e != nil {
			return e
		}
	}
	if deadline.Before(time.Now()) || !validOpenings(o) {
		return bad("Укажите будущий срок и корректные роли/места")
	}
	if e := eventOpen(q, event); e != nil {
		return e
	}
	if e := validateCapacity(q, team, o); e != nil {
		return e
	}
	_, e := q.tx.Exec(q, `INSERT INTO team_events(team_id,event_id,deadline,openings) VALUES($1,$2,$3,$4)`, team, event, deadline, jsonBytes(o))
	if e != nil {
		return e
	}
	_, e = q.tx.Exec(q, `INSERT INTO event_memberships(event_id,user_id,team_id) SELECT $1,user_id,team_id FROM team_members WHERE team_id=$2`, event, team)
	if e != nil {
		return e
	}
	if input != nil {
		return saveVacancies(q, team, event, input)
	}
	return legacyVacancies(q, team, event, o)
}
func (a *App) teamRoutes() {
	a.route("GET /api/teams/{id}", "public", func(q *request) (any, error) { return teamDetail(q, q.r.PathValue("id")) })
	a.route("GET /api/me/teams", "session", func(q *request) (any, error) {
		return list(q, `SELECT (to_jsonb(t)-'draft_data')||jsonb_build_object('pending_count',CASE WHEN t.captain_id=$1 THEN (SELECT count(*) FROM applications a WHERE a.team_id=t.id AND a.status='pending') ELSE 0 END) FROM teams t JOIN team_members m ON t.id=m.team_id WHERE m.user_id=$1 AND (NOT EXISTS(SELECT 1 FROM team_events x JOIN events e ON e.id=x.event_id WHERE x.team_id=t.id AND e.is_test) OR EXISTS(SELECT 1 FROM team_events x JOIN events e ON e.id=x.event_id WHERE x.team_id=t.id AND NOT e.is_test)) ORDER BY t.created_at DESC`, q.user.ID)
	})
	a.route("POST /api/teams", "session", func(q *request) (any, error) {
		if e := requireProfile(q); e != nil {
			return nil, e
		}
		var in TeamInput
		if e := q.decode(&in); e != nil {
			return nil, e
		}
		if !slices.Contains(Roles, in.CaptainRole) {
			return nil, bad("Выберите роль капитана")
		}
		if in.Publish && (strings.TrimSpace(in.Name) == "" || strings.TrimSpace(in.Description) == "" || strings.TrimSpace(in.Requirements) == "" || !in.TeamAllowed) {
			return nil, bad("Заполните поля и подтвердите командное участие по правилам события")
		}
		id := uid()
		status := "draft"
		if in.Publish {
			status = "active"
		}
		_, e := q.tx.Exec(q, `INSERT INTO teams(id,captain_id,name,description,requirements,status) VALUES($1,$2,$3,$4,$5,$6)`, id, q.user.ID, in.Name, in.Description, in.Requirements, status)
		if e != nil {
			return nil, e
		}
		if _, e = q.tx.Exec(q, "INSERT INTO team_members VALUES($1,$2,$3)", id, q.user.ID, in.CaptainRole); e != nil {
			return nil, e
		}
		if _, e = q.tx.Exec(q, "UPDATE teams SET draft_data=$1 WHERE id=$2", jsonBytes(in), id); e != nil {
			return nil, e
		}
		if in.EventID != "" && (in.Publish || ((validOpenings(in.Openings) || in.Vacancies != nil) && in.Deadline.After(time.Now()) && in.TeamAllowed)) {
			if e = bindEvent(q, id, in.EventID, in.Deadline, in.Openings, in.Vacancies); e != nil {
				return nil, e
			}
		} else if in.Publish {
			return nil, bad("Выберите событие")
		}
		return map[string]string{"id": id}, nil
	})
	a.route("PATCH /api/teams/{id}", "session", func(q *request) (any, error) {
		id := q.r.PathValue("id")
		if e := captain(q, id); e != nil {
			return nil, e
		}
		var in struct {
			Name, Requirements *string
			Description        string
			Publish            bool
		}
		if e := q.decode(&in); e != nil {
			return nil, e
		}
		var finalized bool
		if e := q.tx.QueryRow(q, "SELECT EXISTS(SELECT 1 FROM team_events WHERE team_id=$1 AND status='finalized')", id).Scan(&finalized); e != nil {
			return nil, e
		}
		if finalized {
			if in.Name != nil || in.Requirements != nil || in.Publish {
				return nil, conflict("После финализации можно менять только описание")
			}
			if strings.TrimSpace(in.Description) == "" {
				return nil, bad("Заполните описание")
			}
			_, e := q.tx.Exec(q, "UPDATE teams SET description=$1 WHERE id=$2", in.Description, id)
			return map[string]bool{"ok": true}, e
		}
		if in.Name == nil || in.Requirements == nil || strings.TrimSpace(*in.Name) == "" || strings.TrimSpace(in.Description) == "" || strings.TrimSpace(*in.Requirements) == "" {
			return nil, bad("Заполните название, описание и требования")
		}
		var n int
		if e := q.tx.QueryRow(q, "SELECT count(*) FROM team_events WHERE team_id=$1", id).Scan(&n); e != nil {
			return nil, e
		}
		if in.Publish && n == 0 {
			return nil, bad("Добавьте событие")
		}
		_, e := q.tx.Exec(q, `UPDATE teams SET name=$1,description=$2,requirements=$3,status=CASE WHEN $4 THEN 'active' ELSE status END WHERE id=$5 AND status<>'cancelled'`, in.Name, in.Description, in.Requirements, in.Publish, id)
		return map[string]bool{"ok": true}, e
	})
	a.route("POST /api/teams/{id}/events", "session", func(q *request) (any, error) {
		id := q.r.PathValue("id")
		if e := mutableRoster(q, id); e != nil {
			return nil, e
		}
		if e := captain(q, id); e != nil {
			return nil, e
		}
		var in struct {
			EventID        string `json:"event_id"`
			ReplaceEventID string `json:"replace_event_id"`
			Deadline       time.Time
			Openings       []Opening
			Vacancies      []RecruitmentVacancy `json:"vacancies"`
			TeamAllowed    bool                 `json:"team_allowed"`
		}
		if e := q.decode(&in); e != nil {
			return nil, e
		}
		if !in.TeamAllowed {
			return nil, bad("Подтвердите, что правила допускают командное участие")
		}
		if in.ReplaceEventID != "" {
			var status string
			if e := q.tx.QueryRow(q, "SELECT status FROM team_events WHERE team_id=$1 AND event_id=$2", id, in.ReplaceEventID).Scan(&status); e != nil {
				return nil, e
			}
			if status != "recruiting" {
				return nil, conflict("Финализированное участие нельзя переназначить")
			}
			var count int
			if e := q.tx.QueryRow(q, "SELECT count(*) FROM applications WHERE team_id=$1 AND event_id=$2", id, in.ReplaceEventID).Scan(&count); e != nil {
				return nil, e
			}
			if count > 0 {
				return nil, conflict("Переназначение доступно только до первой заявки; иначе добавьте новое событие")
			}
			if _, e := q.tx.Exec(q, "UPDATE team_events SET status='cancelled' WHERE team_id=$1 AND event_id=$2", id, in.ReplaceEventID); e != nil {
				return nil, e
			}
			if _, e := q.tx.Exec(q, "DELETE FROM event_memberships WHERE team_id=$1 AND event_id=$2", id, in.ReplaceEventID); e != nil {
				return nil, e
			}
		}
		e := bindEvent(q, id, in.EventID, in.Deadline, in.Openings, in.Vacancies)
		return map[string]bool{"ok": true}, e
	})
	a.route("PATCH /api/teams/{id}/events/{event}", "session", func(q *request) (any, error) {
		id, event := q.r.PathValue("id"), q.r.PathValue("event")
		if e := mutableRoster(q, id); e != nil {
			return nil, e
		}
		if e := captain(q, id); e != nil {
			return nil, e
		}
		var in struct {
			Deadline  time.Time
			Openings  []Opening
			Vacancies []RecruitmentVacancy `json:"vacancies"`
		}
		if e := q.decode(&in); e != nil {
			return nil, e
		}
		if e := expire(q); e != nil {
			return nil, e
		}
		if in.Vacancies != nil {
			if e := validateVacancies(in.Vacancies); e != nil {
				return nil, e
			}
			var e error
			in.Openings, e = capacityForVacancies(q, id, in.Vacancies)
			if e != nil {
				return nil, e
			}
		}
		if in.Deadline.Before(time.Now()) || !validOpenings(in.Openings) {
			return nil, bad("Проверьте срок и роли")
		}
		if e := validateCapacity(q, id, in.Openings); e != nil {
			return nil, e
		}
		offers, e := list(q, `SELECT jsonb_build_object('role',selected_role,'count',count(*)) FROM applications WHERE team_id=$1 AND event_id=$2 AND status='offered' GROUP BY selected_role`, id, event)
		if e != nil {
			return nil, e
		}
		for _, v := range offers {
			var occupied int
			if e = q.tx.QueryRow(q, "SELECT count(*) FROM team_members WHERE team_id=$1 AND role=$2", id, v["role"]).Scan(&occupied); e != nil {
				return nil, e
			}
			ok := false
			for _, o := range in.Openings {
				if o.Role == v["role"] && float64(o.Places-occupied) >= v["count"].(float64) {
					ok = true
				}
			}
			if !ok {
				return nil, conflict("Нельзя удалить зарезервированные места")
			}
		}
		tag, e := q.tx.Exec(q, "UPDATE team_events SET deadline=$1,openings=$2 WHERE team_id=$3 AND event_id=$4 AND status='recruiting'", in.Deadline, jsonBytes(in.Openings), id, event)
		if e != nil {
			return nil, e
		}
		if tag.RowsAffected() == 0 {
			return nil, conflict("Набор уже завершён")
		}
		if in.Vacancies != nil {
			if e := saveVacancies(q, id, event, in.Vacancies); e != nil {
				return nil, e
			}
		} else {
			if e := legacyVacancies(q, id, event, in.Openings); e != nil {
				return nil, e
			}
		}
		return map[string]bool{"ok": true}, nil
	})
	a.route("POST /api/teams/{id}/events/{event}/finalize", "session", func(q *request) (any, error) {
		id, event := q.r.PathValue("id"), q.r.PathValue("event")
		if e := captain(q, id); e != nil {
			return nil, e
		}
		if e := expire(q); e != nil {
			return nil, e
		}
		var offers int
		if e := q.tx.QueryRow(q, "SELECT count(*) FROM applications WHERE team_id=$1 AND status='offered'", id).Scan(&offers); e != nil {
			return nil, e
		}
		if offers > 0 {
			return nil, conflict("Дождитесь ответов по предложениям или окончания резерва")
		}
		tag, e := q.tx.Exec(q, "UPDATE team_events SET status='finalized' WHERE team_id=$1 AND event_id=$2 AND status='recruiting'", id, event)
		if e != nil {
			return nil, e
		}
		if tag.RowsAffected() == 0 {
			return nil, conflict("Набор уже завершён")
		}
		if _, e = q.tx.Exec(q, "INSERT INTO finalized_members(team_id,event_id,user_id,role) SELECT team_id,$2,user_id,role FROM team_members WHERE team_id=$1", id, event); e != nil {
			return nil, e
		}
		_, e = q.tx.Exec(q, "UPDATE applications SET status='closed',reason='Общий состав команды подтверждён' WHERE team_id=$1 AND status='pending'", id)
		return map[string]bool{"ok": true}, e
	})
	a.route("POST /api/teams/{id}/cancel", "session", func(q *request) (any, error) {
		id := q.r.PathValue("id")
		if e := mutableRoster(q, id); e != nil {
			return nil, e
		}
		if e := captain(q, id); e != nil {
			return nil, e
		}
		for _, sql := range []string{"UPDATE teams SET status='cancelled' WHERE id=$1", "UPDATE team_events SET status='cancelled' WHERE team_id=$1", "DELETE FROM event_memberships WHERE team_id=$1", "UPDATE applications SET status='closed',reason='Команда отменена' WHERE team_id=$1 AND status IN ('pending','offered','accepted')"} {
			if _, e := q.tx.Exec(q, sql, id); e != nil {
				return nil, e
			}
		}
		return map[string]bool{"ok": true}, nil
	})
	a.route("POST /api/teams/{id}/leave", "session", func(q *request) (any, error) {
		id := q.r.PathValue("id")
		if e := mutableRoster(q, id); e != nil {
			return nil, e
		}
		var owner string
		if e := q.tx.QueryRow(q, "SELECT captain_id FROM teams WHERE id=$1", id).Scan(&owner); e != nil {
			return nil, e
		}
		if owner == q.user.ID {
			return nil, conflict("Сначала передайте капитанство или отмените команду")
		}
		if _, e := q.tx.Exec(q, "UPDATE recruitment_vacancies SET filled_by=NULL WHERE team_id=$1 AND filled_by=$2", id, q.user.ID); e != nil {
			return nil, e
		}
		_, e := q.tx.Exec(q, "DELETE FROM team_members WHERE team_id=$1 AND user_id=$2", id, q.user.ID)
		if e != nil {
			return nil, e
		}
		_, e = q.tx.Exec(q, "UPDATE applications SET status='closed',reason='Участник покинул команду',updated_at=now() WHERE team_id=$1 AND user_id=$2 AND status='accepted'", id, q.user.ID)
		return map[string]bool{"ok": true}, e
	})
	a.route("POST /api/teams/{id}/members/{user}/remove", "session", func(q *request) (any, error) {
		id, target := q.r.PathValue("id"), q.r.PathValue("user")
		if e := mutableRoster(q, id); e != nil {
			return nil, e
		}
		if e := captain(q, id); e != nil {
			return nil, e
		}
		if target == q.user.ID {
			return nil, bad("Используйте передачу капитанства")
		}
		if _, e := q.tx.Exec(q, "UPDATE recruitment_vacancies SET filled_by=NULL WHERE team_id=$1 AND filled_by=$2", id, target); e != nil {
			return nil, e
		}
		_, e := q.tx.Exec(q, "DELETE FROM team_members WHERE team_id=$1 AND user_id=$2", id, target)
		if e != nil {
			return nil, e
		}
		_, e = q.tx.Exec(q, "UPDATE applications SET status='closed',reason='Капитан исключил участника из команды',updated_at=now() WHERE team_id=$1 AND user_id=$2 AND status='accepted'", id, target)
		return map[string]bool{"ok": true}, e
	})
	a.route("POST /api/teams/{id}/members/{user}/role", "session", func(q *request) (any, error) {
		id, target := q.r.PathValue("id"), q.r.PathValue("user")
		if e := mutableRoster(q, id); e != nil {
			return nil, e
		}
		if e := captain(q, id); e != nil {
			return nil, e
		}
		if target != q.user.ID {
			return nil, forbidden()
		}
		var in struct {
			Role      string
			VacancyID string `json:"vacancy_id"`
		}
		if e := q.decode(&in); e != nil {
			return nil, e
		}
		if !slices.Contains(Roles, in.Role) {
			return nil, bad("Выберите роль")
		}
		var oldRole string
		if e := q.tx.QueryRow(q, "SELECT role FROM team_members WHERE team_id=$1 AND user_id=$2", id, target).Scan(&oldRole); e != nil {
			return nil, e
		}
		if in.Role != oldRole {
			bindings, e := list(q, `SELECT jsonb_build_object('event_id',event_id) FROM team_events WHERE team_id=$1 AND status='recruiting'`, id)
			if e != nil {
				return nil, e
			}
			for _, binding := range bindings {
				seat, e := one(q, `SELECT to_jsonb(v) FROM recruitment_vacancies v WHERE team_id=$1 AND event_id=$2 AND role=$3 AND filled_by IS NULL AND NOT EXISTS(SELECT 1 FROM application_vacancies av JOIN applications a ON a.id=av.application_id WHERE av.vacancy_id=v.id AND a.status='offered' AND a.offered_until>now()) ORDER BY id LIMIT 1`, id, binding["event_id"], in.Role)
				if e != nil {
					return nil, conflict("Для новой роли нет свободной вакансии на одном из событий")
				}
				if _, e = q.tx.Exec(q, "UPDATE recruitment_vacancies SET filled_by=NULL WHERE team_id=$1 AND event_id=$2 AND filled_by=$3", id, binding["event_id"], target); e != nil {
					return nil, e
				}
				if _, e = q.tx.Exec(q, "UPDATE recruitment_vacancies SET filled_by=$1 WHERE id=$2", target, seat["id"]); e != nil {
					return nil, e
				}
			}
		}
		if _, e := q.tx.Exec(q, "UPDATE team_members SET role=$1 WHERE team_id=$2 AND user_id=$3", in.Role, id, target); e != nil {
			return nil, e
		}
		events, e := list(q, "SELECT jsonb_build_object('openings',openings) FROM team_events WHERE team_id=$1 AND status='recruiting'", id)
		if e != nil {
			return nil, e
		}
		for _, ev := range events {
			var o []Opening
			_ = json.Unmarshal(jsonBytes(ev["openings"]), &o)
			if e = validateCapacity(q, id, o); e != nil {
				return nil, e
			}
		}
		return map[string]bool{"ok": true}, nil
	})
	a.route("POST /api/teams/{id}/transfer", "session", func(q *request) (any, error) {
		id := q.r.PathValue("id")
		if e := mutableRoster(q, id); e != nil {
			return nil, e
		}
		if e := captain(q, id); e != nil {
			return nil, e
		}
		var in struct {
			UserID string `json:"user_id"`
		}
		if e := q.decode(&in); e != nil {
			return nil, e
		}
		tag, e := q.tx.Exec(q, "UPDATE teams SET captain_id=$1 WHERE id=$2 AND EXISTS(SELECT 1 FROM team_members WHERE team_id=$2 AND user_id=$1)", in.UserID, id)
		if e != nil {
			return nil, e
		}
		if tag.RowsAffected() == 0 {
			return nil, bad("Новый капитан должен входить в состав")
		}
		return map[string]bool{"ok": true}, nil
	})
	a.applicationRoutes()
}
func (a *App) applicationRoutes() {
	a.route("GET /api/me/applications", "session", func(q *request) (any, error) {
		return list(q, `SELECT (to_jsonb(a)-'user_id')||jsonb_build_object('team_name',t.name,'available_roles',COALESCE((SELECT jsonb_agg(o->>'role') FROM team_events te CROSS JOIN LATERAL jsonb_array_elements(te.openings) o WHERE te.team_id=a.team_id AND te.event_id=a.event_id),'[]'::jsonb),'status',CASE WHEN a.status='offered' AND a.offered_until<=now() THEN 'expired' ELSE a.status END) FROM applications a JOIN teams t ON t.id=a.team_id WHERE a.user_id=$1 ORDER BY a.created_at DESC`, q.user.ID)
	})
	a.route("GET /api/teams/{id}/applications", "session", func(q *request) (any, error) {
		id := q.r.PathValue("id")
		if e := captain(q, id); e != nil {
			return nil, e
		}
		apps, e := list(q, `SELECT to_jsonb(a)||jsonb_build_object('profile',u.profile-'contact','status',CASE WHEN a.status='offered' AND a.offered_until<=now() THEN 'expired' ELSE a.status END) FROM applications a JOIN users u ON u.id=a.user_id WHERE a.team_id=$1 ORDER BY a.created_at DESC`, id)
		if e != nil {
			return nil, e
		}
		for _, app := range apps {
			seats, e := vacancyDetails(q, id, app["event_id"].(string))
			if e != nil {
				return nil, e
			}
			app["vacancies"] = seats
		}
		return apps, nil
	})
	a.route("POST /api/teams/{id}/applications", "session", func(q *request) (any, error) {
		if e := requireProfile(q); e != nil {
			return nil, e
		}
		var in struct {
			EventID string `json:"event_id"`
			Roles   []string
			Message string
		}
		if e := q.decode(&in); e != nil {
			return nil, e
		}
		id := q.r.PathValue("id")
		if e := mutableRoster(q, id); e != nil {
			return nil, e
		}
		if e := eventOpen(q, in.EventID); e != nil {
			return nil, e
		}
		var openings []byte
		e := q.tx.QueryRow(q, `SELECT te.openings FROM team_events te JOIN teams t ON t.id=te.team_id WHERE te.team_id=$1 AND te.event_id=$2 AND te.status='recruiting' AND te.deadline>now() AND t.status='active'`, id, in.EventID).Scan(&openings)
		if errors.Is(e, pgx.ErrNoRows) {
			return nil, conflict("Набор закрыт")
		}
		if e != nil {
			return nil, e
		}
		var o []Opening
		_ = json.Unmarshal(openings, &o)
		if strings.TrimSpace(in.Message) == "" || len(in.Message) > 3000 || len(in.Roles) == 0 {
			return nil, bad("Выберите роли и напишите сообщение")
		}
		for _, role := range in.Roles {
			if !slices.ContainsFunc(o, func(x Opening) bool { return x.Role == role }) {
				return nil, bad("Выбрана недоступная роль")
			}
		}
		free := false
		for _, role := range in.Roles {
			if er := room(q, id, in.EventID, role, ""); er == nil {
				free = true
			} else {
				var p *problem
				if !errors.As(er, &p) {
					return nil, er
				}
			}
		}
		if !free {
			return nil, conflict("Сейчас все выбранные места заняты или зарезервированы. Выберите другую роль или дождитесь освобождения")
		}
		var occupied bool
		if e = q.tx.QueryRow(q, "SELECT EXISTS(SELECT 1 FROM event_memberships WHERE event_id=$1 AND user_id=$2)", in.EventID, q.user.ID).Scan(&occupied); e != nil {
			return nil, e
		}
		if occupied {
			return nil, conflict("Вы уже состоите в команде этого события")
		}
		app := uid()
		_, e = q.tx.Exec(q, "INSERT INTO applications(id,team_id,event_id,user_id,roles,message) VALUES($1,$2,$3,$4,$5,$6)", app, id, in.EventID, q.user.ID, jsonBytes(in.Roles), in.Message)
		return map[string]string{"id": app}, e
	})
	a.route("POST /api/applications/{id}/{action}", "session", func(q *request) (any, error) {
		if e := expire(q); e != nil {
			return nil, e
		}
		id, action := q.r.PathValue("id"), q.r.PathValue("action")
		var team, event, user, status, owner string
		var rolesRaw []byte
		e := q.tx.QueryRow(q, `SELECT a.team_id,a.event_id,a.user_id,a.status,t.captain_id,a.roles FROM applications a JOIN teams t ON t.id=a.team_id WHERE a.id=$1`, id).Scan(&team, &event, &user, &status, &owner, &rolesRaw)
		if e != nil {
			return nil, e
		}
		var roles []string
		_ = json.Unmarshal(rolesRaw, &roles)
		if action == "edit" || action == "withdraw" {
			if user != q.user.ID {
				return nil, forbidden()
			}
			if status != "pending" {
				return nil, conflict("Заявка уже рассмотрена")
			}
			if action == "withdraw" {
				_, e = q.tx.Exec(q, "UPDATE applications SET status='withdrawn',updated_at=now() WHERE id=$1", id)
			} else {
				var in struct {
					Roles   []string
					Message string
				}
				if e = q.decode(&in); e != nil {
					return nil, e
				}
				if len(in.Roles) == 0 || strings.TrimSpace(in.Message) == "" || len(in.Message) > 3000 {
					return nil, bad("Укажите роли и сообщение")
				}
				var raw []byte
				if e = q.tx.QueryRow(q, "SELECT openings FROM team_events WHERE team_id=$1 AND event_id=$2 AND status='recruiting'", team, event).Scan(&raw); e != nil {
					return nil, e
				}
				var o []Opening
				_ = json.Unmarshal(raw, &o)
				for _, role := range in.Roles {
					if !slices.ContainsFunc(o, func(v Opening) bool { return v.Role == role }) {
						return nil, bad("Роль недоступна")
					}
				}
				_, e = q.tx.Exec(q, "UPDATE applications SET roles=$1,message=$2,updated_at=now() WHERE id=$3", jsonBytes(in.Roles), in.Message, id)
			}
			return map[string]bool{"ok": true}, e
		}
		if action == "reject" || action == "offer" {
			if owner != q.user.ID {
				return nil, forbidden()
			}
			if status != "pending" {
				return nil, conflict("Заявка уже рассмотрена")
			}
			if action == "reject" {
				_, e = q.tx.Exec(q, "UPDATE applications SET status='rejected',updated_at=now() WHERE id=$1", id)
				return map[string]bool{"ok": true}, e
			}
			var in struct {
				Role      string
				VacancyID string `json:"vacancy_id"`
			}
			if e = q.decode(&in); e != nil {
				return nil, e
			}
			if !slices.Contains(roles, in.Role) {
				return nil, bad("Выберите одну из ролей кандидата")
			}
			bindings, er := list(q, "SELECT jsonb_build_object('event_id',event_id,'status',status) FROM team_events WHERE team_id=$1 AND status<>'cancelled'", team)
			if er != nil {
				return nil, er
			}
			for _, binding := range bindings {
				if binding["status"] == "finalized" {
					return nil, conflict("Общий состав уже зафиксирован для одного из событий")
				}
				if e = room(q, team, binding["event_id"].(string), in.Role, ""); e != nil {
					return nil, e
				}
			}
			if e = reserveVacancies(q, id, team, event, user, in.Role, in.VacancyID); e != nil {
				return nil, e
			}
			_, e = q.tx.Exec(q, "UPDATE applications SET status='offered',selected_role=$1,offered_until=now()+interval '48 hours',updated_at=now() WHERE id=$2", in.Role, id)
			return map[string]bool{"ok": true}, e
		}
		if action != "confirm" && action != "decline" {
			return nil, bad("Неизвестное действие")
		}
		if user != q.user.ID {
			return nil, forbidden()
		}
		if status != "offered" {
			return nil, conflict("Предложение недоступно или срок истёк")
		}
		if action == "decline" {
			_, e = q.tx.Exec(q, "UPDATE applications SET status='closed',reason='Кандидат отказался',updated_at=now() WHERE id=$1", id)
			return map[string]bool{"ok": true}, e
		}
		var role string
		if e = q.tx.QueryRow(q, "SELECT selected_role FROM applications WHERE id=$1", id).Scan(&role); e != nil {
			return nil, e
		}
		bindings, e := list(q, "SELECT jsonb_build_object('event_id',event_id,'status',status) FROM team_events WHERE team_id=$1 AND status<>'cancelled'", team)
		if e != nil {
			return nil, e
		}
		for _, b := range bindings {
			if b["status"] == "finalized" {
				return nil, conflict("Один из составов команды уже финализирован; новое вступление запрещено")
			}
			if e = room(q, team, b["event_id"].(string), role, id); e != nil {
				return nil, e
			}
		}
		if _, e = q.tx.Exec(q, "INSERT INTO team_members VALUES($1,$2,$3)", team, user, role); e != nil {
			return nil, e
		}
		if _, e = q.tx.Exec(q, `UPDATE recruitment_vacancies SET filled_by=$1 WHERE id IN (SELECT vacancy_id FROM application_vacancies WHERE application_id=$2) AND filled_by IS NULL`, user, id); e != nil {
			return nil, e
		}
		for _, b := range bindings {
			ev := b["event_id"].(string)
			if _, e = q.tx.Exec(q, "INSERT INTO event_memberships VALUES($1,$2,$3)", ev, user, team); e != nil {
				return nil, e
			}
			if _, e = q.tx.Exec(q, "UPDATE applications SET status='closed',reason='Кандидат выбрал другую команду',updated_at=now() WHERE user_id=$1 AND event_id=$2 AND id<>$3 AND status IN ('pending','offered')", user, ev, id); e != nil {
				return nil, e
			}
		}
		if _, e = q.tx.Exec(q, "UPDATE applications SET status='accepted',updated_at=now() WHERE id=$1", id); e != nil {
			return nil, e
		}
		for _, b := range bindings {
			if e = closeFull(q, team, b["event_id"].(string)); e != nil {
				return nil, e
			}
		}
		return map[string]bool{"ok": true}, nil
	})
}
func room(q *request, team, event, role, exclude string) error {
	var raw []byte
	e := q.tx.QueryRow(q, `SELECT te.openings FROM team_events te JOIN teams t ON t.id=te.team_id WHERE te.team_id=$1 AND te.event_id=$2 AND te.status='recruiting' AND t.status='active'`, team, event).Scan(&raw)
	if errors.Is(e, pgx.ErrNoRows) {
		return conflict("Набор закрыт")
	}
	if e != nil {
		return e
	}
	var o []Opening
	_ = json.Unmarshal(raw, &o)
	capacity := 0
	for _, v := range o {
		if v.Role == role {
			capacity = v.Places
		}
	}
	var used, reserved int
	if e = q.tx.QueryRow(q, "SELECT count(*) FROM team_members WHERE team_id=$1 AND role=$2", team, role).Scan(&used); e != nil {
		return e
	}
	if e = q.tx.QueryRow(q, "SELECT count(DISTINCT user_id) FROM applications WHERE team_id=$1 AND event_id IS NOT NULL AND $2::text IS NOT NULL AND selected_role=$3 AND status='offered' AND offered_until>now() AND id<>$4", team, event, role, exclude).Scan(&reserved); e != nil {
		return e
	}
	if used+reserved >= capacity {
		return conflict("На выбранную роль нет свободных мест")
	}
	return nil
}
func closeFull(q *request, team, event string) error {
	var raw []byte
	if e := q.tx.QueryRow(q, "SELECT openings FROM team_events WHERE team_id=$1 AND event_id=$2", team, event).Scan(&raw); e != nil {
		return e
	}
	var o []Opening
	_ = json.Unmarshal(raw, &o)
	available := []string{}
	for _, v := range o {
		var n int
		if e := q.tx.QueryRow(q, "SELECT count(*) FROM team_members WHERE team_id=$1 AND role=$2", team, v.Role).Scan(&n); e != nil {
			return e
		}
		if n < v.Places {
			available = append(available, v.Role)
		}
	}
	_, e := q.tx.Exec(q, `UPDATE applications SET status='closed',reason='Места заняты',updated_at=now() WHERE team_id=$1 AND event_id=$2 AND status='pending' AND NOT EXISTS(SELECT 1 FROM jsonb_array_elements_text(roles) r WHERE r=ANY($3::text[]))`, team, event, available)
	return e
}
