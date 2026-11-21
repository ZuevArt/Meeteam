package kaggle

import (
	"encoding/json"
	"os"
	"testing"
	"time"
)

func TestEventFixtureAndMissingDate(t *testing.T) {
	b, e := os.ReadFile("testdata/event.json")
	if e != nil {
		t.Fatal(e)
	}
	var raw rawCompetition
	if e = json.Unmarshal(b, &raw); e != nil {
		t.Fatal(e)
	}
	now := time.Date(2029, 1, 1, 0, 0, 0, 0, time.UTC)
	event, reject := normalizeCompetition(raw, now)
	if reject != nil {
		t.Fatal(reject)
	}
	if event.StartAt == nil || event.StartAt.Year() != 2030 || event.StartAt.Day() != 10 || event.OfficialURL == "" {
		t.Fatal(event)
	}
	raw.StartAt = nil
	if _, reject = normalizeCompetition(raw, now); reject == nil {
		t.Fatal("missing date accepted")
	}
}
