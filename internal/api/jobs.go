package api

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

type Job struct {
	ID         string     `json:"id"`
	Type       string     `json:"type"`
	Status     string     `json:"status"`
	Progress   int        `json:"progress"`
	Attempts   int        `json:"attempts"`
	CreatedAt  time.Time  `json:"created_at"`
	StartedAt  *time.Time `json:"started_at,omitempty"`
	FinishedAt *time.Time `json:"finished_at,omitempty"`
	Error      string     `json:"error,omitempty"`
}

const jobColumns = "id::text,type,status,progress,attempts,created_at,started_at,finished_at,COALESCE(error,'')"

func scanJob(row pgx.Row) (Job, error) {
	var j Job
	err := row.Scan(&j.ID, &j.Type, &j.Status, &j.Progress, &j.Attempts,
		&j.CreatedAt, &j.StartedAt, &j.FinishedAt, &j.Error)
	return j, err
}

func (s *Server) listJobs(w http.ResponseWriter, r *http.Request) {
	rows, err := s.db.Query(r.Context(), `SELECT `+jobColumns+` FROM jobs
		ORDER BY (status IN ('queued','running')) DESC, created_at DESC, id DESC LIMIT 20`)
	if err != nil {
		writeError(w, r, 500, "internal_error", "Не удалось прочитать список задач")
		return
	}
	items, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (Job, error) { return scanJob(row) })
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
	if body.Type != "analyze" && body.Type != "crawl" {
		writeError(w, r, http.StatusBadRequest, "invalid_parameter", "type должен быть analyze или crawl")
		return
	}

	s.jobMu.RLock()
	_, configured := s.jobRunners[body.Type]
	s.jobMu.RUnlock()
	if !configured {
		writeError(w, r, http.StatusConflict, "job_runner_unavailable", "Обработчик задачи не настроен")
		return
	}

	job := &Job{ID: newID(), Type: body.Type, Status: "queued", Progress: 0, Attempts: 0, CreatedAt: time.Now().UTC()}
	_, err := s.db.Exec(r.Context(), `INSERT INTO jobs(id,type,status,progress,attempts,max_attempts,created_at,available_at)
		VALUES($1::uuid,$2,'queued',0,0,3,$3,$3)`, job.ID, job.Type, job.CreatedAt)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			writeError(w, r, http.StatusConflict, "job_already_active", "Активная задача этого типа уже существует")
			return
		}
		writeError(w, r, http.StatusInternalServerError, "internal_error", "Не удалось создать задачу")
		return
	}
	writeJSON(w, r, http.StatusAccepted, job)
}

func (s *Server) getJob(w http.ResponseWriter, r *http.Request) {
	job, err := s.readJob(r.Context(), chi.URLParam(r, "id"))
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

func (s *Server) readJob(ctx context.Context, id string) (*Job, error) {
	j, err := scanJob(s.db.QueryRow(ctx, `SELECT `+jobColumns+` FROM jobs WHERE id=$1::uuid`, id))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	return &j, nil
}

// StartJobWorker запускает отдельный воркер PostgreSQL-очереди.
func (s *Server) StartJobWorker(ctx context.Context, owner string) {
	go func() {
		for {
			job, err := s.claimJob(ctx, owner)
			if err == nil && job != nil {
				s.executeJob(ctx, owner, job)
			} else if err != nil {
				s.log.Error("ошибка получения задачи", "err", err)
			}
			select {
			case <-ctx.Done():
				return
			case <-time.After(time.Second):
			}
		}
	}()
}

func (s *Server) claimJob(ctx context.Context, owner string) (*Job, error) {
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var j Job
	err = tx.QueryRow(ctx, `SELECT id::text,type,status,progress,attempts,created_at,started_at,finished_at,COALESCE(error,'')
		FROM jobs
		WHERE (status='queued' AND available_at<=now())
		   OR (status='running' AND lease_until IS NOT NULL AND lease_until<now())
		ORDER BY created_at
		FOR UPDATE SKIP LOCKED
		LIMIT 1`).Scan(&j.ID, &j.Type, &j.Status, &j.Progress, &j.Attempts, &j.CreatedAt, &j.StartedAt, &j.FinishedAt, &j.Error)
	if err != nil {
		if err.Error() == "no rows in result set" {
			return nil, nil
		}
		return nil, err
	}

	j.Status = "running"
	j.Attempts++
	err = tx.QueryRow(ctx, `UPDATE jobs
		SET status='running',attempts=$2,started_at=COALESCE(started_at,now()),lease_owner=$3,
			lease_until=now()+interval '2 minutes',progress=GREATEST(progress,1)
		WHERE id=$1::uuid
		RETURNING started_at`, j.ID, j.Attempts, owner).Scan(&j.StartedAt)
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return &j, nil
}

func (s *Server) executeJob(ctx context.Context, owner string, job *Job) {
	s.jobMu.RLock()
	runner := s.jobRunners[job.Type]
	s.jobMu.RUnlock()
	if runner == nil {
		_ = s.finishJob(ctx, job, owner, "обработчик задачи не настроен")
		return
	}

	jobCtx, cancel := context.WithTimeout(ctx, 30*time.Minute)
	defer cancel()
	if err := runner(jobCtx); err != nil {
		_ = s.finishJob(ctx, job, owner, err.Error())
		return
	}
	_ = s.finishJob(ctx, job, owner, "")
}

func (s *Server) finishJob(ctx context.Context, job *Job, owner, errText string) error {
	if errText == "" {
		_, err := s.db.Exec(ctx, `UPDATE jobs SET status='succeeded',progress=100,error=NULL,
			finished_at=now(),lease_owner=NULL,lease_until=NULL
			WHERE id=$1::uuid AND status='running' AND lease_owner=$2`, job.ID, owner)
		return err
	}

	var status string
	err := s.db.QueryRow(ctx, `UPDATE jobs
		SET status=CASE WHEN attempts<max_attempts THEN 'queued' ELSE 'failed' END,
			available_at=CASE WHEN attempts<max_attempts THEN now()+interval '5 seconds' ELSE available_at END,
			finished_at=CASE WHEN attempts>=max_attempts THEN now() ELSE NULL END,
			error=$3,lease_owner=NULL,lease_until=NULL
		WHERE id=$1::uuid AND status='running' AND lease_owner=$2
		RETURNING status`, job.ID, owner, errText).Scan(&status)
	return err
}
