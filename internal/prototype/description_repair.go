package prototype

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"meeteam/internal/eventtext"
	"meeteam/internal/model"
)

// RepairDescriptions fills missing provider text without reclassifying events,
// changing dates, touching team data or replacing administrative overrides.
func (a *App) RepairDescriptions(ctx context.Context, source string, client *http.Client) (int, int, error) {
	domains := map[string]string{model.HackathonRadarSourceID: "hackathonradar.com", model.DevpostSourceID: "devpost.com", model.DevfolioSourceID: "devfolio.co"}
	domain, ok := domains[source]
	if !ok {
		return 0, 0, fmt.Errorf("description repair is supported for Radar, Devpost and Devfolio")
	}
	rows, err := a.DB.Query(ctx, `SELECT data FROM events WHERE data->>'source_id'=$1 AND status='published' AND NOT is_test ORDER BY id`, source)
	if err != nil {
		return 0, 0, err
	}
	events := []model.Event{}
	previous := map[string]string{}
	for rows.Next() {
		var raw []byte
		if err = rows.Scan(&raw); err != nil {
			rows.Close()
			return 0, 0, err
		}
		var e model.Event
		if err = json.Unmarshal(raw, &e); err != nil {
			rows.Close()
			return 0, 0, err
		}
		if eventtext.Plain(e.Description) == "" {
			previous[e.ID] = e.Description
			events = append(events, e)
		}
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return 0, 0, err
	}
	if len(events) == 0 {
		return 0, 0, nil
	}
	if client == nil {
		client = &http.Client{Timeout: 15 * time.Second}
	}
	ticker := time.NewTicker(250 * time.Millisecond)
	defer ticker.Stop()
	eventtext.Enrich(ctx, client, events, domain, func(c context.Context) error {
		select {
		case <-c.Done():
			return c.Err()
		case <-ticker.C:
			return nil
		}
	})
	tx, err := a.DB.Begin(ctx)
	if err != nil {
		return 0, 0, err
	}
	defer tx.Rollback(ctx)
	if _, err = tx.Exec(ctx, "SELECT pg_advisory_xact_lock(661122)"); err != nil {
		return 0, 0, err
	}
	updated, missing := 0, 0
	for _, e := range events {
		if e.Description == "" {
			missing++
			continue
		}
		fields := jsonBytes(map[string]string{"description": e.Description, "summary": e.Summary})
		// A concurrently refreshed import wins over this earlier snapshot.
		tag, er := tx.Exec(ctx, `UPDATE events SET data=data||$1::jsonb WHERE id=$2 AND COALESCE(data->>'description','')=$3`, fields, e.ID, previous[e.ID])
		if er != nil {
			return 0, 0, er
		}
		if tag.RowsAffected() > 0 {
			updated++
			if _, er = tx.Exec(ctx, `UPDATE event_sources SET data=data||$1::jsonb WHERE id=$2 AND source_id=$3`, fields, e.ID, source); er != nil {
				return 0, 0, er
			}
		}
	}
	if err = tx.Commit(ctx); err != nil {
		return 0, 0, err
	}
	return updated, missing, nil
}

// NormalizeDescriptions repairs saved provider prose after cleanup rules change.
// It never changes administrative overrides, URLs, dates or historical import runs.
func (a *App) NormalizeDescriptions(ctx context.Context) (int, error) {
	tx, err := a.DB.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback(ctx)
	if _, err = tx.Exec(ctx, "SELECT pg_advisory_xact_lock(661122)"); err != nil {
		return 0, err
	}
	rows, err := tx.Query(ctx, `SELECT id,data FROM events WHERE NOT is_test AND data->>'source_id'=ANY($1)`, []string{model.HackathonRadarSourceID, model.DevpostSourceID, model.DevfolioSourceID, model.HackathonsRusSourceID, model.HackathonsProSourceID, model.HackListSourceID, model.KaggleSourceID, model.CodenrockSourceID})
	if err != nil {
		return 0, err
	}
	type repair struct {
		id, description, summary string
		fields                   map[string]string
	}
	changes := []repair{}
	for rows.Next() {
		var id string
		var raw []byte
		if err = rows.Scan(&id, &raw); err != nil {
			rows.Close()
			return 0, err
		}
		var data map[string]any
		if err = json.Unmarshal(raw, &data); err != nil {
			rows.Close()
			return 0, err
		}
		fields := map[string]string{}
		for _, key := range []string{"description", "summary"} {
			if before, ok := data[key].(string); ok {
				if after := eventtext.Plain(before); after != before {
					fields[key] = after
				}
			}
		}
		if len(fields) > 0 {
			description, _ := data["description"].(string)
			summary, _ := data["summary"].(string)
			changes = append(changes, repair{id, description, summary, fields})
		}
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return 0, err
	}
	updated := 0
	for _, change := range changes {
		tag, e := tx.Exec(ctx, `UPDATE events SET data=data||$1::jsonb WHERE id=$2 AND COALESCE(data->>'description','')=$3 AND COALESCE(data->>'summary','')=$4`, jsonBytes(change.fields), change.id, change.description, change.summary)
		if e != nil {
			return 0, e
		}
		updated += int(tag.RowsAffected())
	}
	if err = tx.Commit(ctx); err != nil {
		return 0, err
	}
	return updated, nil
}
