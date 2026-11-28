package hackathonsrus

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

func TestNamedAndNumericDatesKeepRegistrationSeparate(t *testing.T) {
	loc := time.FixedZone("MSK", 10800)
	for _, text := range []string{"Регистрация до 15 november 2026. Даты проведения: 21–23 november 2026.", "Регистрация до 15.11.2026. Даты проведения: 21–23.11.2026.", "Registration closes November 15, 2026. Event dates: November 21–23, 2026."} {
		start, end, _ := parseEventDates(text, 2026, loc)
		deadline := parseRegistrationDeadline(text, 2026, loc)
		if start == nil || end == nil || deadline == nil || start.Day() != 21 || end.Day() != 23 || deadline.Day() != 15 {
			t.Fatal(text, start, end, deadline)
		}
	}
	if start, _, _ := parseEventDates("Регистрация до 21 ноября 2026", 2026, loc); start != nil {
		t.Fatal("registration became event start", start)
	}
}

func TestOnlyOneEventRangeSuppliesEndDate(t *testing.T) {
	start, end, _ := parseEventDates("Креатон проводится 21–23 November 2026", 2026, time.UTC)
	if start == nil || end == nil || end.Day() != 23 {
		t.Fatal(start, end)
	}
	_, end, _ = parseEventDates("4–6 дек 2026 отбор. 15–19 фев 2027 финал.", 2026, time.UTC)
	if end != nil {
		t.Fatal("stage end became the whole event's end", end)
	}
}
