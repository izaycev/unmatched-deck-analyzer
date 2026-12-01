package cli

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"

	"github.com/spf13/cobra"

	"umatch/internal/crawler"
	"umatch/internal/export"
	"umatch/internal/report"
	"umatch/internal/results"
	"umatch/internal/store"
)

func newReportCmd(a *app) *cobra.Command {
	var out string
	cmd := &cobra.Command{
		Use:   "report",
		Short: "Построить HTML-отчёт одним файлом (работает офлайн)",
		Long: `Строит самодостаточный HTML-отчёт по результатам «umatch analyze»: обзор базы,
распределения метрик (фанатские против официальных), диаграмма «здоровье × средняя атака»,
проверка оценки силы на реальных партиях, топ по байесовскому рейтингу, потенциально
несбалансированные колоды с причинами, версии одного героя и таблица всех колод с поиском.
plotly.js встроен в файл, интернет для просмотра не нужен.`,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if out == "" {
				out = filepath.Join(a.cfg.OutDir, "report.html")
			}
			return a.report(cmd.Context(), out)
		},
	}
	cmd.Flags().StringVar(&out, "out", "", "куда записать отчёт (по умолчанию <UMATCH_OUT_DIR>/report.html)")
	return cmd
}

func newExportCmd(a *app) *cobra.Command {
	var noCSV, noXLSX bool
	cmd := &cobra.Command{
		Use:   "export",
		Short: "Выгрузить результаты в Excel и CSV",
		Long: `Выгружает результаты в <UMATCH_OUT_DIR>/umatch.xlsx (листы decks, cards, metrics, outliers,
versions, quality, metric_defs, about) и те же таблицы в CSV (<UMATCH_OUT_DIR>/csv/*.csv, UTF-8 с BOM).`,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return a.export(cmd.Context(), !noCSV, !noXLSX)
		},
	}
	cmd.Flags().BoolVar(&noCSV, "no-csv", false, "не писать CSV")
	cmd.Flags().BoolVar(&noXLSX, "no-xlsx", false, "не писать Excel")
	return cmd
}

func newAllCmd(a *app) *cobra.Command {
	var (
		limit     int
		full      bool
		noOff     bool
		skipCrawl bool
		configDir string
	)
	cmd := &cobra.Command{
		Use:   "all",
		Short: "Всё сразу: crawl + analyze + report + export",
		Long: `Запускает весь конвейер: сбор колод (и раз в неделю — официальных), анализ, HTML-отчёт и выгрузку.
Если сбор не удался (например, нет сети), анализ и отчёты строятся по уже собранным данным,
а команда в конце сообщает об ошибке сбора.`,
		RunE: func(cmd *cobra.Command, _ []string) error {
			ctx := cmd.Context()
			var crawlErr error
			if !skipCrawl {
				crawlErr = a.crawl(ctx, crawler.Options{Limit: limit, Full: full}, !noOff)
				if crawlErr != nil {
					if ctx.Err() != nil {
						return crawlErr
					}
					a.log.Error("сбор не удался — анализ по уже собранным данным", "err", crawlErr)
				}
			}
			if err := a.analyze(ctx, configDir, 10); err != nil {
				return err
			}
			if err := a.report(ctx, filepath.Join(a.cfg.OutDir, "report.html")); err != nil {
				return err
			}
			if err := a.export(ctx, true, true); err != nil {
				return err
			}
			if crawlErr != nil {
				return fmt.Errorf("отчёты построены, но сбор завершился с ошибкой: %w", crawlErr)
			}
			return nil
		},
	}
	f := cmd.Flags()
	f.IntVar(&limit, "limit", 0, "обработать не больше N колод при сборе")
	f.BoolVar(&full, "full", false, "полный проход списка при сборе")
	f.BoolVar(&noOff, "no-official", false, "не обновлять официальные колоды")
	f.BoolVar(&skipCrawl, "skip-crawl", false, "не собирать, только анализ и отчёты по базе")
	f.StringVar(&configDir, "config-dir", "configs", "каталог с keywords.toml и scoring.toml")
	return cmd
}

func (a *app) loadResults(ctx context.Context) (*store.Store, *results.Data, error) {
	st, err := store.Open(ctx, a.cfg.DatabaseURL)
	if err != nil {
		return nil, nil, err
	}
	d, err := results.Load(ctx, st)
	if err != nil {
		_ = st.Close()
		if errors.Is(err, results.ErrNoAnalysis) {
			return nil, nil, err
		}
		return nil, nil, fmt.Errorf("чтение результатов: %w", err)
	}
	return st, d, nil
}

func (a *app) report(ctx context.Context, out string) error {
	st, d, err := a.loadResults(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = st.Close() }()
	n, err := report.Write(out, d, report.Options{BaseURL: a.cfg.TrimmedBaseURL()})
	if err != nil {
		return fmt.Errorf("отчёт: %w", err)
	}
	a.log.Info("HTML-отчёт готов", "file", out, "size_mb", fmt.Sprintf("%.1f", float64(n)/(1<<20)))
	fmt.Printf("HTML-отчёт: %s (%.1f МБ, открывается без интернета)\n", out, float64(n)/(1<<20))
	return nil
}

func (a *app) export(ctx context.Context, csv, xlsx bool) error {
	st, d, err := a.loadResults(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = st.Close() }()
	files, err := export.Run(ctx, st, d, export.Options{OutDir: a.cfg.OutDir, CSV: csv, XLSX: xlsx})
	if err != nil {
		return fmt.Errorf("выгрузка: %w", err)
	}
	if files.XLSX != "" {
		fmt.Printf("Excel: %s\n", files.XLSX)
	}
	if len(files.CSV) > 0 {
		fmt.Printf("CSV: %s (%d файлов)\n", filepath.Dir(files.CSV[0]), len(files.CSV))
	}
	fmt.Printf("Строк: decks %d, cards %d, metrics %d, outliers %d, versions %d, quality %d\n",
		files.Rows["decks"], files.Rows["cards"], files.Rows["metrics"], files.Rows["outliers"], files.Rows["versions"], files.Rows["quality"])
	a.log.Info("выгрузка готова", "xlsx", files.XLSX, "csv", len(files.CSV))
	return nil
}
