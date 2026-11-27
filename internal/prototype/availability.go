package prototype

import (
	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5"
)

type Vacancy struct {
	Role      string `json:"role"`
	Places    int    `json:"places"`
	Occupied  int    `json:"occupied"`
	Reserved  int    `json:"reserved"`
	Available int    `json:"available"`
}

func vacancyStats(q *request, team string, openings []Opening) ([]Vacancy, error) {
	counts, e := list(q, `SELECT jsonb_build_object('role',role,'occupied',count(*)) FROM team_members WHERE team_id=$1 GROUP BY role`, team)
	if e != nil {
		return nil, e
	}
	reserves, e := list(q, `SELECT jsonb_build_object('role',selected_role,'reserved',count(DISTINCT user_id)) FROM applications WHERE team_id=$1 AND status='offered' AND offered_until>now() GROUP BY selected_role`, team)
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
		n := o.Places - used[o.Role] - held[o.Role]
		if n < 0 {
			n = 0
		}
		out = append(out, Vacancy{o.Role, o.Places, used[o.Role], held[o.Role], n})
	}
	return out, nil
}
func enrichTeamEvents(q *request, team string, events []map[string]any) error {
	for _, ev := range events {
		var openings []Opening
		if e := json.Unmarshal(jsonBytes(ev["openings"]), &openings); e != nil {
			return e
		}
		stats, e := vacancyStats(q, team, openings)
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
			mine, err := one(q, `SELECT jsonb_build_object('id',id,'status',CASE WHEN status='offered' AND offered_until<=now() THEN 'expired' ELSE status END) FROM applications WHERE team_id=$1 AND event_id=$2 AND user_id=$3`, team, ev["event_id"], q.user.ID)
			if err != nil && !errors.Is(err, pgx.ErrNoRows) {
				return err
			}
			if err == nil {
				ev["my_application"] = mine
			}
		}

	}
	return nil
}
