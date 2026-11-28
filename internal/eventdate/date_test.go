package eventdate

import (
	"testing"
	"time"
)

func TestCalendarFormatsAndRanges(t *testing.T) {
	for _, tc := range []struct{ s, start, end string }{
		{"21 november 2026", "2026-11-21", "2026-11-21"}, {"21 November 2026", "2026-11-21", "2026-11-21"},
		{"November 21st, 2026", "2026-11-21", "2026-11-21"}, {"21 NOV. 2026", "2026-11-21", "2026-11-21"},
		{"21 ноября 2026 года", "2026-11-21", "2026-11-21"}, {"21.11.2026", "2026-11-21", "2026-11-21"}, {"2026-11-21", "2026-11-21", "2026-11-21"},
		{"2026-11-21 – 2026-11-23", "2026-11-21", "2026-11-23"},
		{"21–23 November 2026", "2026-11-21", "2026-11-23"}, {"November 21–23, 2026", "2026-11-21", "2026-11-23"},
		{"21 November – 2 December 2026", "2026-11-21", "2026-12-02"}, {"Nov 21, 2026 - Dec 2, 2026", "2026-11-21", "2026-12-02"},
		{"28 декабря — 3 января 2027", "2026-12-28", "2027-01-03"}, {"28 December 2026 - 3 January 2027", "2026-12-28", "2027-01-03"},
		{"21.11.2026 — 23.11.2026", "2026-11-21", "2026-11-23"}, {"21–23.11.2026", "2026-11-21", "2026-11-23"},
		{"21\u00a0ноября\u202f2026", "2026-11-21", "2026-11-21"}, {"29 February 2028", "2028-02-29", "2028-02-29"},
	} {
		t.Run(tc.s, func(t *testing.T) {
			ms := FindAll(tc.s, 2026, time.FixedZone("MSK", 10800))
			if len(ms) != 1 || ms[0].Start.Format("2006-01-02") != tc.start || ms[0].End.Format("2006-01-02") != tc.end {
				t.Fatal(ms)
			}
		})
	}
}
func TestInvalidDatesAndUnknownYears(t *testing.T) {
	for _, s := range []string{"31 November 2026", "29–21 November 2026", "29 February 2027", "32.11.2026", "21.13.2026", "Prize: 12.50", "Version 2.0", "November roadmap"} {
		if ms := FindAll(s, 2026, time.UTC); len(ms) > 0 {
			t.Fatalf("invented date for %q: %v", s, ms)
		}
	}
	if _, _, ok := Parse("21 november", time.UTC); ok {
		t.Fatal("invented missing year in structured field")
	}
	original := "2026-11-21T12:30:00+05:30"
	got, precision, ok := Parse(original, time.UTC)
	if !ok || precision != "datetime" || got.Format(time.RFC3339) != original {
		t.Fatal(got, precision, ok)
	}
}

func TestRussianAbbreviationsFromActualFeed(t *testing.T) {
	dates := FindAll("Основные даты: 4–6 дек 2026 — отбор, 15 янв – 14 фев 2027 — подготовка, 15–19 фев 2027 — финал", 2026, time.UTC)
	if len(dates) != 3 || dates[0].Start.Format("2006-01-02") != "2026-12-04" || dates[1].End.Format("2006-01-02") != "2027-02-14" || dates[2].End.Format("2006-01-02") != "2027-02-19" {
		t.Fatal(dates)
	}
}
