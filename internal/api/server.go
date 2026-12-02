// Package api предоставляет HTTP-доступ к данным и аналитике.
package api

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/jackc/pgx/v5/pgxpool"
)

const requestIDHeader = "X-Request-ID"

type Server struct {
	db         *pgxpool.Pool
	log        *slog.Logger
	jobMu      sync.RWMutex
	jobs       map[string]*Job
	jobRunners map[string]func(context.Context) error
}

func New(db *pgxpool.Pool, log *slog.Logger) *Server {
	if log == nil {
		log = slog.Default()
	}
	return &Server{db: db, log: log, jobs: make(map[string]*Job), jobRunners: make(map[string]func(context.Context) error)}
}

func (s *Server) SetJobRunner(kind string, runner func(context.Context) error) {
	s.jobMu.Lock()
	s.jobRunners[kind] = runner
	s.jobMu.Unlock()
}

func (s *Server) Handler() http.Handler {
	r := chi.NewRouter()
	r.Use(s.requestID, s.logging, middleware.Recoverer)
	r.NotFound(func(w http.ResponseWriter, r *http.Request) {
		writeError(w, r, http.StatusNotFound, "not_found", "Маршрут не найден")
	})

	r.Get("/healthz", s.health)
	r.Get("/readyz", s.ready)
	r.Get("/openapi.yaml", s.openAPI)
	r.Get("/docs", s.swagger)
	r.Get("/swagger", s.swagger)

	r.Route("/api/v1", func(r chi.Router) {
		r.Get("/decks", s.listDecks)
		r.Get("/decks/{id}", s.getDeck)
		r.Get("/decks/{id}/metrics", s.deckMetrics)
		r.Get("/rankings", s.rankings)
		r.Get("/statistics", s.statistics)
		r.Post("/jobs", s.createJob)
		r.Get("/jobs/{id}", s.getJob)
	})
	return r
}

func (s *Server) requestID(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := r.Header.Get(requestIDHeader)
		if id == "" {
			id = newID()
		}
		ctx := context.WithValue(r.Context(), requestIDKey{}, id)
		w.Header().Set(requestIDHeader, id)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func (s *Server) logging(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		started := time.Now()
		ww := middleware.NewWrapResponseWriter(w, r.ProtoMajor)
		next.ServeHTTP(ww, r)
		s.log.Info("http request", "method", r.Method, "path", r.URL.Path, "status", ww.Status(), "duration", time.Since(started).Round(time.Millisecond), "request_id", requestID(r))
	})
}

type requestIDKey struct{}

func requestID(r *http.Request) string {
	if v, ok := r.Context().Value(requestIDKey{}).(string); ok {
		return v
	}
	return ""
}

func newID() string {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return strconv.FormatInt(time.Now().UnixNano(), 36)
	}
	return hex.EncodeToString(b)
}

func writeJSON(w http.ResponseWriter, r *http.Request, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		slog.Warn("json response error", "err", err, "request_id", requestID(r))
	}
}

func writeError(w http.ResponseWriter, r *http.Request, status int, code, message string) {
	writeJSON(w, r, status, map[string]any{"error": map[string]any{
		"code": code, "message": message, "request_id": requestID(r),
	}})
}

func parsePositiveInt(r *http.Request, name string, def, max int) (int, error) {
	v := r.URL.Query().Get(name)
	if v == "" {
		return def, nil
	}
	n, err := strconv.Atoi(v)
	if err != nil || n < 1 || n > max {
		return 0, errors.New("параметр " + name + " должен быть целым числом от 1 до " + strconv.Itoa(max))
	}
	return n, nil
}
