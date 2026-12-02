// Package app содержит сценарии сбора и анализа, общие для CLI и фоновых задач.
package app

import (
	"log/slog"

	"umatch/internal/config"
	"umatch/internal/crawler"
	"umatch/internal/httpc"
	"umatch/internal/store"
)

type Service struct {
	cfg config.Config
	log *slog.Logger
}

func New(cfg config.Config, log *slog.Logger) *Service {
	return &Service{cfg: cfg, log: log}
}

// HTTPClient создаёт клиент с общими ограничениями для запросов к источнику.
func (a *Service) HTTPClient() *httpc.Client {
	return httpc.New(httpc.Options{
		UserAgent:  a.cfg.FullUserAgent(),
		RatePerSec: a.cfg.RatePerSec,
		MaxRetries: a.cfg.MaxRetries,
		Timeout:    a.cfg.HTTPTimeout,
		Logger:     a.log,
	})
}

func (a *Service) Crawler(st *store.Store, options crawler.Options) *crawler.Crawler {
	if options.PerPage == 0 {
		options.PerPage = a.cfg.PerPage
	}
	options.ListRetries = 1 // После повтора сборщик уменьшает размер страницы.
	options.ListTimeout = a.cfg.HTTPTimeout
	options.UserAgent = a.cfg.FullUserAgent()
	options.Logger = a.log
	return crawler.New(st, a.HTTPClient(), a.cfg.TrimmedBaseURL(), options)
}
