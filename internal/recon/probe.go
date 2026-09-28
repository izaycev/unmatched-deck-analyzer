package recon

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"strings"

	"umatch/internal/httpc"
	"umatch/internal/robots"
)

// CheckRobots скачивает и разбирает robots.txt. SPA часто отдаёт на любой адрес
// свою HTML-страницу — такой ответ считаем отсутствием robots.txt.
func CheckRobots(ctx context.Context, c *httpc.Client, baseURL, agent string, paths []string) RobotsInfo {
	ri := RobotsInfo{URL: strings.TrimRight(baseURL, "/") + "/robots.txt", PathChecks: map[string]bool{}}
	resp, err := c.Get(ctx, ri.URL, http.Header{"Accept": {"text/plain, */*;q=0.5"}})
	if resp != nil {
		ri.Status = resp.Status
		ri.ContentType = resp.Header.Get("Content-Type")
	}
	var se *httpc.StatusError
	switch {
	case errors.As(err, &se) && (se.Status == 404 || se.Status == 410):
		ri.Note = fmt.Sprintf("robots.txt отсутствует (HTTP %d) — ограничений для роботов нет", se.Status)
		return ri
	case err != nil:
		ri.Error = err.Error()
		ri.Note = "не удалось получить robots.txt"
		return ri
	}
	body := string(resp.Body)
	trimmed := strings.ToLower(strings.TrimSpace(body))
	if strings.Contains(strings.ToLower(ri.ContentType), "html") || strings.HasPrefix(trimmed, "<!doctype") || strings.HasPrefix(trimmed, "<html") {
		ri.Note = "по адресу /robots.txt сайт отдаёт HTML-страницу приложения (SPA): файла robots.txt нет, ограничений для роботов нет"
		return ri
	}
	ri.Present = true
	if len(body) > 4000 {
		body = body[:4000] + "\n…"
	}
	ri.Body = body
	r := robots.Parse(string(resp.Body), agent)
	ri.Disallow, ri.Allow, ri.CrawlDelay = r.Disallow, r.Allow, r.CrawlDelay
	blocked := 0
	for _, p := range paths {
		ok := r.Allowed(p)
		ri.PathChecks[p] = ok
		if !ok {
			blocked++
		}
	}
	if blocked > 0 {
		ri.Note = fmt.Sprintf("robots.txt запрещает %d из %d нужных путей — сбор нужно согласовать", blocked, len(paths))
	} else {
		ri.Note = "robots.txt есть и не запрещает нужные пути"
	}
	return ri
}

// ProbeOptions — какие адреса API проверить напрямую.
type ProbeOptions struct {
	BaseURL   string
	DeckIDs   []string
	ListPaths []string // пути списка колод (разные страницы)
	Extra     []string // другие найденные адреса API (полные URL)
	Logger    *slog.Logger
}

// RunProbes делает прямые запросы к API без браузера.
func RunProbes(ctx context.Context, c *httpc.Client, o ProbeOptions) ([]*Probe, error) {
	base := strings.TrimRight(o.BaseURL, "/")
	var out []*Probe
	for i, id := range o.DeckIDs {
		p := probeOne(ctx, c, "колода "+id, base+"/api/decks/"+url.PathEscape(id), i == 0)
		out = append(out, p)
		if ctx.Err() != nil {
			return out, ctx.Err()
		}
		if errors.Is(p.err, httpc.ErrBlocked) {
			return out, httpc.ErrBlocked
		}
	}
	for i, lp := range o.ListPaths {
		p := probeOne(ctx, c, fmt.Sprintf("список, запрос %d", i+1), base+lp, false)
		out = append(out, p)
		if errors.Is(p.err, httpc.ErrBlocked) {
			return out, httpc.ErrBlocked
		}
	}
	for _, u := range o.Extra {
		p := probeOne(ctx, c, "найденный эндпоинт", u, false)
		out = append(out, p)
		if errors.Is(p.err, httpc.ErrBlocked) {
			return out, httpc.ErrBlocked
		}
	}
	return out, nil
}

var cacheHeaderNames = []string{
	"Cache-Control", "ETag", "Last-Modified", "Age", "Expires", "Vary", "X-Total-Count", "Link",
	"X-RateLimit-Limit", "X-RateLimit-Remaining", "X-RateLimit-Reset", "RateLimit", "RateLimit-Policy",
	"Retry-After", "Server", "Cf-Cache-Status", "Access-Control-Allow-Origin",
}

func probeOne(ctx context.Context, c *httpc.Client, name, u string, conditional bool) *Probe {
	p := &Probe{Name: name, URL: u}
	resp, err := c.Get(ctx, u, http.Header{"Accept": {"application/json"}})
	if resp != nil {
		p.Status = resp.Status
		p.ContentType = resp.Header.Get("Content-Type")
		p.Bytes = len(resp.Body)
		p.ElapsedMs = resp.Elapsed.Milliseconds()
		p.Attempts = resp.Attempts
		p.Body = resp.Body
		p.CacheHeaders = map[string]string{}
		for _, h := range cacheHeaderNames {
			if v := resp.Header.Get(h); v != "" {
				p.CacheHeaders[h] = v
			}
		}
	}
	if err != nil {
		p.Error, p.err = err.Error(), err
		return p
	}
	if json.Valid(resp.Body) {
		shape, top, err := Describe(resp.Body)
		if err == nil {
			p.Shape, p.TopLevel = shape, top
		}
	} else {
		p.TopLevel = "не JSON"
	}
	if conditional {
		p.Conditional = checkConditional(ctx, c, u, resp.Header)
	}
	return p
}

// checkConditional проверяет, отвечает ли сервер 304 на условный запрос —
// от этого зависит, насколько дёшево инкрементальное обновление.
func checkConditional(ctx context.Context, c *httpc.Client, u string, h http.Header) string {
	hdr := http.Header{"Accept": {"application/json"}}
	var used string
	switch {
	case h.Get("ETag") != "":
		hdr.Set("If-None-Match", h.Get("ETag"))
		used = "If-None-Match"
	case h.Get("Last-Modified") != "":
		hdr.Set("If-Modified-Since", h.Get("Last-Modified"))
		used = "If-Modified-Since"
	default:
		return "нет ETag и Last-Modified — условные запросы невозможны, изменения определяем по полям updated_on/version_id"
	}
	resp, err := c.Get(ctx, u, hdr)
	if err != nil {
		return "условный запрос (" + used + ") завершился ошибкой: " + err.Error()
	}
	if resp.Status == http.StatusNotModified {
		return "304 Not Modified по " + used + " — можно дёшево проверять изменения"
	}
	return fmt.Sprintf("на %s сервер ответил %d, а не 304 — условные запросы не работают", used, resp.Status)
}
