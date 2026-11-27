package devpost

import (
	"context"
	"fmt"
	"github.com/PuerkitoBio/goquery"
	"meeteam/internal/eventtext"
	"meeteam/internal/model"
)

func (a *Adapter) enrichDescriptions(ctx context.Context, events []model.Event) int {
	if a.apiURL != defaultAPIURL {
		return 0
	}
	return eventtext.Enrich(ctx, a.client, events, "devpost.com", a.waitForSlot)
}
func pageDescription(doc *goquery.Document, fallback string) string {
	return eventtext.Page(doc, "devpost.com", fallback)
}
func descriptionWarning(n int) string {
	return fmt.Sprintf("Devpost: detailed descriptions unavailable for %d events; source summaries retained where available", n)
}
