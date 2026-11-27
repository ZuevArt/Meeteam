package prototype

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"

	"meeteam/internal/model"
)

func (a *App) eventRoutes() {
	a.route("GET /api/event-filters", "public", func(q *request) (any, error) {
		rows, e := list(q, `SELECT jsonb_build_object('tag',tag,'count',count(DISTINCT e.id)) FROM events e CROSS JOIN LATERAL jsonb_array_elements_text(COALESCE((data||overrides)->'tags','[]'::jsonb)) t(tag) WHERE status='published' AND NOT is_test GROUP BY tag ORDER BY lower(tag)`)
		return map[string]any{"tags": rows}, e
	})
	a.route("GET /api/events", "public", catalogEvents)
	a.route("GET /api/events/{id}", "public", func(q *request) (any, error) {
		row, e := one(q, `SELECT e.data||e.overrides||jsonb_build_object('id',e.id,'publication_status',e.status) FROM events e WHERE e.id=COALESCE((SELECT event_id FROM event_sources WHERE id=$1),$1) AND e.status<>'hidden' AND NOT e.is_test`, q.r.PathValue("id"))
		if e != nil {
			return nil, e
		}
		return publicEvent(row), nil
	})
	a.route("GET /api/events/{id}/teams", "public", func(q *request) (any, error) {
		event, e := one(q, `SELECT jsonb_build_object('id',id) FROM events WHERE id=COALESCE((SELECT event_id FROM event_sources WHERE id=$1),$1) AND status<>'hidden' AND NOT is_test`, q.r.PathValue("id"))
		if e != nil {
			return nil, e
		}
		return list(q, `SELECT (to_jsonb(t)-'draft_data')||jsonb_build_object('recruitment_status',te.status,'deadline',te.deadline,'openings',te.openings,'member_count',(SELECT count(*) FROM team_members WHERE team_id=t.id)) FROM teams t JOIN team_events te ON te.team_id=t.id WHERE te.event_id=$1 AND t.status='active' AND te.status<>'cancelled' ORDER BY t.created_at DESC`, event["id"])
	})
	a.route("GET /api/admin/events", "admin", func(q *request) (any, error) {
		scope := q.r.URL.Query().Get("scope")
		if scope == "" {
			scope = "all"
		}
		if scope != "all" && scope != "catalog" && scope != "test" {
			return nil, bad("Выберите catalog, test или all")
		}
		return list(q, `SELECT data||overrides||jsonb_build_object('id',id,'publication_status',status,'overrides',overrides,'is_test',is_test) FROM events WHERE ($1='all' OR ($1='test' AND is_test) OR ($1='catalog' AND NOT is_test)) ORDER BY created_at DESC,id LIMIT 1000`, scope)
	})
	a.route("POST /api/admin/events", "admin", func(q *request) (any, error) {
		var in model.Event
		if e := q.decode(&in); e != nil {
			return nil, e
		}
		if e := validateEvent(in); e != nil {
			return nil, e
		}
		in.ID = "manual:" + uid()
		in.SourceID = "manual"
		in.SourceName = "Добавлено администратором"
		in.IsTest = model.IsTestEvent(in)
		in.FirstSeenAt = time.Now().UTC()
		in.LastSeenAt = in.FirstSeenAt
		_, e := q.tx.Exec(q, "INSERT INTO events(id,data,is_test) VALUES($1,$2,$3)", in.ID, jsonBytes(in), in.IsTest)
		if e != nil {
			return nil, e
		}
		return in, audit(q, in.ID, "create")
	})
	a.route("PATCH /api/admin/events/{id}", "admin", func(q *request) (any, error) {
		var in struct {
			Fields map[string]any `json:"fields"`
			Status string         `json:"status"`
		}
		if e := q.decode(&in); e != nil {
			return nil, e
		}
		if in.Status != "published" && in.Status != "hidden" && in.Status != "archived" {
			return nil, bad("Неизвестный статус публикации")
		}
		allowed := map[string]bool{"title": true, "description": true, "start_at": true, "end_at": true, "start_precision": true, "registration_deadline_at": true, "listing_expires_at": true, "format": true, "organizer": true, "prize_pool": true, "prize_status": true, "official_url": true, "source_url": true, "image_url": true, "tags": true, "is_test": true}
		for key := range in.Fields {
			if !allowed[key] {
				return nil, bad("Поле недоступно для исправления: " + key)
			}
		}
		id := q.r.PathValue("id")
		existing, e := one(q, `SELECT data||overrides||jsonb_build_object('is_test',is_test) FROM events WHERE id=$1`, id)
		if e != nil {
			return nil, e
		}
		alreadyTest := existing["is_test"] == true
		if alreadyTest && in.Fields["is_test"] == false {
			return nil, conflict("Тестовое событие нельзя перенести в публичный каталог")
		}
		for k, v := range in.Fields {
			existing[k] = v
		}
		var event model.Event
		if e = json.Unmarshal(jsonBytes(existing), &event); e != nil {
			return nil, bad("Проверьте даты и типы полей")
		}
		if e = validateEvent(event); e != nil {
			return nil, e
		}
		isTest := alreadyTest || model.IsTestEvent(event)
		if isTest && in.Status != "hidden" {
			return nil, conflict("Тестовые события доступны только в Лаборатории администратора")
		}
		_, e = q.tx.Exec(q, "UPDATE events SET overrides=overrides||$1::jsonb,status=$2,status_override=($2<>'published'),is_test=$3 WHERE id=$4", jsonBytes(in.Fields), in.Status, isTest, id)
		if e != nil {
			return nil, e
		}
		return map[string]bool{"ok": true}, audit(q, id, "edit:"+string(jsonBytes(in.Fields)))
	})
}
func validateEvent(e model.Event) error {
	if e.PrizeStatus != "" && e.PrizeStatus != "known" && e.PrizeStatus != "none" && e.PrizeStatus != "unknown" {
		return bad("Проверьте статус призового фонда")
	}
	if e.PrizeStatus == "known" && strings.TrimSpace(e.PrizePool) == "" {
		return bad("Укажите призовой фонд или отметьте его неизвестным")
	}
	if strings.TrimSpace(e.Title) == "" || len(e.Title) > 500 {
		return bad("Укажите название")
	}
	for _, u := range []string{e.OfficialURL, e.SourceURL, e.ImageURL} {
		if u != "" && !safeURL(u) {
			return bad("Ссылки должны начинаться с http:// или https://")
		}
	}
	if e.OfficialURL == "" {
		return bad("Укажите официальную ссылку")
	}
	if e.StartPrecision != "date" && e.StartPrecision != "datetime" && e.StartPrecision != "month" {
		return bad("Укажите точность даты: date, datetime или month")
	}
	return nil
}
func safeURL(s string) bool {
	return strings.HasPrefix(s, "https://") || strings.HasPrefix(s, "http://")
}
func audit(q *request, id, action string) error {
	_, e := q.tx.Exec(q, "INSERT INTO moderation_actions(id,actor_id,event_id,action) VALUES($1,$2,$3,$4)", uid(), q.user.ID, id, action)
	return e
}

// Hackathon aggregators also list olympiads and accelerators. Exclude explicit
// non-hackathon categories, retaining unknown records for captain verification.
func withinHackathonScope(e model.Event) bool {
	if e.SourceID == model.KaggleSourceID {
		return false
	}
	text := strings.ToLower(e.Title + " " + strings.Join(e.Tags, " ") + " " + e.Description)
	for _, term := range []string{"хакатон", "hackathon", "hack&", "hacks"} {
		if strings.Contains(text, term) {
			return true
		}
	}
	title := text
	for _, term := range []string{"олимпиад", "конкурс", "акселератор", "чемпионат", "соревновани", "competition", "accelerator", "bootcamp", "workshop", "грант", "grant", "митап", "meetup"} {
		if strings.Contains(title, term) {
			return false
		}
	}
	return e.SourceID != "kaggle"
}

// A team is open only when a real vacancy remains after active reservations.
const openTeamsSQL = `SELECT count(*) FROM team_events te JOIN teams t ON t.id=te.team_id WHERE te.event_id=e.id AND te.status='recruiting' AND te.deadline>now() AND t.status='active' AND NOT EXISTS(SELECT 1 FROM team_events frozen WHERE frozen.team_id=t.id AND frozen.status='finalized') AND COALESCE((e.item->>'registration_deadline_at')::timestamptz>now(),true) AND COALESCE((e.item->>'end_at')::timestamptz>now(),true) AND EXISTS(SELECT 1 FROM jsonb_array_elements(te.openings) o WHERE (o->>'places')::int > (SELECT count(*) FROM team_members m WHERE m.team_id=t.id AND m.role=o->>'role') + (SELECT count(DISTINCT a.user_id) FROM applications a WHERE a.team_id=t.id AND a.selected_role=o->>'role' AND a.status='offered' AND a.offered_until>now()))`

func catalogEvents(q *request) (any, error) {
	params := q.r.URL.Query()
	limit, _ := strconv.Atoi(params.Get("limit"))
	if limit < 1 || limit > 100 {
		limit = 24
	}
	offset, _ := strconv.Atoi(params.Get("offset"))
	if offset < 0 {
		offset = 0
	}
	var from, to any
	zone := time.FixedZone("MSK", 3*3600)
	var start, end time.Time
	if v := params.Get("from"); v != "" {
		t, e := time.ParseInLocation("2006-01-02", v, zone)
		if e != nil {
			return nil, bad("Дата начала фильтра должна быть ГГГГ-ММ-ДД")
		}
		start = t
		from = t
	}
	if v := params.Get("to"); v != "" {
		t, e := time.ParseInLocation("2006-01-02", v, zone)
		if e != nil {
			return nil, bad("Дата окончания фильтра должна быть ГГГГ-ММ-ДД")
		}
		end = t.AddDate(0, 0, 1)
		to = end
	}
	if !start.IsZero() && !end.IsZero() && !start.Before(end) {
		return nil, bad("Начало периода должно быть не позже окончания")
	}
	freshness := params.Get("freshness")
	if freshness != "" && freshness != "fresh" && freshness != "stale" {
		return nil, bad("Неизвестный фильтр свежести")
	}
	args := []any{params.Get("q"), params.Get("format"), from, to, params.Get("tag"), params.Get("recruiting") == "true", freshness}
	cte := `WITH catalog AS(SELECT id,data||overrides item,status FROM events WHERE status='published' AND NOT is_test) `
	where := ` FROM catalog e WHERE ($1='' OR e.item->>'title' ILIKE '%'||$1||'%' OR e.item->>'description' ILIKE '%'||$1||'%') AND ($2='' OR e.item->>'format'=$2) AND ($3::timestamptz IS NULL OR (e.item->>'start_at')::timestamptz>=$3) AND ($4::timestamptz IS NULL OR (e.item->>'start_at')::timestamptz<$4) AND ($5='' OR EXISTS(SELECT 1 FROM jsonb_array_elements_text(COALESCE(e.item->'tags','[]'::jsonb)) tag WHERE lower(tag)=lower($5))) AND (NOT $6::boolean OR (` + openTeamsSQL + `)>0) AND ($7='' OR ($7='fresh' AND COALESCE((e.item->>'last_seen_at')::timestamptz>now()-interval '48 hours',false)) OR ($7='stale' AND NOT COALESCE((e.item->>'last_seen_at')::timestamptz>now()-interval '48 hours',false)))`
	var count int
	if e := q.tx.QueryRow(q, cte+"SELECT count(*)"+where, args...).Scan(&count); e != nil {
		return nil, e
	}
	projection := `SELECT e.item||jsonb_build_object('id',e.id,'publication_status',e.status,'open_team_count',(` + openTeamsSQL + `),'freshness',CASE WHEN COALESCE((e.item->>'last_seen_at')::timestamptz>now()-interval '48 hours',false) THEN 'fresh' ELSE 'stale' END)`
	args = append(args, limit, offset)
	rows, e := list(q, cte+projection+where+fmt.Sprintf(` ORDER BY (e.item->>'start_at')::timestamptz NULLS LAST,e.id LIMIT $%d OFFSET $%d`, len(args)-1, len(args)), args...)
	for _, row := range rows {
		publicEvent(row)
	}
	return map[string]any{"events": rows, "count": count, "offset": offset, "limit": limit}, e
}

// The administrative projection retains raw provenance; the public projection
// returns presentation fields and the opaque routing ID only.
func publicEvent(row map[string]any) map[string]any {
	var event model.Event
	if json.Unmarshal(jsonBytes(row), &event) == nil {
		event = model.NormalizeDetails(event)
		row["organizer"], row["description"], row["prize_pool"], row["prize_status"] = event.Organizer, event.Description, event.PrizePool, event.PrizeStatus
	}
	for _, key := range []string{"source_id", "source_name", "source_url", "source_event_id", "parsing_notes", "raw_fingerprint", "is_test"} {
		delete(row, key)
	}
	return row
}
