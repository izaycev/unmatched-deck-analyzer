package recon

import (
	"net/url"
	"regexp"
	"sort"
	"strings"
)

var idParents = map[string]bool{
	"decks": true, "deck": true, "versions": true, "users": true, "user": true, "sets": true,
	"heroes": true, "cards": true, "posts": true, "results": true, "families": true, "tags": true,
}

var reNumeric = regexp.MustCompile(`^\d+$`)

// Template превращает адрес запроса в шаблон: идентификаторы → {id}, значения query убираются.
func Template(raw string, knownIDs map[string]bool) (host, tmpl string) {
	u, err := url.Parse(raw)
	if err != nil {
		return "", raw
	}
	segs := strings.Split(u.Path, "/")
	for i, s := range segs {
		switch {
		case s == "":
		case knownIDs[s]:
			segs[i] = "{id}"
		case reNumeric.MatchString(s):
			segs[i] = "{n}"
		case i > 0 && idParents[strings.ToLower(segs[i-1])]:
			segs[i] = "{id}"
		}
	}
	tmpl = strings.Join(segs, "/")
	if q := u.Query(); len(q) > 0 {
		keys := make([]string, 0, len(q))
		for k := range q {
			keys = append(keys, k+"=")
		}
		sort.Strings(keys)
		tmpl += "?" + strings.Join(keys, "&")
	}
	return u.Host, tmpl
}

// classify определяет, что за источник данных стоит за запросом.
func classify(rec *RequestRecord, siteHost string) string {
	u, err := url.Parse(rec.URL)
	if err != nil {
		return "прочее"
	}
	h, p := strings.ToLower(u.Host), strings.ToLower(u.Path)
	switch {
	case strings.Contains(h, "firestore.googleapis.com"):
		return "Firebase Firestore"
	case strings.Contains(h, "firebaseio.com"), strings.Contains(h, "firebasedatabase.app"):
		return "Firebase Realtime Database"
	case strings.Contains(h, "identitytoolkit.googleapis.com"), strings.Contains(h, "securetoken.googleapis.com"):
		return "Firebase Auth"
	case strings.Contains(h, "supabase.co"):
		return "Supabase"
	case strings.Contains(h, "algolia"):
		return "Algolia (поиск)"
	case strings.Contains(p, "graphql"):
		return "GraphQL"
	case isTelemetry(h):
		return "аналитика/телеметрия"
	case h == siteHost && strings.HasPrefix(p, "/api/"):
		return "REST API сайта"
	case h == siteHost:
		return "тот же домен"
	}
	return "внешний сервис"
}

var telemetryHosts = []string{
	"google-analytics.com", "googletagmanager.com", "analytics.google.com", "doubleclick.net",
	"sentry.io", "plausible.io", "hotjar", "cloudflareinsights.com", "facebook.", "clarity.ms",
	"segment.io", "mixpanel", "amplitude", "posthog",
}

func isTelemetry(host string) bool {
	for _, t := range telemetryHosts {
		if strings.Contains(host, t) {
			return true
		}
	}
	return false
}

// isDataRequest — запрос за данными (XHR/fetch/JSON), а не за картинкой или скриптом.
func isDataRequest(r *RequestRecord) bool {
	switch r.ResourceType {
	case "XHR", "Fetch", "EventSource", "WebSocket":
		return true
	}
	m := strings.ToLower(r.MimeType)
	return strings.Contains(m, "json")
}

// Summarize группирует запросы за данными по шаблонам и собирает признаки бэкенда.
func Summarize(pages []*PageCapture, baseURL string, knownIDs map[string]bool) ([]Endpoint, []string) {
	bu, _ := url.Parse(baseURL)
	siteHost := ""
	if bu != nil {
		siteHost = strings.ToLower(bu.Host)
	}
	type key struct{ method, host, tmpl string }
	acc := map[key]*Endpoint{}
	var order []key
	hints := map[string]bool{}
	for _, pc := range pages {
		for _, r := range pc.Requests {
			kind := classify(r, siteHost)
			if kind != "тот же домен" && kind != "внешний сервис" && kind != "прочее" {
				hints[kind] = true
			}
			if !isDataRequest(r) {
				continue
			}
			host, tmpl := Template(r.URL, knownIDs)
			k := key{r.Method, host, tmpl}
			e := acc[k]
			if e == nil {
				e = &Endpoint{Method: r.Method, Host: host, Template: tmpl, Kind: kind}
				acc[k] = e
				order = append(order, k)
			}
			e.Count++
			e.Statuses = appendUniqInt(e.Statuses, r.Status)
			if r.MimeType != "" {
				e.MimeTypes = appendUniqStr(e.MimeTypes, r.MimeType)
			}
			e.Pages = appendUniqStr(e.Pages, pc.Path)
		}
	}
	out := make([]Endpoint, 0, len(order))
	for _, k := range order {
		out = append(out, *acc[k])
	}
	hs := make([]string, 0, len(hints))
	for h := range hints {
		hs = append(hs, h)
	}
	sort.Strings(hs)
	return out, hs
}

var reLegal = regexp.MustCompile(`(?i)(terms|privacy|legal|\btos\b|conditions|about|contact|copyright|dmca|faq|guidelines|rules|policy|условия|политика|правила)`)

// LegalLinks выбирает ссылки на страницы с условиями использования, приватностью и т.п.
func LegalLinks(pages []*PageCapture) []Link {
	seen := map[string]bool{}
	var out []Link
	for _, pc := range pages {
		for _, l := range pc.Links {
			if seen[l.Href] {
				continue
			}
			if reLegal.MatchString(l.Href) || reLegal.MatchString(l.Text) {
				seen[l.Href] = true
				out = append(out, l)
			}
		}
	}
	return out
}

func appendUniqInt(s []int, v int) []int {
	for _, x := range s {
		if x == v {
			return s
		}
	}
	return append(s, v)
}

func appendUniqStr(s []string, v string) []string {
	for _, x := range s {
		if x == v {
			return s
		}
	}
	return append(s, v)
}
