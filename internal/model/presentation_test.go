package model

import "testing"

func TestPresentationPreservesKnownZeroAndUnknownPrize(t *testing.T) {
	for _, tc := range []struct{ description, pool, status string }{
		{"Хакатон от nill. Приём работ: Nov 01 - 30, 2026. Призовой фонд: $0.", "$0", "known"},
		{"Хакатон от n/a. Приём работ: Nov 01 - 30, 2026.", "", "unknown"},
		{"Призовой фонд: $1,250.50.", "$1,250.50", "known"},
	} {
		e := NormalizeDetails(Event{SourceID: DevpostSourceID, Organizer: "nill", Description: tc.description})
		if e.Organizer != "" || e.PrizePool != tc.pool || e.PrizeStatus != tc.status || e.Description != "" {
			t.Fatalf("presentation: %+v", e)
		}
	}
	e := NormalizeDetails(Event{PrizeStatus: "none"})
	if e.PrizeStatus != "none" {
		t.Fatal("explicit absence became unknown")
	}
}
