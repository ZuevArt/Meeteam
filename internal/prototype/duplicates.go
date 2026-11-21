package prototype

import (
	"encoding/json"
	"github.com/jackc/pgx/v5"
	"meeteam/internal/model"
	"sort"
)

func duplicateGroups(q *request) (any, error) {
	reviews, e := list(q, "SELECT to_jsonb(d) FROM duplicate_reviews d WHERE status='pending' ORDER BY created_at,id")
	if e != nil {
		return nil, e
	}
	parent := map[string]string{}
	var root func(string) string
	root = func(s string) string {
		if parent[s] == "" {
			parent[s] = s
		}
		if parent[s] != s {
			parent[s] = root(parent[s])
		}
		return parent[s]
	}
	join := func(a, b string) {
		x, y := root(a), root(b)
		if x > y {
			x, y = y, x
		}
		parent[y] = x
	}
	for _, r := range reviews {
		id := r["candidate_id"].(string)
		root(id)
		for _, m := range r["matches"].([]any) {
			join(id, m.(string))
		}
	}
	byRoot := map[string][]map[string]any{}
	for _, r := range reviews {
		key := root(r["candidate_id"].(string))
		byRoot[key] = append(byRoot[key], r)
	}
	keys := []string{}
	for key := range byRoot {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	out := []map[string]any{}
	for _, key := range keys {
		records := byRoot[key]
		ids := []string{}
		for id := range parent {
			if root(id) == key {
				ids = append(ids, id)
			}
		}
		sort.Strings(ids)
		cards := []map[string]any{}
		var reference model.Event
		_ = json.Unmarshal(jsonBytes(records[0]["candidate"]), &reference)
		for _, id := range ids {
			var raw []byte
			e = q.tx.QueryRow(q, `SELECT data FROM (SELECT candidate data,1 priority FROM duplicate_reviews WHERE candidate_id=$1 AND status='pending' UNION ALL SELECT data,2 FROM event_sources WHERE id=$1 UNION ALL SELECT data||overrides,3 FROM events WHERE id=$1) x ORDER BY priority LIMIT 1`, id).Scan(&raw)
			if e == pgx.ErrNoRows {
				continue
			}
			if e != nil {
				return nil, e
			}
			var ev model.Event
			if e = json.Unmarshal(raw, &ev); e != nil {
				return nil, e
			}
			var card map[string]any
			_ = json.Unmarshal(raw, &card)
			card["id"] = id
			if id != reference.ID {
				card["comparison"] = CompareEvents(reference, ev)
			}
			cards = append(cards, card)
		}
		out = append(out, map[string]any{"id": records[0]["id"], "cards": cards, "record_count": len(records), "created_at": records[0]["created_at"]})
	}
	return out, nil
}
