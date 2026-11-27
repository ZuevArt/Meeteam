package devpost

import (
	"github.com/PuerkitoBio/goquery"
	"strings"
	"testing"
)

func TestPublicSummaryReplacesGeneratedMetadata(t *testing.T) {
	doc, _ := goquery.NewDocumentFromReader(strings.NewReader(`<html><head><meta property="og:description" content="Build accessible tools for local communities using open data."></head></html>`))
	if got := pageDescription(doc, "Хакатон от Team."); got != "Build accessible tools for local communities using open data." {
		t.Fatal(got)
	}
	doc, _ = goquery.NewDocumentFromReader(strings.NewReader(`<html></html>`))
	if got := pageDescription(doc, "Original summary"); got != "Original summary" {
		t.Fatal(got)
	}
}
