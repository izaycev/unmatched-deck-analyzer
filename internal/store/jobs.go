package store

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

// Job — надёжно сохраняемая асинхронная задача.
type Job struct {
	ID          string
	Type        string
	Status      string
	Progress    int
	Attempts    int
	MaxAttempts int
	Error       string
	CreatedAt   time.Time
	StartedAt   *time.Time
	FinishedAt  *time.Time
	AvailableAt time.Time
}

const (
	JobQueued    = "queued"
	JobRunning   = "running"
	JobSucceeded = "succeeded"
	JobFailed    = "failed"
)

func NewJobID() string {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return fmt.Sprintf("%x", time.Now().UnixNano())
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%08x-%04x-%04x-%04x-%012x",
		b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

// CreateJob добавляет задачу с защитой от дублирующего активного запуска.
func (s *Store) CreateJob(ctx context.Context, typ string) (*Job, error) {
	job := &Job{ID: NewJobID(), Type: typ, Status: JobQueued, Progress: 0, Attempts: 0, MaxAttempts: 3, CreatedAt: time.Now().UTC(), AvailableAt: time.Now().UTC()}
	err := s.db.QueryRow(ctx, `INSERT INTO jobs(id,type,status,max_attempts,created_at,available_at)
		VALUES($1,$2,$3,$4,$5,$6)
		RETURNING id::text,type,status,progress,attempts,max_attempts,COALESCE(error,''),created_at,available_at`,
		job.ID, job.Type, job.Status, job.MaxAttempts, job.CreatedAt, job.AvailableAt).
		Scan(&job.ID, &job.Type, &job.Status, &job.Progress, &job.Attempts, &job.MaxAttempts, &job.Error, &job.CreatedAt, &job.AvailableAt)
	if err != nil {
		if isUniqueViolation(err) {
			return nil, fmt.Errorf("активная задача типа %s уже существует", typ)
		}
		return nil, err
	}
	return job, nil
}

func isUniqueViolation(err error) bool {
	var pgErr interface{ SQLState() string }
	if errors.As(err, &pgErr) && pgErr.SQLState() == "23505" {
		return true
	}
	return false
}

func (s *Store) GetJob(ctx context.Context, id string) (*Job, error) {
	row := s.db.QueryRow(ctx, `SELECT id::text,type,status,progress,attempts,max_attempts,COALESCE(error,''),
		created_at,started_at,finished_at,available_at FROM jobs WHERE id=$1::uuid`, id)
	var j Job
	err := row.Scan(&j.ID, &j.Type, &j.Status, &j.Progress, &j.Attempts, &j.MaxAttempts, &j.Error,
		&j.CreatedAt, &j.StartedAt, &j.FinishedAt, &j.AvailableAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	return &j, err
}

// ClaimJob atomically claims a recoverable job with SKIP LOCKED and a lease.
func (s *Store) ClaimJob(ctx context.Context, owner string, lease time.Duration) (*Job, error) {
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var j Job
	err = tx.QueryRow(ctx, `SELECT id::text,type,status,progress,attempts,max_attempts,COALESCE(error,''),
		created_at,started_at,finished_at,available_at
		FROM jobs
		WHERE (status='queued' AND available_at<=now())
			OR (status='running' AND lease_until IS NOT NULL AND lease_until<now())
		ORDER BY created_at ASC
		FOR UPDATE SKIP LOCKED
		LIMIT 1`).Scan(&j.ID, &j.Type, &j.Status, &j.Progress, &j.Attempts, &j.MaxAttempts, &j.Error,
		&j.CreatedAt, &j.StartedAt, &j.FinishedAt, &j.AvailableAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}

	j.Status = JobRunning
	j.Attempts++
	if err := tx.QueryRow(ctx, `UPDATE jobs SET status='running', attempts=$2, started_at=COALESCE(started_at,now()),
		lease_owner=$3, lease_until=now()+$4::interval, progress=GREATEST(progress,1)
		WHERE id=$1::uuid
		RETURNING started_at`, j.ID, j.Attempts, owner, lease.String()).Scan(&j.StartedAt); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return &j, nil
}

func (s *Store) SetJobProgress(ctx context.Context, id string, progress int, owner string) error {
	if progress < 0 {
		progress = 0
	}
	if progress > 100 {
		progress = 100
	}
	_, err := s.db.Exec(ctx, `UPDATE jobs SET progress=$2, lease_until=now()+interval '2 minutes'
		WHERE id=$1::uuid AND status='running' AND lease_owner=$3`, id, progress, owner)
	return err
}

func (s *Store) FinishJob(ctx context.Context, id string, owner string, errText string) error {
	if errText == "" {
		_, err := s.db.Exec(ctx, `UPDATE jobs SET status='succeeded', progress=100, error=NULL,
			finished_at=now(), lease_owner=NULL, lease_until=NULL
			WHERE id=$1::uuid AND status='running' AND lease_owner=$2`, id, owner)
		return err
	}
	return s.retryOrFailJob(ctx, id, owner, errText)
}

func (s *Store) retryOrFailJob(ctx context.Context, id, owner, errText string) error {
	row := s.db.QueryRow(ctx, `UPDATE jobs
		SET status=CASE WHEN attempts < max_attempts THEN 'queued' ELSE 'failed' END,
			available_at=CASE WHEN attempts < max_attempts THEN now()+interval '5 seconds' ELSE available_at END,
			error=$3, finished_at=CASE WHEN attempts >= max_attempts THEN now() ELSE NULL END,
			lease_owner=NULL, lease_until=NULL
		WHERE id=$1::uuid AND status='running' AND lease_owner=$2
		RETURNING status`, id, owner, errText)
	var status string
	return row.Scan(&status)
}
