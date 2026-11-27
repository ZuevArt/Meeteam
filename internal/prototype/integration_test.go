package prototype

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"meeteam/internal/importer"
	"meeteam/internal/model"
)

type testApp struct {
	a       *App
	handler http.Handler
	t       *testing.T
}
type testUser struct{ id, cookie, csrf string }

func fixture(t *testing.T) *testApp {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL not set")
	}
	ctx := context.Background()
	root, e := pgxpool.New(ctx, dsn)
	if e != nil {
		t.Fatal(e)
	}
	schema := "test_" + uid()
	if _, e = root.Exec(ctx, "CREATE SCHEMA "+schema); e != nil {
		t.Fatal(e)
	}
	cfg, e := pgxpool.ParseConfig(dsn)
	if e != nil {
		t.Fatal(e)
	}
	cfg.ConnConfig.RuntimeParams["search_path"] = schema
	db, e := pgxpool.NewWithConfig(ctx, cfg)
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { db.Close(); _, _ = root.Exec(ctx, "DROP SCHEMA "+schema+" CASCADE"); root.Close() })
	a := &App{DB: db, Origin: "http://localhost:8080", mux: http.NewServeMux(), attempts: map[string][]time.Time{}}
	if e = a.Migrate(ctx); e != nil {
		t.Fatal(e)
	}
	return &testApp{a, a.Handler(), t}
}
func (f *testApp) call(user testUser, method, path string, body any) (int, Row) {
	f.t.Helper()
	b, _ := json.Marshal(body)
	r := httptest.NewRequest(method, "http://localhost:8080/api"+path, bytes.NewReader(b))
	r.Header.Set("Origin", "http://localhost:8080")
	r.Header.Set("X-CSRF-Token", user.csrf)
	r.Header.Set("Content-Type", "application/json")
	if user.cookie != "" {
		r.AddCookie(&http.Cookie{Name: "meeteam_session", Value: user.cookie})
	}
	w := httptest.NewRecorder()
	f.handler.ServeHTTP(w, r)
	var out Row
	if e := json.Unmarshal(w.Body.Bytes(), &out); e != nil {
		var array []any
		if json.Unmarshal(w.Body.Bytes(), &array) == nil {
			out = Row{"items": array}
		} else {
			f.t.Fatalf("invalid response: %s", w.Body.String())
		}
	}
	return w.Code, out
}

type Row = map[string]any

func (f *testApp) ok(u testUser, method, path string, body any) Row {
	f.t.Helper()
	code, out := f.call(u, method, path, body)
	if code != 200 {
		f.t.Fatalf("%s %s: %d %v", method, path, code, out)
	}
	return out
}
func (f *testApp) user(name string, admin bool) testUser {
	f.t.Helper()
	id, token, csrf := uid(), uid(), uid()
	h, _ := passwordHash("example-password")
	role := "user"
	if admin {
		role = "admin"
	}
	p := Profile{Name: name, Skills: []string{"Go"}, Role: "Backend", Experience: "Опыт", Description: "О себе", Contact: "@" + name}
	_, e := f.a.DB.Exec(context.Background(), "INSERT INTO users(id,email,password_hash,role,profile) VALUES($1,$2,$3,$4,$5)", id, name+"@example.test", h, role, jsonBytes(p))
	if e != nil {
		f.t.Fatal(e)
	}
	_, e = f.a.DB.Exec(context.Background(), "INSERT INTO sessions VALUES($1,$2,$3,now()+interval '1 day')", hash(token), id, csrf)
	if e != nil {
		f.t.Fatal(e)
	}
	return testUser{id, token, csrf}
}
func eventFixture(id, title string) model.Event {
	start := time.Now().Add(10 * 24 * time.Hour)
	return model.Event{ID: id, SourceID: strings.Split(id, ":")[0], SourceEventID: id, Title: title, StartAt: &start, StartPrecision: "date", OfficialURL: "https://example.test/" + id, SourceURL: "https://example.test/source/" + id}
}
func (f *testApp) event(id string) {
	e := eventFixture(id, id)
	_, err := f.a.DB.Exec(context.Background(), "INSERT INTO events(id,data) VALUES($1,$2)", id, jsonBytes(e))
	if err != nil {
		f.t.Fatal(err)
	}
}
func (f *testApp) team(u testUser, event string, places int) string {
	f.t.Helper()
	r := f.ok(u, "POST", "/teams", TeamInput{Name: "Команда", Description: "Описание", Requirements: "Требования", CaptainRole: "Backend", EventID: event, Deadline: time.Now().Add(24 * time.Hour), Openings: []Opening{{"Backend", places}}, Publish: true, TeamAllowed: true})
	return r["id"].(string)
}
func (f *testApp) apply(u testUser, team, event string) string {
	return f.ok(u, "POST", "/teams/"+team+"/applications", Row{"event_id": event, "roles": []string{"Backend"}, "message": "Хочу участвовать"})["id"].(string)
}
func TestAccountLifecycleAndPrivacy(t *testing.T) {
	f := fixture(t)
	anon := testUser{}
	r := httptest.NewRequest("POST", "http://localhost:8080/api/auth/register", strings.NewReader(`{"email":" PERSON@example.test ","password":"example-password","name":"Участник","skills":["Go"],"consent":true}`))
	w := httptest.NewRecorder()
	f.handler.ServeHTTP(w, r)
	if w.Code != 200 {
		t.Fatal(w.Body.String())
	}
	var registered struct{ User User }
	if e := json.Unmarshal(w.Body.Bytes(), &registered); e != nil {
		t.Fatal(e)
	}
	if registered.User.Email != "person@example.test" || registered.User.CSRF == "" || len(w.Result().Cookies()) != 1 {
		t.Fatal("registration must normalize email and start a session")
	}
	cookie := w.Result().Cookies()[0]
	if !cookie.HttpOnly || cookie.SameSite != http.SameSiteLaxMode {
		t.Fatal("registration cookie protections missing")
	}
	u := testUser{registered.User.ID, cookie.Value, registered.User.CSRF}
	f.ok(u, "GET", "/me/profile", nil)
	f.ok(u, "PUT", "/me/profile", Profile{Name: "Имя", Role: "Backend", Skills: []string{"Go"}, Experience: "Начинающий", Description: "Описание", Contact: "@private"})
	f.event("registration:event")
	f.team(u, "registration:event", 2)
	pub := f.ok(anon, "GET", "/profiles/"+u.id, nil)
	for _, key := range []string{"email", "contact", "verified"} {
		if _, exists := pub[key]; exists {
			t.Fatal("private/obsolete field leaked", key)
		}
	}
	if code, _ := f.call(testUser{u.id, u.cookie, "wrong"}, "PUT", "/me/profile", Profile{}); code != 403 {
		t.Fatal("csrf", code)
	}
	if code, _ := f.call(u, "GET", "/admin/events", nil); code != 403 {
		t.Fatal("admin access", code)
	}
	if code, _ := f.call(anon, "GET", "/me/profile", nil); code != 401 {
		t.Fatal("anonymous access", code)
	}
	if code, _ := f.call(anon, "POST", "/auth/register", Row{"email": "PERSON@example.test", "password": "example-password", "name": "Повтор", "skills": []string{"Go"}, "consent": true}); code != 409 {
		t.Fatal("duplicate email", code)
	}
	for _, route := range []string{"/auth/verify", "/auth/resend", "/auth/password-reset/request", "/auth/password-reset/confirm"} {
		r := httptest.NewRequest("POST", "http://localhost:8080/api"+route, strings.NewReader("{}"))
		w := httptest.NewRecorder()
		f.handler.ServeHTTP(w, r)
		if w.Code != 404 {
			t.Fatal("removed mail route still available", route, w.Code)
		}

	}
	if code, _ := f.call(anon, "POST", "/auth/login", Row{"email": "person@example.test", "password": "wrong-password"}); code != 401 {
		t.Fatal("wrong password accepted", code)
	}
	f.ok(u, "POST", "/auth/logout", Row{})
	if me := f.ok(u, "GET", "/auth/me", nil); me["user"] != nil {
		t.Fatal("session survived logout")
	}
	login := f.ok(anon, "POST", "/auth/login", Row{"email": "person@example.test", "password": "example-password"})
	if login["user"].(map[string]any)["id"] != u.id {
		t.Fatal("login failed after registration")
	}
}
func TestRemoveEmailVerificationMigrationPreservesAccounts(t *testing.T) {
	f := fixture(t)
	ctx := context.Background()
	u := f.user("existing-unverified", false)
	f.event("migration:event")
	team := f.team(u, "migration:event", 2)
	// Restore the legacy mail schema to exercise an upgrade with an unverified account.
	_, e := f.a.DB.Exec(ctx, `ALTER TABLE users ADD COLUMN verified boolean NOT NULL DEFAULT false;
 CREATE TABLE auth_tokens(token_hash text PRIMARY KEY,user_id text REFERENCES users(id));
 CREATE TABLE mail_outbox(id text PRIMARY KEY,user_id text REFERENCES users(id));
 DELETE FROM schema_migrations WHERE version='004_remove_email_verification.sql';`)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = f.a.DB.Exec(ctx, "INSERT INTO auth_tokens VALUES('old-link',$1);", u.id); e != nil {
		t.Fatal(e)
	}
	if _, e = f.a.DB.Exec(ctx, "INSERT INTO mail_outbox VALUES('queued-mail',$1)", u.id); e != nil {
		t.Fatal(e)
	}
	if e = f.a.Migrate(ctx); e != nil {
		t.Fatal(e)
	}
	if e = f.a.Migrate(ctx); e != nil {
		t.Fatal("migration not repeatable", e)
	}
	f.ok(u, "GET", "/me/profile", nil)
	if got := f.ok(u, "GET", "/teams/"+team, nil); got["captain_id"] != u.id {
		t.Fatal("team lost", got)
	}
	var obsolete bool
	if e = f.a.DB.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM information_schema.columns WHERE table_schema=current_schema() AND table_name='users' AND column_name='verified') OR to_regclass('auth_tokens') IS NOT NULL OR to_regclass('mail_outbox') IS NOT NULL`).Scan(&obsolete); e != nil || obsolete {
		t.Fatal("legacy verification schema remains", obsolete, e)
	}
	f.ok(testUser{}, "POST", "/auth/login", Row{"email": "existing-unverified@example.test", "password": "example-password"})
}
func TestCandidateSelectsOneTeamAndFinalizes(t *testing.T) {
	f := fixture(t)
	f.event("source:event")
	c1, c2, candidate := f.user("captain1", false), f.user("captain2", false), f.user("candidate", false)
	team1, team2 := f.team(c1, "source:event", 2), f.team(c2, "source:event", 2)
	a1, a2 := f.apply(candidate, team1, "source:event"), f.apply(candidate, team2, "source:event")
	f.ok(c1, "POST", "/applications/"+a1+"/offer", Row{"role": "Backend"})
	f.ok(c2, "POST", "/applications/"+a2+"/offer", Row{"role": "Backend"})
	f.ok(candidate, "POST", "/applications/"+a1+"/confirm", Row{})
	var status, reason string
	_ = f.a.DB.QueryRow(context.Background(), "SELECT status,reason FROM applications WHERE id=$1", a2).Scan(&status, &reason)
	if status != "closed" || !strings.Contains(reason, "другую") {
		t.Fatal(status, reason)
	}
	if code, _ := f.call(candidate, "POST", "/applications/"+a2+"/confirm", Row{}); code != 409 {
		t.Fatal(code)
	}
	detail := f.ok(c1, "GET", "/teams/"+team1, nil)
	members := detail["members"].([]any)
	visible := false
	for _, m := range members {
		v := m.(map[string]any)
		if v["id"] == candidate.id && v["contact"] == "@candidate" {
			visible = true
		}
	}
	if !visible {
		t.Fatal("captain cannot see contact")
	}
	f.ok(c1, "POST", "/teams/"+team1+"/events/source:event/finalize", Row{})
	newUser := f.user("late", false)
	if code, _ := f.call(newUser, "POST", "/teams/"+team1+"/applications", Row{"event_id": "source:event", "roles": []string{"Backend"}, "message": "late"}); code != 409 {
		t.Fatal("finalization", code)
	}
	if code, _ := f.call(c2, "PATCH", "/teams/"+team1, Row{"Name": "x"}); code != 403 {
		t.Fatal("foreign edit", code)
	}
}
func TestLastPlaceRaceAndExpiry(t *testing.T) {
	f := fixture(t)
	f.event("source:event")
	captain := f.user("captain", false)
	team := f.team(captain, "source:event", 2)
	u, v := f.user("one", false), f.user("two", false)
	a, b := f.apply(u, team, "source:event"), f.apply(v, team, "source:event")
	var wg sync.WaitGroup
	codes := make(chan int, 2)
	for _, id := range []string{a, b} {
		wg.Add(1)
		go func(id string) {
			defer wg.Done()
			code, _ := f.call(captain, "POST", "/applications/"+id+"/offer", Row{"role": "Backend"})
			codes <- code
		}(id)
	}
	wg.Wait()
	close(codes)
	success, conflicts := 0, 0
	for code := range codes {
		if code == 200 {
			success++
		}
		if code == 409 {
			conflicts++
		}
	}
	if success != 2 || conflicts != 0 {
		t.Fatalf("race: %d %d", success, conflicts)
	}
	_, _ = f.a.DB.Exec(context.Background(), "UPDATE applications SET offered_until=now()-interval '1 second' WHERE id=$1", a)
	if code, _ := f.call(u, "POST", "/applications/"+a+"/confirm", Row{}); code != 409 {
		t.Fatal("expired offer accepted", code)
	}
	f.ok(v, "POST", "/applications/"+b+"/confirm", Row{})

}

type fakeAdapter struct {
	id    string
	event model.Event
	delay time.Duration
	fail  bool
}

func (f fakeAdapter) Source() model.SourceState {
	return model.SourceState{ID: f.id, Name: f.id, Enabled: true}
}
func (f fakeAdapter) Fetch(ctx context.Context) (model.ImportResult, error) {
	select {
	case <-ctx.Done():
		return model.ImportResult{}, ctx.Err()
	case <-time.After(f.delay):
	}
	if f.fail {
		return model.ImportResult{}, fmt.Errorf("HTTP 503")
	}
	return model.ImportResult{SourceID: f.id, Events: []model.Event{f.event}, ValidCount: 1, FetchedCount: 1, Complete: true}, nil
}
func TestParallelImportBarrierDuplicatesAndOverrides(t *testing.T) {
	f := fixture(t)
	ctx := context.Background()
	admin := f.user("admin", true)
	e1, e2, e3 := eventFixture("a:1", "Общий хакатон 2027"), eventFixture("b:1", "Общий хакатон 2027"), eventFixture("c:1", "Совершенно другая конференция кода")
	cycle := uid()
	_, _ = f.a.DB.Exec(ctx, "INSERT INTO import_cycles(id,status) VALUES($1,'running')", cycle)
	done := make(chan error, 1)
	var active, peak atomic.Int32
	go func() {
		adapters := []importer.Adapter{}
		for _, adapter := range []fakeAdapter{{"a", e1, 150 * time.Millisecond, false}, {"b", e2, 150 * time.Millisecond, false}, {"c", e3, 150 * time.Millisecond, false}} {
			adapters = append(adapters, observedAdapter{adapter, &active, &peak})
		}
		done <- f.a.runCycle(ctx, cycle, "", adapters)
	}()
	time.Sleep(75 * time.Millisecond)
	var count int
	_ = f.a.DB.QueryRow(ctx, "SELECT count(*) FROM events").Scan(&count)
	if count != 0 {
		t.Fatal("published before cycle end")
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if peak.Load() < 2 {
		t.Fatal("imports were not parallel")
	}
	_ = f.a.DB.QueryRow(ctx, "SELECT count(*) FROM events WHERE status='published'").Scan(&count)
	if count != 1 {
		t.Fatal("duplicates published", count)
	}
	var review string
	_ = f.a.DB.QueryRow(ctx, "SELECT id FROM duplicate_reviews LIMIT 1").Scan(&review)
	f.ok(admin, "POST", "/admin/duplicates/"+review+"/resolve", Row{"action": "merge", "keep_id": "a:1"})
	_ = f.a.DB.QueryRow(ctx, "SELECT count(*) FROM events WHERE status='published'").Scan(&count)
	if count != 2 {
		t.Fatal("merge count", count)
	}
	f.ok(admin, "PATCH", "/admin/events/a:1", Row{"status": "published", "fields": Row{"title": "Ручная правка"}})
	e1.Title = "Изменено источником"
	next := uid()
	_, _ = f.a.DB.Exec(ctx, "INSERT INTO import_cycles(id,status) VALUES($1,'running')", next)
	if err := f.a.runCycle(ctx, next, "", []importer.Adapter{fakeAdapter{"a", e1, 0, false}, fakeAdapter{"b", e2, 0, true}}); err != nil {
		t.Fatal(err)
	}
	ev := f.ok(testUser{}, "GET", "/events/a:1", nil)
	if ev["title"] != "Ручная правка" {
		t.Fatal("override lost", ev)
	}
	_ = f.a.DB.QueryRow(ctx, "SELECT count(*) FROM event_sources WHERE event_id='a:1'").Scan(&count)
	if count != 2 {
		t.Fatal("lost aliases", count)
	}
}
func TestDraftCreationRejectedAndAccountDeletion(t *testing.T) {
	f := fixture(t)
	u := f.user("delete", false)
	if code, _ := f.call(u, "POST", "/teams", TeamInput{CaptainRole: "Backend", EventID: "not-yet-bound"}); code != 422 {
		t.Fatal("draft accepted", code)
	}
	f.event("delete:event")
	id := f.team(u, "delete:event", 1)
	f.ok(u, "DELETE", "/me/account", Row{"password": "example-password"})
	var n int
	_ = f.a.DB.QueryRow(context.Background(), "SELECT count(*) FROM users WHERE id=$1", u.id).Scan(&n)
	if n != 0 {
		t.Fatal("user retained")
	}
	_ = f.a.DB.QueryRow(context.Background(), "SELECT count(*) FROM teams WHERE id=$1", id).Scan(&n)
	if n != 0 {
		t.Fatal("empty team retained")
	}
}

func TestSharedRosterEventsAndCapacity(t *testing.T) {
	f := fixture(t)
	ctx := context.Background()
	f.event("source:first")
	f.event("source:second")
	captain, u, v := f.user("sharedcaptain", false), f.user("sharedone", false), f.user("sharedtwo", false)
	team := f.team(captain, "source:first", 2)
	f.legacyBind(team, "source:second", time.Now().Add(24*time.Hour), []Opening{{"Backend", 2}}, nil)
	a, b := f.apply(u, team, "source:first"), f.apply(v, team, "source:second")
	f.ok(captain, "POST", "/applications/"+a+"/offer", Row{"role": "Backend"})
	f.ok(captain, "POST", "/applications/"+b+"/offer", Row{"role": "Backend"})
	f.ok(u, "POST", "/applications/"+a+"/confirm", Row{})
	var n int
	_ = f.a.DB.QueryRow(ctx, "SELECT count(*) FROM event_memberships WHERE user_id=$1", u.id).Scan(&n)
	if n != 2 {
		t.Fatal("shared roster missing event", n)
	}
	if code, _ := f.call(captain, "PATCH", "/teams/"+team+"/events/source:first", Row{"Deadline": time.Now().Add(time.Hour), "Openings": []Opening{{"Backend", 1}}}); code != 409 {
		t.Fatal("silently reduced occupied seats", code)
	}
	f.ok(captain, "POST", "/teams/"+team+"/events/source:first/finalize", Row{})
	if code, _ := f.call(u, "POST", "/teams/"+team+"/leave", Row{}); code != 409 {
		t.Fatal("frozen shared roster changed", code)
	}
	detail := f.ok(testUser{}, "GET", "/teams/"+team, nil)
	for _, event := range detail["events"].([]any) {
		ev := event.(map[string]any)
		if ev["event_id"] == "source:first" && len(ev["confirmed_roster"].([]any)) != 2 {
			t.Fatal("finalized snapshot changed")
		}
	}
	f.ok(captain, "DELETE", "/me/account", Row{"password": "example-password"})
	_ = f.a.DB.QueryRow(ctx, "SELECT count(*) FROM finalized_members WHERE user_id=$1", captain.id).Scan(&n)
	if n != 0 {
		t.Fatal("deleted captain retained in snapshot")
	}
}
func TestArchivalRequiresTwoConsecutiveCompleteRuns(t *testing.T) {
	f := fixture(t)
	ctx := context.Background()
	event := eventFixture("x:one", "Первое событие")
	run := func(events []model.Event, complete bool, status string) {
		t.Helper()
		cycle := uid()
		if _, e := f.a.DB.Exec(ctx, "INSERT INTO import_cycles(id,status) VALUES($1,'running')", cycle); e != nil {
			t.Fatal(e)
		}
		_, _ = f.a.DB.Exec(ctx, "INSERT INTO import_runs VALUES($1,$2,'x',$3,'{}',$4)", uid(), cycle, status, complete)
		for _, ev := range events {
			_, _ = f.a.DB.Exec(ctx, "INSERT INTO staged_events VALUES($1,$2,'x',$3)", cycle, ev.ID, jsonBytes(ev))
		}
		if e := f.a.finishCycle(ctx, cycle); e != nil {
			t.Fatal(e)
		}
	}
	state := func() string {
		var s string
		if e := f.a.DB.QueryRow(ctx, "SELECT status FROM events WHERE id=$1", event.ID).Scan(&s); e != nil {
			t.Fatal(e)
		}
		return s
	}
	run([]model.Event{event}, true, "success")
	run(nil, true, "success")
	if state() != "published" {
		t.Fatal("archived after one absence")
	}
	run(nil, false, "failed")
	run(nil, true, "success")
	if state() != "published" {
		t.Fatal("failure counted as full cycle")
	}
	run(nil, true, "success")
	if state() != "archived" {
		t.Fatal("not archived after two complete absences")
	}
	run([]model.Event{event}, true, "success")
	if state() != "published" {
		t.Fatal("reappearing event not restored")
	}
}
func TestCandidateDataErasureAndBackups(t *testing.T) {
	f := fixture(t)
	t.Setenv("BACKUP_DIR", t.TempDir())
	backup := os.Getenv("BACKUP_DIR") + "/meeteam-test.dump"
	if e := os.WriteFile(backup, []byte("private snapshot"), 0600); e != nil {
		t.Fatal(e)
	}
	f.event("source:event")
	captain, u := f.user("owner", false), f.user("erase", false)
	team := f.team(captain, "source:event", 2)
	app := f.apply(u, team, "source:event")
	f.ok(captain, "POST", "/applications/"+app+"/offer", Row{"role": "Backend"})
	f.ok(u, "POST", "/applications/"+app+"/confirm", Row{})
	f.ok(captain, "POST", "/teams/"+team+"/events/source:event/finalize", Row{})
	f.ok(u, "DELETE", "/me/account", Row{"password": "example-password"})
	for _, table := range []string{"users", "sessions", "team_members", "event_memberships", "applications", "finalized_members"} {
		column := "user_id"
		if table == "users" {
			column = "id"
		}
		var n int
		if e := f.a.DB.QueryRow(context.Background(), "SELECT count(*) FROM "+table+" WHERE "+column+"=$1", u.id).Scan(&n); e != nil {
			t.Fatal(e)
		}
		if n != 0 {
			t.Fatal("erasure left data", table, n)
		}
	}
	if _, e := os.Stat(backup); !os.IsNotExist(e) {
		t.Fatal("managed backup not erased")
	}
}

func TestMergeKeepsLinkedTeamsAndOldEventURL(t *testing.T) {
	f := fixture(t)
	ctx := context.Background()
	admin, captain := f.user("mergeadmin", true), f.user("mergecaptain", false)
	f.event("manual:old")
	old := eventFixture("manual:old", "Один хакатон 2030")
	_, _ = f.a.DB.Exec(ctx, "UPDATE events SET data=$1 WHERE id=$2", jsonBytes(old), old.ID)
	team := f.team(captain, old.ID, 2)
	newEvent := old
	newEvent.ID = "new:1"
	newEvent.SourceID = "new"
	cycle := uid()
	_, _ = f.a.DB.Exec(ctx, "INSERT INTO import_cycles(id,status) VALUES($1,'running')", cycle)
	_, _ = f.a.DB.Exec(ctx, "INSERT INTO staged_events VALUES($1,$2,'new',$3)", cycle, newEvent.ID, jsonBytes(newEvent))
	if e := f.a.finishCycle(ctx, cycle); e != nil {
		t.Fatal(e)
	}
	var review string
	if e := f.a.DB.QueryRow(ctx, "SELECT id FROM duplicate_reviews WHERE status='pending' LIMIT 1").Scan(&review); e != nil {
		t.Fatal("manual event wasn't compared", e)
	}
	f.ok(admin, "POST", "/admin/duplicates/"+review+"/resolve", Row{"action": "merge", "keep_id": newEvent.ID})
	var linked string
	if e := f.a.DB.QueryRow(ctx, "SELECT event_id FROM team_events WHERE team_id=$1", team).Scan(&linked); e != nil || linked != newEvent.ID {
		t.Fatal("team link lost", linked, e)
	}
	f.ok(testUser{}, "GET", "/teams/"+team, nil)
	resolved := f.ok(testUser{}, "GET", "/events/"+old.ID, nil)
	if resolved["id"] != newEvent.ID {
		t.Fatal("old URL lost", resolved)
	}
}

type observedAdapter struct {
	importer.Adapter
	active, peak *atomic.Int32
}

func (a observedAdapter) Fetch(ctx context.Context) (model.ImportResult, error) {
	n := a.active.Add(1)
	defer a.active.Add(-1)
	for old := a.peak.Load(); n > old; old = a.peak.Load() {
		if a.peak.CompareAndSwap(old, n) {
			break
		}
	}
	return a.Adapter.Fetch(ctx)
}

func TestSnapshotTransferIsOneTimeAndKeepsSourceFile(t *testing.T) {
	f := fixture(t)
	ctx := context.Background()
	event := eventFixture("snapshot:1", "Хакатон 2030")
	path := t.TempDir() + "/state.json"
	raw := jsonBytes(Row{"events": Row{event.ID: event}, "sources": Row{}, "runs": []any{}})
	if e := os.WriteFile(path, raw, 0600); e != nil {
		t.Fatal(e)
	}
	if e := f.a.TransferSnapshot(ctx, path); e != nil {
		t.Fatal(e)
	}
	_, e := f.a.DB.Exec(ctx, `UPDATE events SET data=jsonb_set(data,'{title}','"Свежий заголовок"') WHERE id=$1`, event.ID)
	if e != nil {
		t.Fatal(e)
	}
	if e = f.a.TransferSnapshot(ctx, path); e != nil {
		t.Fatal(e)
	}
	var title string
	if e = f.a.DB.QueryRow(ctx, "SELECT data->>'title' FROM events WHERE id=$1", event.ID).Scan(&title); e != nil {
		t.Fatal(e)
	}
	if title != "Свежий заголовок" {
		t.Fatal("snapshot overwrote live data")
	}
	after, _ := os.ReadFile(path)
	if !bytes.Equal(raw, after) {
		t.Fatal("source snapshot changed")
	}
}

// Historical multi-event teams are still readable and safe after the UI/API
// stop creating new bindings. Build this old shape directly as a migration fixture.
func (f *testApp) legacyBind(team, event string, deadline time.Time, openings []Opening, seats []RecruitmentVacancy) {
	f.t.Helper()
	ctx := context.Background()
	tx, e := f.a.DB.Begin(ctx)
	if e != nil {
		f.t.Fatal(e)
	}
	defer tx.Rollback(ctx)
	if e = bindEvent(&request{Context: ctx, tx: tx}, team, event, deadline, openings, seats); e != nil {
		f.t.Fatal(e)
	}
	if e = tx.Commit(ctx); e != nil {
		f.t.Fatal(e)
	}
}
