package app

import (
	"context"
	"fmt"
	"strings"
	"time"

	"umatch/internal/analysis"
	"umatch/internal/parse"
	"umatch/internal/store"
)

func (a *Service) Analyze(ctx context.Context, configDir string) (*analysis.Result, error) {
	cfg, err := analysis.LoadConfig(configDir)
	if err != nil {
		return nil, err
	}
	st, err := store.Open(ctx, a.cfg.DatabaseURL)
	if err != nil {
		return nil, err
	}
	defer func() { _ = st.Close() }()
	start := time.Now()
	decks, err := st.LoadDecks(ctx)
	if err != nil {
		return nil, err
	}
	if len(decks) == 0 {
		return nil, fmt.Errorf("база пуста: сначала соберите колоды (umatch crawl)")
	}
	wins, err := st.OfficialWinRates(ctx, parse.OfficialPrefix)
	if err != nil {
		return nil, err
	}
	a.log.Info("анализ", "колод", len(decks), "настройки", strings.Join(cfg.Sources, ", "))
	res := analysis.Run(decks, wins, cfg, time.Now())
	if err := analysis.Save(ctx, st, res); err != nil {
		return nil, fmt.Errorf("запись результатов: %w", err)
	}
	a.log.Info("анализ сохранён", "за", time.Since(start).Round(time.Millisecond))
	return res, nil
}
