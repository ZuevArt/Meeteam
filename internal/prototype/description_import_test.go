package prototype

import (
	"context"
	"encoding/json"
	"io"
	"meeteam/internal/eventtext"
	"meeteam/internal/model"
	"net/http"
	"strings"
	"testing"
)

func TestTemporaryDescriptionFailureRetainsSavedOverview(t *testing.T) {
	f := fixture(t)
	ctx := context.Background()
	event := eventFixture("description:stable", "Useful event")
	event.Description = "<p>Соберите доступный сервис для горожан.</p>"
	event.Summary = "Краткий обзор задачи."
	tx, e := f.a.DB.Begin(ctx)
	if e != nil {
		t.Fatal(e)
	}
	q := &request{Context: ctx, tx: tx}
	if e = publish(q, event, event.ID); e != nil {
		t.Fatal(e)
	}
	if e = tx.Commit(ctx); e != nil {
		t.Fatal(e)
	}
	event.Description = ""
	event.Summary = ""
	event.ParsingNotes = []string{eventtext.DetailUnavailableNote}
	tx, e = f.a.DB.Begin(ctx)
	if e != nil {
		t.Fatal(e)
	}
	q = &request{Context: ctx, tx: tx}
	if e = publish(q, event, event.ID); e != nil {
		t.Fatal(e)
	}
	if e = tx.Commit(ctx); e != nil {
		t.Fatal(e)
	}
	row := f.ok(testUser{}, "GET", "/events/"+event.ID, nil)
	if row["description"] != "Соберите доступный сервис для горожан." || row["summary"] != "Краткий обзор задачи." {
		t.Fatal(row)
	}
}

type descriptionTransport func(*http.Request) (*http.Response, error)

func (f descriptionTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func TestRepairMissingDescriptionKeepsManualTextAndEventDates(t *testing.T) {
	f := fixture(t)
	ctx := context.Background()
	event := eventFixture("hackathon-radar:repair", "Stored event")
	event.SourceID = "hackathon-radar"
	event.SourceURL = "https://www.hackathonradar.com/database/hackathon/stored-event"
	event.Description = ""
	_, e := f.a.DB.Exec(ctx, `INSERT INTO events(id,data,overrides) VALUES($1,$2,'{"description":"Manual overview"}')`, event.ID, jsonBytes(event))
	if e != nil {
		t.Fatal(e)
	}
	client := &http.Client{Transport: descriptionTransport(func(r *http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`<div class="prose"><p>Build a useful accessible application with public data.</p></div>`)), Header: make(http.Header)}, nil
	})}
	updated, missing, e := f.a.RepairDescriptions(ctx, "hackathon-radar", client)
	if e != nil || updated != 1 || missing != 0 {
		t.Fatal(updated, missing, e)
	}
	var raw []byte
	_ = f.a.DB.QueryRow(ctx, "SELECT data FROM events WHERE id=$1", event.ID).Scan(&raw)
	var stored model.Event
	_ = json.Unmarshal(raw, &stored)
	if stored.Description != "Build a useful accessible application with public data." || !stored.StartAt.Equal(*event.StartAt) {
		t.Fatal(stored)
	}
	public := f.ok(testUser{}, "GET", "/events/"+event.ID, nil)
	if public["description"] != "Manual overview" {
		t.Fatal(public)
	}
}

func TestNormalizeSavedMarkdownPreservesOtherFields(t *testing.T) {
	f := fixture(t)
	ctx := context.Background()
	event := eventFixture("devfolio:normalize", "Innerve 11")
	event.SourceID = model.DevfolioSourceID
	event.Description = "**Innerve 11** builds tools.\n\nLink: [https://tinyurl.com/sample](https://tinyurl.com/sample)"
	event.Summary = "**Build** tools."
	if _, e := f.a.DB.Exec(ctx, `INSERT INTO events(id,data,overrides) VALUES($1,$2,'{"description":"**Manual** input"}')`, event.ID, jsonBytes(event)); e != nil {
		t.Fatal(e)
	}
	updated, e := f.a.NormalizeDescriptions(ctx)
	if e != nil || updated != 1 {
		t.Fatal(updated, e)
	}
	var raw, overrides []byte
	_ = f.a.DB.QueryRow(ctx, "SELECT data,overrides FROM events WHERE id=$1", event.ID).Scan(&raw, &overrides)
	var stored model.Event
	_ = json.Unmarshal(raw, &stored)
	if stored.Description != "Innerve 11 builds tools." || stored.OfficialURL != event.OfficialURL || !stored.StartAt.Equal(*event.StartAt) || !strings.Contains(string(overrides), "**Manual**") {
		t.Fatal(stored, string(overrides))
	}
	updated, e = f.a.NormalizeDescriptions(ctx)
	if e != nil || updated != 0 {
		t.Fatal("not idempotent", updated, e)
	}
}
