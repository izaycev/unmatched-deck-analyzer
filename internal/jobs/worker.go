// Package jobs выполняет фоновые задачи из очереди PostgreSQL.
package jobs

import (
	"context"
	"crypto/rand"
	"log/slog"
	"time"

	"umatch/internal/store"
)

const (
	Analyze = "analyze"
	Crawl   = "crawl"
)

// Runners содержит обработчики задач и заполняется при запуске сервера.
type Runners map[string]func(context.Context) error

func Run(ctx context.Context, st *store.Store, log *slog.Logger, runners Runners) {
	owner := "umatch-api-" + rand.Text()
	for ctx.Err() == nil {
		job, err := st.ClaimJob(ctx, owner, 2*time.Minute)
		if err != nil {
			if ctx.Err() == nil {
				log.Error("ошибка получения задачи", "err", err)
			}
		} else if job != nil {
			run(ctx, st, log, owner, runners[job.Type], job.ID)
		}

		select {
		case <-ctx.Done():
			return
		case <-time.After(time.Second):
		}
	}
}

func run(ctx context.Context, st *store.Store, log *slog.Logger, owner string, runner func(context.Context) error, id string) {
	message := "обработчик задачи не настроен"
	if runner != nil {
		jobCtx, cancel := context.WithTimeout(ctx, 30*time.Minute)
		err := runner(jobCtx)
		cancel()
		message = ""
		if err != nil {
			message = err.Error()
		}
	}
	if err := st.FinishJob(ctx, id, owner, message); err != nil && ctx.Err() == nil {
		log.Error("ошибка завершения задачи", "id", id, "err", err)
	}
}
