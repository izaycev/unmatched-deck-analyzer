package recon

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"umatch/internal/httpc"
	"umatch/internal/robots"
)

// DefaultPages — страницы, которые открываем в браузере: главная, список колод,
// тестовые колоды, база официальных колод (UmDb) и статистика партий.
var DefaultPages = []string{"/", "/decks", "/decks/pWdg", "/decks/42MIJM", "/umdb/decks", "/results"}

// DefaultDeckIDs — тестовые колоды (pWdg — Дарт Вейдер, 42MIJM — версия «Мандалорца»).
var DefaultDeckIDs = []string{"pWdg", "42MIJM"}

// DefaultListPath — адрес списка колод, если браузер не подсказал другой
// (так запрашивает список сам сайт); {page} заменяется номером страницы.
const DefaultListPath = "/api/decks?sortBy=updated&sortDesc=true&perPage=5&currentPage={page}&filter="

// Options — параметры разведки.
type Options struct {
	BaseURL        string
	UserAgent      string
	Pages          []string
	DeckIDs        []string
	ListPath       string
	UseBrowser     bool
	Browser        BrowserOptions
	RawDir         string // куда сохранять сырые ответы (data/recon)
	FixturesDir    string // куда копировать фикстуры для тестов ("" — не копировать)
	ReportPath     string // docs/recon.md
	MaxExtraProbes int
	Logger         *slog.Logger
}

// Run выполняет разведку и обновляет отчёт.
func Run(ctx context.Context, o Options, c *httpc.Client) (*Result, error) {
	if o.Logger == nil {
		o.Logger = slog.Default()
	}
	if o.ListPath == "" {
		o.ListPath = DefaultListPath
	}
	res := &Result{GeneratedAt: time.Now(), BaseURL: o.BaseURL, UserAgent: o.UserAgent}
	knownIDs := map[string]bool{}
	for _, id := range o.DeckIDs {
		knownIDs[id] = true
	}

	// 1. robots.txt
	interesting := []string{"/decks", "/umdb/decks", "/api/decks", "/api/decks?page=1"}
	for _, id := range o.DeckIDs {
		interesting = append(interesting, "/decks/"+id, "/api/decks/"+id)
	}
	o.Logger.Info("проверяем robots.txt")
	res.Robots = CheckRobots(ctx, c, o.BaseURL, o.UserAgent, interesting)
	o.Logger.Info("robots.txt", "вывод", res.Robots.Note)
	if res.Robots.Status == 0 && res.Robots.Error != "" {
		// Сайт не ответил вообще — дальше продолжать бессмысленно.
		return res, finish(res, o, fmt.Errorf("сайт недоступен: %s", res.Robots.Error))
	}
	var rules *robots.Rules
	if res.Robots.Present {
		r := robots.Rules{Disallow: res.Robots.Disallow, Allow: res.Robots.Allow}
		rules = &r
		for p, ok := range res.Robots.PathChecks {
			if !ok {
				res.Warnings = append(res.Warnings, "robots.txt запрещает путь "+p+" — прямые запросы к нему пропущены")
			}
		}
	}

	// 2. Браузер
	if o.UseBrowser {
		bo := o.Browser
		bo.BaseURL, bo.Paths, bo.Logger = o.BaseURL, o.Pages, o.Logger
		o.Logger.Info("открываем страницы в headless Chrome", "pages", len(o.Pages))
		pages, err := CapturePages(ctx, bo)
		res.Pages = pages
		switch {
		case errors.Is(err, ErrNoChrome):
			res.Warnings = append(res.Warnings, err.Error()+" — запись запросов браузера пропущена")
			o.Logger.Warn(err.Error())
		case err != nil:
			return res, finish(res, o, err)
		}
		for _, pc := range pages {
			if pc.Blocked {
				res.Blocked, res.BlockReason = true, fmt.Sprintf("%s (страница %s)", pc.BlockReason, pc.Path)
			}
		}
		if err := saveBodies(res, o.RawDir); err != nil {
			res.Warnings = append(res.Warnings, "не удалось сохранить тела ответов: "+err.Error())
		}
		res.Endpoints, res.BackendHints = Summarize(res.Pages, o.BaseURL, knownIDs)
		res.LegalLinks = LegalLinks(res.Pages)
	} else {
		res.Warnings = append(res.Warnings, "браузер не запускался (--no-browser): эндпоинты известны только из прямых запросов")
	}
	if res.Blocked {
		return res, finish(res, o, httpc.ErrBlocked)
	}

	// 3. Прямые запросы к API
	po := ProbeOptions{BaseURL: o.BaseURL, Logger: o.Logger}
	for _, id := range o.DeckIDs {
		if rules == nil || rules.Allowed("/api/decks/"+id) {
			po.DeckIDs = append(po.DeckIDs, id)
		}
	}
	for _, lp := range listPaths(res.Pages, o.BaseURL, o.ListPath) {
		if rules == nil || rules.Allowed(lp) {
			po.ListPaths = append(po.ListPaths, lp)
		}
	}
	po.Extra = extraEndpoints(res.Pages, o.BaseURL, knownIDs, o.MaxExtraProbes, rules)
	o.Logger.Info("прямые запросы к API без браузера", "decks", len(po.DeckIDs), "list", len(po.ListPaths), "extra", len(po.Extra))
	probes, perr := RunProbes(ctx, c, po)
	res.Probes = probes
	if errors.Is(perr, httpc.ErrBlocked) {
		res.Blocked, res.BlockReason = true, "API ответил страницей защиты от ботов"
	}
	if err := saveProbes(res, o.RawDir, o.FixturesDir); err != nil {
		res.Warnings = append(res.Warnings, "не удалось сохранить ответы API: "+err.Error())
	}
	return res, finish(res, o, perr)
}

// finish сохраняет сводку и отчёт даже при ошибке, чтобы ничего не терять.
func finish(res *Result, o Options, runErr error) error {
	var errs []error
	if runErr != nil {
		errs = append(errs, runErr)
	}
	if o.RawDir != "" {
		p := filepath.Join(o.RawDir, "recon.json")
		if err := writeJSON(p, res); err != nil {
			errs = append(errs, err)
		} else {
			res.Files = append(res.Files, p)
		}
	}
	if o.ReportPath != "" {
		if err := UpdateFile(o.ReportPath, RenderMarkdown(res)); err != nil {
			errs = append(errs, fmt.Errorf("запись %s: %w", o.ReportPath, err))
		} else {
			o.Logger.Info("отчёт обновлён", "file", o.ReportPath)
		}
	}
	return errors.Join(errs...)
}

// listPaths выбирает адреса двух страниц списка колод: по самому подробному запросу,
// который сделал сам сайт (с параметром страницы), или по шаблону по умолчанию.
func listPaths(pages []*PageCapture, baseURL, fallback string) []string {
	bu, _ := url.Parse(baseURL)
	var best *url.URL
	for _, pc := range pages {
		for _, r := range pc.Requests {
			u, err := url.Parse(r.URL)
			if err != nil || r.Method != "GET" || bu == nil || u.Host != bu.Host || r.Status != 200 {
				continue
			}
			if strings.TrimRight(u.Path, "/") != "/api/decks" {
				continue
			}
			if best == nil || len(u.Query()) > len(best.Query()) {
				best = u
			}
		}
	}
	if best == nil {
		return []string{strings.ReplaceAll(fallback, "{page}", "1"), strings.ReplaceAll(fallback, "{page}", "2")}
	}
	q := best.Query()
	for _, k := range []string{"perPage", "per_page", "limit", "pageSize"} {
		if q.Has(k) {
			q.Set(k, "5")
		}
	}
	pageKey := ""
	for _, k := range []string{"currentPage", "page"} {
		if q.Has(k) {
			pageKey = k
		}
	}
	if pageKey == "" {
		return []string{best.Path + "?" + q.Encode()}
	}
	var out []string
	for _, n := range []string{"1", "2"} {
		q.Set(pageKey, n)
		out = append(out, best.Path+"?"+q.Encode())
	}
	return out
}

// extraEndpoints — другие GET-эндпоинты API того же сайта (по одному на шаблон),
// чтобы проверить, что они работают без браузера.
func extraEndpoints(pages []*PageCapture, baseURL string, knownIDs map[string]bool, limit int, rules *robots.Rules) []string {
	bu, _ := url.Parse(baseURL)
	seen := map[string]bool{}
	var out []string
	for _, pc := range pages {
		for _, r := range pc.Requests {
			if len(out) >= limit {
				return out
			}
			u, err := url.Parse(r.URL)
			if err != nil || bu == nil || u.Host != bu.Host || r.Method != "GET" || !strings.HasPrefix(u.Path, "/api/") {
				continue
			}
			if strings.HasPrefix(u.Path, "/api/decks") {
				continue // колоды и список проверяются отдельно
			}
			if rules != nil && !rules.Allowed(u.RequestURI()) {
				continue
			}
			_, tmpl := Template(r.URL, knownIDs)
			if seen[tmpl] {
				continue
			}
			seen[tmpl] = true
			out = append(out, r.URL)
		}
	}
	return out
}

var reUnsafe = regexp.MustCompile(`[^A-Za-z0-9._-]+`)

func slug(s string, n int) string {
	s = strings.Trim(reUnsafe.ReplaceAllString(s, "_"), "_")
	if len(s) > n {
		s = s[:n]
	}
	if s == "" {
		s = "root"
	}
	return s
}

func saveBodies(res *Result, dir string) error {
	if dir == "" {
		return nil
	}
	for _, pc := range res.Pages {
		pdir := filepath.Join(dir, "pages", slug(pc.Path, 40))
		for _, r := range pc.Requests {
			if len(r.Body) == 0 {
				continue
			}
			u, _ := url.Parse(r.URL)
			name := fmt.Sprintf("%03d_%s", r.Seq, slug(u.Host+u.Path+"_"+u.RawQuery, 90))
			if json.Valid(r.Body) {
				name += ".json"
			} else {
				name += ".txt"
			}
			p := filepath.Join(pdir, name)
			if err := os.MkdirAll(pdir, 0o755); err != nil {
				return err
			}
			if err := os.WriteFile(p, r.Body, 0o644); err != nil {
				return err
			}
			r.BodyFile = p
		}
	}
	return nil
}

func saveProbes(res *Result, rawDir, fixturesDir string) error {
	for i, p := range res.Probes {
		if len(p.Body) == 0 {
			continue
		}
		u, _ := url.Parse(p.URL)
		base := fmt.Sprintf("%02d_%s", i+1, slug(u.Path+"_"+u.RawQuery, 90))
		if rawDir != "" {
			dir := filepath.Join(rawDir, "probes")
			if err := os.MkdirAll(dir, 0o755); err != nil {
				return err
			}
			path := filepath.Join(dir, base+".json")
			if err := os.WriteFile(path, p.Body, 0o644); err != nil {
				return err
			}
			p.BodyFile = path
		}
		if fixturesDir != "" && p.Status == 200 && json.Valid(p.Body) {
			name := fixtureName(u)
			if err := os.MkdirAll(fixturesDir, 0o755); err != nil {
				return err
			}
			path := filepath.Join(fixturesDir, name)
			if err := os.WriteFile(path, p.Body, 0o644); err != nil {
				return err
			}
			res.Files = append(res.Files, path)
		}
	}
	return nil
}

// fixtureName даёт устойчивые имена фикстурам: api_deck_<id>.json, api_decks_page<N>.json.
func fixtureName(u *url.URL) string {
	path := strings.TrimRight(u.Path, "/")
	if strings.HasPrefix(path, "/api/decks/") {
		return "api_deck_" + slug(strings.TrimPrefix(path, "/api/decks/"), 60) + ".json"
	}
	if path == "/api/decks" {
		page := u.Query().Get("currentPage")
		if page == "" {
			page = u.Query().Get("page")
		}
		if page == "" {
			page = "1"
		}
		return "api_decks_page" + slug(page, 5) + ".json"
	}
	return "api_" + slug(strings.TrimPrefix(path, "/api/")+"_"+u.RawQuery, 80) + ".json"
}

func writeJSON(path string, v any) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, b, 0o644)
}
