package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
)

func (s *Server) health(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, r, http.StatusOK, map[string]any{"status": "ok", "time": time.Now().UTC()})
}

func (s *Server) ready(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()
	if err := s.db.Ping(ctx); err != nil {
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

func (s *Server) listDecks(w http.ResponseWriter, r *http.Request) {
	page, err := parsePositiveInt(r, "page", 1, 100000)
	if err != nil {
		writeError(w, r, http.StatusBadRequest, "invalid_parameter", err.Error())
		return
	}
	pageSize, err := parsePositiveInt(r, "page_size", 50, 200)
	if err != nil {
		writeError(w, r, http.StatusBadRequest, "invalid_parameter", err.Error())
		return
	}

	source := r.URL.Query().Get("source")
	if source != "" && source != "fan" && source != "official" {
		writeError(w, r, http.StatusBadRequest, "invalid_parameter", "source должен быть fan или official")
		return
	}
	sort := r.URL.Query().Get("sort")
	if sort == "" {
		sort = "likes"
	}
	sortKeys := map[string]string{"likes": "d.likes", "name": "d.name", "rating": "sc.rating", "strength": "sc.strength", "updated": "d.updated_at"}
	orderBy, ok := sortKeys[sort]
	if !ok {
		writeError(w, r, http.StatusBadRequest, "invalid_parameter", "Недопустимое значение sort")
		return
	}
	direction := "DESC"
	if r.URL.Query().Get("order") == "asc" {
		direction = "ASC"
	}
	if d := r.URL.Query().Get("order"); d != "" && d != "asc" && d != "desc" {
		writeError(w, r, http.StatusBadRequest, "invalid_parameter", "order должен быть asc или desc")
		return
	}

	q := `SELECT d.id, d.name, d.source, COALESCE(d.author,''), COALESCE(d.language,''), d.likes,
		COALESCE(d.total_cards,0), COALESCE(d.updated_at,''), d.url,
		COALESCE(sc.rating,0), sc.rating IS NOT NULL, COALESCE(sc.strength,0), sc.strength IS NOT NULL
		FROM decks d LEFT JOIN deck_scores sc ON sc.deck_id=d.id WHERE 1=1`
	args := []any{}
	if source != "" {
		args = append(args, source)
		q += " AND d.source=$" + strconv.Itoa(len(args))
	}
	if lang := strings.TrimSpace(r.URL.Query().Get("language")); lang != "" {
		args = append(args, lang)
		q += " AND d.language=$" + strconv.Itoa(len(args))
	}
	if search := strings.TrimSpace(r.URL.Query().Get("search")); search != "" {
		args = append(args, "%"+search+"%")
		q += " AND (d.name ILIKE $" + strconv.Itoa(len(args)) + " OR d.author ILIKE $" + strconv.Itoa(len(args)) + ")"
	}

	var total int
	countQ := "SELECT COUNT(*) FROM (" + q + ") q"
	if err := s.db.QueryRow(r.Context(), countQ, args...).Scan(&total); err != nil {
		writeError(w, r, 500, "internal_error", "Ошибка чтения базы")
		return
	}

	q += " ORDER BY " + orderBy + " " + direction + " NULLS LAST, d.id ASC LIMIT $" + strconv.Itoa(len(args)+1) + " OFFSET $" + strconv.Itoa(len(args)+2)
	args = append(args, pageSize, (page-1)*pageSize)
	rows, err := s.db.Query(r.Context(), q, args...)
	if err != nil {
		writeError(w, r, 500, "internal_error", "Ошибка чтения базы")
		return
	}
	defer rows.Close()
	items := []map[string]any{}
	for rows.Next() {
		var id, name, src, author, language, updated, url string
		var likes, totalCards int
		var rating, floatStrength float64
		var ratingOK, strengthOK bool
		if err := rows.Scan(&id, &name, &src, &author, &language, &likes, &totalCards, &updated, &url, &rating, &ratingOK, &floatStrength, &strengthOK); err != nil {
			writeError(w, r, 500, "internal_error", "Ошибка чтения базы")
			return
		}
		items = append(items, map[string]any{"id": id, "name": name, "source": src, "author": author, "language": language, "likes": likes, "total_cards": totalCards, "updated_at": updated, "url": url, "rating": nullable(rating, ratingOK), "strength": nullable(floatStrength, strengthOK)})
	}
	if err := rows.Err(); err != nil {
		writeError(w, r, 500, "internal_error", "Ошибка чтения базы")
		return
	}
	totalPages := (total + pageSize - 1) / pageSize
	writeJSON(w, r, 200, map[string]any{"items": items, "pagination": pageMeta{page, pageSize, total, totalPages}})
}

func nullable(v float64, ok bool) any {
	if ok {
		return v
	}
	return nil
}

func (s *Server) getDeck(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	var name, src, author, language, url, updated, version string
	var likes, totalCards int
	err := s.db.QueryRow(r.Context(), `SELECT name,source,COALESCE(author,''),COALESCE(language,''),likes,
		COALESCE(total_cards,0),COALESCE(updated_at,''),url,COALESCE(version_name,'') FROM decks WHERE id=$1`, id).
		Scan(&name, &src, &author, &language, &likes, &totalCards, &updated, &url, &version)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			writeError(w, r, 404, "deck_not_found", "Колода не найдена")
		} else {
			writeError(w, r, 500, "internal_error", "Ошибка чтения базы")
		}
		return
	}
	writeJSON(w, r, 200, map[string]any{"id": id, "name": name, "source": src, "author": author, "language": language, "likes": likes, "total_cards": totalCards, "updated_at": updated, "url": url, "version_name": version})
}

func (s *Server) deckMetrics(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	var exists int
	if err := s.db.QueryRow(r.Context(), "SELECT COUNT(*) FROM decks WHERE id=$1", id).Scan(&exists); err != nil || exists == 0 {
		writeError(w, r, 404, "deck_not_found", "Колода не найдена")
		return
	}
	rows, err := s.db.Query(r.Context(), `SELECT dm.metric,dm.value,dm.z,dm.pct,COALESCE(md.label,'')
		FROM deck_metrics dm LEFT JOIN metric_defs md ON md.key=dm.metric WHERE dm.deck_id=$1 ORDER BY dm.metric`, id)
	if err != nil {
		writeError(w, r, 500, "internal_error", "Ошибка чтения базы")
		return
	}
	defer rows.Close()
	metrics := []map[string]any{}
	for rows.Next() {
		var key, label string
		var value float64
		var z, pct *float64
		if err := rows.Scan(&key, &value, &z, &pct, &label); err != nil {
			writeError(w, r, 500, "internal_error", "Ошибка чтения базы")
			return
		}
		metrics = append(metrics, map[string]any{"key": key, "label": label, "value": value, "z": z, "percentile": pct})
	}
	writeJSON(w, r, 200, map[string]any{"deck_id": id, "metrics": metrics})
}

func (s *Server) rankings(w http.ResponseWriter, r *http.Request) {
	page, err := parsePositiveInt(r, "page", 1, 100000)
	if err != nil {
		writeError(w, r, 400, "invalid_parameter", err.Error())
		return
	}
	pageSize, err := parsePositiveInt(r, "page_size", 50, 200)
	if err != nil {
		writeError(w, r, 400, "invalid_parameter", err.Error())
		return
	}
	by := r.URL.Query().Get("by")
	if by == "" {
		by = "rating"
	}
	if by != "rating" && by != "strength" && by != "likes" {
		writeError(w, r, 400, "invalid_parameter", "by должен быть rating, strength или likes")
		return
	}
	var col string
	if by == "rating" {
		col = "sc.rating"
	}
	if by == "strength" {
		col = "sc.strength"
	}
	if by == "likes" {
		col = "d.likes"
	}
	var total int
	if err := s.db.QueryRow(r.Context(), "SELECT COUNT(*) FROM decks d LEFT JOIN deck_scores sc ON sc.deck_id=d.id WHERE d.source='fan'").Scan(&total); err != nil {
		writeError(w, r, 500, "internal_error", "Ошибка чтения базы")
		return
	}
	q := `SELECT d.id,d.name,d.likes,COALESCE(sc.rating,0),sc.rating IS NOT NULL,COALESCE(sc.strength,0),sc.strength IS NOT NULL,COALESCE(sc.rating_rank,0),COALESCE(sc.strength_rank,0)
		FROM decks d LEFT JOIN deck_scores sc ON sc.deck_id=d.id WHERE d.source='fan' ORDER BY ` + col + ` DESC NULLS LAST,d.id ASC LIMIT $1 OFFSET $2`
	rows, err := s.db.Query(r.Context(), q, pageSize, (page-1)*pageSize)
	if err != nil {
		writeError(w, r, 500, "internal_error", "Ошибка чтения базы")
		return
	}
	defer rows.Close()
	items := []map[string]any{}
	rank := 0
	for rows.Next() {
		var id, name string
		var likes, rr, sr int
		var rating, strength float64
		var rok, sok bool
		if err := rows.Scan(&id, &name, &likes, &rating, &rok, &strength, &sok, &rr, &sr); err != nil {
			writeError(w, r, 500, "internal_error", "Ошибка чтения базы")
			return
		}
		rank++
		items = append(items, map[string]any{"rank": rank + (page-1)*pageSize, "id": id, "name": name, "likes": likes, "rating": nullable(rating, rok), "strength": nullable(strength, sok), "rating_rank": rr, "strength_rank": sr})
	}
	writeJSON(w, r, 200, map[string]any{"items": items, "pagination": pageMeta{page, pageSize, total, (total + pageSize - 1) / pageSize}})
}

func (s *Server) statistics(w http.ResponseWriter, r *http.Request) {
	var decks, fan, official, missing, authors, cards int
	if err := s.db.QueryRow(r.Context(), `SELECT COUNT(*),COUNT(*) FILTER(WHERE source='fan'),COUNT(*) FILTER(WHERE source='official'),COUNT(*) FILTER(WHERE missing_since IS NOT NULL),COUNT(DISTINCT author) FROM decks`).Scan(&decks, &fan, &official, &missing, &authors); err != nil {
		writeError(w, r, 500, "internal_error", "Ошибка чтения базы")
		return
	}
	if err := s.db.QueryRow(r.Context(), "SELECT COUNT(*) FROM cards").Scan(&cards); err != nil {
		writeError(w, r, 500, "internal_error", "Ошибка чтения базы")
		return
	}
	var analyzed int
	s.db.QueryRow(r.Context(), "SELECT COUNT(*) FROM deck_scores").Scan(&analyzed)
	writeJSON(w, r, 200, map[string]any{"decks": decks, "fan_decks": fan, "official_decks": official, "missing_decks": missing, "authors": authors, "cards": cards, "analyzed_decks": analyzed})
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
