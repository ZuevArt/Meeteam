package model

import "testing"

func TestLaboratoryClassificationUsesExactMarkers(t *testing.T) {
	cases := []struct {
		event Event
		want  bool
	}{
		{Event{ID: "demo:one"}, true},
		{Event{ID: "real:one", IsTest: true}, true},
		{Event{ID: "devfolio:lab-1", SourceEventID: "lab-1"}, true},
		{Event{SourceID: "demo-source"}, true},
		{Event{SourceID: "devfolio", SourceEventID: "baseline", OfficialURL: "https://example.org/event"}, true},
		{Event{OfficialURL: "https://lab-demo.devfolio.co/"}, true},
		{Event{Title: "test"}, true}, {Event{Title: "Sandbox test 2"}, true},
		{Event{Title: "IdeaLab Hacks", SourceID: "devpost"}, false},
		{Event{Title: "Test Driven Development Hackathon", SourceID: "devpost"}, false},
		{Event{Title: "Cloudflight Coding Contest", SourceID: "hackathon-radar"}, false},
		{Event{OfficialURL: "https://localhost-nyc.com/", Title: "Worn: Smart Glasses Hackathon"}, false},
	}
	for _, tc := range cases {
		if got := IsTestEvent(tc.event); got != tc.want {
			t.Errorf("%+v: got %v want %v", tc.event, got, tc.want)
		}
	}
}
