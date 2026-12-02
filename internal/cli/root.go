// Package cli — команды umatch: recon, crawl, analyze, report, export, all.
package cli

import (
	"context"
	"fmt"
	"log/slog"
	"os"

	"github.com/spf13/cobra"

	"umatch/internal/config"
	"umatch/internal/httpc"
	"umatch/internal/logx"
)

// app — общее состояние команд: конфигурация и логгер.
type app struct {
	envFile  string
	logLevel string
	cfg      config.Config
	log      *slog.Logger
	closeLog func() error
}

// NewRootCmd собирает дерево команд.
func NewRootCmd() *cobra.Command {
	a := &app{}
	root := &cobra.Command{
		Use:   "unmatched-deck-analyzer",
		Short: "Сбор и анализ баланса фанатских колод Unmatched с unmatched.cards",
		Long: `Unmatched Deck Analyzer собирает колоды с unmatched.cards в локальную базу PostgreSQL,
сравнивает их с официальными героями и строит отчёты.

Проект для личного анализа: не публикуйте собранные колоды и не делайте из них зеркало сайта.`,
		Version:       config.Version,
		SilenceUsage:  true,
		SilenceErrors: true,
		PersistentPreRunE: func(cmd *cobra.Command, _ []string) error {
			return a.init()
		},
		PersistentPostRunE: func(*cobra.Command, []string) error {
			if a.closeLog != nil {
				return a.closeLog()
			}
			return nil
		},
	}
	root.PersistentFlags().StringVar(&a.envFile, "env-file", ".env", "файл с настройками (если существует)")
	root.PersistentFlags().StringVar(&a.logLevel, "log-level", "", "уровень логов: debug|info|warn|error (перекрывает UMATCH_LOG_LEVEL)")

	root.AddCommand(newReconCmd(a))
	root.AddCommand(newCrawlCmd(a))
	root.AddCommand(newOfficialCmd(a))
	root.AddCommand(newAnalyzeCmd(a))
	root.AddCommand(newReportCmd(a))
	root.AddCommand(newExportCmd(a))
	root.AddCommand(newAllCmd(a))
	root.AddCommand(newServeCmd(a))
	return root
}

func (a *app) init() error {
	cfg, err := config.Load(a.envFile)
	if err != nil {
		return fmt.Errorf("ошибка в настройках: %w", err)
	}
	if a.logLevel != "" {
		cfg.LogLevel = a.logLevel
	}
	log, closeFn, err := logx.Setup(cfg.LogDir, cfg.LogLevel, os.Stderr)
	if err != nil {
		return err
	}
	a.cfg, a.log, a.closeLog = cfg, log, closeFn
	return nil
}

// httpClient создаёт вежливый HTTP-клиент по настройкам.
func (a *app) httpClient() *httpc.Client {
	return httpc.New(httpc.Options{
		UserAgent:  a.cfg.FullUserAgent(),
		RatePerSec: a.cfg.RatePerSec,
		MaxRetries: a.cfg.MaxRetries,
		Timeout:    a.cfg.HTTPTimeout,
		Logger:     a.log,
	})
}

// Execute запускает CLI и возвращает код выхода.
func Execute(ctx context.Context) int {
	root := NewRootCmd()
	if err := root.ExecuteContext(ctx); err != nil {
		fmt.Fprintln(os.Stderr, "ошибка:", err)
		return 1
	}
	return 0
}
