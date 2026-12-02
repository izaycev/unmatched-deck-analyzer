package store

import (
	"context"
	"errors"
	"time"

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

var ErrJobAlreadyActive = errors.New("активная задача этого типа уже существует")

const jobColumns = "id::text,type,status,progress,attempts,created_at,started_at,finished_at,COALESCE(error,'')"

func scanJob(row pgx.Row) (Job, error) {
	var job Job
	err := row.Scan(&job.ID, &job.Type, &job.Status, &job.Progress, &job.Attempts,
		&job.CreatedAt, &job.StartedAt, &job.FinishedAt, &job.Error)
	return job, err
}

func (s *Store) ListJobs(ctx context.Context) ([]Job, error) {
	rows, err := s.db.Query(ctx, `SELECT `+jobColumns+` FROM jobs
		ORDER BY (status IN ('queued','running')) DESC, created_at DESC, id DESC LIMIT 20`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (Job, error) { return scanJob(row) })
}

func (s *Store) CreateJob(ctx context.Context, id, kind string) (Job, error) {
	job := Job{ID: id, Type: kind, Status: "queued", CreatedAt: time.Now().UTC()}
	_, err := s.db.Exec(ctx, `INSERT INTO jobs(id,type,status,progress,attempts,max_attempts,created_at,available_at)
		VALUES($1::uuid,$2,'queued',0,0,3,$3,$3)`, job.ID, job.Type, job.CreatedAt)
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return Job{}, ErrJobAlreadyActive
	}
	return job, err
}

func (s *Store) GetJob(ctx context.Context, id string) (*Job, error) {
	job, err := scanJob(s.db.QueryRow(ctx, `SELECT `+jobColumns+` FROM jobs WHERE id=$1::uuid`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	return &job, err
}

// ClaimJob резервирует одну задачу и обновляет её аренду в той же транзакции.
func (s *Store) ClaimJob(ctx context.Context, owner string, lease time.Duration) (*Job, error) {
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var id string
	err = tx.QueryRow(ctx, `SELECT id::text FROM jobs
		WHERE (status='queued' AND available_at<=now())
		   OR (status='running' AND lease_until IS NOT NULL AND lease_until<now())
		ORDER BY created_at
		FOR UPDATE SKIP LOCKED
		LIMIT 1`).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}

	job, err := scanJob(tx.QueryRow(ctx, `UPDATE jobs
		SET status='running',attempts=attempts+1,started_at=COALESCE(started_at,now()),
			lease_owner=$2,lease_until=now()+$3::interval,progress=GREATEST(progress,1)
		WHERE id=$1::uuid RETURNING `+jobColumns, id, owner, lease.String()))
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return &job, nil
}

func (s *Store) FinishJob(ctx context.Context, id, owner, errText string) error {
	if errText == "" {
		_, err := s.db.Exec(ctx, `UPDATE jobs SET status='succeeded',progress=100,error=NULL,
			finished_at=now(),lease_owner=NULL,lease_until=NULL
			WHERE id=$1::uuid AND status='running' AND lease_owner=$2`, id, owner)
		return err
	}
	_, err := s.db.Exec(ctx, `UPDATE jobs
		SET status=CASE WHEN attempts<max_attempts THEN 'queued' ELSE 'failed' END,
			available_at=CASE WHEN attempts<max_attempts THEN now()+interval '5 seconds' ELSE available_at END,
			finished_at=CASE WHEN attempts>=max_attempts THEN now() ELSE NULL END,
			error=$3,lease_owner=NULL,lease_until=NULL
		WHERE id=$1::uuid AND status='running' AND lease_owner=$2`, id, owner, errText)
	return err
}
