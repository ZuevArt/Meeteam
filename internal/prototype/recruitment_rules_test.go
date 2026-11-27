package prototype

import (
	"context"
	"sync"
	"testing"
	"time"
)

func TestInvitationsRaceAndVacancyReopens(t *testing.T) {
	f := fixture(t)
	ctx := context.Background()
	event := "rules:race"
	f.event(event)
	cap, u, v := f.user("rulescap", false), f.user("rulesone", false), f.user("rulestwo", false)
	team := f.team(cap, event, 2)
	seat := f.seats(team)[0]["id"].(string)
	a, b := f.requestSeat(u, team, event, seat), f.requestSeat(v, team, event, seat)
	f.ok(cap, "POST", "/applications/"+a+"/offer", Row{})
	f.ok(cap, "POST", "/applications/"+b+"/offer", Row{})
	// Invitations keep the vacancy available; conditions cannot change underneath them.
	detail := f.ok(testUser{}, "GET", "/teams/"+team, nil)
	var found bool
	for _, raw := range detail["events"].([]any)[0].(map[string]any)["vacancies"].([]any) {
		s := raw.(map[string]any)
		if s["id"] == seat {
			found = s["status"] == "available" && s["invitation_count"] == float64(2)
		}
	}
	if !found {
		t.Fatal("invitations block the seat", detail)
	}
	var wg sync.WaitGroup
	codes := make(chan int, 2)
	for _, r := range []struct {
		u  testUser
		id string
	}{{u, a}, {v, b}} {
		wg.Add(1)
		go func(user testUser, id string) {
			defer wg.Done()
			c, _ := f.call(user, "POST", "/applications/"+id+"/confirm", Row{})
			codes <- c
		}(r.u, r.id)
	}
	wg.Wait()
	close(codes)
	success, conflict := 0, 0
	for c := range codes {
		if c == 200 {
			success++
		}
		if c == 409 {
			conflict++
		}
	}
	if success != 1 || conflict != 1 {
		t.Fatal("confirmation race", success, conflict)
	}
	var winner string
	var members int
	_ = f.a.DB.QueryRow(ctx, "SELECT filled_by FROM recruitment_vacancies WHERE id=$1", seat).Scan(&winner)
	_ = f.a.DB.QueryRow(ctx, "SELECT count(*) FROM team_members WHERE team_id=$1", team).Scan(&members)
	if members != 2 {
		t.Fatal("overfilled", members)
	}
	accepted, loser, loserApp := u, v, b
	if winner == v.id {
		accepted, loser, loserApp = v, u, a
	}
	var status, reason string
	_ = f.a.DB.QueryRow(ctx, "SELECT status,reason FROM applications WHERE id=$1", loserApp).Scan(&status, &reason)
	if status != "closed" || reason != "Другой кандидат первым подтвердил вступление" {
		t.Fatal("loser not archived", status, reason)
	}
	// A departure releases the same exact vacancy with its requirements intact.
	f.ok(accepted, "POST", "/teams/"+team+"/leave", Row{})
	var free bool
	_ = f.a.DB.QueryRow(ctx, "SELECT filled_by IS NULL FROM recruitment_vacancies WHERE id=$1", seat).Scan(&free)
	if !free {
		t.Fatal("departure did not reopen seat")
	}
	next := f.requestSeat(loser, team, event, seat)
	f.ok(cap, "POST", "/applications/"+next+"/offer", Row{})
	f.ok(loser, "POST", "/applications/"+next+"/confirm", Row{})
	f.ok(cap, "POST", "/teams/"+team+"/members/"+loser.id+"/remove", Row{})
	_ = f.a.DB.QueryRow(ctx, "SELECT filled_by IS NULL FROM recruitment_vacancies WHERE id=$1", seat).Scan(&free)
	if !free {
		t.Fatal("dismissal did not reopen seat")
	}
	f.requestSeat(accepted, team, event, seat)
}

func TestRecruitmentDeadlineBoundsAndLiveTeamCount(t *testing.T) {
	f := fixture(t)
	ctx := context.Background()
	event := "rules:deadline"
	f.event(event)
	cap := f.user("deadlinecap", false)
	end := time.Now().UTC().Add(2 * time.Hour).Truncate(time.Second)
	_, err := f.a.DB.Exec(ctx, `UPDATE events SET data=data||jsonb_build_object('registration_deadline_at',$1::timestamptz) WHERE id=$2`, end, event)
	if err != nil {
		t.Fatal(err)
	}
	in := TeamInput{Publish: true, Name: "Сроки", Description: "Описание", Requirements: "Требования", CaptainRole: "Backend", EventID: event, TeamAllowed: true, Vacancies: []RecruitmentVacancy{}}
	for _, d := range []time.Time{time.Now().Add(-time.Minute), end.Add(time.Second)} {
		in.Deadline = d
		if c, _ := f.call(cap, "POST", "/teams", in); c != 422 {
			t.Fatal("invalid create deadline", c, d)
		}
	}
	in.Deadline = end
	team := f.ok(cap, "POST", "/teams", in)["id"].(string)
	for _, d := range []time.Time{time.Now().Add(-time.Minute), end.Add(time.Second)} {
		if c, _ := f.call(cap, "PATCH", "/teams/"+team+"/events/"+event, Row{"deadline": d, "vacancies": []RecruitmentVacancy{}}); c != 422 {
			t.Fatal("invalid edit deadline", c, d)
		}
	}
	// Administrative overrides, rather than stale imported dates, define the bound.
	override := end.Add(-time.Hour)
	_, _ = f.a.DB.Exec(ctx, `UPDATE events SET overrides=jsonb_build_object('registration_deadline_at',$1::timestamptz) WHERE id=$2`, override, event)
	if c, _ := f.call(cap, "PATCH", "/teams/"+team+"/events/"+event, Row{"deadline": end, "vacancies": []RecruitmentVacancy{}}); c != 422 {
		t.Fatal("override ignored", c)
	}
	f.ok(cap, "PATCH", "/teams/"+team+"/events/"+event, Row{"deadline": override, "vacancies": []RecruitmentVacancy{}})
	count := func(want float64) {
		t.Helper()
		detail := f.ok(testUser{}, "GET", "/events/"+event, nil)
		if detail["team_count"] != want {
			t.Fatal("detail team count", detail)
		}
		page := f.ok(testUser{}, "GET", "/events", nil)
		for _, raw := range page["events"].([]any) {
			e := raw.(map[string]any)
			if e["id"] == event && e["team_count"] != want {
				t.Fatal("catalog team count", e)
			}
		}
		teams := f.ok(testUser{}, "GET", "/events/"+event+"/teams", nil)
		if float64(len(teams["items"].([]any))) != want {
			t.Fatal("team list count", teams)
		}
	}
	count(1)
	f.ok(cap, "POST", "/teams/"+team+"/events/"+event+"/finalize", Row{})
	count(1)
	f.ok(cap, "POST", "/teams/"+team+"/cancel", Row{})
	count(0)
}

func TestManualDescriptionOverridesImportedCardSummary(t *testing.T) {
	f := fixture(t)
	ctx := context.Background()
	f.event("summary:event")
	_, e := f.a.DB.Exec(ctx, `UPDATE events SET data=data||jsonb_build_object('description','Full imported overview','summary','Imported short summary'),overrides=jsonb_build_object('description','Organizer-approved manual description') WHERE id='summary:event'`)
	if e != nil {
		t.Fatal(e)
	}
	detail := f.ok(testUser{}, "GET", "/events/summary:event", nil)
	if detail["summary"] != "Organizer-approved manual description" {
		t.Fatal(detail)
	}
	page := f.ok(testUser{}, "GET", "/events", nil)
	for _, raw := range page["events"].([]any) {
		row := raw.(map[string]any)
		if row["id"] == "summary:event" && row["summary"] != "Organizer-approved manual description" {
			t.Fatal(row)
		}
	}
}
