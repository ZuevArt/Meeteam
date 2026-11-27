package prototype

import (
	"encoding/json"
	"sort"
	"strconv"
	"strings"
	"time"

	"meeteam/internal/eventtext"
	"meeteam/internal/model"
)

func (a *App) eventRoutes() {
	a.route("GET /api/event-filters", "public", func(q *request) (any, error) {
		rows, e := list(q, `SELECT jsonb_build_object('tag',tag,'count',count(DISTINCT e.id)) FROM events e CROSS JOIN LATERAL jsonb_array_elements_text(COALESCE((data||overrides)->'tags','[]'::jsonb)) t(tag) WHERE status='published' AND NOT is_test GROUP BY tag ORDER BY lower(tag)`)
		return map[string]any{"tags": rows}, e
	})
	a.route("GET /api/events", "public", catalogEvents)
	a.route("GET /api/events/{id}", "public", func(q *request) (any, error) {
		row, e := one(q, `SELECT e.data||e.overrides||CASE WHEN e.overrides ? 'description' THEN jsonb_build_object('summary',e.overrides->'description') ELSE '{}'::jsonb END||jsonb_build_object('id',e.id,'publication_status',e.status,'team_count',(SELECT count(*) FROM team_events te JOIN teams t ON t.id=te.team_id WHERE te.event_id=e.id AND t.status='active' AND te.status<>'cancelled')) FROM events e WHERE e.id=COALESCE((SELECT event_id FROM event_sources WHERE id=$1),$1) AND e.status<>'hidden' AND NOT e.is_test`, q.r.PathValue("id"))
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
		allowed := map[string]bool{"title": true, "description": true, "start_at": true, "end_at": true, "start_precision": true, "registration_start_at": true, "registration_deadline_at": true, "listing_expires_at": true, "format": true, "organizer": true, "prize_pool": true, "prize_status": true, "official_url": true, "source_url": true, "image_url": true, "tags": true, "is_test": true}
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
		return true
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
	return true
}

// A team is open only when a real vacancy remains after active reservations.
const openTeamsSQL = `SELECT count(*) FROM team_events te JOIN teams t ON t.id=te.team_id WHERE te.event_id=e.id AND te.status='recruiting' AND te.deadline>now() AND t.status='active' AND NOT EXISTS(SELECT 1 FROM team_events frozen WHERE frozen.team_id=t.id AND frozen.status='finalized') AND COALESCE((e.item->>'registration_deadline_at')::timestamptz>now(),true) AND COALESCE((e.item->>'end_at')::timestamptz>now(),true) AND EXISTS(SELECT 1 FROM recruitment_vacancies v WHERE v.team_id=t.id AND v.event_id=te.event_id AND v.filled_by IS NULL)`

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
	formats := nonempty(params["format"])
	for i, v := range formats {
		if translated, ok := map[string]string{"Онлайн": "online", "Офлайн": "offline", "Гибрид": "hybrid"}[v]; ok {
			formats[i] = translated
		}
	}
	tags := nonempty(params["tag"])
	order := params.Get("sort")
	if order == "" {
		order = "registration_end"
	}
	if !contains([]string{"registration_end", "newest", "prize", "teams"}, order) {
		return nil, bad("Неизвестный порядок событий")
	}
	currency := params.Get("currency")
	if currency != "" && !contains([]string{"USD", "RUB", "EUR", "INR", "GBP"}, currency) {
		return nil, bad("Неизвестная валюта")
	}
	args := []any{params.Get("q"), formats, from, to, tags, params.Get("recruiting") == "true", freshness}
	cte := `WITH catalog AS(SELECT id,data||overrides||CASE WHEN overrides ? 'description' THEN jsonb_build_object('summary',overrides->'description') ELSE '{}'::jsonb END item,status,created_at FROM events WHERE status='published' AND NOT is_test) `
	where := ` FROM catalog e WHERE ($1='' OR e.item->>'title' ILIKE '%'||$1||'%' OR e.item->>'description' ILIKE '%'||$1||'%') AND (COALESCE(cardinality($2::text[]),0)=0 OR e.item->>'format'=ANY($2::text[])) AND ($3::timestamptz IS NULL OR (e.item->>'start_at')::timestamptz>=$3) AND ($4::timestamptz IS NULL OR (e.item->>'start_at')::timestamptz<$4) AND (COALESCE(cardinality($5::text[]),0)=0 OR EXISTS(SELECT 1 FROM jsonb_array_elements_text(COALESCE(e.item->'tags','[]'::jsonb)) tag WHERE lower(tag)=ANY(SELECT lower(unnest($5::text[]))))) AND (NOT $6::boolean OR (` + openTeamsSQL + `)>0) AND ($7='' OR ($7='fresh' AND COALESCE((e.item->>'last_seen_at')::timestamptz>now()-interval '48 hours',false)) OR ($7='stale' AND NOT COALESCE((e.item->>'last_seen_at')::timestamptz>now()-interval '48 hours',false)))`
	projection := `SELECT e.item||jsonb_build_object('id',e.id,'publication_status',e.status,'catalog_created_at',e.created_at,'team_count',(SELECT count(*) FROM team_events te JOIN teams t ON t.id=te.team_id WHERE te.event_id=e.id AND t.status='active' AND te.status<>'cancelled'),'open_team_count',(` + openTeamsSQL + `),'freshness',CASE WHEN COALESCE((e.item->>'last_seen_at')::timestamptz>now()-interval '48 hours',false) THEN 'fresh' ELSE 'stale' END)`
	rows, e := list(q, cte+projection+where, args...)
	if e != nil {
		return nil, e
	}
	filtered := make([]map[string]any, 0, len(rows))
	for _, row := range rows {
		publicEvent(row)
		amount, code, known := model.MonetaryPrize(str(row["prize_pool"]), str(row["prize_status"]))
		if currency != "" && code != currency {
			continue
		}
		row["prize_amount"] = nil
		row["prize_currency"] = code
		if known {
			row["prize_amount"] = amount
		}
		filtered = append(filtered, row)
	}
	now := time.Now()
	sort.SliceStable(filtered, func(i, j int) bool {
		a, b := filtered[i], filtered[j]
		switch order {
		case "teams":
			if a["team_count"] != b["team_count"] {
				return number(a["team_count"]) > number(b["team_count"])
			}
		case "prize":
			ak, bk := a["prize_amount"] != nil && str(a["prize_currency"]) != "", b["prize_amount"] != nil && str(b["prize_currency"]) != ""
			if ak != bk {
				return ak
			}
			if ak {
				if a["prize_currency"] != b["prize_currency"] {
					return str(a["prize_currency"]) < str(b["prize_currency"])
				}
				if a["prize_amount"] != b["prize_amount"] {
					return number(a["prize_amount"]) > number(b["prize_amount"])
				}
			}
		case "newest":
			av, bv := catalogTime(a, "registration_start_at", "catalog_created_at"), catalogTime(b, "registration_start_at", "catalog_created_at")
			if !av.Equal(bv) {
				return av.After(bv)
			}
		default:
			av, bv := catalogTime(a, "registration_deadline_at", ""), catalogTime(b, "registration_deadline_at", "")
			ar, br := deadlineRank(av, now), deadlineRank(bv, now)
			if ar != br {
				return ar < br
			}
			if !av.Equal(bv) {
				return av.Before(bv)
			}
		}
		return str(a["id"]) < str(b["id"])
	})
	count := len(filtered)
	if offset > count {
		offset = count
	}
	endIndex := offset + limit
	if endIndex > count {
		endIndex = count
	}
	return map[string]any{"events": filtered[offset:endIndex], "count": count, "offset": offset, "limit": limit}, nil

}

// The administrative projection retains raw provenance; the public projection
// returns presentation fields and the opaque routing ID only.
func publicEvent(row map[string]any) map[string]any {
	if summary, ok := row["summary"].(string); ok {
		row["summary"] = eventtext.Clean(summary)
	}
	var event model.Event
	if json.Unmarshal(jsonBytes(row), &event) == nil {
		event = model.NormalizeDetails(event)
		row["organizer"], row["description"], row["prize_pool"], row["prize_status"] = event.Organizer, event.Description, event.PrizePool, event.PrizeStatus
	}
	if description, ok := row["description"].(string); ok {
		row["description"] = eventtext.Clean(description)
	}
	for _, key := range []string{"source_id", "source_name", "source_url", "source_event_id", "parsing_notes", "raw_fingerprint", "is_test"} {
		delete(row, key)
	}
	return row
}

func str(v any) string     { s, _ := v.(string); return s }
func number(v any) float64 { f, _ := v.(float64); return f }
func catalogTime(row map[string]any, key, fallback string) time.Time {
	t, _ := time.Parse(time.RFC3339Nano, str(row[key]))
	if t.IsZero() && fallback != "" {
		t, _ = time.Parse(time.RFC3339Nano, str(row[fallback]))
	}
	return t
}
func deadlineRank(t, now time.Time) int {
	if t.IsZero() {
		return 2
	}
	if t.Before(now) {
		return 1
	}
	return 0
}

func nonempty(values []string) []string {
	out := []string{}
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			out = append(out, strings.TrimSpace(v))
		}
	}
	return out
}
