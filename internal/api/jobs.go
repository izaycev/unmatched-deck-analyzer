package api

import (
	"context"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
)

type Job struct {
	ID         string     `json:"id"`
	Type       string     `json:"type"`
	Status     string     `json:"status"`
	CreatedAt  time.Time  `json:"created_at"`
	StartedAt  *time.Time `json:"started_at,omitempty"`
	FinishedAt *time.Time `json:"finished_at,omitempty"`
	Error      string     `json:"error,omitempty"`
}

func (s *Server) createJob(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Type string `json:"type"`
	}
	if !decodeBody(w, r, &body) {
		return
	}
	if body.Type != "analyze" && body.Type != "crawl" {
		writeError(w, r, 400, "invalid_parameter", "type должен быть analyze или crawl")
		return
	}

	s.jobMu.RLock()
	runner := s.jobRunners[body.Type]
	s.jobMu.RUnlock()
	if runner == nil {
		writeError(w, r, 409, "job_runner_unavailable", "Обработчик задачи не настроен")
		return
	}

	job := &Job{ID: newID(), Type: body.Type, Status: "queued", CreatedAt: time.Now().UTC()}
	s.jobMu.Lock()
	s.jobs[job.ID] = job
	s.jobMu.Unlock()

	go func() {
		now := time.Now().UTC()
		s.jobMu.Lock()
		job.Status = "running"
		job.StartedAt = &now
		s.jobMu.Unlock()
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
		defer cancel()
		if err := runner(ctx); err != nil {
			s.jobMu.Lock()
			job.Status = "failed"
			job.Error = err.Error()
			finished := time.Now().UTC()
			job.FinishedAt = &finished
			s.jobMu.Unlock()
			return
		}
		s.jobMu.Lock()
		job.Status = "succeeded"
		finished := time.Now().UTC()
		job.FinishedAt = &finished
		s.jobMu.Unlock()
	}()
	writeJSON(w, r, 202, job)
}

func (s *Server) getJob(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	s.jobMu.RLock()
	job := s.jobs[id]
	s.jobMu.RUnlock()
	if job == nil {
		writeError(w, r, 404, "job_not_found", "Задача не найдена")
		return
	}
	writeJSON(w, r, 200, job)
}
