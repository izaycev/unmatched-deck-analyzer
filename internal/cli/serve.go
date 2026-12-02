package cli

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/spf13/cobra"

	"umatch/internal/api"
	"umatch/internal/crawler"
	"umatch/internal/jobs"
	"umatch/internal/store"
)

func newServeCmd(a *app) *cobra.Command {
	var addr string
	cmd := &cobra.Command{
		Use:   "serve",
		Short: "Запустить HTTP REST API",
		RunE: func(cmd *cobra.Command, _ []string) error {
			if addr != "" {
				a.cfg.HTTPAddr = addr
			}
			return a.serve(cmd.Context())
		},
	}
	cmd.Flags().StringVar(&addr, "addr", "", "адрес сервера, например 127.0.0.1:8080")
	return cmd
}

func (a *app) serve(ctx context.Context) error {
	st, err := store.Open(ctx, a.cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer func() { _ = st.Close() }()

	runners := jobs.Runners{
		jobs.Analyze: func(ctx context.Context) error {
			_, err := a.workflows.Analyze(ctx, "configs")
			return err
		},
		jobs.Crawl: func(ctx context.Context) error {
			_, err := a.workflows.Crawl(ctx, crawler.Options{}, true)
			return err
		},
	}
	srv := api.New(st, a.log, runners)
	workerCtx, stopWorker := context.WithCancel(ctx)
	workerDone := make(chan struct{})
	go func() {
		defer close(workerDone)
		jobs.Run(workerCtx, st, a.log, runners)
	}()
	defer func() {
		stopWorker()
		<-workerDone
	}()

	httpServer := &http.Server{
		Addr:         a.cfg.HTTPAddr,
		Handler:      srv.Handler(),
		ReadTimeout:  a.cfg.HTTPReadTimeout,
		WriteTimeout: a.cfg.HTTPWriteTimeout,
		IdleTimeout:  a.cfg.HTTPIdleTimeout,
	}

	done := make(chan error, 1)
	go func() {
		a.log.Info("HTTP API запущен", "addr", a.cfg.HTTPAddr)
		done <- httpServer.ListenAndServe()
	}()

	select {
	case err := <-done:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := httpServer.Shutdown(shutdownCtx); err != nil {
			return err
		}
		return nil
	}
}
