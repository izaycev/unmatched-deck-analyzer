package cli

import (
	"fmt"
	"path/filepath"

	"github.com/spf13/cobra"

	"umatch/internal/crawler"
	"umatch/internal/store"
)

func newOfficialCmd(a *app) *cobra.Command {
	var doc string
	cmd := &cobra.Command{
		Use:   "official",
		Short: "Загрузить официальные колоды (UmDb) и статистику партий → docs/official.md",
		Long: `Загружает официальные колоды из раздела UmDb сайта (/api/db/decks), даты выхода наборов
(/api/db/sets) и статистику партий официальных героев (/api/games/grid) — всего 3 запроса.
Колоды из data/official/*.json заменяют или дополняют данные UmDb.
Список героев с источниками записывается в docs/official.md.

«umatch crawl» делает то же самое сам раз в неделю.`,
		RunE: func(cmd *cobra.Command, _ []string) error {
			ctx := cmd.Context()
			st, err := store.Open(ctx, a.cfg.DatabaseURL)
			if err != nil {
				return err
			}
			defer func() { _ = st.Close() }()
			var o crawler.Options
			a.fillCrawlOptions(&o)
			res, err := crawler.New(st, a.httpClient(), a.cfg.TrimmedBaseURL(), o).Official(ctx, a.cfg.OfficialDir)
			if err != nil {
				return err
			}
			if doc != "" {
				if err := crawler.WriteOfficialDoc(doc, res); err != nil {
					return err
				}
			}
			fmt.Printf("\nОфициальных колод: %d, пригодны как эталон: %d, неполных: %d, пар героев в статистике партий: %d\n",
				len(res.Heroes), res.Complete(), len(res.Heroes)-res.Complete(), res.Matchups)
			if doc != "" {
				fmt.Printf("Список героев с источниками: %s\n", doc)
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&doc, "doc", filepath.Join("docs", "official.md"), "куда записать список героев (пусто — не записывать)")
	return cmd
}
