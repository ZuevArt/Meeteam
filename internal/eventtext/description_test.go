package eventtext

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
	"meeteam/internal/model"
)

func TestOrganizerOverviewAndHonestFallback(t *testing.T) {
	for _, tc := range []struct{ platform, html, want string }{
		{"devpost.com", `<meta property="og:description" content="Join the world's largest hackathon platform"><article id="challenge-description"><h2>Build for access</h2><p>Create accessible tools for local communities using open data.</p><script>tracking()</script></article>`, "Build for access\n\nCreate accessible tools for local communities using open data."},
		{"devfolio.co", `<script id="__NEXT_DATA__">{"props":{"pageProps":{"hackathon":{"desc":"# Open data\n\nBuild useful accessible tools for local communities with [open data](https://example.test)."}}}}</script>`, "Open data\n\nBuild useful accessible tools for local communities with open data."},
		{"devfolio.co", `<script id="__NEXT_DATA__">{"props":{"pageProps":{"hackathon":{"desc":"To be done"}}}}</script>`, ""},
	} {
		doc, _ := goquery.NewDocumentFromReader(strings.NewReader(tc.html))
		if got := Page(doc, tc.platform, "Хакатон от Organizer."); got != tc.want {
			t.Errorf("%s got %q want %q", tc.platform, got, tc.want)
		}
	}
}

type transport func(*http.Request) (*http.Response, error)

func (f transport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func TestDetailFailuresRetainOnlySourceContent(t *testing.T) {
	client := &http.Client{Transport: transport(func(r *http.Request) (*http.Response, error) {
		code, body := 200, `<article id="challenge-description"><p>Build accessible tools that solve real problems for local communities.</p></article>`
		if strings.HasPrefix(r.URL.Host, "down.") {
			code, body = 503, "unavailable"
		}
		return &http.Response{StatusCode: code, Body: io.NopCloser(strings.NewReader(body)), Header: make(http.Header)}, nil
	})}
	events := []model.Event{{OfficialURL: "https://one.devpost.com", Description: "Хакатон от Org."}, {OfficialURL: "https://down.devpost.com", Description: "Original organizer summary"}, {OfficialURL: "https://down.devpost.com", Description: "Хакатон от Org."}, {OfficialURL: "https://other.example.test", Description: "Do not fetch other hosts"}}
	if missing := Enrich(context.Background(), client, events, "devpost.com", func(context.Context) error { return nil }); missing != 2 {
		t.Fatal(missing)
	}
	if events[0].Description != "Build accessible tools that solve real problems for local communities." || events[1].Description != "Original organizer summary" || events[2].Description != "" || events[3].Description != "Do not fetch other hosts" {
		t.Fatal(events)
	}
}

func TestCatalogSummaryKeepsFullOverview(t *testing.T) {
	doc, _ := goquery.NewDocumentFromReader(strings.NewReader(`<meta property="og:description" content="Build an accessible map with open data for local communities."><article id="challenge-description"><p>Welcome to the hackathon!</p><p>Participants will build an accessible map and present a working prototype.</p></article>`))
	full := Page(doc, "devpost.com", "")
	if got := Summary(doc, full); got != "Build an accessible map with open data for local communities." {
		t.Fatal(got)
	}
	if !strings.Contains(full, "present a working prototype") {
		t.Fatal("overview lost", full)
	}
}

func TestHTMLAndEscapedDescriptions(t *testing.T) {
	for _, s := range []string{
		`Открываем регистрацию на продуктовый креатон <strong>«Сервисный портал 2.0»</strong> — работаем над реальной задачей.`,
		`Открываем регистрацию на продуктовый креатон &lt;strong&gt;«Сервисный портал 2.0»&lt;/strong&gt; — работаем над реальной задачей.`,
		`Открываем регистрацию на продуктовый креатон &amp;lt;strong&amp;gt;«Сервисный портал 2.0»&amp;lt;/strong&amp;gt; — работаем над реальной задачей.`,
	} {
		got := Plain(s)
		if strings.Contains(got, "<strong>") || strings.Contains(got, "&lt;") || !strings.Contains(got, "«Сервисный портал 2.0»") {
			t.Fatal(got)
		}
	}
	if got := Plain(`<p>Build useful tools.</p><script>steal()</script><p>Explain x &lt; y and use Go &amp; React.</p>`); got != "Build useful tools.\n\nExplain x < y and use Go & React." {
		t.Fatal(got)
	}
}

func TestShortAndStructuredSourceDescriptionsAreNotDropped(t *testing.T) {
	for _, tc := range []struct{ platform, body, want string }{
		{"devfolio.co", `<script id="__NEXT_DATA__">{"props":{"pageProps":{"hackathon":{"desc":"Build an AI copilot."}}}}</script>`, "Build an AI copilot."},
		{"devpost.com", `<script type="application/ld+json">{"@graph":[{"@type":"WebSite","description":"Platform advertisement"},{"@type":"Event","description":"<p>Соберите сервис для горожан.</p>"}]}</script>`, "Соберите сервис для горожан."},
	} {
		doc, _ := goquery.NewDocumentFromReader(strings.NewReader(tc.body))
		if got := Page(doc, tc.platform, ""); got != tc.want {
			t.Fatal(got, tc.want)
		}
	}
}

func TestBoilerplateRemovedWithoutLosingCodeNotation(t *testing.T) {
	got := Plain(`Build a Vector&lt;T&gt; processor and explain x &lt; y. Хочешь узнавать о новых хакатонах? Подпишись.`)
	if got != "Build a Vector<T> processor and explain x < y." {
		t.Fatal(got)
	}
}

func TestLineBreaksAndHeadingsRemainReadable(t *testing.T) {
	if got := Plain(`Some text.<br><br>What you get?<div>First<br/>Second</div>`); got != "Some text.\n\nWhat you get?\n\nFirst\n\nSecond" {
		t.Fatal(got)
	}
}
