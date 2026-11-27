package prototype

import (
	"slices"
	"strings"
)

type RecruitmentVacancy struct {
	ID     string   `json:"id"`
	Role   string   `json:"role"`
	Tasks  string   `json:"tasks"`
	Skills []string `json:"skills"`
}

func validateVacancies(v []RecruitmentVacancy) error {
	if len(v) > 100 {
		return bad("В команде может быть не более 100 вакансий")
	}
	seen := map[string]bool{}
	for _, seat := range v {
		if !slices.Contains(Roles, seat.Role) || len(seat.Tasks) > 3000 {
			return bad("Выберите роль и сократите задачи до 3000 символов")
		}
		if seat.ID != "" && seen[seat.ID] {
			return bad("Вакансия повторяется")
		}
		seen[seat.ID] = true
		skills := map[string]bool{}
		for _, skill := range seat.Skills {
			if !slices.Contains(Skills, skill) || skills[strings.ToLower(skill)] {
				return bad("Выберите навыки из списка без повторов")
			}
			skills[strings.ToLower(skill)] = true
		}
	}
	return nil
}

// Replace only open seats; filled seats and active reservations keep their IDs
// and contents. A transaction rollback also restores the capacity projection.
func saveVacancies(q *request, team, event string, input []RecruitmentVacancy) error {
	if e := validateVacancies(input); e != nil {
		return e
	}
	old, e := list(q, `SELECT to_jsonb(v)||jsonb_build_object('reserved',EXISTS(SELECT 1 FROM application_vacancies av JOIN applications a ON a.id=av.application_id WHERE av.vacancy_id=v.id AND a.status='offered' AND a.offered_until>now())) FROM recruitment_vacancies v WHERE team_id=$1 AND event_id=$2`, team, event)
	if e != nil {
		return e
	}
	previous := map[string]map[string]any{}
	for _, v := range old {
		previous[v["id"].(string)] = v
	}
	kept := map[string]bool{}
	for _, seat := range input {
		if seat.Skills == nil {
			seat.Skills = []string{}
		}
		if seat.ID == "" {
			seat.ID = uid()
		} else {
			v, ok := previous[seat.ID]
			if !ok {
				return bad("Вакансия не принадлежит этому набору")
			}
			if v["filled_by"] != nil {
				return conflict("Занятое место нельзя редактировать")
			}
			if v["reserved"] == true && (v["role"] != seat.Role || v["tasks"] != seat.Tasks || string(jsonBytes(v["skills"])) != string(jsonBytes(seat.Skills))) {
				return conflict("Условия зарезервированной вакансии менять нельзя")
			}
		}
		if old, ok := previous[seat.ID]; ok && (old["role"] != seat.Role || old["tasks"] != seat.Tasks || string(jsonBytes(old["skills"])) != string(jsonBytes(seat.Skills))) {
			if _, e = q.tx.Exec(q, "UPDATE applications SET status='closed',reason='Условия вакансии изменились',updated_at=now() WHERE requested_vacancy_id=$1 AND status='pending'", seat.ID); e != nil {
				return e
			}
		}
		kept[seat.ID] = true
		if _, e = q.tx.Exec(q, `INSERT INTO recruitment_vacancies(id,team_id,event_id,role,tasks,skills) VALUES($1,$2,$3,$4,$5,$6) ON CONFLICT(id) DO UPDATE SET role=excluded.role,tasks=excluded.tasks,skills=excluded.skills`, seat.ID, team, event, seat.Role, seat.Tasks, jsonBytes(seat.Skills)); e != nil {
			return e
		}
	}
	for id, v := range previous {
		if kept[id] || v["filled_by"] != nil {
			continue
		}
		if v["reserved"] == true {
			return conflict("Нельзя удалить вакансию с действующим резервом")
		}
		if _, e = q.tx.Exec(q, "UPDATE applications SET status='closed',reason='Вакансия удалена',updated_at=now() WHERE requested_vacancy_id=$1 AND status='pending'", id); e != nil {
			return e
		}
		// Historical applications keep their role; inactive allocation links can go.
		if _, e = q.tx.Exec(q, "DELETE FROM application_vacancies WHERE vacancy_id=$1", id); e != nil {
			return e
		}
		if _, e = q.tx.Exec(q, "DELETE FROM recruitment_vacancies WHERE id=$1", id); e != nil {
			return e
		}
	}
	// Every current member has a hidden occupied seat, including the captain.
	// This keeps transfers, later departure and privacy deletion consistent.
	if _, e = q.tx.Exec(q, `INSERT INTO recruitment_vacancies(id,team_id,event_id,role,filled_by) SELECT 'member:'||md5($1||':'||$2||':'||m.user_id),$1,$2,m.role,m.user_id FROM team_members m WHERE m.team_id=$1 AND NOT EXISTS(SELECT 1 FROM recruitment_vacancies v WHERE v.team_id=$1 AND v.event_id=$2 AND v.filled_by=m.user_id)`, team, event); e != nil {
		return e
	}
	return refreshCapacity(q, team, event)
}
func refreshCapacity(q *request, team, event string) error {
	_, e := q.tx.Exec(q, `UPDATE team_events SET openings=COALESCE((SELECT jsonb_agg(jsonb_build_object('role',role,'places',places)) FROM (SELECT role,count(*) places FROM (SELECT role FROM team_members WHERE team_id=$1 UNION ALL SELECT role FROM recruitment_vacancies WHERE team_id=$1 AND event_id=$2 AND filled_by IS NULL) seats GROUP BY role) capacities),'[]'::jsonb) WHERE team_id=$1 AND event_id=$2`, team, event)
	return e
}
func legacyVacancies(q *request, team, event string, openings []Opening) error {
	// Compatibility for old API clients and saved drafts: retain occupied seats,
	// then represent remaining quotas as individual vacancies.
	input := []RecruitmentVacancy{}
	for _, o := range openings {
		var occupied int
		if e := q.tx.QueryRow(q, "SELECT count(*) FROM team_members WHERE team_id=$1 AND role=$2", team, o.Role).Scan(&occupied); e != nil {
			return e
		}
		existing, e := list(q, `SELECT to_jsonb(v) FROM recruitment_vacancies v WHERE team_id=$1 AND event_id=$2 AND role=$3 AND filled_by IS NULL ORDER BY id`, team, event, o.Role)
		if e != nil {
			return e
		}
		for n := 0; n < o.Places-occupied; n++ {
			v := RecruitmentVacancy{Role: o.Role, Skills: []string{}}
			if n < len(existing) {
				_ = jsonUnmarshal(jsonBytes(existing[n]), &v)
			}
			input = append(input, v)
		}
	}
	return saveVacancies(q, team, event, input)
}
func vacancyDetails(q *request, team, event string) ([]map[string]any, error) {
	return list(q, `SELECT (to_jsonb(v)-'filled_by')||jsonb_build_object('status',CASE WHEN filled_by IS NOT NULL THEN 'filled' ELSE 'available' END,'invitation_count',(SELECT count(*) FROM application_vacancies av JOIN applications a ON a.id=av.application_id WHERE av.vacancy_id=v.id AND a.status='offered' AND a.offered_until>now())) FROM recruitment_vacancies v WHERE team_id=$1 AND event_id=$2 ORDER BY id`, team, event)
}

// Each invitation targets a concrete seat. Several candidates may be invited;
// the first confirmation claims it within the write transaction.
func reserveVacancies(q *request, app, team, event, user, role, selected string) error {
	bindings, e := list(q, `SELECT jsonb_build_object('event_id',event_id) FROM team_events WHERE team_id=$1 AND status='recruiting'`, team)
	if e != nil {
		return e
	}
	for _, b := range bindings {
		chosen := ""
		if b["event_id"] == event {
			chosen = selected
		}
		seat, e := one(q, `SELECT to_jsonb(v) FROM recruitment_vacancies v WHERE v.team_id=$1 AND v.event_id=$2 AND v.role=$3 AND v.filled_by IS NULL AND ($4='' OR v.id=$4) ORDER BY v.id LIMIT 1`, team, b["event_id"], role, chosen)
		if e != nil {
			return conflict("Выбранная вакансия недоступна или нет места на одном из событий")
		}
		if _, e = q.tx.Exec(q, `INSERT INTO application_vacancies VALUES($1,$2) ON CONFLICT DO NOTHING`, app, seat["id"]); e != nil {
			return e
		}
	}
	return nil
}

func capacityForVacancies(q *request, team string, seats []RecruitmentVacancy) ([]Opening, error) {
	counts, e := list(q, `SELECT jsonb_build_object('role',role,'n',count(*)) FROM team_members WHERE team_id=$1 GROUP BY role`, team)
	if e != nil {
		return nil, e
	}
	byRole := map[string]int{}
	for _, r := range counts {
		byRole[r["role"].(string)] = int(r["n"].(float64))
	}
	for _, v := range seats {
		byRole[v.Role]++
	}
	out := []Opening{}
	for _, role := range Roles {
		if byRole[role] > 0 {
			out = append(out, Opening{Role: role, Places: byRole[role]})
		}
	}
	return out, nil
}
