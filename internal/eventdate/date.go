// Package eventdate parses explicit calendar dates without using publication
// dates, numeric amounts or missing years as invented event metadata.
package eventdate

import (
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

type Match struct {
	Start, End   time.Time
	From, To     int
	ExplicitYear bool
}

const monthWord = `(?:январ[ья]|феврал[ья]|март[а]?|апрел[ья]|ма[йя]|июн[ья]|июл[ья]|август[а]?|сентябр[ья]|октябр[ья]|ноябр[ья]|декабр[ья]|january|jan|february|feb|march|mar|april|apr|may|june|jun|july|jul|august|aug|september|sept|sep|october|oct|november|nov|december|dec|янв|февр|фев|мар|апр|июн|июл|авг|сент|сен|окт|нояб|ноя|дек)`
const ws = `[\s\x{00a0}\x{202f}]`
const day = `([0-3]?\d)(?:st|nd|rd|th)?`
const year = `(?:` + ws + `*,?` + ws + `*(\d{4}))?`
const dmy = day + ws + `+(` + monthWord + `)\.?` + year
const mdy = `(` + monthWord + `)\.?` + ws + `+` + day + year
const between = ws + `*(?:-|–|—|по|to|through)` + ws + `*`

var fullRange = regexp.MustCompile(`(?i)` + dmy + between + dmy)
var usRange = regexp.MustCompile(`(?i)` + mdy + between + mdy)
var shortRange = regexp.MustCompile(`(?i)` + day + between + day + ws + `+(` + monthWord + `)\.?` + year)
var usShortRange = regexp.MustCompile(`(?i)(` + monthWord + `)\.?` + ws + `+` + day + between + day + year)
var numericRange = regexp.MustCompile(`(\d{1,2})[./](\d{1,2})[./](\d{4})` + between + `(\d{1,2})[./](\d{1,2})[./](\d{4})`)
var numericShortRange = regexp.MustCompile(`(\d{1,2})` + between + `(\d{1,2})[./](\d{1,2})[./](\d{4})`)
var singleDMY = regexp.MustCompile(`(?i)` + dmy)
var singleMDY = regexp.MustCompile(`(?i)` + mdy)
var numeric = regexp.MustCompile(`(\d{1,2})[./](\d{1,2})[./](\d{4})`)
var isoRange = regexp.MustCompile(`(\d{4})-(\d{2})-(\d{2})` + between + `(\d{4})-(\d{2})-(\d{2})`)
var iso = regexp.MustCompile(`(\d{4})-(\d{2})-(\d{2})`)

func atoi(s string) int { n, _ := strconv.Atoi(s); return n }
func month(s string) time.Month {
	s = strings.ToLower(strings.TrimSuffix(s, "."))
	for i, aliases := range []string{"январь января january jan янв", "февраль февраля february feb февр фев", "март марта march mar мар", "апрель апреля april apr апр", "май мая may", "июнь июня june jun июн", "июль июля july jul июл", "август августа august aug авг", "сентябрь сентября september sept sep сент сен", "октябрь октября october oct окт", "ноябрь ноября november nov нояб ноя", "декабрь декабря december dec дек"} {
		for _, alias := range strings.Fields(aliases) {
			if s == alias {
				return time.Month(i + 1)
			}
		}
	}
	return 0
}
func valid(y int, m time.Month, d int, loc *time.Location) (time.Time, bool) {
	if y < 1900 || y > 2200 || m < 1 || m > 12 || d < 1 || d > 31 {
		return time.Time{}, false
	}
	t := time.Date(y, m, d, 0, 0, 0, 0, loc)
	return t, t.Year() == y && t.Month() == m && t.Day() == d
}
func years(start, end string, sm, em time.Month, ref int) (int, int) {
	sy, ey := atoi(start), atoi(end)
	if sy == 0 && ey == 0 {
		sy, ey = ref, ref
		if em < sm {
			ey++
		}
	} else if sy == 0 {
		sy = ey
		if sm > em {
			sy--
		}
	} else if ey == 0 {
		ey = sy
		if em < sm {
			ey++
		}
	}
	return sy, ey
}

// FindAll returns nonoverlapping dates and ranges in source order. Range patterns
// take precedence so "21–23 November" cannot silently become a one-day event.
func FindAll(text string, referenceYear int, loc *time.Location) []Match {
	if loc == nil {
		loc = time.UTC
	}
	out := []Match{}
	covered := [][2]int{}
	add := func(re *regexp.Regexp, decode func([]string) (int, time.Month, int, int, time.Month, int, bool)) {
		for _, idx := range re.FindAllStringSubmatchIndex(text, -1) {
			from, to := idx[0], idx[1]
			if from > 0 && text[from-1] >= '0' && text[from-1] <= '9' || to < len(text) && text[to] >= '0' && text[to] <= '9' {
				continue
			}
			// Do not parse a named-month substring of a longer word.
			if to < len(text) && ((text[to] >= 'a' && text[to] <= 'z') || (text[to] >= 'A' && text[to] <= 'Z')) {
				continue
			}
			overlaps := false
			for _, m := range covered {
				if from < m[1] && to > m[0] {
					overlaps = true
					break
				}
			}
			if overlaps {
				continue
			}
			covered = append(covered, [2]int{from, to})
			vals := []string{}
			for n := 2; n < len(idx); n += 2 {
				if idx[n] < 0 {
					vals = append(vals, "")
				} else {
					vals = append(vals, text[idx[n]:idx[n+1]])
				}
			}
			sy, sm, sd, ey, em, ed, explicit := decode(vals)
			start, ok := valid(sy, sm, sd, loc)
			end, endOK := valid(ey, em, ed, loc)
			if ok && endOK && !end.Before(start) {
				out = append(out, Match{start, end, from, to, explicit})
			}
		}
	}
	add(fullRange, func(v []string) (int, time.Month, int, int, time.Month, int, bool) {
		sm, em := month(v[1]), month(v[4])
		sy, ey := years(v[2], v[5], sm, em, referenceYear)
		return sy, sm, atoi(v[0]), ey, em, atoi(v[3]), v[2] != "" || v[5] != ""
	})
	add(usRange, func(v []string) (int, time.Month, int, int, time.Month, int, bool) {
		sm, em := month(v[0]), month(v[3])
		sy, ey := years(v[2], v[5], sm, em, referenceYear)
		return sy, sm, atoi(v[1]), ey, em, atoi(v[4]), v[2] != "" || v[5] != ""
	})
	add(shortRange, func(v []string) (int, time.Month, int, int, time.Month, int, bool) {
		m := month(v[2])
		sy, ey := years(v[3], v[3], m, m, referenceYear)
		return sy, m, atoi(v[0]), ey, m, atoi(v[1]), v[3] != ""
	})
	add(usShortRange, func(v []string) (int, time.Month, int, int, time.Month, int, bool) {
		m := month(v[0])
		sy, ey := years(v[3], v[3], m, m, referenceYear)
		return sy, m, atoi(v[1]), ey, m, atoi(v[2]), v[3] != ""
	})
	add(numericRange, func(v []string) (int, time.Month, int, int, time.Month, int, bool) {
		return atoi(v[2]), time.Month(atoi(v[1])), atoi(v[0]), atoi(v[5]), time.Month(atoi(v[4])), atoi(v[3]), true
	})
	add(numericShortRange, func(v []string) (int, time.Month, int, int, time.Month, int, bool) {
		return atoi(v[3]), time.Month(atoi(v[2])), atoi(v[0]), atoi(v[3]), time.Month(atoi(v[2])), atoi(v[1]), true
	})
	add(isoRange, func(v []string) (int, time.Month, int, int, time.Month, int, bool) {
		return atoi(v[0]), time.Month(atoi(v[1])), atoi(v[2]), atoi(v[3]), time.Month(atoi(v[4])), atoi(v[5]), true
	})
	add(iso, func(v []string) (int, time.Month, int, int, time.Month, int, bool) {
		return atoi(v[0]), time.Month(atoi(v[1])), atoi(v[2]), atoi(v[0]), time.Month(atoi(v[1])), atoi(v[2]), true
	})
	add(singleDMY, func(v []string) (int, time.Month, int, int, time.Month, int, bool) {
		y, _ := years(v[2], v[2], month(v[1]), month(v[1]), referenceYear)
		return y, month(v[1]), atoi(v[0]), y, month(v[1]), atoi(v[0]), v[2] != ""
	})
	add(singleMDY, func(v []string) (int, time.Month, int, int, time.Month, int, bool) {
		y, _ := years(v[2], v[2], month(v[0]), month(v[0]), referenceYear)
		return y, month(v[0]), atoi(v[1]), y, month(v[0]), atoi(v[1]), v[2] != ""
	})
	add(numeric, func(v []string) (int, time.Month, int, int, time.Month, int, bool) {
		return atoi(v[2]), time.Month(atoi(v[1])), atoi(v[0]), atoi(v[2]), time.Month(atoi(v[1])), atoi(v[0]), true
	})
	sort.Slice(out, func(i, j int) bool { return out[i].From < out[j].From })
	return out
}

// Parse accepts an explicit whole date field, preserving RFC3339 time zones.
func Parse(value string, loc *time.Location) (time.Time, string, bool) {
	value = strings.TrimSpace(value)
	if t, err := time.Parse(time.RFC3339Nano, value); err == nil {
		return t, "datetime", true
	}
	matches := FindAll(value, 2000, loc)
	if len(matches) == 1 && matches[0].ExplicitYear && strings.TrimSpace(value[:matches[0].From]) == "" && strings.Trim(strings.TrimSpace(value[matches[0].To:]), ".,года ") == "" && matches[0].Start.Equal(matches[0].End) {
		return matches[0].Start, "date", true
	}
	return time.Time{}, "", false
}
