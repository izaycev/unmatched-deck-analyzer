package robots

import (
	"testing"
	"time"
)

const sample = `
# пример
User-agent: badbot
Disallow: /

User-agent: *
Disallow: /api/
Allow: /api/decks/
Disallow: /*.json$
Crawl-delay: 2
`

func TestParseStarGroup(t *testing.T) {
	r := Parse(sample, "umatch/0.1")
	if r.Agent != "*" {
		t.Fatalf("ожидали группу *, получили %q", r.Agent)
	}
	if r.CrawlDelay != 2*time.Second {
		t.Errorf("Crawl-delay = %v", r.CrawlDelay)
	}
	cases := map[string]bool{
		"/":                 true,
		"/decks/pWdg":       true,
		"/api/users":        false,
		"/api/decks/pWdg":   true,  // Allow длиннее Disallow
		"/data/x.json":      false, // шаблон с $
		"/data/x.json?x=1":  true,
		"/api/decks?page=1": false,
	}
	for path, want := range cases {
		if got := r.Allowed(path); got != want {
			t.Errorf("Allowed(%q) = %v, ожидали %v", path, got, want)
		}
	}
}

func TestParseNamedAgent(t *testing.T) {
	r := Parse(sample, "Mozilla BadBot/2")
	if r.Agent != "badbot" || r.Allowed("/decks") {
		t.Errorf("для badbot всё запрещено: %+v", r)
	}
}

func TestEmpty(t *testing.T) {
	r := Parse("", "umatch")
	if !r.Allowed("/anything") {
		t.Error("пустой robots.txt ничего не запрещает")
	}
}
