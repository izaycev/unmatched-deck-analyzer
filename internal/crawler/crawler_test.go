package crawler

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"umatch/internal/httpc"
	"umatch/internal/logx"
	"umatch/internal/source"
	"umatch/internal/store"
)

// fakeSite — поддельный unmatched.cards на основе сохранённых настоящих ответов.
type fakeSite struct {
	mu       sync.Mutex
	decks    []map[string]any // отсортированы по updated_on (новые сверху) при выдаче
	requests []string
	robots   string
	// перехватчик: вернуть true, если ответ уже записан
	intercept func(w http.ResponseWriter, r *http.Request) bool
	ignorePg  bool // сломанная пагинация: всегда первая страница
}

func loadDecks(t *testing.T) []map[string]any {
	t.Helper()
	var out []map[string]any
	seen := map[string]bool{}
	for _, f := range []string{"api_decks_updated_page1.json", "api_decks_page1.json"} {
		b, err := os.ReadFile(filepath.Join("..", "..", "testdata", "fixtures", f))
		if err != nil {
			t.Fatal(err)
		}
		var p struct{ Decks []map[string]any }
		if err := json.Unmarshal(b, &p); err != nil {
			t.Fatal(err)
		}
		for _, d := range p.Decks {
			if id := d["id"].(string); !seen[id] {
				seen[id] = true
				out = append(out, d)
			}
		}
	}
	for _, f := range []string{"api_deck_pWdg.json", "api_deck_42MIJM.json"} {
		b, err := os.ReadFile(filepath.Join("..", "..", "testdata", "fixtures", f))
		if err != nil {
			t.Fatal(err)
		}
		var d map[string]any
		if err := json.Unmarshal(b, &d); err != nil {
			t.Fatal(err)
		}
		if id := d["id"].(string); !seen[id] {
			seen[id] = true
			out = append(out, d)
		}
	}
	return out
}

func newFakeSite(t *testing.T) (*fakeSite, *httptest.Server) {
	fs := &fakeSite{decks: loadDecks(t)}
	srv := httptest.NewServer(fs)
	t.Cleanup(srv.Close)
	return fs, srv
}

func updatedOf(d map[string]any) time.Time {
	t, _ := time.Parse(time.RFC1123, d["updated_on"].(string))
	return t
}

func (fs *fakeSite) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	fs.mu.Lock()
	defer fs.mu.Unlock()
	fs.requests = append(fs.requests, r.URL.RequestURI())
	if fs.intercept != nil && fs.intercept(w, r) {
		return
	}
	switch {
	case r.URL.Path == "/robots.txt":
		if fs.robots == "" {
			w.Header().Set("Content-Type", "text/html")
			_, _ = w.Write([]byte("<!DOCTYPE html><html></html>"))
			return
		}
		w.Header().Set("Content-Type", "text/plain")
		_, _ = w.Write([]byte(fs.robots))
	case r.URL.Path == "/api/decks":
		q := r.URL.Query()
		if q.Get("sortBy") != "updated" || q.Get("sortDesc") != "true" {
			http.Error(w, "bad sort", http.StatusBadRequest)
			return
		}
		per, _ := strconv.Atoi(q.Get("perPage"))
		page, _ := strconv.Atoi(q.Get("currentPage"))
		if fs.ignorePg {
			page = 1
		}
		sorted := append([]map[string]any(nil), fs.decks...)
		sort.SliceStable(sorted, func(i, j int) bool { return updatedOf(sorted[i]).After(updatedOf(sorted[j])) })
		from := min((page-1)*per, len(sorted))
		to := min(from+per, len(sorted))
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"decks": sorted[from:to], "total": len(sorted)})
	case strings.HasPrefix(r.URL.Path, "/api/decks/"):
		id := strings.TrimPrefix(r.URL.Path, "/api/decks/")
		for _, d := range fs.decks {
			if d["id"] == id || d["version_id"] == id {
				w.Header().Set("Content-Type", "application/json")
				_ = json.NewEncoder(w).Encode(d)
				return
			}
		}
		http.NotFound(w, r)
	default:
		http.NotFound(w, r)
	}
}

func (fs *fakeSite) listRequests() []string {
	fs.mu.Lock()
	defer fs.mu.Unlock()
	var out []string
	for _, r := range fs.requests {
		if strings.HasPrefix(r, "/api/decks?") {
			out = append(out, r)
		}
	}
	return out
}

func (fs *fakeSite) reset() {
	fs.mu.Lock()
	fs.requests = nil
	fs.mu.Unlock()
}

type env struct {
	st  *store.Store
	h   *httpc.Client
	url string
}

func newEnv(t *testing.T, srvURL string) *env {
	t.Helper()
	if os.Getenv("UMATCH_TEST_DATABASE_URL") == "" {
		t.Skip("UMATCH_TEST_DATABASE_URL не задан")
	}
	st, err := store.Open(context.Background(), os.Getenv("UMATCH_TEST_DATABASE_URL"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	h := httpc.New(httpc.Options{UserAgent: "umatch-test", RatePerSec: 1000, MaxRetries: 0})
	return &env{st: st, h: h, url: srvURL}
}

func (e *env) run(t *testing.T, o Options) (*Summary, error) {
	t.Helper()
	o.Logger = logx.Discard()
	if o.MinPerPage == 0 {
		o.MinPerPage = o.PerPage
	}
	return New(e.st, e.h, e.url, o).Run(context.Background())
}

func count(t *testing.T, st *store.Store, q string) int {
	t.Helper()
	var n int
	if err := st.DB().QueryRow(context.Background(), q).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestFullCrawl(t *testing.T) {
	fs, srv := newFakeSite(t)
	e := newEnv(t, srv.URL)
	sum, err := e.run(t, Options{PerPage: 10})
	if err != nil {
		t.Fatal(err)
	}
	total := len(fs.decks)
	if sum.Run.Mode != ModeFull || sum.Run.Status != store.RunDone || sum.Run.New != total {
		t.Fatalf("итог: %+v", sum.Run)
	}
	if got := len(fs.listRequests()); got != (total+9)/10 {
		t.Errorf("страниц запрошено %d", got)
	}
	if sum.Counts.Fan != total || count(t, e.st, "SELECT COUNT(*) FROM raw_decks") != total {
		t.Errorf("в базе %+v", sum.Counts)
	}
	// Нормализованные данные на месте: «Мандалорец» (lDOM) — 30 карт, герой и помощник.
	if n := count(t, e.st, "SELECT SUM(quantity) FROM cards WHERE deck_id = 'lDOM' AND is_extra = 0"); n != 30 {
		t.Errorf("карт у lDOM: %d", n)
	}
	if n := count(t, e.st, "SELECT COUNT(*) FROM sidekicks WHERE deck_id = 'lDOM'"); n != 1 {
		t.Errorf("помощников у lDOM: %d", n)
	}
	if n := count(t, e.st, "SELECT COUNT(*) FROM deck_versions WHERE deck_id = 'lDOM' AND version_id = '42MIJM'"); n != 1 {
		t.Error("версия 42MIJM не сопоставлена колоде lDOM")
	}
	// Сырой ответ хранится как есть.
	raw, err := e.st.RawDeck(context.Background(), "lDOM")
	if err != nil || !json.Valid(raw) || !strings.Contains(string(raw), `"version_id"`) {
		t.Errorf("сырой ответ: %v %.80s", err, raw)
	}
	if v, _ := e.st.Meta(context.Background(), metaLastFullListing); v == "" {
		t.Error("не отмечен полный проход")
	}
}

func TestLimit(t *testing.T) {
	fs, srv := newFakeSite(t)
	e := newEnv(t, srv.URL)
	sum, err := e.run(t, Options{PerPage: 50, Limit: 7})
	if err != nil {
		t.Fatal(err)
	}
	if sum.Run.Status != store.RunLimited || sum.Counts.Fan != 7 {
		t.Fatalf("итог: %+v %+v", sum.Run, sum.Counts)
	}
	reqs := fs.listRequests()
	if len(reqs) != 1 || !strings.Contains(reqs[0], "perPage=7") {
		t.Errorf("при --limit 7 нужен один запрос на 7 колод: %v", reqs)
	}
	// Запуск с --limit не считается полным проходом: следующий запуск тоже полный.
	fs.reset()
	sum, err = e.run(t, Options{PerPage: 10})
	if err != nil {
		t.Fatal(err)
	}
	if sum.Run.Mode != ModeFull || sum.Run.New != len(fs.decks)-7 || sum.Run.Unchanged != 7 {
		t.Errorf("второй запуск: %+v", sum.Run)
	}
}

func TestResumeAfterFailure(t *testing.T) {
	fs, srv := newFakeSite(t)
	e := newEnv(t, srv.URL)
	fail := true
	fs.intercept = func(w http.ResponseWriter, r *http.Request) bool {
		if fail && r.URL.Query().Get("currentPage") == "2" {
			w.WriteHeader(http.StatusBadGateway)
			return true
		}
		return false
	}
	sum, err := e.run(t, Options{PerPage: 10})
	if err == nil {
		t.Fatal("ожидали ошибку на второй странице")
	}
	if sum.Run.NextOffset != 10 || sum.Counts.Fan != 10 {
		t.Fatalf("после сбоя: %+v %+v", sum.Run, sum.Counts)
	}
	fail = false
	fs.reset()
	sum, err = e.run(t, Options{PerPage: 10})
	if err != nil {
		t.Fatal(err)
	}
	if !sum.Resumed || sum.Run.Status != store.RunDone || sum.Counts.Fan != len(fs.decks) {
		t.Fatalf("после продолжения: %+v %+v", sum.Run, sum.Counts)
	}
	for _, r := range fs.listRequests() {
		if strings.Contains(r, "currentPage=1&") {
			t.Errorf("первая страница не должна запрашиваться повторно: %v", fs.listRequests())
		}
	}
}

func TestRestartDropsInterruptedRun(t *testing.T) {
	fs, srv := newFakeSite(t)
	e := newEnv(t, srv.URL)
	fs.intercept = func(w http.ResponseWriter, r *http.Request) bool {
		if r.URL.Query().Get("currentPage") == "2" {
			w.WriteHeader(http.StatusBadGateway)
			return true
		}
		return false
	}
	if _, err := e.run(t, Options{PerPage: 10}); err == nil {
		t.Fatal("ожидали ошибку")
	}
	fs.intercept = nil
	fs.reset()
	sum, err := e.run(t, Options{PerPage: 10, Restart: true})
	if err != nil {
		t.Fatal(err)
	}
	if sum.Resumed || !strings.Contains(fs.listRequests()[0], "currentPage=1&") {
		t.Errorf("--restart должен начать с первой страницы: %+v %v", sum, fs.listRequests())
	}
}

func TestShrinkPageOnServerError(t *testing.T) {
	fs, srv := newFakeSite(t)
	e := newEnv(t, srv.URL)
	fs.intercept = func(w http.ResponseWriter, r *http.Request) bool {
		if r.URL.Path == "/api/decks" && r.URL.Query().Get("perPage") == "20" {
			w.WriteHeader(http.StatusGatewayTimeout)
			return true
		}
		return false
	}
	sum, err := e.run(t, Options{PerPage: 20, MinPerPage: 5})
	if err != nil {
		t.Fatal(err)
	}
	if sum.Run.PerPage != 10 || sum.Counts.Fan != len(fs.decks) {
		t.Errorf("страница должна уменьшиться до 10 и собрать всё: %+v %+v", sum.Run, sum.Counts)
	}
}

func TestIncremental(t *testing.T) {
	fs, srv := newFakeSite(t)
	e := newEnv(t, srv.URL)
	if _, err := e.run(t, Options{PerPage: 5}); err != nil {
		t.Fatal(err)
	}
	// На сайте: одна колода обновилась (новая версия), одна появилась, у одной поменялись лайки.
	now := time.Now().UTC().Format(time.RFC1123)
	fs.mu.Lock()
	var old map[string]any
	for _, d := range fs.decks {
		if d["id"] == "lDOM" {
			old = d
		}
	}
	old["version_id"], old["updated_on"] = "NEWVER", now
	clone := map[string]any{}
	for k, v := range old {
		clone[k] = v
	}
	clone["id"], clone["family_id"], clone["version_id"], clone["name"] = "zzNEW", "zzNEW", "zzV1", "Brand new"
	fs.decks = append(fs.decks, clone)
	for _, d := range fs.decks {
		if d["id"] == "pWdg" || d["id"] == "kg1K" {
			d["likes"] = 999.0
		}
	}
	fs.requests = nil
	fs.mu.Unlock()

	sum, err := e.run(t, Options{PerPage: 5})
	if err != nil {
		t.Fatal(err)
	}
	if sum.Run.Mode != ModeIncremental || sum.Run.New != 1 || sum.Run.Updated != 1 {
		t.Fatalf("инкрементальный запуск: %+v", sum.Run)
	}
	// Остановились рано: первая страница с изменениями + 2 страницы без изменений.
	if got := len(fs.listRequests()); got != 3 {
		t.Errorf("инкрементальный запуск запросил %d страниц, ожидали 3", got)
	}
	if n := count(t, e.st, "SELECT COUNT(*) FROM raw_decks WHERE deck_id = 'lDOM'"); n != 2 {
		t.Errorf("история сырых ответов lDOM: %d строк, ожидали 2", n)
	}
	if n := count(t, e.st, "SELECT likes FROM decks WHERE id = 'kg1K'"); n != 999 {
		t.Errorf("лайки kg1K (на первой странице) должны обновиться: %d", n)
	}

	// --full проходит весь список и обновляет лайки у всех.
	fs.reset()
	sum, err = e.run(t, Options{PerPage: 5, Full: true})
	if err != nil {
		t.Fatal(err)
	}
	if sum.Run.Mode != ModeFull || sum.Run.Unchanged != len(fs.decks) {
		t.Errorf("полный проход: %+v", sum.Run)
	}
	if n := count(t, e.st, "SELECT likes FROM decks WHERE id = 'pWdg'"); n != 999 {
		t.Errorf("лайки pWdg после --full: %d", n)
	}
}

func TestMissingDecks(t *testing.T) {
	fs, srv := newFakeSite(t)
	e := newEnv(t, srv.URL)
	if _, err := e.run(t, Options{PerPage: 10}); err != nil {
		t.Fatal(err)
	}
	fs.mu.Lock()
	fs.decks = fs.decks[1:]
	fs.mu.Unlock()
	sum, err := e.run(t, Options{PerPage: 10, Full: true})
	if err != nil {
		t.Fatal(err)
	}
	if sum.Run.Missing != 1 || sum.Counts.Missing != 1 {
		t.Errorf("пропавшая колода не отмечена: %+v %+v", sum.Run, sum.Counts)
	}
}

func TestIDs(t *testing.T) {
	_, srv := newFakeSite(t)
	e := newEnv(t, srv.URL)
	sum, err := e.run(t, Options{IDs: []string{"42MIJM", "nope"}})
	if err != nil {
		t.Fatal(err)
	}
	if sum.Run.New != 1 || sum.Run.Errors != 1 || count(t, e.st, "SELECT COUNT(*) FROM decks WHERE id = 'lDOM'") != 1 {
		t.Errorf("сбор по id: %+v", sum.Run)
	}
}

func TestRobotsDisallow(t *testing.T) {
	fs, srv := newFakeSite(t)
	fs.robots = "User-agent: *\nDisallow: /api/\n"
	e := newEnv(t, srv.URL)
	if _, err := e.run(t, Options{PerPage: 10}); !errors.Is(err, ErrRobots) {
		t.Fatalf("ожидали ErrRobots, получили %v", err)
	}
	if len(fs.listRequests()) != 0 {
		t.Error("при запрете в robots.txt нельзя запрашивать список")
	}
}

func TestBlockedStops(t *testing.T) {
	fs, srv := newFakeSite(t)
	fs.intercept = func(w http.ResponseWriter, r *http.Request) bool {
		if r.URL.Path == "/api/decks" {
			w.WriteHeader(http.StatusForbidden)
			_, _ = w.Write([]byte("<title>Just a moment...</title>"))
			return true
		}
		return false
	}
	e := newEnv(t, srv.URL)
	if _, err := e.run(t, Options{PerPage: 10}); !errors.Is(err, httpc.ErrBlocked) {
		t.Fatalf("ожидали ErrBlocked, получили %v", err)
	}
	if len(fs.listRequests()) != 1 {
		t.Errorf("после капчи запросов быть не должно: %v", fs.listRequests())
	}
}

func TestBrokenPagination(t *testing.T) {
	fs, srv := newFakeSite(t)
	fs.ignorePg = true
	e := newEnv(t, srv.URL)
	_, err := e.run(t, Options{PerPage: 5})
	if err == nil || !strings.Contains(err.Error(), "пагинация") {
		t.Fatalf("ожидали ошибку пагинации, получили %v", err)
	}
	if n := len(fs.listRequests()); n > 5 {
		t.Errorf("слишком много запросов при сломанной пагинации: %d", n)
	}
}

func TestProgressLine(t *testing.T) {
	r := &store.Run{NextOffset: 100, PerPage: 50}
	line := progressLine(r, 2, pageStats{newN: 3, updated: 1, unchanged: 46}, &source.DeckPage{Total: 24107, Elapsed: 20 * time.Second}, []time.Duration{20 * time.Second})
	for _, want := range []string{"стр. 2", "100/24107", "новых 3", "≈"} {
		if !strings.Contains(line, want) {
			t.Errorf("в строке прогресса нет %q: %s", want, line)
		}
	}
	t.Log(line)
}
