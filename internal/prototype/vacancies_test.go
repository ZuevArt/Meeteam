package prototype

import (
	"context"
	"testing"
	"time"
)

func TestMinimalProfileAndSkillDictionary(t *testing.T) {
	p := Profile{Name: "Участник", Skills: []string{"React", "Go"}}
	if !p.valid() {
		t.Fatal("biography, contact and desired role must be optional")
	}
	p.Skills = []string{"Go", "Go"}
	if p.valid() {
		t.Fatal("duplicate skill accepted")
	}
	p.Skills = []string{"Invented skill"}
	if p.valid() {
		t.Fatal("unknown skill accepted")
	}
	p.Skills = nil
	if p.valid() {
		t.Fatal("skills must be required")
	}
}
func TestIndividualVacanciesReservationsAndFreeze(t *testing.T) {
	f := fixture(t)
	f.event("seats:first")
	f.event("seats:second")
	cap, u, v := f.user("seatcap", false), f.user("seatone", false), f.user("seattwo", false)
	input := TeamInput{Name: "Вакансии", Description: "Описание", Requirements: "Требования", CaptainRole: "Backend", EventID: "seats:first", Deadline: time.Now().Add(time.Hour), Vacancies: []RecruitmentVacancy{{Role: "Backend", Tasks: "API", Skills: []string{"Go"}}, {Role: "Backend", Tasks: "Данные", Skills: []string{"SQL"}}}, Publish: true, TeamAllowed: true}
	if code, _ := f.call(testUser{}, "POST", "/teams", input); code != 401 {
		t.Fatal("guest created team", code)
	}
	team := f.ok(cap, "POST", "/teams", input)["id"].(string)
	f.legacyBind(team, "seats:second", input.Deadline, nil, input.Vacancies)
	detail := f.ok(cap, "GET", "/teams/"+team, nil)
	var seats []any
	for _, raw := range detail["events"].([]any) {
		ev := raw.(map[string]any)
		if ev["event_id"] == "seats:first" {
			seats = ev["vacancies"].([]any)
		}
	}
	openSeats := []any{}
	for _, raw := range seats {
		if raw.(map[string]any)["status"] != "filled" {
			openSeats = append(openSeats, raw)
		}
	}
	seats = openSeats
	if len(seats) != 2 {
		t.Fatal("captain counted as vacancy", detail)
	}
	seat := seats[0].(map[string]any)
	a := f.apply(u, team, "seats:first")
	b := f.apply(v, team, "seats:first")
	mine := f.ok(cap, "GET", "/me/teams", nil)["items"].([]any)[0].(map[string]any)
	if mine["pending_count"] != float64(2) {
		t.Fatal("wrong captain count", mine)
	}
	other := f.ok(u, "GET", "/me/teams", nil)["items"].([]any)
	if len(other) != 0 {
		t.Fatal("candidate is not yet a member")
	}
	f.ok(cap, "POST", "/applications/"+a+"/offer", Row{"role": "Backend", "vacancy_id": seat["id"]})
	f.ok(cap, "POST", "/applications/"+b+"/offer", Row{"role": "Backend", "vacancy_id": seat["id"]})
	if code, _ := f.call(cap, "PATCH", "/teams/"+team+"/events/seats:first", Row{"deadline": input.Deadline, "vacancies": []RecruitmentVacancy{}}); code != 409 {
		t.Fatal("reserved vacancy deleted", code)
	}
	if code, _ := f.call(cap, "PATCH", "/teams/"+team+"/events/seats:first", Row{"deadline": input.Deadline, "vacancies": []RecruitmentVacancy{{ID: seat["id"].(string), Role: "Backend", Tasks: "Changed"}}}); code != 409 {
		t.Fatal("reserved tasks edited", code)
	}
	f.ok(u, "POST", "/applications/"+a+"/confirm", Row{})
	if code, _ := f.call(cap, "POST", "/teams/"+team+"/members/"+u.id+"/role", Row{"role": "Frontend"}); code != 403 {
		t.Fatal("captain unilaterally changed another role", code)
	}
	f.ok(cap, "POST", "/teams/"+team+"/events/seats:first/finalize", Row{})
	for _, path := range []string{"/members/" + u.id + "/remove", "/transfer", "/events"} {
		if code, _ := f.call(cap, "POST", "/teams/"+team+path, Row{}); code != 409 {
			t.Fatal("frozen mutation", path, code)
		}
	}
	if code, _ := f.call(cap, "PATCH", "/teams/"+team+"/events/seats:second", Row{"deadline": input.Deadline, "vacancies": input.Vacancies}); code != 409 {
		t.Fatal("other event allowed frozen mutation", code)
	}
	f.ok(cap, "PATCH", "/teams/"+team, Row{"description": "Новое описание"})
	if code, _ := f.call(cap, "PATCH", "/teams/"+team, Row{"description": "Другое", "name": "Изменено"}); code != 409 {
		t.Fatal("name changed after freeze", code)
	}
	var members, allocations int
	_ = f.a.DB.QueryRow(context.Background(), "SELECT count(*) FROM team_members WHERE team_id=$1", team).Scan(&members)
	_ = f.a.DB.QueryRow(context.Background(), "SELECT count(*) FROM recruitment_vacancies WHERE team_id=$1 AND filled_by=$2", team, u.id).Scan(&allocations)
	if members != 2 || allocations != 2 {
		t.Fatal("shared roster allocation lost", members, allocations)
	}
}
func TestPublicEventProvenanceIsPrivate(t *testing.T) {
	f := fixture(t)
	f.event("privacy:event")
	for _, path := range []string{"/events/privacy:event", "/events"} {
		row := f.ok(testUser{}, "GET", path, nil)
		if path == "/events" {
			row = row["events"].([]any)[0].(map[string]any)
		}
		for _, key := range []string{"source_id", "source_name", "source_url", "source_event_id", "parsing_notes", "raw_fingerprint"} {
			if _, ok := row[key]; ok {
				t.Fatal("provenance exposed", key)
			}
		}
		if row["official_url"] == "" {
			t.Fatal("official link removed")
		}
	}
}

func TestQuotaMigrationPreservesMembersAndOffers(t *testing.T) {
	f := fixture(t)
	f.event("migration:event")
	cap, member, candidate := f.user("migratecap", false), f.user("migratemember", false), f.user("migratecandidate", false)
	team := f.team(cap, "migration:event", 3)
	accepted := f.apply(member, team, "migration:event")
	f.ok(cap, "POST", "/applications/"+accepted+"/offer", Row{"role": "Backend"})
	f.ok(member, "POST", "/applications/"+accepted+"/confirm", Row{})
	offered := f.apply(candidate, team, "migration:event")
	f.ok(cap, "POST", "/applications/"+offered+"/offer", Row{"role": "Backend"})
	// Return this isolated schema to the exact pre-vacancy database shape.
	ctx := context.Background()
	if _, e := f.a.DB.Exec(ctx, "DROP TABLE application_vacancies; DROP TABLE recruitment_vacancies; ALTER TABLE applications DROP COLUMN requested_vacancy_id, DROP COLUMN vacancy_role, DROP COLUMN vacancy_tasks, DROP COLUMN hidden_by_applicant; DELETE FROM schema_migrations WHERE version IN ('005_vacancies.sql','008_application_vacancies.sql')"); e != nil {
		t.Fatal(e)
	}
	if e := f.a.Migrate(ctx); e != nil {
		t.Fatal(e)
	}
	var occupied, reserved, available int
	if e := f.a.DB.QueryRow(ctx, "SELECT count(*) FILTER(WHERE filled_by IS NOT NULL),count(*) FILTER(WHERE filled_by IS NULL) FROM recruitment_vacancies WHERE team_id=$1", team).Scan(&occupied, &available); e != nil {
		t.Fatal(e)
	}
	if e := f.a.DB.QueryRow(ctx, "SELECT count(*) FROM application_vacancies WHERE application_id=$1", offered).Scan(&reserved); e != nil {
		t.Fatal(e)
	}
	if occupied != 2 || available != 1 || reserved != 1 {
		t.Fatal("migration lost occupied/reserved capacity", occupied, available, reserved)
	}
	f.ok(candidate, "POST", "/applications/"+offered+"/confirm", Row{})
}
