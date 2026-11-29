package hackathonradar

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"
)

func TestEventFixtureAndMissingDate(t *testing.T) {
	b, e := os.ReadFile("testdata/event.json")
	if e != nil {
		t.Fatal(e)
	}
	var raw rawEvent
	if e = json.Unmarshal(b, &raw); e != nil {
		t.Fatal(e)
	}
	now := time.Date(2029, 1, 1, 0, 0, 0, 0, time.UTC)
	event, reject := normalizeEvent(raw, now, now)
	if reject != nil {
		t.Fatal(reject)
	}
	if event.StartAt == nil || event.StartAt.Year() != 2030 || event.StartAt.Day() != 10 || event.OfficialURL == "" {
		t.Fatal(event)
	}
	raw.StartAt = ""
	if _, reject = normalizeEvent(raw, now, now); reject == nil {
		t.Fatal("missing date accepted")
	}
}

func TestDefaultUsesServerRenderedHTTPContract(t *testing.T) {
	raw, e := os.ReadFile("testdata/event.json")
	if e != nil {
		t.Fatal(e)
	}
	chunk := `0:{"data":[` + string(raw) + `],"pagination":{"page":1,"limit":20,"total":1,"totalPages":1}}`
	encoded, _ := json.Marshal(chunk)
	body := `<html><script>self.__next_f.push([1,` + string(encoded) + `])</script></html>`
	calls := 0
	client := &http.Client{Transport: fixtureTransport(func(r *http.Request) (*http.Response, error) {
		calls++
		if strings.Contains(r.URL.Path, "/database/hackathon/") {
			return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(`<div class="prose"><p>Build a service for accessible public spaces using open data.</p></div>`)), Request: r}, nil
		}
		if r.URL.Query().Get("page") != "1" {
			t.Error("missing pagination")
		}
		return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(body)), Request: r}, nil
	})}
	a := New(Config{Client: client, Now: func() time.Time { return time.Date(2029, 1, 1, 0, 0, 0, 0, time.UTC) }})
	result, e := a.Fetch(context.Background())
	if e != nil {
		t.Fatal(e)
	}
	if calls != 2 || len(result.Events) != 1 || !result.Complete || result.Events[0].Description != "Build a service for accessible public spaces using open data." {
		t.Fatal("HTTP contract not fully traversed", calls, result)
	}
	if New(Config{}).useBrowser {
		t.Fatal("default must not depend on Chrome")
	}
}

type fixtureTransport func(*http.Request) (*http.Response, error)

func (f fixtureTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
