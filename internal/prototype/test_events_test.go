package prototype

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"meeteam/internal/model"
	"meeteam/internal/store"
)

func TestLaboratoryEventsAreAdminOnlyAndCannotBeRepublished(t *testing.T) {
	f := fixture(t)
	admin, user := f.user("labadmin", true), f.user("labuser", false)
	input := eventFixture("ignored", "Проверка карточки")
	input.IsTest = true
	input.Tags = []string{"ТолькоЛаборатория"}
	created := f.ok(admin, "POST", "/admin/events", input)
	id := created["id"].(string)
	f.event("real:event")
	public := f.ok(testUser{}, "GET", "/events", nil)
	if public["count"] != float64(1) {
		t.Fatal("test record in public count", public)
	}
	facets := f.ok(testUser{}, "GET", "/event-filters", nil)
	if len(facets["tags"].([]any)) != 0 {
		t.Fatal("laboratory facet leaked", facets)
	}
	for _, actor := range []testUser{{}, user, admin} {
		for _, path := range []string{"/events/" + id, "/events/" + id + "/teams"} {
			if code, _ := f.call(actor, "GET", path, nil); code != 404 {
				t.Fatal("test direct link leaked", path, code)
			}
		}
	}
	for _, actor := range []testUser{{}, user} {
		code, _ := f.call(actor, "GET", "/admin/events?scope=test", nil)
		if code != 401 && code != 403 {
			t.Fatal("non-admin read laboratory", code)
		}
	}
	lab := f.ok(admin, "GET", "/admin/events?scope=test", nil)["items"].([]any)
	if len(lab) != 1 || lab[0].(map[string]any)["is_test"] != true {
		t.Fatal("lab not preserved", lab)
	}
	normal := f.ok(admin, "GET", "/admin/events?scope=catalog", nil)["items"].([]any)
	if len(normal) != 1 {
		t.Fatal("admin scope mixed", normal)
	}
	f.ok(admin, "PATCH", "/admin/events/"+id, Row{"fields": Row{"description": "Обновлённый тест"}, "status": "hidden"})
	for _, body := range []Row{{"fields": Row{}, "status": "published"}, {"fields": Row{"is_test": false}, "status": "hidden"}} {
		if code, _ := f.call(admin, "PATCH", "/admin/events/"+id, body); code != 409 {
			t.Fatal("lab moved to public", code)
		}
	}
	ctx := context.Background()
	if _, e := f.a.DB.Exec(ctx, "UPDATE events SET is_test=false,status='published',data=jsonb_set(data,'{is_test}','false') WHERE id=$1", id); e != nil {
		t.Fatal(e)
	}
	var hidden bool
	if e := f.a.DB.QueryRow(ctx, "SELECT is_test AND status='hidden' FROM events WHERE id=$1", id).Scan(&hidden); e != nil || !hidden {
		t.Fatal("database guard bypassed", e)
	}
	// A guessed test event must not start a normal recruitment flow.
	in := TeamInput{Name: "Команда", Description: "Описание", Requirements: "Требования", CaptainRole: "Backend", EventID: id, Deadline: time.Now().Add(time.Hour), Vacancies: []RecruitmentVacancy{}, Publish: true, TeamAllowed: true}
	if code, _ := f.call(user, "POST", "/teams", in); code != 409 {
		t.Fatal("test recruitment allowed", code)
	}
}

func TestHistoricalProviderTestsMigratedWithoutHidingRealLabs(t *testing.T) {
	f := fixture(t)
	ctx := context.Background()
	// Reproduce the pre-006 schema in this disposable fixture only.
	if _, e := f.a.DB.Exec(ctx, `DROP TRIGGER guard_test_event ON events; DROP FUNCTION meeteam_guard_test_event(); DROP FUNCTION meeteam_is_test_event(text,jsonb); ALTER TABLE events DROP COLUMN is_test CASCADE; DELETE FROM schema_migrations WHERE version='006_test_events.sql'`); e != nil {
		t.Fatal(e)
	}
	for _, ev := range []model.Event{eventFixture("devpost:32111", "Sandbox test 2"), eventFixture("hackathon-radar:test-id", "test"), eventFixture("devpost:real", "IdeaLab Hacks")} {
		if _, e := f.a.DB.Exec(ctx, "INSERT INTO events(id,data) VALUES($1,$2)", ev.ID, jsonBytes(ev)); e != nil {
			t.Fatal(e)
		}
	}
	if e := f.a.Migrate(ctx); e != nil {
		t.Fatal(e)
	}
	var hidden, real int
	_ = f.a.DB.QueryRow(ctx, "SELECT count(*) FILTER(WHERE is_test AND status='hidden'),count(*) FILTER(WHERE NOT is_test AND status='published') FROM events").Scan(&hidden, &real)
	if hidden != 2 || real != 1 {
		t.Fatal("migration misclassified provider events", hidden, real)
	}
	f.ok(testUser{}, "GET", "/events/devpost:real", nil)
}

func TestTransferredLaboratorySnapshotsRemainPrivateAndDoNotMerge(t *testing.T) {
	f := fixture(t)
	ctx := context.Background()
	normal := eventFixture("devpost:real", "Urban Hackathon")
	test := normal
	test.ID = "devpost:baseline"
	test.SourceEventID = "baseline"
	test.OfficialURL = "https://example.org/event"
	test.IsTest = true
	path := filepath.Join(t.TempDir(), "transfer.json")
	// Transfer a saved snapshot into PostgreSQL through the real publication path.
	saved, e := store.NewFileStore(path)
	if e != nil {
		t.Fatal(e)
	}
	_, e = saved.ApplySuccess(model.ImportResult{SourceID: "devpost", StartedAt: time.Now(), FinishedAt: time.Now(), Complete: true, FetchedCount: 2, ValidCount: 2, Events: []model.Event{normal, test}})
	if e != nil {
		t.Fatal(e)
	}
	if e = f.a.TransferSnapshot(ctx, path); e != nil {
		t.Fatal(e)
	}
	if count := f.ok(testUser{}, "GET", "/events", nil)["count"]; count != float64(1) {
		t.Fatal("transferred lab leaked", count)
	}
	if Similar(normal, test) {
		t.Fatal("test and normal events matched")
	}
	tx, e := f.a.DB.Begin(ctx)
	if e != nil {
		t.Fatal(e)
	}
	defer tx.Rollback(ctx)
	q := &request{Context: ctx, tx: tx}
	if e = mergeEvents(q, test.ID, normal.ID); e == nil {
		t.Fatal("cross-scope merge allowed")
	}
}
