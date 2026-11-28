// Package eventtext extracts organizer-written descriptions from public event pages.
package eventtext

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	stdhtml "html"
	"io"
	"net/http"
	"net/url"
	"os/exec"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/PuerkitoBio/goquery"
	"meeteam/internal/model"
)

var markup = regexp.MustCompile(`(?i)</?(?:strong|em|b|i|u|p|div|span|br|li|ol|ul|h[1-6]|a|section|article|script|style|noscript|iframe|svg|table|thead|tbody|tr|td|th|blockquote|pre|code)(?:\s[^>]*|/)?>`)
var whitespace = regexp.MustCompile(`\s+`)

// Clean removes generated metadata placeholders, without inventing a summary.
func cleanPlaceholder(s string) string {
	s = strings.TrimSpace(s)
	lower := strings.ToLower(s)
	for _, footer := range []string{"хочешь узнавать о новых хакатонах", "хотите узнавать о новых хакатонах"} {
		if i := strings.Index(lower, footer); i >= 0 {
			s = strings.TrimSpace(s[:i])
			lower = strings.ToLower(s)
		}
	}
	if strings.HasPrefix(lower, "хакатон от ") && !strings.Contains(s, "\n") && strings.Count(s, ".") <= 1 {
		return ""
	}
	for _, prefix := range []string{"открытая регистрация на devfolio", "devpost is the home", "join the world's largest hackathon platform", "hackathons, programming challenges"} {
		if strings.HasPrefix(lower, prefix) {
			return ""
		}
	}
	switch lower {
	case "to be done", "tbd", "coming soon", "description", "no description", "null", "undefined":
		return ""
	}
	return s
}

func Clean(s string) string { return Plain(s) }

// Plain handles raw HTML, escaped HTML and plain prose, including saved imports.
// Markup is converted to text; it is never injected into the application DOM.
func Plain(s string) string {
	for pass := 0; pass < 3; pass++ {
		s = plainPass(s)
		decoded := stdhtml.UnescapeString(s)
		if !markup.MatchString(decoded) {
			s = decoded
			break
		}
		s = decoded
	}
	s = cleanPlaceholder(markdownPlain(s))
	r := []rune(s)
	if len(r) > 4000 {
		s = string(r[:4000]) + "…"
	}
	return s
}
func text(s string) string { return Plain(s) }
func plainPass(s string) string {
	if !markup.MatchString(s) {
		return normalizePlain(stdhtml.UnescapeString(s))
	}
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(s))
	if err != nil {
		return ""
	}
	doc.Find("script,style,noscript,iframe,svg").Remove()
	doc.Find("br").ReplaceWithHtml("\n")
	doc.Find("p,li,h1,h2,h3,h4,h5,h6,div,section,article,blockquote,pre,tr,ul,ol").Each(func(_ int, n *goquery.Selection) { n.PrependHtml("\n"); n.AppendHtml("\n") })
	doc.Find("td,th").Each(func(_ int, n *goquery.Selection) { n.AppendHtml(" ") })
	return normalizePlain(doc.Text())
}
func normalizePlain(s string) string {
	lines := []string{}
	for _, line := range strings.Split(s, "\n") {
		if line = strings.TrimSpace(whitespace.ReplaceAllString(line, " ")); line != "" {
			lines = append(lines, line)
		}
	}
	s = strings.Join(lines, "\n\n")
	return s
}

// Page prefers the event's actual overview to metadata, menu text or platform ads.
func Page(doc *goquery.Document, platform, fallback string) string {
	if platform == "devfolio.co" {
		var payload struct {
			Props struct {
				PageProps struct {
					Hackathon struct {
						Desc string `json:"desc"`
					} `json:"hackathon"`
				} `json:"pageProps"`
			} `json:"props"`
		}
		if json.Unmarshal([]byte(doc.Find("script#__NEXT_DATA__").Text()), &payload) == nil {
			if s := text(payload.Props.PageProps.Hackathon.Desc); s != "" {
				return s
			}
		}
	}
	selectors := []string{"#challenge-description"}
	if platform == "devfolio.co" {
		selectors = []string{`[class*="Overview__StyledMarkdown"]`}
	}
	if platform == "hackathonradar.com" {
		selectors = []string{`.prose`, `[itemprop="description"]`}
	}
	for _, selector := range selectors {
		raw, _ := doc.Find(selector).First().Html()
		if s := text(raw); s != "" {
			return s
		}
	}
	var structured string
	doc.Find(`script[type="application/ld+json"]`).EachWithBreak(func(_ int, n *goquery.Selection) bool {
		var value any
		if json.Unmarshal([]byte(n.Text()), &value) == nil {
			structured = eventDescription(value)
		}
		return structured == ""
	})
	if structured != "" {
		return structured
	}
	if platform == "hackathonradar.com" {
		return Clean(fallback)
	}
	for _, selector := range []string{`meta[property="og:description"]`, `meta[name="description"]`} {
		raw, _ := doc.Find(selector).First().Attr("content")
		if s := text(raw); s != "" {
			return s
		}
	}
	return Clean(fallback)
}

func eventDescription(v any) string {
	switch data := v.(type) {
	case []any:
		for _, item := range data {
			if s := eventDescription(item); s != "" {
				return s
			}
		}
	case map[string]any:
		typ, _ := data["@type"].(string)
		if strings.Contains(strings.ToLower(typ), "event") {
			if raw, ok := data["description"].(string); ok {
				if s := Plain(raw); s != "" {
					return s
				}
			}
		}
		if graph, ok := data["@graph"]; ok {
			return eventDescription(graph)
		}
	}
	return ""
}

const DetailUnavailableNote = "event description detail could not be retrieved; previous text retained if available"

func allowed(raw, domain string) bool {
	u, err := url.Parse(raw)
	return err == nil && u.Scheme == "https" && (u.Hostname() == domain || strings.HasSuffix(u.Hostname(), "."+domain))
}

// Summary uses the organizer's short metadata for catalog cards. The full
// overview remains available on the detail page.
func Summary(doc *goquery.Document, fallback string) string {
	if doc != nil {
		for _, selector := range []string{`meta[property="og:description"]`, `meta[name="description"]`} {
			raw, _ := doc.Find(selector).First().Attr("content")
			if s := text(raw); len([]rune(s)) >= 40 && len([]rune(s)) <= 600 {
				return s
			}
		}
	}
	for _, paragraph := range strings.Split(Clean(fallback), "\n\n") {
		if len([]rune(paragraph)) >= 60 {
			r := []rune(paragraph)
			if len(r) > 600 {
				return string(r[:600]) + "…"
			}
			return paragraph
		}
	}
	return ""
}

// Some public Devpost pages reject Go's HTTP client while serving the same
// unauthenticated URL to curl. Keep this optional fallback bounded and restricted
// to the already validated final URL; custom transports remain deterministic.
func curlDocument(ctx context.Context, raw string) (*goquery.Document, error) {
	cmd := exec.CommandContext(ctx, "curl", "--fail", "--silent", "--show-error", "--max-time", "10", "--max-filesize", "2097152", "--proto", "=https", "--user-agent", "Mozilla/5.0 (compatible; Meeteam event catalog)", raw)
	output := &limitedOutput{remaining: 2 << 20}
	cmd.Stdout = output
	cmd.Stderr = io.Discard
	if err := cmd.Run(); err != nil {
		return nil, err
	}
	return goquery.NewDocumentFromReader(bytes.NewReader(output.Bytes()))
}

type limitedOutput struct {
	bytes.Buffer
	remaining int
}

func (b *limitedOutput) Write(p []byte) (int, error) {
	if len(p) > b.remaining {
		return 0, fmt.Errorf("description response exceeds limit")
	}
	b.remaining -= len(p)
	return b.Buffer.Write(p)
}

// Enrich bounds all detail requests together. Failed details do not drop valid
// catalog entries; the caller exposes a warning and keeps an honest fallback.
func Enrich(ctx context.Context, client *http.Client, events []model.Event, domain string, wait func(context.Context) error) int {
	ctx, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	safe := *client
	safe.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if !allowed(req.URL.String(), domain) || len(via) >= 5 {
			return fmt.Errorf("unexpected event page redirect")
		}
		if client.CheckRedirect != nil {
			return client.CheckRedirect(req, via)
		}
		return nil
	}
	jobs := make(chan int)
	var wg sync.WaitGroup
	var mu sync.Mutex
	missing := 0
	for w := 0; w < 6; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range jobs {
				e := &events[i]
				e.Description = Clean(e.Description)
				target := e.OfficialURL
				if domain == "hackathonradar.com" {
					if e.Description != "" {
						continue
					}
					target = e.SourceURL
				}
				if !allowed(target, domain) {
					continue
				}
				c, stop := context.WithTimeout(ctx, 10*time.Second)
				req, err := http.NewRequestWithContext(c, http.MethodGet, target, nil)
				if err == nil {
					req.Header.Set("User-Agent", "Mozilla/5.0 (compatible; Meeteam event catalog)")
					err = wait(c)
				}
				detailed := false
				if err == nil {
					resp, er := safe.Do(req)
					if er == nil {
						if resp.StatusCode == http.StatusOK {
							doc, er := goquery.NewDocumentFromReader(io.LimitReader(resp.Body, 2<<20))
							if er == nil {
								if parsed := Page(doc, domain, ""); parsed != "" {
									e.Description = parsed
									if domain == "hackathonradar.com" {
										e.Summary = Summary(nil, parsed)
									} else {
										e.Summary = Summary(doc, parsed)
									}
									detailed = true
								}
							}
						}
						if resp.StatusCode == http.StatusForbidden && domain == "devpost.com" && client.Transport == nil && allowed(resp.Request.URL.String(), domain) {
							if doc, err := curlDocument(c, resp.Request.URL.String()); err == nil {
								if parsed := Page(doc, domain, ""); parsed != "" {
									e.Description = parsed
									if domain == "hackathonradar.com" {
										e.Summary = Summary(nil, parsed)
									} else {
										e.Summary = Summary(doc, parsed)
									}
									detailed = true
								}
							}
						}
						resp.Body.Close()
					}
				}
				stop()
				if !detailed {
					e.ParsingNotes = append(e.ParsingNotes, DetailUnavailableNote)
					mu.Lock()
					missing++
					mu.Unlock()
				}
			}
		}()
	}
	for i := range events {
		select {
		case jobs <- i:
		case <-ctx.Done():
			mu.Lock()
			missing += len(events) - i
			mu.Unlock()
			close(jobs)
			wg.Wait()
			return missing
		}
	}
	close(jobs)
	wg.Wait()
	return missing
}
