package cli

import (
	"fmt"

	"github.com/spf13/cobra"
)

// Команды следующих фаз. Пока сообщают, в какой фазе появятся.

func notYet(phase int) func(*cobra.Command, []string) error {
	return func(*cobra.Command, []string) error {
		return fmt.Errorf("команда появится в фазе %d", phase)
	}
}

func newCrawlCmd(_ *app) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "crawl",
		Short: "Собрать колоды с сайта в SQLite (фаза 1)",
		RunE:  notYet(1),
	}
	cmd.Flags().Int("limit", 0, "собрать не больше N колод (для пробного запуска)")
	return cmd
}

func newAnalyzeCmd(_ *app) *cobra.Command {
	return &cobra.Command{Use: "analyze", Short: "Посчитать метрики и сравнения (фаза 3)", RunE: notYet(3)}
}

func newReportCmd(_ *app) *cobra.Command {
	return &cobra.Command{Use: "report", Short: "Построить HTML-отчёт (фаза 4)", RunE: notYet(4)}
}

func newExportCmd(_ *app) *cobra.Command {
	return &cobra.Command{Use: "export", Short: "Выгрузить CSV/XLSX (фаза 4)", RunE: notYet(4)}
}

func newAllCmd(_ *app) *cobra.Command {
	return &cobra.Command{Use: "all", Short: "crawl + analyze + report + export", RunE: notYet(4)}
}
