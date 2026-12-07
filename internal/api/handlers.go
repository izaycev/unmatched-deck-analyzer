package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"umatch/internal/store"
)

func (s *Server) health(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, r, 200, map[string]any{"status": "ok", "time": time.Now().UTC()})
}

func (s *Server) ready(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()
	if err := s.store.Ping(ctx); err != nil {
		writeError(w, r, http.StatusServiceUnavailable, "not_ready", "PostgreSQL недоступен")
		return
	}
	writeJSON(w, r, http.StatusOK, map[string]any{"status": "ready"})
}

type pageMeta struct {
	Page       int `json:"page"`
	PageSize   int `json:"page_size"`
	Total      int `json:"total"`
	TotalPages int `json:"total_pages"`
}

func pagination(w http.ResponseWriter, r *http.Request) (page, size int, ok bool) {
	page, err := parsePositiveInt(r, "page", 1, 100000)
	if err != nil {
		writeError(w, r, http.StatusBadRequest, "invalid_parameter", err.Error())
		return 0, 0, false
	}
	size, err = parsePositiveInt(r, "page_size", 50, 200)
	if err != nil {
		writeError(w, r, http.StatusBadRequest, "invalid_parameter", err.Error())
		return 0, 0, false
	}
	return page, size, true
}

func writePage(w http.ResponseWriter, r *http.Request, items any, page, size, total int) {
	writeJSON(w, r, 200, map[string]any{
		"items":      items,
		"pagination": pageMeta{page, size, total, (total + size - 1) / size},
	})
}

func (s *Server) listDecks(w http.ResponseWriter, r *http.Request) {
	page, size, ok := pagination(w, r)
	if !ok {
		return
	}

	query := r.URL.Query()
	source := query.Get("source")
	if source != "" && source != "fan" && source != "official" {
		writeError(w, r, http.StatusBadRequest, "invalid_parameter", "source должен быть fan или official")
		return
	}
	sort := store.DeckSort(query.Get("sort"))
	if sort == "" {
		sort = store.SortLikes
	}
	if !sort.Valid() {
		writeError(w, r, http.StatusBadRequest, "invalid_parameter", "Недопустимое значение sort")
		return
	}
	order := query.Get("order")
	if order != "" && order != "asc" && order != "desc" {
		writeError(w, r, http.StatusBadRequest, "invalid_parameter", "order должен быть asc или desc")
		return
	}

	items, total, err := s.store.ListDecks(r.Context(), store.DeckFilter{
		Source: source, Language: strings.TrimSpace(query.Get("language")), Search: strings.TrimSpace(query.Get("search")),
		Sort: sort, Ascending: order == "asc", Limit: size, Offset: (page - 1) * size,
	})
	if err != nil {
		writeReadError(w, r, err)
		return
	}
	writePage(w, r, items, page, size, total)
}

// deckID возвращает id колоды из пути, раскодируя percent-encoding.
// chi отдаёт параметр в escaped-виде, а id официальных колод содержит двоеточие (umdb:hero).
func deckID(r *http.Request) string {
	id := chi.URLParam(r, "id")
	if decoded, err := url.PathUnescape(id); err == nil {
		return decoded
	}
	return id
}

func (s *Server) getDeck(w http.ResponseWriter, r *http.Request) {
	deck, err := s.store.GetDeckDetails(r.Context(), deckID(r))
	if err != nil {
		writeReadError(w, r, err)
		return
	}
	writeJSON(w, r, 200, deck)
}

func (s *Server) deckMetrics(w http.ResponseWriter, r *http.Request) {
	id := deckID(r)
	metrics, err := s.store.DeckMetrics(r.Context(), id)
	if err != nil {
		writeReadError(w, r, err)
		return
	}
	writeJSON(w, r, 200, map[string]any{"deck_id": id, "metrics": metrics})
}

func (s *Server) deckComposition(w http.ResponseWriter, r *http.Request) {
	composition, err := s.store.DeckComposition(r.Context(), deckID(r))
	if err != nil {
		writeReadError(w, r, err)
		return
	}
	writeJSON(w, r, 200, composition)
}

func (s *Server) rankings(w http.ResponseWriter, r *http.Request) {
	page, size, ok := pagination(w, r)
	if !ok {
		return
	}
	sort := store.DeckSort(r.URL.Query().Get("by"))
	if sort == "" {
		sort = store.SortRating
	}
	if sort != store.SortRating && sort != store.SortStrength && sort != store.SortLikes {
		writeError(w, r, 400, "invalid_parameter", "by должен быть rating, strength или likes")
		return
	}
	items, total, err := s.store.Rankings(r.Context(), sort, size, (page-1)*size)
	if err != nil {
		writeReadError(w, r, err)
		return
	}
	writePage(w, r, items, page, size, total)
}

func (s *Server) matchupHeroes(w http.ResponseWriter, r *http.Request) {
	heroes, err := s.store.MatchupHeroes(r.Context())
	if err != nil {
		writeReadError(w, r, err)
		return
	}
	writeJSON(w, r, 200, map[string]any{"items": heroes})
}

func (s *Server) matchups(w http.ResponseWriter, r *http.Request) {
	minGames, err := parseNonNegativeInt(r, "min_games", 0, 100000)
	if err != nil {
		writeError(w, r, http.StatusBadRequest, "invalid_parameter", err.Error())
		return
	}
	matrix, err := s.store.MatchupMatrix(r.Context(), minGames)
	if err != nil {
		writeReadError(w, r, err)
		return
	}
	writeJSON(w, r, 200, matrix)
}

func (s *Server) statistics(w http.ResponseWriter, r *http.Request) {
	stats, err := s.store.CatalogStats(r.Context())
	if err != nil {
		writeReadError(w, r, err)
		return
	}
	writeJSON(w, r, 200, stats)
}

func writeReadError(w http.ResponseWriter, r *http.Request, err error) {
	if errors.Is(err, store.ErrDeckNotFound) {
		writeError(w, r, 404, "deck_not_found", "Колода не найдена")
		return
	}
	writeError(w, r, 500, "internal_error", "Ошибка чтения базы")
}

func decodeBody(w http.ResponseWriter, r *http.Request, v any) bool {
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		writeError(w, r, 400, "invalid_json", "Некорректное JSON-тело: "+err.Error())
		return false
	}
	return true
}
