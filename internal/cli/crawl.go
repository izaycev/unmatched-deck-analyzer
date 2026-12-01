package cli

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"umatch/internal/crawler"
	"umatch/internal/store"
)

func newCrawlCmd(a *app) *cobra.Command {
	var (
		limit   int
		full    bool
		restart bool
		noOff   bool
		perPage int
		ids     []string
	)
	cmd := &cobra.Command{
		Use:   "crawl",
		Short: "Собрать колоды с сайта в PostgreSQL",
		Long: `Собирает фанатские колоды с unmatched.cards в локальную базу (UMATCH_DATABASE_URL).

Колоды берутся постранично из списка /api/decks (он отдаёт колоды целиком),
новые и изменённые — первыми. Первый запуск проходит весь список, следующие —
инкрементальные: останавливаются, когда дальше идут только неизменённые колоды.

Прогресс сохраняется после каждой страницы: если запуск прервать (Ctrl+C, обрыв сети),
следующий «umatch crawl» продолжит с того же места.`,
		Example: `  umatch crawl --limit 20     # пробный запуск: 20 колод
  umatch crawl                # полный сбор или обновление
  umatch crawl --full         # принудительно пройти весь список (обновит лайки у всех)
  umatch crawl --id pWdg --id 42MIJM   # только указанные колоды`,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return a.crawl(cmd.Context(), crawler.Options{Limit: limit, Full: full, Restart: restart, PerPage: perPage, IDs: splitIDs(ids)}, !noOff)
		},
	}
	f := cmd.Flags()
	f.IntVar(&limit, "limit", 0, "обработать не больше N колод (для пробного запуска)")
	f.BoolVar(&full, "full", false, "пройти весь список, а не только новые и изменённые колоды")
	f.BoolVar(&noOff, "no-official", false, "не обновлять официальные колоды (по умолчанию обновляются раз в неделю)")
	f.BoolVar(&restart, "restart", false, "не продолжать прерванный запуск, а начать заново")
	f.IntVar(&perPage, "per-page", 0, "колод на странице списка (по умолчанию UMATCH_PER_PAGE)")
	f.StringSliceVar(&ids, "id", nil, "собрать только эти колоды (id колоды или версии; можно через запятую)")
	return cmd
}

// officialMaxAge — как часто crawl обновляет официальные колоды сам.
const officialMaxAge = 7 * 24 * time.Hour

// crawl запускает сборщик и печатает итог. withOfficial — обновить официальные колоды,
// если они старше недели (3 запроса).
func (a *app) crawl(ctx context.Context, o crawler.Options, withOfficial bool) error {
	st, err := store.Open(ctx, a.cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer func() { _ = st.Close() }()
	a.fillCrawlOptions(&o)
	c := crawler.New(st, a.httpClient(), a.cfg.TrimmedBaseURL(), o)

	if withOfficial && len(o.IDs) == 0 {
		due, err := c.OfficialDue(ctx, officialMaxAge)
		if err != nil {
			return err
		}
		if due {
			if _, err := c.Official(ctx, a.cfg.OfficialDir); err != nil {
				if ctx.Err() != nil {
					return err
				}
				// Официальные колоды не должны мешать сбору фанатских.
				a.log.Warn("официальные колоды не обновлены", "err", err)
			}
		}
	}

	a.log.Info("сбор колод", "db", a.cfg.DatabaseURL, "rate", a.cfg.RatePerSec, "limit", o.Limit)
	sum, err := c.Run(ctx)
	if sum != nil {
		printSummary(sum, err)
	}
	if errors.Is(err, context.Canceled) {
		return errors.New("сбор прерван; прогресс сохранён — повторный запуск продолжит с того же места")
	}
	return err
}

func (a *app) fillCrawlOptions(o *crawler.Options) {
	if o.PerPage == 0 {
		o.PerPage = a.cfg.PerPage
	}
	o.ListRetries = 1 // дальше — уменьшение страницы, а не повтор того же тяжёлого запроса
	o.ListTimeout = a.cfg.HTTPTimeout
	o.UserAgent = a.cfg.FullUserAgent()
	o.Logger = a.log
}

func printSummary(s *crawler.Summary, runErr error) {
	r := s.Run
	mode := map[string]string{crawler.ModeFull: "полный проход", crawler.ModeIncremental: "инкрементальное обновление", crawler.ModeIDs: "выбранные колоды"}[r.Mode]
	status := "завершён"
	switch {
	case runErr != nil:
		status = "остановлен"
	case r.Status == store.RunLimited:
		status = "остановлен по --limit"
	}
	resumed := ""
	if s.Resumed {
		resumed = ", продолжение прерванного"
	}
	fmt.Printf("\nСбор %s (запуск #%d, %s%s, %s)\n", status, r.ID, mode, resumed, s.Duration.Round(time.Second))
	fmt.Printf("  новых: %d, обновлено: %d, без изменений: %d, повторов: %d, ошибок: %d, пропали с сайта: %d\n",
		r.New, r.Updated, r.Unchanged, r.Duplicates, r.Errors, r.Missing)
	if r.TotalReported > 0 && r.Mode != crawler.ModeIDs {
		fmt.Printf("  позиция в списке: %d из %d\n", r.NextOffset, r.TotalReported)
	}
	c := s.Counts
	fmt.Printf("  в базе: %d колод (фанатских %d, официальных %d, пропавших %d), авторов %d, карт %d\n",
		c.Decks, c.Fan, c.Official, c.Missing, c.Authors, c.Cards)
	if r.Message != "" {
		fmt.Printf("  %s\n", r.Message)
	}
}

func splitIDs(in []string) []string {
	var out []string
	for _, s := range in {
		for _, p := range strings.FieldsFunc(s, func(r rune) bool { return r == ',' || r == ' ' }) {
			if p != "" {
				out = append(out, p)
			}
		}
	}
	return out
}
