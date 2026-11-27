package prototype

import (
	"encoding/json"
)

type Vacancy struct {
	Role        string `json:"role"`
	Places      int    `json:"places"`
	Occupied    int    `json:"occupied"`
	Reserved    int    `json:"reserved"` // Deprecated: invitations do not reserve capacity.
	Invitations int    `json:"invitations"`
	Available   int    `json:"available"`
}

func vacancyStats(q *request, team, event string, openings []Opening) ([]Vacancy, error) {
	counts, e := list(q, `SELECT jsonb_build_object('role',role,'occupied',count(*)) FROM team_members WHERE team_id=$1 GROUP BY role`, team)
	if e != nil {
		return nil, e
	}
	reserves, e := list(q, `SELECT jsonb_build_object('role',role,'reserved',max(n)) FROM (SELECT v.event_id,v.role,count(DISTINCT a.id) n FROM recruitment_vacancies v JOIN application_vacancies av ON av.vacancy_id=v.id JOIN applications a ON a.id=av.application_id WHERE v.team_id=$1 AND ($2='' OR v.event_id=$2) AND a.status='offered' AND a.offered_until>now() GROUP BY v.event_id,v.role) reserves GROUP BY role`, team, event)
	if e != nil {
		return nil, e
	}
	used, held := map[string]int{}, map[string]int{}
	for _, v := range counts {
		used[v["role"].(string)] = int(v["occupied"].(float64))
	}
	for _, v := range reserves {
		held[v["role"].(string)] = int(v["reserved"].(float64))
	}
	out := []Vacancy{}
	for _, o := range openings {
		n := o.Places - used[o.Role]
		if n < 0 {
			n = 0
		}
		out = append(out, Vacancy{Role: o.Role, Places: o.Places, Occupied: used[o.Role], Invitations: held[o.Role], Available: n})
	}
	return out, nil
}
func enrichTeamEvents(q *request, team string, events []map[string]any) error {
	for _, ev := range events {
		var openings []Opening
		if e := json.Unmarshal(jsonBytes(ev["openings"]), &openings); e != nil {
			return e
		}
		stats, e := vacancyStats(q, team, ev["event_id"].(string), openings)
		if e != nil {
			return e
		}
		ev["openings"] = stats
		seats, err := vacancyDetails(q, team, ev["event_id"].(string))
		if err != nil {
			return err
		}
		ev["vacancies"] = seats
		if q.user.ID != "" {
			mine, err := list(q, `SELECT jsonb_build_object('id',id,'vacancy_id',requested_vacancy_id,'status',CASE WHEN status='offered' AND offered_until<=now() THEN 'expired' ELSE status END) FROM applications WHERE team_id=$1 AND event_id=$2 AND user_id=$3 AND status IN ('pending','offered','accepted') AND NOT hidden_by_applicant ORDER BY created_at DESC`, team, ev["event_id"], q.user.ID)
			if err != nil {
				return err
			}
			ev["my_applications"] = mine
		}

	}
	return nil
}
