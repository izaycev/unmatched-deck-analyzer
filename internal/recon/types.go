// Package recon — разведка сайта: какие запросы делает SPA, откуда приходят данные,
// работает ли API напрямую без браузера. Итог пишется в docs/recon.md.
package recon

import (
	"time"
)

// RequestRecord — один сетевой запрос, замеченный браузером.
type RequestRecord struct {
	Seq             int               `json:"seq"`
	Page            string            `json:"page"`
	Method          string            `json:"method"`
	URL             string            `json:"url"`
	ResourceType    string            `json:"resource_type"`
	Status          int               `json:"status,omitempty"`
	MimeType        string            `json:"mime_type,omitempty"`
	RequestHeaders  map[string]string `json:"request_headers,omitempty"`
	ResponseHeaders map[string]string `json:"response_headers,omitempty"`
	PostData        string            `json:"post_data,omitempty"`
	EncodedBytes    int64             `json:"encoded_bytes,omitempty"`
	FromCache       bool              `json:"from_cache,omitempty"`
	AfterScroll     bool              `json:"after_scroll,omitempty"`
	BodyFile        string            `json:"body_file,omitempty"`
	Error           string            `json:"error,omitempty"`
	Body            []byte            `json:"-"`
}

// Link — ссылка на странице.
type Link struct {
	Text string `json:"text"`
	Href string `json:"href"`
}

// PageCapture — всё, что удалось записать при открытии одной страницы.
type PageCapture struct {
	Path        string           `json:"path"`
	URL         string           `json:"url"`
	FinalURL    string           `json:"final_url"`
	Title       string           `json:"title"`
	DocStatus   int              `json:"doc_status"`
	TextLength  int              `json:"text_length"`
	Requests    []*RequestRecord `json:"requests"`
	Links       []Link           `json:"links,omitempty"`
	Blocked     bool             `json:"blocked,omitempty"`
	BlockReason string           `json:"block_reason,omitempty"`
	Error       string           `json:"error,omitempty"`
}

// RobotsInfo — результат проверки robots.txt.
type RobotsInfo struct {
	URL         string          `json:"url"`
	Status      int             `json:"status"`
	ContentType string          `json:"content_type"`
	Present     bool            `json:"present"`
	Note        string          `json:"note"`
	Disallow    []string        `json:"disallow,omitempty"`
	Allow       []string        `json:"allow,omitempty"`
	CrawlDelay  time.Duration   `json:"crawl_delay,omitempty"`
	PathChecks  map[string]bool `json:"path_checks,omitempty"` // путь → разрешён ли
	Body        string          `json:"body,omitempty"`
	Error       string          `json:"error,omitempty"`
}

// Field — один путь в структуре JSON.
type Field struct {
	Path    string   `json:"path"`
	Types   []string `json:"types"`
	Example string   `json:"example,omitempty"`
}

// Probe — прямой запрос к API без браузера.
type Probe struct {
	Name         string            `json:"name"`
	URL          string            `json:"url"`
	Status       int               `json:"status"`
	ContentType  string            `json:"content_type"`
	Bytes        int               `json:"bytes"`
	ElapsedMs    int64             `json:"elapsed_ms"`
	Attempts     int               `json:"attempts"`
	CacheHeaders map[string]string `json:"cache_headers,omitempty"`
	Conditional  string            `json:"conditional,omitempty"`
	TopLevel     string            `json:"top_level,omitempty"`
	Shape        []Field           `json:"shape,omitempty"`
	BodyFile     string            `json:"body_file,omitempty"`
	Error        string            `json:"error,omitempty"`
	Body         []byte            `json:"-"`
	err          error
}

// Endpoint — сгруппированный по шаблону адреса запрос к данным.
type Endpoint struct {
	Method    string   `json:"method"`
	Host      string   `json:"host"`
	Template  string   `json:"template"`
	Kind      string   `json:"kind"`
	Statuses  []int    `json:"statuses"`
	MimeTypes []string `json:"mime_types"`
	Count     int      `json:"count"`
	Pages     []string `json:"pages"`
}

// Result — итог разведки.
type Result struct {
	GeneratedAt  time.Time      `json:"generated_at"`
	BaseURL      string         `json:"base_url"`
	UserAgent    string         `json:"user_agent"`
	Robots       RobotsInfo     `json:"robots"`
	Pages        []*PageCapture `json:"pages"`
	Probes       []*Probe       `json:"probes"`
	Endpoints    []Endpoint     `json:"endpoints"`
	BackendHints []string       `json:"backend_hints"`
	LegalLinks   []Link         `json:"legal_links"`
	Blocked      bool           `json:"blocked"`
	BlockReason  string         `json:"block_reason,omitempty"`
	Warnings     []string       `json:"warnings,omitempty"`
	Files        []string       `json:"files,omitempty"`
}

// Reached — ответил ли сайт хотя бы на один запрос.
func (r *Result) Reached() bool {
	if r.Robots.Status > 0 {
		return true
	}
	for _, p := range r.Pages {
		if p.DocStatus > 0 {
			return true
		}
	}
	for _, p := range r.Probes {
		if p.Status > 0 {
			return true
		}
	}
	return false
}
