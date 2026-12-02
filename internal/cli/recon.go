package cli

import (
	"errors"
	"fmt"
	"path/filepath"
	"time"

	"github.com/spf13/cobra"

	"umatch/internal/config"
	"umatch/internal/httpc"
	"umatch/internal/recon"
)

func newReconCmd(a *app) *cobra.Command {
	var (
		pages       []string
		deckIDs     []string
		listPath    string
		noBrowser   bool
		headful     bool
		noScroll    bool
		fixtures    string
		report      string
		pageTimeout time.Duration
		maxExtra    int
	)
	cmd := &cobra.Command{
		Use:   "recon",
		Short: "Разведка сайта: запись сетевых запросов, проверка API и robots.txt → docs/recon.md",
		Long: `Открывает страницы сайта в headless Chrome/Chromium и записывает все сетевые запросы,
затем проверяет, работают ли найденные API-эндпоинты напрямую без браузера.

Сырые ответы сохраняются в <data>/recon/, фикстуры для тестов — в testdata/fixtures/,
автоматический раздел отчёта — в docs/recon.md (ручной текст файла сохраняется).
Если сайт показывает капчу или проверку браузера, разведка останавливается.`,
		RunE: func(cmd *cobra.Command, _ []string) error {
			o := recon.Options{
				BaseURL:     a.cfg.TrimmedBaseURL(),
				UserAgent:   a.cfg.FullUserAgent(),
				Pages:       pages,
				DeckIDs:     deckIDs,
				ListPath:    listPath,
				UseBrowser:  !noBrowser,
				RawDir:      filepath.Join(a.cfg.DataDir, "recon"),
				FixturesDir: fixtures,
				ReportPath:  report,
				Logger:      a.log,
				Browser: recon.BrowserOptions{
					ChromePath:  a.cfg.ChromePath,
					Headful:     headful,
					PageTimeout: pageTimeout,
					IdleTime:    2 * time.Second,
					Pause:       time.Duration(float64(time.Second) / a.cfg.RatePerSec),
					Scroll:      !noScroll,
					UATag:       "umatch-recon/" + config.Version,
				},
				MaxExtraProbes: maxExtra,
			}
			res, err := recon.Run(cmd.Context(), o, a.workflows.HTTPClient())
			if res != nil {
				a.log.Info("разведка завершена",
					"pages", len(res.Pages), "endpoints", len(res.Endpoints), "probes", len(res.Probes),
					"backend", res.BackendHints, "report", report)
			}
			if errors.Is(err, httpc.ErrBlocked) {
				return fmt.Errorf("%w. Отчёт сохранён в %s", err, report)
			}
			return err
		},
	}
	f := cmd.Flags()
	f.StringSliceVar(&pages, "page", recon.DefaultPages, "страницы для открытия в браузере (можно повторять)")
	f.StringSliceVar(&deckIDs, "deck", recon.DefaultDeckIDs, "ID тестовых колод для прямых запросов к API")
	f.StringVar(&listPath, "list-path", recon.DefaultListPath, "адрес списка колод, если браузер не подскажет свой; {page} — номер страницы")
	f.BoolVar(&noBrowser, "no-browser", false, "не запускать браузер, только прямые запросы к API")
	f.BoolVar(&headful, "headful", false, "показывать окно браузера")
	f.BoolVar(&noScroll, "no-scroll", false, "не прокручивать страницы вниз (прокрутка помогает найти подгрузку списка)")
	f.StringVar(&fixtures, "fixtures", filepath.Join("testdata", "fixtures"), "каталог для фикстур тестов (пусто — не сохранять)")
	f.StringVar(&report, "report", filepath.Join("docs", "recon.md"), "файл отчёта")
	f.DurationVar(&pageTimeout, "page-timeout", 60*time.Second, "сколько ждать загрузку одной страницы")
	f.IntVar(&maxExtra, "max-extra", 6, "сколько других найденных эндпоинтов API проверить напрямую")
	return cmd
}
