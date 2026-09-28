package store

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

// Статусы запуска сбора.
const (
	RunRunning = "running" // идёт или был прерван — следующий запуск продолжит
	RunDone    = "done"
	RunLimited = "limited" // остановлен по --limit
	RunFailed  = "failed"
)

// Run — запуск сборщика и его прогресс.
type Run struct {
	ID            int64
	Kind          string
	Mode          string
	Status        string
	StartedAt     time.Time
	PerPage       int
	NextOffset    int
	Pages         int
	TotalReported int
	Seen          int
	New           int
	Updated       int
	Unchanged     int
	Duplicates    int
	Errors        int
	Missing       int
	Message       string
}

// ActiveRun возвращает незавершённый запуск указанного вида (или nil).
func (s *Store) ActiveRun(ctx context.Context, kind string) (*Run, error) {
	row := s.db.QueryRowContext(ctx, `SELECT id, kind, mode, status, started_at, per_page, next_offset, pages,
		COALESCE(total_reported, 0), seen, new, updated, unchanged, duplicates, errors, missing, COALESCE(message, '')
		FROM crawl_runs WHERE kind = ? AND status = ? ORDER BY id DESC LIMIT 1`, kind, RunRunning)
	var r Run
	var started string
	err := row.Scan(&r.ID, &r.Kind, &r.Mode, &r.Status, &started, &r.PerPage, &r.NextOffset, &r.Pages,
		&r.TotalReported, &r.Seen, &r.New, &r.Updated, &r.Unchanged, &r.Duplicates, &r.Errors, &r.Missing, &r.Message)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	r.StartedAt, _ = time.Parse(time.RFC3339, started)
	return &r, nil
}

// CreateRun создаёт запуск.
func (s *Store) CreateRun(ctx context.Context, r *Run) error {
	r.Status = RunRunning
	res, err := s.db.ExecContext(ctx, `INSERT INTO crawl_runs(kind, mode, status, started_at, per_page, next_offset)
		VALUES(?,?,?,?,?,?)`, r.Kind, r.Mode, r.Status, r.StartedAt.UTC().Format(time.RFC3339), r.PerPage, r.NextOffset)
	if err != nil {
		return err
	}
	r.ID, err = res.LastInsertId()
	return err
}

// SaveRun сохраняет прогресс запуска внутри транзакции (вместе с данными страницы).
func (t *Tx) SaveRun(ctx context.Context, r *Run) error {
	_, err := t.tx.ExecContext(ctx, `UPDATE crawl_runs SET mode=?, status=?, per_page=?, next_offset=?, pages=?,
		total_reported=?, seen=?, new=?, updated=?, unchanged=?, duplicates=?, errors=?, missing=?, message=? WHERE id=?`,
		r.Mode, r.Status, r.PerPage, r.NextOffset, r.Pages, r.TotalReported, r.Seen, r.New, r.Updated, r.Unchanged,
		r.Duplicates, r.Errors, r.Missing, nullStr(r.Message), r.ID)
	return err
}

// FinishRun завершает запуск с указанным статусом.
func (s *Store) FinishRun(ctx context.Context, r *Run, status, message string, now time.Time) error {
	r.Status, r.Message = status, message
	tx, err := s.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := tx.SaveRun(ctx, r); err != nil {
		return err
	}
	if _, err := tx.tx.ExecContext(ctx, "UPDATE crawl_runs SET finished_at = ? WHERE id = ?", now.UTC().Format(time.RFC3339), r.ID); err != nil {
		return err
	}
	if status != RunRunning {
		// Список встреченных колод больше не нужен.
		if _, err := tx.tx.ExecContext(ctx, "DELETE FROM crawl_seen WHERE run_id = ?", r.ID); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// MarkMissing помечает фанатские колоды, которых не было в полном проходе списка.
// Вызывается только после полного прохода. Возвращает число новых пропавших колод.
func (s *Store) MarkMissing(ctx context.Context, runID int64, now time.Time) (int, error) {
	res, err := s.db.ExecContext(ctx, `UPDATE decks SET missing_since = ?
		WHERE source = 'fan' AND missing_since IS NULL
		AND id NOT IN (SELECT deck_id FROM crawl_seen WHERE run_id = ?)`, now.UTC().Format(time.RFC3339), runID)
	if err != nil {
		return 0, err
	}
	n, err := res.RowsAffected()
	return int(n), err
}

// Counts — сводка по базе.
type Counts struct {
	Decks, Fan, Official, Missing, Authors, Cards int
}

// Counts считает колоды и карты в базе.
func (s *Store) Counts(ctx context.Context) (Counts, error) {
	var c Counts
	err := s.db.QueryRowContext(ctx, `SELECT COUNT(*),
		COALESCE(SUM(source = 'fan'), 0), COALESCE(SUM(source = 'official'), 0),
		COALESCE(SUM(missing_since IS NOT NULL), 0), COUNT(DISTINCT author) FROM decks`).
		Scan(&c.Decks, &c.Fan, &c.Official, &c.Missing, &c.Authors)
	if err != nil {
		return c, err
	}
	err = s.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM cards").Scan(&c.Cards)
	return c, err
}
