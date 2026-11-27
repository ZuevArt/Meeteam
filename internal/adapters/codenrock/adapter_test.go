package codenrock

import (
	"errors"
	"os"
	"strings"
	"testing"
	"time"
)

func TestRenderedFixtureDates(t *testing.T) {
	b, e := os.ReadFile("testdata/catalog.html")
	if e != nil {
		t.Fatal(e)
	}
	cards, e := parseRenderedMonth(string(b), "https://codenrock.com/contests")
	if e != nil || len(cards) != 1 {
		t.Fatal(cards, e)
	}
	now := time.Date(2029, 1, 1, 0, 0, 0, 0, time.UTC)
	event, reject := normalizeCard(cards[0], now, now, moscowLocation())
	if reject != nil {
		t.Fatal(reject)
	}
	if event.StartAt == nil || event.StartAt.Day() != 10 {
		t.Fatal(event)
	}
	cards[0].EventDates = ""
	if _, reject = normalizeCard(cards[0], now, now, moscowLocation()); reject == nil {
		t.Fatal("registration date used as start")
	}
}

func TestNetworkErrorExplainsSavedCatalog(t *testing.T) {
	err := browserError(errors.New("page load error net::ERR_CONNECTION_CLOSED"))
	if !strings.Contains(err.Error(), "Сохранённые карточки не удалены") {
		t.Fatal(err)
	}
}
