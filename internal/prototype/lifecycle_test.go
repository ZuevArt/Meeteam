package prototype

import (
	"context"
	"testing"
	"time"
)

func (f *testApp) seats(team string) []Row {
	f.t.Helper()
	d := f.ok(testUser{}, "GET", "/teams/"+team, nil)
	ev := d["events"].([]any)[0].(map[string]any)
	out := []Row{}
	for _, raw := range ev["vacancies"].([]any) {
		v := raw.(map[string]any)
		if v["status"] != "filled" {
			out = append(out, v)
		}
	}
	return out
}
func (f *testApp) requestSeat(u testUser, team, event, seat string) string {
	return f.ok(u, "POST", "/teams/"+team+"/applications", Row{"event_id": event, "vacancy_id": seat, "message": "Хочу помочь с этой вакансией"})["id"].(string)
}
func (f *testApp) ownRequests(u testUser) []any {
	return f.ok(u, "GET", "/me/applications", nil)["items"].([]any)
}
func TestOneRequestPerVacancyAndExactOffers(t *testing.T) {
	f := fixture(t)
	f.event("lifecycle:event")
	cap, u := f.user("lifecap", false), f.user("lifeuser", false)
	team := f.ok(cap, "POST", "/teams", Row{"name": "Команда", "description": "Описание", "requirements": "Требования", "captain_role": "Backend", "event_id": "lifecycle:event", "deadline": time.Now().Add(time.Hour), "team_allowed": true, "vacancies": []RecruitmentVacancy{{Role: "Frontend", Tasks: "UI"}, {Role: "Дизайнер", Tasks: "Макеты"}, {Role: "Frontend", Tasks: "Кабинет"}}})["id"].(string)
	seats := f.seats(team)
	first, second := seats[0], seats[1]
	a := f.requestSeat(u, team, "lifecycle:event", first["id"].(string))
	b := f.requestSeat(u, team, "lifecycle:event", second["id"].(string))
	if len(f.ownRequests(u)) != 2 {
		t.Fatal("requests collapsed")
	}
	capApps := f.ok(cap, "GET", "/teams/"+team+"/applications", nil)["items"].([]any)
	if len(capApps) != 2 {
		t.Fatal(capApps)
	}
	for _, raw := range capApps {
		app := raw.(map[string]any)
		if len(app["roles"].([]any)) != 1 || app["requested_vacancy_id"] == nil {
			t.Fatal("multi role request", app)
		}
	}
	if code, _ := f.call(u, "POST", "/teams/"+team+"/applications", Row{"event_id": "lifecycle:event", "vacancy_id": first["id"], "message": "Ещё раз"}); code != 409 {
		t.Fatal("duplicate", code)
	}
	if code, _ := f.call(cap, "POST", "/applications/"+a+"/offer", Row{"vacancy_id": second["id"]}); code != 409 {
		t.Fatal("vacancy reassigned", code)
	}
	wrong := "Backend"
	if first["role"] == wrong {
		wrong = "Frontend"
	}
	if code, _ := f.call(cap, "POST", "/applications/"+a+"/offer", Row{"role": wrong}); code != 422 {
		t.Fatal("role reassigned", code)
	}
	f.ok(cap, "POST", "/applications/"+a+"/offer", Row{})
	var selected, allocated string
	_ = f.a.DB.QueryRow(context.Background(), "SELECT selected_role FROM applications WHERE id=$1", a).Scan(&selected)
	_ = f.a.DB.QueryRow(context.Background(), "SELECT vacancy_id FROM application_vacancies WHERE application_id=$1", a).Scan(&allocated)
	if selected != first["role"] || allocated != first["id"] {
		t.Fatal("offer changed vacancy", selected, allocated)
	}
	f.ok(u, "POST", "/applications/"+a+"/withdraw", Row{})
	var archived bool
	for _, raw := range f.ownRequests(u) {
		r := raw.(map[string]any)
		if r["id"] == a {
			archived = r["archived"] == true
		}
		if r["id"] == b && r["archived"] != false {
			t.Fatal("other request archived", r)
		}
	}
	if !archived {
		t.Fatal("withdrawal not archived")
	}
	// Withdrawing an offer releases this exact slot and permits a fresh request.
	f.requestSeat(u, team, "lifecycle:event", first["id"].(string))
}
func TestDissolveFinalizedTeamAndArchivePrivacy(t *testing.T) {
	f := fixture(t)
	f.event("dissolve:event")
	cap, u, other := f.user("dissolvecap", false), f.user("dissolvemember", false), f.user("dissolveother", false)
	team := f.team(cap, "dissolve:event", 2)
	seat := f.seats(team)[0]
	app := f.requestSeat(u, team, "dissolve:event", seat["id"].(string))
	if code, _ := f.call(u, "DELETE", "/applications/"+app, nil); code != 409 {
		t.Fatal("active deleted", code)
	}
	f.ok(cap, "POST", "/applications/"+app+"/offer", Row{})
	f.ok(u, "POST", "/applications/"+app+"/confirm", Row{})
	r := f.ownRequests(u)[0].(map[string]any)
	if r["archived"] != false || r["can_withdraw"] != false {
		t.Fatal("accepted request state", r)
	}
	f.ok(cap, "POST", "/teams/"+team+"/events/dissolve:event/finalize", Row{})
	if code, _ := f.call(u, "POST", "/teams/"+team+"/cancel", Row{}); code != 403 {
		t.Fatal("noncaptain dissolved team", code)
	}
	f.ok(cap, "POST", "/teams/"+team+"/cancel", Row{})
	for _, who := range []testUser{cap, u} {
		if len(f.ok(who, "GET", "/me/teams", nil)["items"].([]any)) != 0 {
			t.Fatal("cancelled team visible")
		}
	}
	if code, _ := f.call(cap, "GET", "/teams/"+team, nil); code != 404 {
		t.Fatal("cancelled team public", code)
	}
	r = f.ownRequests(u)[0].(map[string]any)
	if r["archived"] != true || r["status"] != "team_cancelled" || r["team_url"] != nil {
		t.Fatal("cancelled application projection", r)
	}
	if code, _ := f.call(other, "DELETE", "/applications/"+app, nil); code != 404 {
		t.Fatal("foreign archive deletion", code)
	}
	f.ok(u, "DELETE", "/applications/"+app, nil)
	if len(f.ownRequests(u)) != 0 {
		t.Fatal("deleted archive reappeared")
	}
	var records int
	_ = f.a.DB.QueryRow(context.Background(), "SELECT count(*) FROM applications WHERE id=$1", app).Scan(&records)
	if records != 1 {
		t.Fatal("audit/history was destroyed")
	}
}
func TestEventEndArchivesAndBlocksLateAcceptance(t *testing.T) {
	f := fixture(t)
	f.event("ended:event")
	cap, u := f.user("endedcap", false), f.user("endeduser", false)
	team := f.team(cap, "ended:event", 2)
	app := f.requestSeat(u, team, "ended:event", f.seats(team)[0]["id"].(string))
	_, e := f.a.DB.Exec(context.Background(), `UPDATE events SET overrides=overrides||jsonb_build_object('end_at',now()-interval '1 minute') WHERE id='ended:event'`)
	if e != nil {
		t.Fatal(e)
	}
	r := f.ownRequests(u)[0].(map[string]any)
	if r["archived"] != true || r["status"] != "event_ended" || r["can_withdraw"] != false {
		t.Fatal(r)
	}
	if code, _ := f.call(cap, "POST", "/applications/"+app+"/offer", Row{}); code != 409 {
		t.Fatal("late offer", code)
	}
	f.ok(u, "DELETE", "/applications/"+app, nil)
}
func TestNoDraftsOrAdditionalEventBindings(t *testing.T) {
	f := fixture(t)
	f.event("single:event")
	f.event("single:other")
	cap := f.user("singlecap", false)
	in := Row{"name": "Полная команда", "description": "Описание", "requirements": "Требования", "captain_role": "Backend", "event_id": "single:event", "deadline": time.Now().Add(time.Hour), "team_allowed": true, "vacancies": []RecruitmentVacancy{}}
	in["publish"] = false
	if code, _ := f.call(cap, "POST", "/teams", in); code != 422 {
		t.Fatal("draft accepted", code)
	}
	delete(in, "publish")
	team := f.ok(cap, "POST", "/teams", in)["id"].(string)
	if code, _ := f.call(cap, "POST", "/teams/"+team+"/events", Row{"event_id": "single:other", "team_allowed": true}); code != 409 {
		t.Fatal("additional event", code)
	}
	var n int
	_ = f.a.DB.QueryRow(context.Background(), "SELECT count(*) FROM teams WHERE status='draft'").Scan(&n)
	if n != 0 {
		t.Fatal("draft stored")
	}
}

func TestMigrationSplitsLegacyRolesAndClosesPrivateDrafts(t *testing.T) {
	f := fixture(t)
	ctx := context.Background()
	f.event("legacy:multi")
	cap, u := f.user("legacycap", false), f.user("legacyapplicant", false)
	team := f.ok(cap, "POST", "/teams", Row{"name": "Команда", "description": "Описание", "requirements": "Требования", "captain_role": "Backend", "event_id": "legacy:multi", "deadline": time.Now().Add(time.Hour), "team_allowed": true, "vacancies": []RecruitmentVacancy{{Role: "Frontend", Tasks: "UI"}, {Role: "Дизайнер", Tasks: "Макеты"}}})["id"].(string)
	if _, e := f.a.DB.Exec(ctx, `ALTER TABLE applications DROP COLUMN requested_vacancy_id,DROP COLUMN vacancy_role,DROP COLUMN vacancy_tasks,DROP COLUMN hidden_by_applicant;
 ALTER TABLE applications ADD CONSTRAINT applications_team_id_event_id_user_id_key UNIQUE(team_id,event_id,user_id);
 ALTER TABLE teams DROP CONSTRAINT teams_status_check; ALTER TABLE teams ADD CONSTRAINT teams_status_check CHECK(status IN ('active','draft','cancelled'));
 DELETE FROM schema_migrations WHERE version='008_application_vacancies.sql'`); e != nil {
		t.Fatal(e)
	}
	if _, e := f.a.DB.Exec(ctx, `INSERT INTO applications(id,team_id,event_id,user_id,roles,message) VALUES('old:request',$1,'legacy:multi',$2,'["Frontend","Дизайнер","Frontend"]','Старая заявка')`, team, u.id); e != nil {
		t.Fatal(e)
	}
	if _, e := f.a.DB.Exec(ctx, `INSERT INTO teams(id,captain_id,name,status) VALUES('old:draft',$1,'Приватный черновик','draft')`, cap.id); e != nil {
		t.Fatal(e)
	}
	if e := f.a.Migrate(ctx); e != nil {
		t.Fatal(e)
	}
	rows := f.ownRequests(u)
	if len(rows) != 2 {
		t.Fatal("legacy roles not split", rows)
	}
	ids := map[any]bool{}
	for _, raw := range rows {
		r := raw.(map[string]any)
		if len(r["roles"].([]any)) != 1 || r["vacancy_id"] == nil || r["archived"] != false || ids[r["vacancy_id"]] {
			t.Fatal("bad migrated request", r)
		}
		ids[r["vacancy_id"]] = true
	}
	var state string
	_ = f.a.DB.QueryRow(ctx, "SELECT status FROM teams WHERE id='old:draft'").Scan(&state)
	if state != "cancelled" {
		t.Fatal("private draft became public", state)
	}
	if code, _ := f.call(cap, "GET", "/teams/old:draft", nil); code != 404 {
		t.Fatal(code)
	}
	// Migrated requests use the same fixed-vacancy acceptance as new requests.
	f.ok(cap, "POST", "/applications/old:request/offer", Row{})
}
