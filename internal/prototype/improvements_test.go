package prototype

import (
	"context"
	"strings"
	"testing"
	"time"
)

func TestSimilarityKeepsSemanticURLsAndSeparatesAnnualEvents(t *testing.T) {
	if normalizedURL("https://www.example.org/event?id=1&utm_source=x") == normalizedURL("https://example.org/event?id=2&utm_source=x") {
		t.Fatal("different event IDs collapsed")
	}
	if normalizedURL("https://www.example.org/event?id=1&utm_source=x") != normalizedURL("https://example.org/event?id=1&utm_medium=y") {
		t.Fatal("tracking prevents match")
	}
	a := eventFixture("a:1", "Urban Hackathon 2026")
	b := a
	b.ID = "b:1"
	b.Title = "Urban Hackathon 2027"
	later := a.StartAt.AddDate(1, 0, 0)
	b.StartAt = &later
	if Similar(a, b) {
		t.Fatal("annual editions conflated by reused URL")
	}
	a.Title, b.Title = "Hackathon", "Hackathon"
	a.OfficialURL, b.OfficialURL = "https://first.test/", "https://second.test/"
	b.StartAt = a.StartAt
	if Similar(a, b) {
		t.Fatal("generic name treated as evidence")
	}
	a.Title, b.Title = "Urban Code Hackathon", "Urban Code Hackathon"
	r := CompareEvents(a, b)
	if !r.Similar || len(r.Reasons) == 0 || r.TitleScore < 0.9 {
		t.Fatal("missing explanation", r)
	}
}
func TestCatalogFiltersAndReservedVacancies(t *testing.T) {
	f := fixture(t)
	ctx := context.Background()
	cap, candidate := f.user("filtercap", false), f.user("filtercandidate", false)
	event := eventFixture("filter:1", "Хакатон Go")
	stamp := time.Date(2030, 1, 10, 0, 30, 0, 0, time.FixedZone("MSK", 3*3600))
	event.StartAt = &stamp
	event.Tags = []string{"Go", "Backend"}
	event.LastSeenAt = time.Now().UTC()
	event.Format = "online"
	if _, e := f.a.DB.Exec(ctx, "INSERT INTO events(id,data) VALUES($1,$2)", event.ID, jsonBytes(event)); e != nil {
		t.Fatal(e)
	}
	unknown := event
	unknown.ID = "filter:unknown"
	unknown.StartAt = nil
	unknown.LastSeenAt = time.Now().Add(-72 * time.Hour)
	_, _ = f.a.DB.Exec(ctx, "INSERT INTO events(id,data) VALUES($1,$2)", unknown.ID, jsonBytes(unknown))
	check := func(query string, count float64) {
		t.Helper()
		r := f.ok(testUser{}, "GET", "/events?"+query, nil)
		if r["count"] != count {
			t.Fatalf("%s => %v", query, r)
		}
	}
	check("from=2030-01-10&to=2030-01-10&tag=Go&format=online", 1)
	check("from=2030-01-11", 0)
	check("freshness=fresh", 1)
	check("freshness=stale", 1)
	check("tag=Unknown", 0)
	if code, _ := f.call(testUser{}, "GET", "/events?from=2030-02-01&to=2030-01-01", nil); code != 422 {
		t.Fatal("invalid range accepted", code)
	}
	team := f.team(cap, event.ID, 2)
	check("recruiting=true", 1)
	app := f.apply(candidate, team, event.ID)
	f.ok(cap, "POST", "/applications/"+app+"/offer", Row{"role": "Backend"})
	check("recruiting=true", 1)
	d := f.ok(testUser{}, "GET", "/teams/"+team, nil)
	ev := d["events"].([]any)[0].(map[string]any)
	o := ev["openings"].([]any)[0].(map[string]any)
	if o["occupied"] != float64(1) || o["reserved"] != float64(0) || o["invitations"] != float64(1) || o["available"] != float64(1) {
		t.Fatal("incorrect vacancy projection", o)
	}
	third := f.user("filterthird", false)
	if code, _ := f.call(third, "POST", "/teams/"+team+"/applications", Row{"event_id": event.ID, "roles": []string{"Backend"}, "message": "Здравствуйте"}); code != 200 {
		t.Fatal("invitation incorrectly blocks new application", code)
	}
	_, _ = f.a.DB.Exec(ctx, "UPDATE applications SET offered_until=now()-interval '1 second' WHERE id=$1", app)
	check("recruiting=true", 1)
}
func TestDuplicateReviewReturnsOneConnectedComparisonGroup(t *testing.T) {
	f := fixture(t)
	ctx := context.Background()
	admin := f.user("groupadmin", true)
	cycle := uid()
	_, _ = f.a.DB.Exec(ctx, "INSERT INTO import_cycles(id,status) VALUES($1,'running')", cycle)
	for _, id := range []string{"a:1", "b:1", "c:1"} {
		ev := eventFixture(id, "Общий хакатон городских сервисов")
		_, _ = f.a.DB.Exec(ctx, "INSERT INTO staged_events VALUES($1,$2,$3,$4)", cycle, id, strings.Split(id, ":")[0], jsonBytes(ev))
	}
	if e := f.a.finishCycle(ctx, cycle); e != nil {
		t.Fatal(e)
	}
	r := f.ok(admin, "GET", "/admin/duplicates", nil)
	groups := r["items"].([]any)
	if len(groups) != 1 {
		t.Fatal("pairwise duplicates still repeated", len(groups))
	}
	g := groups[0].(map[string]any)
	cards := g["cards"].([]any)
	if len(cards) != 3 {
		t.Fatal("missing card", g)
	}
	explained := 0
	for _, c := range cards {
		if _, ok := c.(map[string]any)["comparison"]; ok {
			explained++
		}
	}
	if explained != 2 {
		t.Fatal("missing match reasons")
	}
	f.ok(admin, "POST", "/admin/duplicates/"+g["id"].(string)+"/resolve", Row{"action": "distinct"})
	r = f.ok(admin, "GET", "/admin/duplicates", nil)
	if len(r["items"].([]any)) != 0 {
		t.Fatal("group not resolved")
	}
}
func TestRosterManagementAfterTransferAndFinalization(t *testing.T) {
	f := fixture(t)
	f.event("manage:event")
	cap, u, v := f.user("managecap", false), f.user("manageone", false), f.user("managetwo", false)
	team := f.team(cap, "manage:event", 3)
	for _, person := range []testUser{u, v} {
		app := f.apply(person, team, "manage:event")
		f.ok(cap, "POST", "/applications/"+app+"/offer", Row{"role": "Backend"})
		f.ok(person, "POST", "/applications/"+app+"/confirm", Row{})
	}
	f.ok(cap, "POST", "/teams/"+team+"/transfer", Row{"user_id": u.id})
	if code, _ := f.call(cap, "POST", "/teams/"+team+"/members/"+v.id+"/remove", Row{}); code != 403 {
		t.Fatal("old captain kept privileges", code)
	}
	f.ok(u, "POST", "/teams/"+team+"/members/"+v.id+"/remove", Row{})
	f.ok(u, "POST", "/teams/"+team+"/events/manage:event/finalize", Row{})
	for _, action := range []struct {
		user testUser
		path string
	}{{cap, "/leave"}} {
		if code, _ := f.call(action.user, "POST", "/teams/"+team+action.path, Row{}); code != 409 {
			t.Fatal("frozen roster changed", code)
		}
	}
	d := f.ok(testUser{}, "GET", "/teams/"+team, nil)
	if d["status"] != "active" {
		t.Fatal(d)
	}
	if code, _ := f.call(u, "POST", "/teams/"+team+"/events", Row{"event_id": "manage:event"}); code != 409 {
		t.Fatal("cancelled team accepted an event mutation", code)
	}
	f.ok(u, "POST", "/teams/"+team+"/cancel", Row{})
}

func TestAdminBootstrapIsRepeatableWithoutChangingCredentials(t *testing.T) {
	f := fixture(t)
	ctx := context.Background()
	if e := f.a.CreateAdmin(ctx, "bootstrap@example.test", "initial-admin-password"); e != nil {
		t.Fatal(e)
	}
	var before, after string
	if e := f.a.DB.QueryRow(ctx, "SELECT password_hash FROM users WHERE email='bootstrap@example.test'").Scan(&before); e != nil {
		t.Fatal(e)
	}
	if e := f.a.CreateAdmin(ctx, "bootstrap@example.test", "different-password"); e != nil {
		t.Fatal("repeated bootstrap failed", e)
	}
	if e := f.a.DB.QueryRow(ctx, "SELECT password_hash FROM users WHERE email='bootstrap@example.test'").Scan(&after); e != nil {
		t.Fatal(e)
	}
	if before != after {
		t.Fatal("bootstrap replaced an existing administrator password")
	}
	regular := f.user("not-an-admin", false)
	if e := f.a.CreateAdmin(ctx, "not-an-admin@example.test", "example-password"); e == nil {
		t.Fatal("bootstrap promoted an existing ordinary account")
	}
	var role string
	if e := f.a.DB.QueryRow(ctx, "SELECT role FROM users WHERE id=$1", regular.id).Scan(&role); e != nil || role != "user" {
		t.Fatal("ordinary account privileges changed", role, e)
	}
}
