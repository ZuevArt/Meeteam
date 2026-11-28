package hackathonspro

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"
)

func TestFeedFixturePreservesEventAndRegistrationDates(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		file := "testdata/feed.json"
		if r.URL.Path == "/post" {
			file = "testdata/post.json"
		}
		b, e := os.ReadFile(file)
		if e != nil {
			t.Error(e)
			w.WriteHeader(500)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(b)
	}))
	defer server.Close()
	a := New(Config{Client: server.Client(), FeedURL: server.URL + "/feed", PostURL: server.URL + "/post", MinDelay: time.Nanosecond, Now: func() time.Time { return time.Date(2029, 1, 1, 0, 0, 0, 0, time.UTC) }})
	result, e := a.Fetch(context.Background())
	if e != nil {
		t.Fatal(e)
	}
	if len(result.Events) != 1 {
		t.Fatal(result)
	}
	event := result.Events[0]
	if event.StartAt == nil || event.StartAt.Day() != 10 || event.StartAt.Year() != 2030 {
		t.Fatal("start was confused with registration", event)
	}
	if event.RegistrationDeadlineAt == nil || event.RegistrationDeadlineAt.Day() != 5 {
		t.Fatal("registration lost", event)
	}
}

func TestLiveTildaHostFixtureAndExactHostValidation(t *testing.T) {
	for _, url := range []string{"https://hackathonspro.tilda.ws/tpost/hin6ioa491-event", "https://hackathons.pro/tpost/event"} {
		if !validSourceURL(url) {
			t.Fatal("known publisher host rejected", url)
		}
	}
	for _, url := range []string{"https://other.tilda.ws/tpost/event", "https://hackathonspro.tilda.ws.evil.test/tpost/event", "https://hackathons.pro.evil.test/tpost/event"} {
		if validSourceURL(url) {
			t.Fatal("unrelated publisher trusted", url)
		}
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		file := "testdata/tilda-host-feed.json"
		if r.URL.Path == "/post" {
			file = "testdata/tilda-host-post.json"
		}
		b, e := os.ReadFile(file)
		if e != nil {
			t.Fatal(e)
		}
		_, _ = w.Write(b)
	}))
	defer server.Close()
	a := New(Config{Client: server.Client(), FeedURL: server.URL + "/feed", PostURL: server.URL + "/post", MinDelay: time.Nanosecond, Now: func() time.Time { return time.Date(2026, 10, 20, 0, 0, 0, 0, time.UTC) }})
	result, e := a.Fetch(context.Background())
	if e != nil || len(result.Events) != 1 {
		t.Fatal("public Tilda response rejected", e, result.Rejected)
	}
	if result.Events[0].StartAt.Day() != 7 || result.Events[0].StartAt.Month() != time.November {
		t.Fatal("event date changed", result.Events[0])
	}
}

func TestNamedAndNumericEventRanges(t *testing.T) {
	for _, text := range []string{"Дата: 21–23 november 2026. Формат: онлайн.", "Дата: 21.11.2026 — 23.11.2026. Формат: онлайн.", "Event dates: November 21–23, 2026."} {
		start, end, precision, _ := parseEventRange(eventDateText(text, "Описание команды"), 2026, time.UTC)
		if start == nil || end == nil || start.Day() != 21 || end.Day() != 23 || precision != "date" {
			t.Fatal(text, start, end, precision)
		}
	}
	if got := parseRegistrationDeadline("Registration closes 15 November 2026", 2026, time.UTC); got == nil || got.Day() != 15 {
		t.Fatal(got)
	}
}
