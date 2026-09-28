package recon

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"umatch/internal/httpc"
	"umatch/internal/logx"
)

// Упрощённый ответ API колоды в формате unmatched.cards (синтетический, для тестов).
const deckJSON = `{
  "id": "abcd", "family_id": "abcd", "version_id": "v1", "name": "Test Hero",
  "likes": 3, "tags": [{"name": "Melee Hero", "slug": "melee-hero"}],
  "deck_data": {
    "hero": {"name": "TEST", "hp": 15, "move": 2, "isRanged": false, "specialAbility": "..."},
    "sidekick": {"name": "PAL", "hp": null, "quantity": 2, "isRanged": true},
    "cards": [
      {"title": "Hit", "type": "attack", "value": 3, "boost": 1, "quantity": 3, "characterName": "ANY"},
      {"title": "Plan", "type": "scheme", "value": null, "boost": 2, "quantity": 2, "characterName": "TEST"}
    ]
  }
}`

func newClient() *httpc.Client {
	return httpc.New(httpc.Options{UserAgent: "umatch-test", RatePerSec: 1000, MaxRetries: 0})
}

func TestDescribe(t *testing.T) {
	fields, top, err := Describe([]byte(deckJSON))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(top, "объект: ") || !strings.Contains(top, "deck_data") {
		t.Errorf("верхний уровень: %q", top)
	}
	byPath := map[string]Field{}
	for _, f := range fields {
		byPath[f.Path] = f
	}
	v := byPath["deck_data.cards[].value"]
	if strings.Join(v.Types, ",") != "null,number" {
		t.Errorf("value должен быть number|null, получено %v", v.Types)
	}
	if byPath["deck_data.sidekick.hp"].Types[0] != "null" {
		t.Errorf("sidekick.hp: %v", byPath["deck_data.sidekick.hp"])
	}
	if _, ok := byPath["tags[].slug"]; !ok {
		t.Error("нет пути tags[].slug")
	}
}

func TestTemplate(t *testing.T) {
	known := map[string]bool{"pWdg": true}
	cases := map[string]string{
		"https://unmatched.cards/api/decks/pWdg":                       "/api/decks/{id}",
		"https://unmatched.cards/api/decks/XyZ9":                       "/api/decks/{id}",
		"https://unmatched.cards/api/decks?perPage=40&page=2&sortBy=x": "/api/decks?page=&perPage=&sortBy=",
		"https://unmatched.cards/api/sets/12/decks":                    "/api/sets/{n}/decks",
		"https://unmatched.cards/api/decks/pWdg/versions/abc123":       "/api/decks/{id}/versions/{id}",
	}
	for in, want := range cases {
		if _, got := Template(in, known); got != want {
			t.Errorf("Template(%s) = %s, ожидали %s", in, got, want)
		}
	}
}

func TestClassify(t *testing.T) {
	cases := map[string]string{
		"https://unmatched.cards/api/decks/x":                                        "REST API сайта",
		"https://firestore.googleapis.com/google.firestore.v1.Firestore/Listen/chan": "Firebase Firestore",
		"https://example.com/graphql":                                                "GraphQL",
		"https://www.google-analytics.com/g/collect":                                 "аналитика/телеметрия",
	}
	for u, want := range cases {
		if got := classify(&RequestRecord{URL: u}, "unmatched.cards"); got != want {
			t.Errorf("classify(%s) = %s, ожидали %s", u, got, want)
		}
	}
}

func TestUpdateFileKeepsManualText(t *testing.T) {
	p := filepath.Join(t.TempDir(), "recon.md")
	manual := "# Разведка\n\nРучной текст.\n"
	if err := os.WriteFile(p, []byte(manual), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := UpdateFile(p, "первый прогон\n"); err != nil {
		t.Fatal(err)
	}
	if err := UpdateFile(p, "второй прогон\n"); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(p)
	s := string(b)
	if !strings.HasPrefix(s, manual) {
		t.Errorf("ручной текст потерян:\n%s", s)
	}
	if strings.Contains(s, "первый прогон") || !strings.Contains(s, "второй прогон") {
		t.Errorf("автоматический раздел не заменён:\n%s", s)
	}
	if strings.Count(s, MarkerStart) != 1 {
		t.Errorf("маркер должен быть один:\n%s", s)
	}
}

func TestCheckRobotsSPAFallback(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte("<!DOCTYPE html><html><noscript>doesn't work without JavaScript</noscript></html>"))
	}))
	defer srv.Close()
	ri := CheckRobots(context.Background(), newClient(), srv.URL, "umatch", []string{"/api/decks"})
	if ri.Present || !strings.Contains(ri.Note, "SPA") {
		t.Errorf("HTML вместо robots.txt должен считаться отсутствием файла: %+v", ri)
	}
}

func TestCheckRobotsDisallow(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/plain")
		_, _ = w.Write([]byte("User-agent: *\nDisallow: /api/\n"))
	}))
	defer srv.Close()
	ri := CheckRobots(context.Background(), newClient(), srv.URL, "umatch", []string{"/api/decks", "/decks"})
	if !ri.Present || ri.PathChecks["/api/decks"] || !ri.PathChecks["/decks"] {
		t.Errorf("неверный разбор: %+v", ri)
	}
	if !strings.Contains(ri.Note, "запрещает") {
		t.Errorf("вывод должен предупреждать о запрете: %q", ri.Note)
	}
}

// fakeSite — маленький сайт с API в формате unmatched.cards и ETag.
func fakeSite(t *testing.T) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("/robots.txt", func(w http.ResponseWriter, _ *http.Request) { http.NotFound(w, nil) })
	mux.HandleFunc("/api/decks/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("ETag", `"v1"`)
		if r.Header.Get("If-None-Match") == `"v1"` {
			w.WriteHeader(http.StatusNotModified)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(deckJSON))
	})
	mux.HandleFunc("/api/decks", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("X-Total-Count", "2")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"page": r.URL.Query().Get("page"), "total": 2,
			"decks": []map[string]any{{"id": "abcd", "name": "Test Hero", "likes": 3}},
		})
	})
	mux.HandleFunc("/", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte(testPage))
	})
	return httptest.NewServer(mux)
}

const testPage = `<!DOCTYPE html><html><head><title>Test SPA</title></head><body>
<a href="/terms">Terms of use</a> <a href="/decks">Decks</a>
<div id="app"></div>
<script>
fetch('/api/decks/abcd').then(r => r.json()).then(d => { document.getElementById('app').innerText = d.name; });
fetch('/api/decks?page=1&perPage=40&sortBy=likes');
</script></body></html>`

func TestRunWithoutBrowser(t *testing.T) {
	srv := fakeSite(t)
	defer srv.Close()
	dir := t.TempDir()
	o := Options{
		BaseURL: srv.URL, UserAgent: "umatch-test", DeckIDs: []string{"abcd"},
		RawDir: filepath.Join(dir, "raw"), FixturesDir: filepath.Join(dir, "fx"),
		ReportPath: filepath.Join(dir, "recon.md"), Logger: logx.Discard(),
	}
	res, err := Run(context.Background(), o, newClient())
	if err != nil {
		t.Fatal(err)
	}
	if res.Robots.Present || !strings.Contains(res.Robots.Note, "404") {
		t.Errorf("robots: %+v", res.Robots)
	}
	if len(res.Probes) != 3 {
		t.Fatalf("ожидали 3 прямых запроса (колода + 2 страницы списка), получили %d", len(res.Probes))
	}
	if !strings.Contains(res.Probes[0].Conditional, "304") {
		t.Errorf("должны обнаружить поддержку ETag: %q", res.Probes[0].Conditional)
	}
	if res.Probes[1].CacheHeaders["X-Total-Count"] != "2" {
		t.Errorf("заголовок X-Total-Count не записан: %v", res.Probes[1].CacheHeaders)
	}
	for _, name := range []string{"api_deck_abcd.json", "api_decks_page1.json", "api_decks_page2.json"} {
		if _, err := os.Stat(filepath.Join(dir, "fx", name)); err != nil {
			t.Errorf("нет фикстуры %s: %v", name, err)
		}
	}
	md, _ := os.ReadFile(o.ReportPath)
	for _, want := range []string{MarkerStart, "Прямые запросы", "api/decks/abcd", "deck_data.hero.hp"} {
		if !strings.Contains(string(md), want) {
			t.Errorf("в отчёте нет %q", want)
		}
	}
}

func TestBrowserCapture(t *testing.T) {
	if testing.Short() {
		t.Skip("короткий режим: без браузера")
	}
	chrome := FindChrome(os.Getenv("UMATCH_CHROME_PATH"))
	if chrome == "" {
		t.Skip("Chrome/Chromium не найден")
	}
	srv := fakeSite(t)
	defer srv.Close()
	dir := t.TempDir()
	o := Options{
		BaseURL: srv.URL, UserAgent: "umatch-test", DeckIDs: []string{"abcd"},
		Pages: []string{"/"}, UseBrowser: true,
		Browser:        BrowserOptions{ChromePath: chrome, IdleTime: 500e6, PageTimeout: 20e9, UATag: "umatch-recon/test"},
		RawDir:         filepath.Join(dir, "raw"),
		ReportPath:     filepath.Join(dir, "recon.md"),
		MaxExtraProbes: 3,
		Logger:         logx.Discard(),
	}
	res, err := Run(context.Background(), o, newClient())
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Pages) != 1 || res.Pages[0].Title != "Test SPA" {
		t.Fatalf("страница не записана: %+v", res.Pages)
	}
	var deckReq *RequestRecord
	for _, r := range res.Pages[0].Requests {
		if strings.HasSuffix(r.URL, "/api/decks/abcd") {
			deckReq = r
		}
		if ua := r.RequestHeaders["user-agent"]; ua != "" && !strings.Contains(ua, "umatch-recon/test") {
			t.Errorf("User-Agent браузера без пометки umatch: %q", ua)
		}
	}
	if deckReq == nil || deckReq.Status != 200 || deckReq.BodyFile == "" {
		t.Fatalf("запрос к API колоды не записан или без тела: %+v", deckReq)
	}
	body, _ := os.ReadFile(deckReq.BodyFile)
	if !json.Valid(body) || !strings.Contains(string(body), "Test Hero") {
		t.Errorf("тело ответа не сохранено: %s", body)
	}
	if len(res.Endpoints) < 2 {
		t.Errorf("ожидали минимум 2 эндпоинта, получили %+v", res.Endpoints)
	}
	if len(res.LegalLinks) != 1 || !strings.HasSuffix(res.LegalLinks[0].Href, "/terms") {
		t.Errorf("ссылка на условия не найдена: %+v", res.LegalLinks)
	}
	// Список: должны взять адрес, который запросил сам сайт, с уменьшенным perPage.
	found := false
	for _, p := range res.Probes {
		if strings.Contains(p.URL, "perPage=5") && strings.Contains(p.URL, "sortBy=likes") {
			found = true
		}
	}
	if !found {
		t.Errorf("адрес списка не взят из запросов сайта: %+v", res.Probes)
	}
}
