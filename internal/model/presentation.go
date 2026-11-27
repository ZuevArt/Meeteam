package model

import (
	"regexp"
	"strings"
)

var devpostPrize = regexp.MustCompile(`(?i)\s*Призовой фонд:\s*(.+?)\.?\s*$`)
var devpostPeriod = regexp.MustCompile(`(?i)\s*Приём работ:\s*[^.]+\.?`)

func UnknownOrganizer(s string) bool {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "", "nil", "nill", "null", "n/a", "na", "none", "undefined", "-", "не указан", "неизвестно":
		return true
	}
	return false
}

// NormalizeDetails also handles saved Devpost cards from before prize fields
// existed. Only the adapter's known generated labels are removed from prose.
func NormalizeDetails(e Event) Event {
	if UnknownOrganizer(e.Organizer) {
		e.Organizer = ""
	}
	if e.SourceID == DevpostSourceID {
		if match := devpostPrize.FindStringSubmatch(e.Description); len(match) > 0 {
			if e.PrizePool == "" {
				e.PrizePool = strings.TrimSuffix(strings.TrimSpace(match[1]), ".")
			}
			e.Description = devpostPrize.ReplaceAllString(e.Description, "")
		}
		e.Description = strings.TrimSpace(devpostPeriod.ReplaceAllString(e.Description, ""))
		if e.Organizer == "" && strings.HasPrefix(e.Description, "Хакатон от ") {
			e.Description = ""
		}
	}
	if e.PrizeStatus == "" {
		if e.PrizePool != "" {
			e.PrizeStatus = "known"
		} else {
			e.PrizeStatus = "unknown"
		}
	}
	return e
}
