package model

import (
	"net/url"
	"regexp"
	"strings"
)

var reservedTestTitle = regexp.MustCompile(`(?i)^(sandbox\s+)?test(\s+[0-9]+)?$`)

// IsTestEvent recognizes explicit flags and exact historical laboratory markers.
// Words such as "Lab", "testing" or "contest" in real titles are not markers.
func IsTestEvent(e Event) bool {
	if e.IsTest {
		return true
	}
	id, source := strings.ToLower(e.ID), strings.ToLower(e.SourceID)
	for _, prefix := range []string{"demo:", "qa:", "lab:", "test:"} {
		if strings.HasPrefix(id, prefix) {
			return true
		}
	}
	for _, prefix := range []string{"demo", "qa", "lab", "test"} {
		if source == prefix || strings.HasPrefix(source, prefix+"-") || strings.HasPrefix(source, prefix+":") {
			return true
		}
	}
	if strings.HasPrefix(strings.ToLower(e.SourceEventID), "lab-") || reservedTestTitle.MatchString(strings.TrimSpace(e.Title)) {
		return true
	}
	official, _ := url.Parse(e.OfficialURL)
	if official != nil && strings.EqualFold(official.Hostname(), "lab-demo.devfolio.co") {
		return true
	}
	return official != nil && official.Hostname() == "example.org" && official.Path == "/event" && (source == "control" || e.SourceEventID == "baseline" || e.SourceEventID == "untouched" || e.SourceEventID == "new")
}
