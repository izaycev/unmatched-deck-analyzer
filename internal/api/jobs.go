package api

import (
	"errors"
	"net/http"

	"github.com/go-chi/chi/v5"

	"umatch/internal/jobs"
	"umatch/internal/store"
)

func (s *Server) listJobs(w http.ResponseWriter, r *http.Request) {
	items, err := s.store.ListJobs(r.Context())
	if err != nil {
		writeError(w, r, 500, "internal_error", "Не удалось прочитать список задач")
		return
	}
	writeJSON(w, r, 200, map[string]any{"items": items})
}

func (s *Server) createJob(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Type string `json:"type"`
	}
	if !decodeBody(w, r, &body) {
		return
	}
	if body.Type != jobs.Analyze && body.Type != jobs.Crawl {
		writeError(w, r, http.StatusBadRequest, "invalid_parameter", "type должен быть analyze или crawl")
		return
	}
	if s.runners[body.Type] == nil {
		writeError(w, r, http.StatusConflict, "job_runner_unavailable", "Обработчик задачи не настроен")
		return
	}

	job, err := s.store.CreateJob(r.Context(), newID(), body.Type)
	if errors.Is(err, store.ErrJobAlreadyActive) {
		writeError(w, r, http.StatusConflict, "job_already_active", "Активная задача этого типа уже существует")
		return
	}
	if err != nil {
		writeError(w, r, http.StatusInternalServerError, "internal_error", "Не удалось создать задачу")
		return
	}
	writeJSON(w, r, http.StatusAccepted, job)
}

func (s *Server) getJob(w http.ResponseWriter, r *http.Request) {
	job, err := s.store.GetJob(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, r, http.StatusInternalServerError, "internal_error", "Не удалось прочитать задачу")
		return
	}
	if job == nil {
		writeError(w, r, http.StatusNotFound, "job_not_found", "Задача не найдена")
		return
	}
	writeJSON(w, r, http.StatusOK, job)
}
