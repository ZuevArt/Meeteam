package prototype

import (
	"context"
	"meeteam/internal/model"
	"net/url"
	"testing"
	"time"
)

func TestReviewCatalogFiltersAndRanking(t *testing.T) {
	f := fixture(t)
	ctx := context.Background()
	now := time.Now().UTC()
	for i, c := range []struct {
		id, format, tag, prize string
		days                   int
	}{
		{"review:a", "online", "Go", "$10,000", 4}, {"review:b", "offline", "Design", "$50,000", 2}, {"review:c", "hybrid", "Go", "1 млн ₽", 1}, {"review:d", "offline", "Other", "", 0},
	} {
		e := eventFixture(c.id, c.id)
		e.Format = c.format
		e.Tags = []string{c.tag}
		e.PrizePool = c.prize
		e.PrizeStatus = "known"
		if c.prize == "" {
			e.PrizeStatus = "unknown"
		}
		start := now.Add(time.Duration(i) * time.Hour)
		e.RegistrationStartAt = &start
		if c.days > 0 {
			deadline := now.Add(time.Duration(c.days) * 24 * time.Hour)
			e.RegistrationDeadlineAt = &deadline
		}
		_, err := f.a.DB.Exec(ctx, "INSERT INTO events(id,data) VALUES($1,$2)", e.ID, jsonBytes(e))
		if err != nil {
			t.Fatal(err)
		}
	}
	query := func(params string) []any { return f.ok(testUser{}, "GET", "/events?"+params, nil)["events"].([]any) }
	if rows := query("format=online&format=offline&tag=Go&tag=Design"); len(rows) != 2 {
		t.Fatalf("multi filters: %v", rows)
	}
	if rows := query("format=" + url.QueryEscape("Онлайн")); len(rows) != 1 {
		t.Fatalf("translated format: %v", rows)
	}
	for _, c := range []struct{ params, id string }{{"sort=registration_end", "review:c"}, {"sort=newest", "review:d"}, {"sort=prize&currency=USD", "review:b"}} {
		rows := query(c.params)
		if rows[0].(map[string]any)["id"] != c.id {
			t.Fatalf("ranking %s: %v", c.params, rows)
		}
	}
	captain := f.user("review-captain", false)
	f.team(captain, "review:a", 2)
	if rows := query("sort=teams"); rows[0].(map[string]any)["id"] != "review:a" || rows[0].(map[string]any)["team_count"] != float64(1) {
		t.Fatalf("teams ranking: %v", rows)
	}
	if rows := query("sort=prize&currency=USD&limit=1&offset=1"); len(rows) != 1 || rows[0].(map[string]any)["id"] != "review:a" {
		t.Fatalf("ranked pagination: %v", rows)
	}
	for _, params := range []string{"sort=oops", "currency=oops"} {
		code, _ := f.call(testUser{}, "GET", "/events?"+params, nil)
		if code != 422 {
			t.Fatalf("invalid order: %d", code)
		}
	}
}
func TestSourceLaboratoryIsAdministrativeAndIsolated(t *testing.T) {
	f := fixture(t)
	admin := f.user("lab-review-admin", true)
	user := f.user("lab-review-user", false)
	f.event("real:preserved")
	for _, u := range []testUser{{}, user} {
		for _, path := range []string{"/admin/lab", "/admin/lab/validate"} {
			code, _ := f.call(u, "POST", path, Row{})
			if code != 401 && code != 403 {
				t.Fatalf("access %s: %d", path, code)
			}
		}
	}
	for _, scenario := range []string{"unavailable", "timeout", "changed_format", "recovery"} {
		out := f.ok(admin, "POST", "/admin/lab", Row{"source_id": "devfolio", "scenario": scenario})
		if out["passed"] != true {
			t.Fatalf("scenario %s: %v", scenario, out)
		}
	}
	out := f.ok(admin, "POST", "/admin/lab/validate", Row{"event": model.Event{Title: "Новый хакатон", OfficialURL: "https://example.org/hack", StartPrecision: "date"}})
	if out["passed"] != true {
		t.Fatal(out)
	}
	out = f.ok(admin, "POST", "/admin/lab/validate", Row{"event": Row{"title": "Нет ссылки"}})
	if out["passed"] != false {
		t.Fatal(out)
	}
	var events, runs int
	err := f.a.DB.QueryRow(context.Background(), "SELECT (SELECT count(*) FROM events),(SELECT count(*) FROM import_cycles)").Scan(&events, &runs)
	if err != nil || events != 1 || runs != 0 {
		t.Fatalf("lab touched database: %d %d %v", events, runs, err)
	}
	code, _ := f.call(admin, "POST", "/admin/lab", Row{"source_id": "nope", "scenario": "timeout"})
	if code != 422 {
		t.Fatal(code)
	}
	sources := f.ok(admin, "GET", "/admin/sources", nil)["items"].([]any)
	found := false
	for _, raw := range sources {
		s := raw.(map[string]any)
		if s["id"] == "kaggle" {
			found = s["enabled"] == true && s["adapter_available"] == true
		}
	}
	if !found {
		t.Fatal("Kaggle is not available")
	}
	f.ok(admin, "POST", "/admin/imports", Row{"source": "kaggle"})
}
