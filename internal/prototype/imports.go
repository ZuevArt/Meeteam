package prototype

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/jackc/pgx/v5"
	"meeteam/internal/eventtext"
	"meeteam/internal/importer"
	"meeteam/internal/model"
	sourceRegistry "meeteam/internal/sources"
	"meeteam/internal/store"
)

func (a *App) importRoutes() {
	a.route("POST /api/admin/imports", "admin", func(q *request) (any, error) {
		var in struct{ Source string }
		if e := q.decode(&in); e != nil {
			return nil, e
		}
		if in.Source != "" {
			known := false
			for _, ad := range sourceRegistry.All() {
				if ad.Source().ID == in.Source {
					known = true
					break
				}
			}
			if !known {
				return nil, bad("Неизвестный источник")
			}

		}
		id := uid()
		_, e := q.tx.Exec(q, "INSERT INTO import_cycles(id,requested_source) VALUES($1,$2)", id, in.Source)
		return map[string]string{"id": id}, e
	})
	a.route("GET /api/admin/imports", "admin", func(q *request) (any, error) {
		return list(q, "SELECT to_jsonb(c) FROM import_cycles c ORDER BY created_at DESC LIMIT 50")
	})
	a.route("GET /api/admin/import-runs", "admin", func(q *request) (any, error) {
		return list(q, "SELECT to_jsonb(r) FROM import_runs r JOIN import_cycles c ON c.id=r.cycle_id ORDER BY c.created_at DESC,source_id LIMIT 100")
	})
	a.route("GET /api/admin/staged", "admin", func(q *request) (any, error) {
		return list(q, "SELECT s.data||jsonb_build_object('cycle_id',s.cycle_id) FROM staged_events s JOIN import_cycles c ON c.id=s.cycle_id ORDER BY c.created_at DESC LIMIT 1000")
	})
	a.route("GET /api/admin/sources", "admin", func(q *request) (any, error) {
		rows, e := list(q, "SELECT data FROM sources ORDER BY id")
		if e != nil {
			return nil, e
		}
		for _, row := range rows {
			row["adapter_available"] = true
			row["catalog_allowed"] = true
		}
		for _, ad := range sourceRegistry.All() {
			found := false
			for _, row := range rows {
				if row["id"] == ad.Source().ID {
					found = true
					break
				}
			}
			if !found {
				var row map[string]any
				_ = json.Unmarshal(jsonBytes(ad.Source()), &row)
				row["adapter_available"] = true
				row["catalog_allowed"] = true
				rows = append(rows, row)
			}
		}
		return rows, nil
	})
	a.route("GET /api/admin/duplicates", "admin", duplicateGroups)
	a.route("POST /api/admin/duplicates/{id}/resolve", "admin", a.resolveDuplicates)

}
func contains(s []string, v string) bool {
	for _, x := range s {
		if x == v {
			return true
		}
	}
	return false
}
func pair(a, b string) (string, string) {
	if a > b {
		return b, a
	}
	return a, b
}
func normalizedURL(s string) string {
	u, e := url.Parse(strings.TrimSpace(s))
	if e != nil || u.Host == "" {
		return ""
	}
	query := u.Query()
	for key := range query {
		lower := strings.ToLower(key)
		if strings.HasPrefix(lower, "utm_") || lower == "gclid" || lower == "yclid" || lower == "fbclid" {
			query.Del(key)
		}
	}
	host := strings.TrimPrefix(strings.ToLower(u.Host), "www.")
	host = strings.TrimSuffix(strings.TrimSuffix(host, ":443"), ":80")
	result := host + strings.TrimRight(u.EscapedPath(), "/")
	if encoded := query.Encode(); encoded != "" {
		result += "?" + encoded
	}
	return result
}

func words(s string) map[string]bool {
	out := map[string]bool{}
	for _, w := range strings.FieldsFunc(strings.ToLower(s), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) }) {
		if len([]rune(w)) >= 2 {
			out[w] = true
		}
	}
	return out
}

type Similarity struct {
	Similar    bool     `json:"similar"`
	TitleScore float64  `json:"title_score"`
	Reasons    []string `json:"reasons"`
	Dates      string   `json:"dates"`
}

func CompareEvents(a, b model.Event) Similarity {
	if model.IsTestEvent(a) != model.IsTestEvent(b) {
		return Similarity{Reasons: []string{"Разные области: лаборатория и публичный каталог"}, Dates: "Не объединяются"}
	}
	result := Similarity{Reasons: []string{}, Dates: "Даты не полностью известны"}
	compatible := true
	if a.StartAt != nil && b.StartAt != nil {
		compatible = a.StartAt.Sub(*b.StartAt).Abs() <= 72*time.Hour
		if (a.StartPrecision == "month" || b.StartPrecision == "month") && a.StartAt.Year() == b.StartAt.Year() && a.StartAt.Month() == b.StartAt.Month() {
			compatible = true
		}
		if compatible {
			result.Dates = "Даты начала совместимы"
		} else {
			result.Dates = "Даты начала различаются"
		}
	}
	left, right := words(a.Title), words(b.Title)
	intersection, distinctive := 0, 0
	generic := map[string]bool{"хакатон": true, "hackathon": true, "hacks": true, "the": true, "and": true, "для": true}
	for w := range left {
		if right[w] {
			intersection++
			if !generic[w] {
				distinctive++
			}
		}
	}
	if len(left)+len(right)-intersection > 0 {
		result.TitleScore = float64(intersection) / float64(len(left)+len(right)-intersection)
	}
	ua, ub := normalizedURL(a.OfficialURL), normalizedURL(b.OfficialURL)
	if ua != "" && ua == ub {
		result.Reasons = append(result.Reasons, "Совпадает официальная ссылка без рекламных меток")
	}
	if result.TitleScore >= 0.65 && distinctive > 0 {
		result.Reasons = append(result.Reasons, "Похожие названия мероприятий")
	}
	sameOrganizer := strings.TrimSpace(a.Organizer) != "" && strings.EqualFold(strings.TrimSpace(a.Organizer), strings.TrimSpace(b.Organizer))
	if sameOrganizer {
		result.Reasons = append(result.Reasons, "Совпадает организатор")
	}
	meaningfulURL := false
	if u, e := url.Parse(a.OfficialURL); e == nil {
		meaningfulURL = strings.Trim(u.Path, "/") != "" || strings.Contains(ua, "?")
	}
	result.Similar = compatible && ((ua != "" && ua == ub && (meaningfulURL || result.TitleScore >= 0.65)) || (result.TitleScore >= 0.65 && distinctive > 0) || (result.TitleScore >= 0.5 && distinctive > 0 && sameOrganizer))
	return result
}
func Similar(a, b model.Event) bool { return CompareEvents(a, b).Similar }

func publish(q *request, event model.Event, canonical string) error {
	event.Description = eventtext.Plain(event.Description)
	event.Summary = eventtext.Plain(event.Summary)
	if contains(event.ParsingNotes, eventtext.DetailUnavailableNote) {
		var oldDescription, oldSummary string
		err := q.tx.QueryRow(q, `SELECT COALESCE(data->>'description',''),COALESCE(data->>'summary','') FROM events WHERE id=$1`, event.ID).Scan(&oldDescription, &oldSummary)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		if oldDescription = eventtext.Plain(oldDescription); oldDescription != "" {
			event.Description = oldDescription
			event.Summary = eventtext.Plain(oldSummary)
		}
	}
	event.IsTest = model.IsTestEvent(event)
	if canonical != event.ID {
		var targetTest bool
		if e := q.tx.QueryRow(q, "SELECT is_test FROM events WHERE id=$1", canonical).Scan(&targetTest); e != nil && !errors.Is(e, pgx.ErrNoRows) {
			return e
		}
		if targetTest != event.IsTest {
			return conflict("Тестовые события нельзя объединять с публичным каталогом")
		}
	}
	raw := jsonBytes(event)
	if canonical == event.ID {
		if _, e := q.tx.Exec(q, "INSERT INTO events(id,data) VALUES($1,$2) ON CONFLICT(id) DO UPDATE SET data=EXCLUDED.data,status=CASE WHEN events.status='archived' AND NOT events.status_override THEN 'published' ELSE events.status END", canonical, raw); e != nil {
			return e
		}
	} else {
		var exists bool
		if e := q.tx.QueryRow(q, "SELECT EXISTS(SELECT 1 FROM events WHERE id=$1)", canonical).Scan(&exists); e != nil {
			return e
		}
		if !exists {
			if _, e := q.tx.Exec(q, "INSERT INTO events(id,data) VALUES($1,$2)", canonical, raw); e != nil {
				return e
			}
		}
	}
	_, e := q.tx.Exec(q, `INSERT INTO event_sources(id,event_id,source_id,data) VALUES($1,$2,$3,$4) ON CONFLICT(id) DO UPDATE SET event_id=EXCLUDED.event_id,data=EXCLUDED.data,missing_count=0,last_seen_at=now()`, event.ID, canonical, event.SourceID, raw)
	return e
}
func mergeEvents(q *request, from, to string) error {
	var mixed bool
	if e := q.tx.QueryRow(q, "SELECT EXISTS(SELECT 1 FROM events a JOIN events b ON a.is_test<>b.is_test WHERE a.id=$1 AND b.id=$2)", from, to).Scan(&mixed); e != nil {
		return e
	}
	if mixed {
		return conflict("Тестовые события нельзя объединять с публичным каталогом")
	}
	if from == to {
		return nil
	}
	var collision bool
	if e := q.tx.QueryRow(q, `SELECT EXISTS(SELECT 1 FROM event_memberships a JOIN event_memberships b ON a.user_id=b.user_id WHERE a.event_id=$1 AND b.event_id=$2 AND a.team_id<>b.team_id) OR EXISTS(SELECT 1 FROM team_events a JOIN team_events b ON a.team_id=b.team_id WHERE a.event_id=$1 AND b.event_id=$2)`, from, to).Scan(&collision); e != nil {
		return e
	}
	if collision {
		return conflict("Объединение создаёт конфликт составов или двух наборов одной команды. Сначала устраните конфликт участия")
	}
	queries := []string{
		`INSERT INTO team_events(team_id,event_id,status,deadline,openings) SELECT team_id,$2,status,deadline,openings FROM team_events WHERE event_id=$1`,
		`UPDATE applications SET event_id=$2 WHERE event_id=$1`,
		`UPDATE finalized_members SET event_id=$2 WHERE event_id=$1`,
		`UPDATE event_memberships SET event_id=$2 WHERE event_id=$1`,
		`DELETE FROM team_events WHERE event_id=$1 AND $2::text IS NOT NULL`,
		`UPDATE event_sources SET event_id=$2 WHERE event_id=$1`,
		`INSERT INTO event_sources(id,event_id,source_id,data) SELECT id,$2,COALESCE(data->>'source_id','manual'),data FROM events WHERE id=$1 ON CONFLICT(id) DO UPDATE SET event_id=EXCLUDED.event_id`,
		`UPDATE events SET status='hidden' WHERE id=$1 AND $2::text IS NOT NULL`,
	}
	for _, sql := range queries {
		if _, e := q.tx.Exec(q, sql, from, to); e != nil {
			return e
		}
	}
	return nil
}

func (a *App) finishCycle(ctx context.Context, cycle string) error {
	tx, e := a.DB.Begin(ctx)
	if e != nil {
		return e
	}
	defer tx.Rollback(ctx)
	if _, e = tx.Exec(ctx, "SELECT pg_advisory_xact_lock(661122)"); e != nil {
		return e
	}
	q := &request{Context: ctx, tx: tx}
	staged, e := list(q, "SELECT data FROM staged_events WHERE cycle_id=$1 ORDER BY id", cycle)
	if e != nil {
		return e
	}
	known, e := list(q, "SELECT data FROM event_sources UNION ALL SELECT data||overrides||jsonb_build_object('id',id) FROM events WHERE status<>'hidden' UNION ALL SELECT data FROM staged_events WHERE cycle_id=$1", cycle)
	if e != nil {
		return e
	}
	events := []model.Event{}
	for _, v := range known {
		var event model.Event
		_ = json.Unmarshal(jsonBytes(v), &event)
		events = append(events, event)
	}
	for _, v := range staged {
		var event model.Event
		_ = json.Unmarshal(jsonBytes(v), &event)
		var canonical string
		e = tx.QueryRow(ctx, "SELECT event_id FROM event_sources WHERE id=$1", event.ID).Scan(&canonical)
		if e != nil && !errors.Is(e, pgx.ErrNoRows) {
			return e
		}
		matches := []string{}
		seen := map[string]bool{}
		for _, other := range events {
			if model.IsTestEvent(other) != model.IsTestEvent(event) {
				continue
			}
			if other.ID == event.ID || seen[other.ID] || !Similar(event, other) {
				continue
			}
			seen[other.ID] = true
			var otherCanonical string
			er := tx.QueryRow(ctx, "SELECT event_id FROM event_sources WHERE id=$1", other.ID).Scan(&otherCanonical)
			if er != nil && !errors.Is(er, pgx.ErrNoRows) {
				return er
			}
			if canonical != "" && otherCanonical == canonical {
				continue
			}
			x, y := pair(event.ID, other.ID)
			var distinct bool
			if e = tx.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM distinct_pairs WHERE a=$1 AND b=$2)", x, y).Scan(&distinct); e != nil {
				return e
			}
			if !distinct {
				matches = append(matches, other.ID)
			}
		}
		if len(matches) > 0 {
			sort.Strings(matches)
			var pending bool
			if e = tx.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM duplicate_reviews WHERE candidate_id=$1 AND status='pending')", event.ID).Scan(&pending); e != nil {
				return e
			}
			if pending {
				if _, e = tx.Exec(ctx, "UPDATE duplicate_reviews SET candidate=$1,matches=$2,cycle_id=$3 WHERE candidate_id=$4 AND status='pending'", jsonBytes(event), jsonBytes(matches), cycle, event.ID); e != nil {
					return e
				}
			} else if _, e = tx.Exec(ctx, "INSERT INTO duplicate_reviews(id,cycle_id,candidate_id,candidate,matches) VALUES($1,$2,$3,$4,$5)", uid(), cycle, event.ID, jsonBytes(event), jsonBytes(matches)); e != nil {
				return e
			}
			continue
		}
		if canonical == "" {
			canonical = event.ID
		}
		if e = publish(q, event, canonical); e != nil {
			return e
		}
	}
	// Keep explicit olympiads/accelerators from historical aggregator snapshots out of the hackathon feed.
	current, er := list(q, "SELECT data||jsonb_build_object('id',id) FROM events WHERE status='published'")
	if er != nil {
		return er
	}
	for _, v := range current {
		var ev model.Event
		_ = json.Unmarshal(jsonBytes(v), &ev)
		if ev.SourceID != "manual" && !withinHackathonScope(ev) {
			if _, er = tx.Exec(ctx, "UPDATE events SET status='hidden' WHERE id=$1", ev.ID); er != nil {
				return er
			}
		}
	}
	// Only explicitly proven complete results can advance absence counters.
	runs, e := list(q, "SELECT jsonb_build_object('source_id',source_id,'complete',complete,'status',status) FROM import_runs WHERE cycle_id=$1", cycle)
	if e != nil {
		return e
	}
	failed := 0
	for _, run := range runs {
		if run["status"] == "failed" {
			failed++
		}
		if run["complete"] == true && run["status"] == "success" {
			if _, e = tx.Exec(ctx, `UPDATE event_sources SET missing_count=missing_count+1 WHERE source_id=$1 AND id NOT IN(SELECT id FROM staged_events WHERE cycle_id=$2)`, run["source_id"], cycle); e != nil {
				return e
			}
		} else {
			if _, e = tx.Exec(ctx, "UPDATE event_sources SET missing_count=0 WHERE source_id=$1", run["source_id"]); e != nil {
				return e
			}
		}
	}
	if _, e = tx.Exec(ctx, `UPDATE events e SET status='archived' WHERE status='published' AND EXISTS(SELECT 1 FROM event_sources s WHERE s.event_id=e.id) AND NOT EXISTS(SELECT 1 FROM event_sources s WHERE s.event_id=e.id AND missing_count<2)`); e != nil {
		return e
	}
	status := "completed"
	if failed > 0 {
		status = "partial"
	}
	if failed == len(runs) && failed > 0 {
		status = "failed"
	}
	if _, e = tx.Exec(ctx, "UPDATE import_cycles SET status=$1,finished_at=now() WHERE id=$2", status, cycle); e != nil {
		return e
	}
	return tx.Commit(ctx)
}
func (a *App) runCycle(ctx context.Context, cycle, source string, adapters []importer.Adapter) error {
	limit, _ := strconv.Atoi(env("IMPORT_WORKERS", "4"))
	if limit < 1 {
		limit = 1
	}
	if limit > 8 {
		limit = 8
	}
	sem := make(chan struct{}, limit)
	browser := make(chan struct{}, 1)
	var wg sync.WaitGroup
	var mu sync.Mutex
	var firstErr error
	for _, adapter := range adapters {
		if source != "" && source != adapter.Source().ID {
			continue
		}
		wg.Add(1)
		go func(ad importer.Adapter) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			sid := ad.Source().ID
			if sid == model.CodenrockSourceID || sid == model.KaggleSourceID {
				browser <- struct{}{}
				defer func() { <-browser }()
			}
			c, cancel := context.WithTimeout(ctx, 3*time.Minute)
			defer cancel()
			started := time.Now().UTC()
			stateStart := ad.Source()
			stateStart.Status = "running"
			stateStart.LastAttemptAt = &started
			if _, er := a.DB.Exec(ctx, "INSERT INTO sources(id,data) VALUES($1,$2) ON CONFLICT(id) DO UPDATE SET data=sources.data||jsonb_build_object('status','running','last_attempt_at',$3::timestamptz)", sid, jsonBytes(stateStart), started); er != nil {
				mu.Lock()
				if firstErr == nil {
					firstErr = er
				}
				mu.Unlock()
				return
			}

			result, fetchErr := ad.Fetch(c)
			if result.SourceID == "" {
				result.SourceID = sid
			}
			result.StartedAt = started
			result.FinishedAt = time.Now().UTC()
			status := "success"
			summary := ""
			if fetchErr != nil {
				status, summary = "failed", fetchErr.Error()
			} else if len(result.Rejected) > 0 || len(result.Warnings) > 0 {
				status = "partial"
			}
			record := map[string]any{"result": result, "error": summary}
			state := ad.Source()
			state.Status = status
			state.LastAttemptAt = &started
			state.LastError = summary
			state.FetchedCount = result.FetchedCount
			state.ValidCount = result.ValidCount
			state.RejectedCount = len(result.Rejected)
			if fetchErr == nil && result.ValidCount > 0 {
				state.LastSuccessAt = &result.FinishedAt
			}
			tx, e := a.DB.Begin(ctx)
			if e == nil {
				defer tx.Rollback(ctx)
				_, e = tx.Exec(ctx, "INSERT INTO import_runs VALUES($1,$2,$3,$4,$5,$6)", uid(), cycle, sid, status, jsonBytes(record), result.Complete && status == "success")
				if e == nil {
					_, e = tx.Exec(ctx, `INSERT INTO sources(id,data) VALUES($1,$2) ON CONFLICT(id) DO UPDATE SET data=EXCLUDED.data||jsonb_build_object('last_success_at',COALESCE(EXCLUDED.data->'last_success_at',sources.data->'last_success_at'))`, sid, jsonBytes(state))
				}
				if fetchErr == nil && e == nil {
					for _, event := range result.Events {
						event = model.NormalizeDetails(event)
						event.IsTest = model.IsTestEvent(event)
						if event.ID == "" || validateEvent(event) != nil || !withinHackathonScope(event) {
							continue
						}
						event.LastSeenAt = result.FinishedAt
						if _, e = tx.Exec(ctx, "INSERT INTO staged_events VALUES($1,$2,$3,$4) ON CONFLICT(cycle_id,id) DO UPDATE SET data=EXCLUDED.data", cycle, event.ID, sid, jsonBytes(event)); e != nil {
							break
						}
					}
				}
				if e == nil {
					e = tx.Commit(ctx)
				}
			}
			if e != nil {
				mu.Lock()
				if firstErr == nil {
					firstErr = e
				}
				mu.Unlock()
			}
		}(adapter)
	}
	wg.Wait()
	if firstErr != nil {
		return firstErr
	}
	return a.finishCycle(ctx, cycle)
}
func (a *App) Worker(ctx context.Context, adapters []importer.Adapter) error {
	conn, e := a.DB.Acquire(ctx)
	if e != nil {
		return e
	}
	defer conn.Release()
	var locked bool
	if e = conn.QueryRow(ctx, "SELECT pg_try_advisory_lock(661123)").Scan(&locked); e != nil {
		return e
	}
	if !locked {
		return errors.New("another worker is running")
	}
	defer conn.Exec(context.Background(), "SELECT pg_advisory_unlock(661123)")
	if _, e = a.DB.Exec(ctx, "UPDATE import_cycles SET status='failed',finished_at=now() WHERE status='running'"); e != nil {
		return e
	}
	for i, ad := range adapters {
		state := ad.Source()
		state.ImportOrder = i + 1
		if _, e = a.DB.Exec(ctx, `INSERT INTO sources(id,data) VALUES($1,$2) ON CONFLICT(id) DO NOTHING`, state.ID, jsonBytes(state)); e != nil {
			return e
		}
	}
	ticker := time.NewTicker(3 * time.Second)
	defer ticker.Stop()
	for {
		if e = a.workerTick(ctx, adapters); e != nil && ctx.Err() == nil {
			slog.Error("worker tick", "error", e)
		}
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
		}
	}
}
func (a *App) workerTick(ctx context.Context, adapters []importer.Adapter) error {
	if _, e := a.DB.Exec(ctx, closeEndedApplicationsSQL); e != nil {
		return e
	}
	if _, err := a.DB.Exec(ctx, `UPDATE events SET status='archived' WHERE status='published' AND (COALESCE(((data||overrides)->>'end_at')::timestamptz<now(),false) OR COALESCE(((data||overrides)->>'listing_expires_at')::timestamptz<now(),false))`); err != nil {
		return err
	}

	if _, err := a.DB.Exec(ctx, "UPDATE applications SET status='expired',reason='Срок подтверждения истёк',updated_at=now() WHERE status='offered' AND offered_until<=now()"); err != nil {
		return err
	}
	if _, err := a.DB.Exec(ctx, "DELETE FROM sessions WHERE expires_at<=now()"); err != nil {
		return err
	}

	_, e := a.DB.Exec(ctx, `INSERT INTO import_cycles(id) SELECT $1 WHERE NOT EXISTS(SELECT 1 FROM import_cycles WHERE status IN ('queued','running')) AND NOT EXISTS(SELECT 1 FROM import_cycles WHERE created_at>now()-interval '1 day' AND requested_source<>'snapshot') ON CONFLICT DO NOTHING`, uid())
	if e != nil {
		return e
	}
	var cycle, source string
	e = a.DB.QueryRow(ctx, "UPDATE import_cycles SET status='running',started_at=now() WHERE id=(SELECT id FROM import_cycles WHERE status='queued' ORDER BY created_at LIMIT 1) RETURNING id,requested_source").Scan(&cycle, &source)
	if errors.Is(e, pgx.ErrNoRows) {
		return nil
	}
	if e != nil {
		return e
	}
	e = a.runCycle(ctx, cycle, source, adapters)
	if e != nil {
		_, _ = a.DB.Exec(context.Background(), "UPDATE import_cycles SET status='failed',finished_at=now() WHERE id=$1", cycle)
	}
	return e
}
func (a *App) TransferSnapshot(ctx context.Context, path string) error {
	fs, e := store.NewFileStore(path)
	if e != nil {
		return e
	}
	snapshot := fs.Snapshot()
	tx, e := a.DB.Begin(ctx)
	if e != nil {
		return e
	}
	defer tx.Rollback(ctx)
	if _, e = tx.Exec(ctx, "SELECT pg_advisory_xact_lock(661122)"); e != nil {
		return e
	}
	cycle := "snapshot:" + hash(path)
	var alreadyTransferred bool
	if e = tx.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM import_cycles WHERE id=$1 AND finished_at IS NOT NULL)", cycle).Scan(&alreadyTransferred); e != nil {
		return e
	}
	if alreadyTransferred {
		return tx.Commit(ctx)
	}
	if _, e = tx.Exec(ctx, "INSERT INTO import_cycles(id,status,requested_source) VALUES($1,'running','snapshot') ON CONFLICT(id) DO NOTHING", cycle); e != nil {
		return e
	}
	for _, event := range snapshot.Events {
		if !withinHackathonScope(event) {
			continue
		}
		if validateEvent(event) != nil {
			continue
		}
		if _, e = tx.Exec(ctx, "INSERT INTO staged_events VALUES($1,$2,$3,$4) ON CONFLICT DO NOTHING", cycle, event.ID, event.SourceID, jsonBytes(event)); e != nil {
			return e
		}
	}
	for _, s := range snapshot.Sources {
		s.TestScenario = ""
		s.TestSetAt = nil
		if _, e = tx.Exec(ctx, "INSERT INTO sources VALUES($1,$2) ON CONFLICT DO NOTHING", s.ID, jsonBytes(s)); e != nil {
			return e
		}
	}
	for _, r := range snapshot.Runs {
		if _, e = tx.Exec(ctx, "INSERT INTO import_runs(id,cycle_id,source_id,status,data) VALUES($1,$2,$3,$4,$5) ON CONFLICT DO NOTHING", r.ID, cycle, r.SourceID, r.Status, jsonBytes(r)); e != nil {
			return e
		}
	}
	if e = tx.Commit(ctx); e != nil {
		return e
	}
	return a.finishCycle(ctx, cycle)
}
func (a *App) CreateAdmin(ctx context.Context, email, passwordValue string) error {
	email, e := normalizedEmail(email)
	if e != nil {
		return e
	}
	if e = password(passwordValue); e != nil {
		return e
	}
	h, e := passwordHash(passwordValue)
	if e != nil {
		return e
	}
	tag, e := a.DB.Exec(ctx, "INSERT INTO users(id,email,password_hash,role,profile) VALUES($1,$2,$3,'admin',$4) ON CONFLICT(email) DO NOTHING", uid(), email, h, jsonBytes(Profile{Name: "Администратор"}))
	if e != nil {
		return e
	}
	if tag.RowsAffected() == 0 {
		var role string
		if e := a.DB.QueryRow(ctx, "SELECT role FROM users WHERE email=$1", email).Scan(&role); e != nil {
			return e
		}
		if role != "admin" {
			return fmt.Errorf("account already exists: admin creation never promotes existing users")
		}
		// Repeated startup keeps the existing administrator and password unchanged.
	}
	return nil
}

// Resolve the entire connected component, so pairs from one cycle cannot publish duplicates independently.
func (a *App) resolveDuplicates(q *request) (any, error) {
	var in struct {
		Action string
		KeepID string `json:"keep_id"`
	}
	if e := q.decode(&in); e != nil {
		return nil, e
	}
	if in.Action != "distinct" && in.Action != "merge" {
		return nil, bad("Выберите distinct или merge")
	}
	reviews, e := list(q, "SELECT to_jsonb(d) FROM duplicate_reviews d WHERE status='pending'")
	if e != nil {
		return nil, e
	}
	selected := q.r.PathValue("id")
	component := map[string]bool{}
	found := false
	for _, r := range reviews {
		if r["id"] == selected {
			found = true
			component[r["candidate_id"].(string)] = true
			for _, id := range r["matches"].([]any) {
				component[id.(string)] = true
			}
		}
	}
	if !found {
		return nil, pgx.ErrNoRows
	}
	for changed := true; changed; {
		changed = false
		for _, r := range reviews {
			linked := component[r["candidate_id"].(string)]
			for _, id := range r["matches"].([]any) {
				linked = linked || component[id.(string)]
			}
			if linked {
				if !component[r["candidate_id"].(string)] {
					changed = true
					component[r["candidate_id"].(string)] = true
				}
				for _, v := range r["matches"].([]any) {
					id := v.(string)
					if !component[id] {
						changed = true
						component[id] = true
					}
				}
			}
		}
	}
	events := map[string]model.Event{}
	canonical := map[string]string{}
	ids := []string{}
	for id := range component {
		ids = append(ids, id)
		var raw []byte
		e = q.tx.QueryRow(q, `SELECT data FROM (SELECT data,2 priority FROM event_sources WHERE id=$1 UNION ALL SELECT candidate,1 FROM duplicate_reviews WHERE candidate_id=$1 AND status='pending' UNION ALL SELECT data,3 FROM events WHERE id=$1) x ORDER BY priority LIMIT 1`, id).Scan(&raw)
		if e != nil {
			return nil, e
		}
		var ev model.Event
		if e = json.Unmarshal(raw, &ev); e != nil {
			return nil, e
		}
		events[id] = ev
		var c string
		e = q.tx.QueryRow(q, "SELECT event_id FROM event_sources WHERE id=$1", id).Scan(&c)
		if e != nil && !errors.Is(e, pgx.ErrNoRows) {
			return nil, e
		}
		if c == "" {
			c = id
		}
		canonical[id] = c
	}
	sort.Strings(ids)
	if in.Action == "distinct" {
		for _, id := range ids {
			if e = publish(q, events[id], canonical[id]); e != nil {
				return nil, e
			}
		}
		for i, id := range ids {
			for _, other := range ids[i+1:] {
				if _, e = q.tx.Exec(q, "INSERT INTO distinct_pairs VALUES($1,$2) ON CONFLICT DO NOTHING", id, other); e != nil {
					return nil, e
				}
			}
		}
	} else {
		if !component[in.KeepID] {
			return nil, bad("Выберите основное событие из группы")
		}
		target := canonical[in.KeepID]
		if e = publish(q, events[in.KeepID], target); e != nil {
			return nil, e
		}
		for _, id := range ids {
			if id == in.KeepID {
				continue
			}
			var existing bool
			if e = q.tx.QueryRow(q, "SELECT EXISTS(SELECT 1 FROM events WHERE id=$1)", canonical[id]).Scan(&existing); e != nil {
				return nil, e
			}
			if existing && canonical[id] != target {
				if e = mergeEvents(q, canonical[id], target); e != nil {
					return nil, e
				}
			}
			if e = publish(q, events[id], target); e != nil {
				return nil, e
			}
		}
	}
	for _, r := range reviews {
		if component[r["candidate_id"].(string)] {
			if _, e = q.tx.Exec(q, "UPDATE duplicate_reviews SET status=$1,resolved_by=$2 WHERE id=$3", in.Action, q.user.ID, r["id"]); e != nil {
				return nil, e
			}
		}
	}
	return map[string]any{"ok": true, "resolved": len(ids)}, nil
}
