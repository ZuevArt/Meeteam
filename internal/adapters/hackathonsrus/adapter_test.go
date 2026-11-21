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
