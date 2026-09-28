// Package source — эндпоинты API unmatched.cards (см. docs/recon.md).
package source

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"umatch/internal/httpc"
	"umatch/internal/robots"
)

// Client — клиент API сайта поверх вежливого HTTP-клиента.
type Client struct {
	h    *httpc.Client
	base string
}

// New создаёт клиента.
func New(h *httpc.Client, baseURL string) *Client {
	return &Client{h: h, base: strings.TrimRight(baseURL, "/")}
}

// BaseURL — адрес сайта.
func (c *Client) BaseURL() string { return c.base }

// WithHTTP возвращает клиента с другим HTTP-клиентом (например, с другими повторами).
func (c *Client) WithHTTP(h *httpc.Client) *Client { return &Client{h: h, base: c.base} }

// DeckPage — страница списка колод: {"decks": [...], "total": N}.
type DeckPage struct {
	Decks   []json.RawMessage `json:"decks"`
	Total   int               `json:"total"`
	URL     string            `json:"-"`
	Elapsed time.Duration     `json:"-"`
}

// ListURL — адрес страницы списка. Сортировка по времени обновления (новые сверху), как на сайте:
// так при инкрементальном обновлении новые и изменённые колоды идут первыми.
func (c *Client) ListURL(page, perPage int) string {
	q := url.Values{}
	q.Set("sortBy", "updated")
	q.Set("sortDesc", "true")
	q.Set("perPage", strconv.Itoa(perPage))
	q.Set("currentPage", strconv.Itoa(page))
	q.Set("filter", "")
	return c.base + "/api/decks?" + q.Encode()
}

// ListDecks загружает страницу списка колод (page — с 1).
func (c *Client) ListDecks(ctx context.Context, page, perPage int) (*DeckPage, error) {
	u := c.ListURL(page, perPage)
	resp, err := c.h.Get(ctx, u, http.Header{"Accept": {"application/json"}})
	if err != nil {
		return nil, err
	}
	var p DeckPage
	if err := json.Unmarshal(resp.Body, &p); err != nil {
		return nil, fmt.Errorf("список колод: неожиданный ответ (%s): %w", snippet(resp.Body), err)
	}
	if p.Decks == nil {
		return nil, fmt.Errorf("список колод: в ответе нет поля decks (%s)", snippet(resp.Body))
	}
	p.URL, p.Elapsed = u, resp.Elapsed
	return &p, nil
}

// DeckURL — адрес колоды (id колоды или id версии).
func (c *Client) DeckURL(id string) string {
	return c.base + "/api/decks/" + url.PathEscape(id)
}

// Deck загружает одну колоду по id колоды или id версии.
func (c *Client) Deck(ctx context.Context, id string) ([]byte, error) {
	resp, err := c.h.Get(ctx, c.DeckURL(id), http.Header{"Accept": {"application/json"}})
	if err != nil {
		return nil, err
	}
	if !json.Valid(resp.Body) {
		return nil, fmt.Errorf("колода %s: ответ не JSON (%s)", id, snippet(resp.Body))
	}
	return resp.Body, nil
}

// Robots загружает robots.txt. present=false, если файла нет (404 или HTML-заглушка SPA).
func (c *Client) Robots(ctx context.Context, agent string) (rules robots.Rules, present bool, err error) {
	resp, err := c.h.Get(ctx, c.base+"/robots.txt", http.Header{"Accept": {"text/plain, */*;q=0.5"}})
	var se *httpc.StatusError
	if errors.As(err, &se) && (se.Status == 404 || se.Status == 410) {
		return robots.Rules{}, false, nil
	}
	if err != nil {
		return robots.Rules{}, false, err
	}
	body := strings.TrimSpace(string(resp.Body))
	lower := strings.ToLower(body)
	if strings.Contains(strings.ToLower(resp.Header.Get("Content-Type")), "html") ||
		strings.HasPrefix(lower, "<!doctype") || strings.HasPrefix(lower, "<html") {
		return robots.Rules{}, false, nil
	}
	return robots.Parse(body, agent), true, nil
}

func snippet(b []byte) string {
	s := string(b)
	if len(s) > 200 {
		s = s[:200] + "…"
	}
	return s
}

// GetJSON загружает JSON по относительному пути API (например, "/api/db/decks").
func (c *Client) GetJSON(ctx context.Context, path string) ([]byte, string, error) {
	u := c.base + path
	resp, err := c.h.Get(ctx, u, http.Header{"Accept": {"application/json"}})
	if err != nil {
		return nil, u, err
	}
	if !json.Valid(resp.Body) {
		return nil, u, fmt.Errorf("%s: ответ не JSON (%s)", path, snippet(resp.Body))
	}
	return resp.Body, u, nil
}

// Эндпоинты UmDb (официальные колоды) и статистики партий.
const (
	PathOfficialDecks = "/api/db/decks"
	PathOfficialSets  = "/api/db/sets"
	PathGamesGrid     = "/api/games/grid"
)
