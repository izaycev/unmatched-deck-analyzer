package app

import (
	"context"
	"errors"
	"time"

	"umatch/internal/crawler"
	"umatch/internal/store"
)

// officialMaxAge — как часто crawl обновляет официальные колоды сам.
const officialMaxAge = 7 * 24 * time.Hour

// Crawl запускает сборщик. withOfficial — обновить официальные колоды,
// если они старше недели (3 запроса).
func (a *Service) Crawl(ctx context.Context, o crawler.Options, withOfficial bool) (*crawler.Summary, error) {
	st, err := store.Open(ctx, a.cfg.DatabaseURL)
	if err != nil {
		return nil, err
	}
	defer func() { _ = st.Close() }()
	c := a.Crawler(st, o)

	if withOfficial && len(o.IDs) == 0 {
		due, err := c.OfficialDue(ctx, officialMaxAge)
		if err != nil {
			return nil, err
		}
		if due {
			if _, err := c.Official(ctx, a.cfg.OfficialDir); err != nil {
				if ctx.Err() != nil {
					return nil, err
				}
				// Официальные колоды не должны мешать сбору фанатских.
				a.log.Warn("официальные колоды не обновлены", "err", err)
			}
		}
	}

	a.log.Info("сбор колод", "db", a.cfg.DatabaseURL, "rate", a.cfg.RatePerSec, "limit", o.Limit)
	sum, err := c.Run(ctx)
	if errors.Is(err, context.Canceled) {
		return sum, errors.New("сбор прерван; прогресс сохранён — повторный запуск продолжит с того же места")
	}
	return sum, err
}
