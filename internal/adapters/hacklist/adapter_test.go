package hacklist

import (
	"os"
	"testing"
	"time"
)

func TestSchemaFixtureDoesNotInventDeadline(t *testing.T) {
	b, e := os.ReadFile("testdata/detail.html")
	if e != nil {
		t.Fatal(e)
	}
	raw, e := parseDetailHTML(b, catalogCard{SourceEventID: "fixture", Title: "Fixture Hackathon", SourceURL: "https://hacklist.ru/events/fixture/"})
	if e != nil {
		t.Fatal(e)
	}
	now := time.Date(2029, 1, 1, 0, 0, 0, 0, time.UTC)
	event, reject := normalizeEvent(raw, now, now)
	if reject != nil {
		t.Fatal(reject)
	}
	if event.StartAt == nil || event.StartAt.Day() != 10 || event.RegistrationDeadlineAt != nil {
		t.Fatal("invented date semantics", event)
	}
}
