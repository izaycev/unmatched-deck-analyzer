package cli

import (
	"context"
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"umatch/internal/analysis"
	"umatch/internal/parse"
	"umatch/internal/store"
)

func newAnalyzeCmd(a *app) *cobra.Command {
	var configDir string
	var top int
	cmd := &cobra.Command{
		Use:   "analyze",
		Short: "Посчитать метрики, сравнить с официальными героями, оценить силу и проверить данные",
		Long: `Считает для каждой колоды метрики (состав, значения, бойцы, эффекты по словарю),
z-score относительно официальных героев и выбросы, ближайшего официального героя,
группы версий одного героя, байесовский рейтинг по лайкам, эвристическую «оценку силы»
и проверки качества данных. Результаты записываются в базу (таблицы deck_metrics,
deck_scores, outliers, quality_issues, hero_groups, metric_defs).

Словарь эффектов и веса оценки силы — в configs/keywords.toml и configs/scoring.toml.
«Оценка силы» — эвристика по параметрам колоды, а не результат реальных партий.`,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return a.analyze(cmd.Context(), configDir, top)
		},
	}
	cmd.Flags().StringVar(&configDir, "config-dir", "configs", "каталог с keywords.toml и scoring.toml (нет файлов — встроенные)")
	cmd.Flags().IntVar(&top, "top", 10, "сколько колод показать в топах")
	return cmd
}

func (a *app) analyze(ctx context.Context, configDir string, top int) error {
	cfg, err := analysis.LoadConfig(configDir)
	if err != nil {
		return err
	}
	st, err := store.Open(ctx, a.cfg.DBPath)
	if err != nil {
		return err
	}
	defer func() { _ = st.Close() }()
	start := time.Now()
	decks, err := st.LoadDecks(ctx)
	if err != nil {
		return err
	}
	if len(decks) == 0 {
		return fmt.Errorf("база пуста: сначала соберите колоды (umatch crawl)")
	}
	wins, err := st.OfficialWinRates(ctx, parse.OfficialPrefix)
	if err != nil {
		return err
	}
	a.log.Info("анализ", "колод", len(decks), "настройки", strings.Join(cfg.Sources, ", "))
	res := analysis.Run(decks, wins, cfg, time.Now())
	if err := analysis.Save(ctx, st, res); err != nil {
		return fmt.Errorf("запись результатов: %w", err)
	}
	a.log.Info("анализ сохранён", "за", time.Since(start).Round(time.Millisecond))
	printAnalysis(res, top)
	return nil
}

var issueLabels = map[string]string{
	"missing_hero":         "нет героя",
	"missing_hp":           "не указано здоровье героя",
	"missing_move":         "не указано движение",
	"missing_field":        "пустые поля",
	"no_cards":             "нет карт",
	"no_texts":             "нет текстов карт",
	"language_unsupported": "язык не поддержан словарём эффектов",
	"unrecognized_fighter": "карта: боец не распознан",
	"guessed_fighter":      "карта: боец угадан (отнесена к герою)",
	"unknown_type":         "карта: неизвестный тип",
	"non_numeric_value":    "карта: значение не число",
	"not_30_cards":         "в колоде не 30 карт",
	"incomplete_official":  "неполная официальная колода",
	"unreleased":           "набор ещё не вышел",
	"extra_fighters":       "есть доп. бойцы или формы",
	"duplicate_content":    "дубликат по содержимому",
	"duplicate_name":       "то же название у того же автора",
	"missing":              "пропала с сайта",
	"bad_date":             "не разобрана дата",
	"parse_warning":        "прочие замечания разбора",
}

func printAnalysis(res *analysis.Result, top int) {
	var fan, off, withOutliers int
	issues := map[string]int{}
	for _, d := range res.Decks {
		if d.Deck.IsOfficial {
			off++
		} else {
			fan++
			if len(d.Outliers) > 0 {
				withOutliers++
			}
		}
		seen := map[string]bool{}
		for _, is := range d.Issues {
			if !seen[is.Kind] {
				issues[is.Kind]++
				seen[is.Kind] = true
			}
		}
	}
	fmt.Printf("\nАнализ готов: колод %d (фанатских %d, официальных %d), эталон — %d официальных колод.\n",
		len(res.Decks), fan, off, len(res.BaselineIDs))
	if len(res.BaselineIDs) == 0 {
		fmt.Println("⚠ Нет официальных колод в базе: сравнение и оценка силы не посчитаны. Запустите «umatch official».")
	}

	sc := res.StrengthCorr
	fmt.Println("\n«Оценка силы» — эвристика по параметрам колоды, а не результат реальных партий.")
	if sc.N >= 5 {
		fmt.Printf("Проверка на официальных героях (%d героев, у каждого ≥ %d партий на сайте): связь оценки с долей побед ρ = %+.2f (Спирмен), r = %+.2f (Пирсон).\n",
			sc.N, res.Config.Scoring.Validation.MinGames, sc.Spearman, sc.Pearson)
		var hints []string
		n := 0
		fmt.Print("Сильнее всего с победами связаны: ")
		for _, c := range res.Correlations {
			if n < 5 {
				if n > 0 {
					fmt.Print("; ")
				}
				fmt.Printf("%s (ρ = %+.2f)", c.Label, c.Spearman)
				n++
			}
			if c.Weight != 0 && math.Abs(c.Spearman) >= 0.2 && math.Signbit(c.Weight) != math.Signbit(c.Spearman) {
				hints = append(hints, fmt.Sprintf("  • «%s»: вес %+.1f, а у официальных героев связь с победами %+.2f", c.Label, c.Weight, c.Spearman))
			}
		}
		fmt.Println(".")
		if len(hints) > 0 {
			fmt.Println("Возможно, стоит поправить веса в configs/scoring.toml:")
			fmt.Println(strings.Join(hints, "\n"))
		}
	} else {
		fmt.Println("Проверить оценку на реальных партиях не получилось: нет статистики официальных героев (запустите «umatch official»).")
	}

	fmt.Printf("\nПотенциальный дисбаланс (|z| > %.1f хотя бы по одной метрике): %d фанатских колод из %d.\n",
		res.Config.Scoring.Outliers.ZThreshold, withOutliers, fan)

	if len(issues) > 0 {
		fmt.Println("\nПроверки качества данных (колод):")
		kinds := make([]string, 0, len(issues))
		for k := range issues {
			kinds = append(kinds, k)
		}
		sort.Slice(kinds, func(i, j int) bool { return issues[kinds[i]] > issues[kinds[j]] })
		for _, k := range kinds {
			label := issueLabels[k]
			if label == "" {
				label = k
			}
			fmt.Printf("  %-40s %d\n", label, issues[k])
		}
	}

	fans := make([]*analysis.DeckResult, 0, fan)
	for _, d := range res.Decks {
		if !d.Deck.IsOfficial {
			fans = append(fans, d)
		}
	}
	printTop("по оценке силы (эвристика)", fans, top, func(d *analysis.DeckResult) (float64, bool) {
		if d.Strength == nil {
			return 0, false
		}
		return *d.Strength, true
	}, func(d *analysis.DeckResult) string {
		s := fmt.Sprintf("сила %+.2f", *d.Strength)
		if d.StrengthPct != nil {
			s += fmt.Sprintf(", сильнее %.0f%% официальных", *d.StrengthPct)
		}
		if d.NearestName != "" {
			s += ", похожа на " + d.NearestName
		}
		return s
	})
	minLikes := res.Config.Scoring.Rating.MinLikesForTop
	printTop("по байесовскому рейтингу (лайки в год со сглаживанием)", fans, top, func(d *analysis.DeckResult) (float64, bool) {
		if d.Rating == nil || d.Likes < minLikes {
			return 0, false
		}
		return *d.Rating, true
	}, func(d *analysis.DeckResult) string {
		return fmt.Sprintf("%.1f в год (лайков %d за %.1f г.)", *d.Rating, d.Likes, d.ExposureYears)
	})

	if len(res.Groups) > 0 {
		fmt.Printf("\nГрупп версий одного героя: %d. Крупнейшие: ", len(res.Groups))
		for i, g := range res.Groups {
			if i == 5 {
				break
			}
			if i > 0 {
				fmt.Print(", ")
			}
			fmt.Printf("%s ×%d", g.Name, g.Fan)
			if g.Official != "" {
				fmt.Print(" (+ официальный)")
			}
		}
		fmt.Println(".")
	}
	fmt.Println("\nПодробности — в таблицах базы (deck_scores, outliers, quality_issues, hero_groups); отчёт и Excel — в фазе 4.")
}

func printTop(title string, decks []*analysis.DeckResult, n int, key func(*analysis.DeckResult) (float64, bool), line func(*analysis.DeckResult) string) {
	type kv struct {
		d *analysis.DeckResult
		v float64
	}
	var xs []kv
	for _, d := range decks {
		if v, ok := key(d); ok {
			xs = append(xs, kv{d, v})
		}
	}
	if len(xs) == 0 || n <= 0 {
		return
	}
	sort.SliceStable(xs, func(i, j int) bool { return xs[i].v > xs[j].v })
	fmt.Printf("\nТоп-%d фанатских колод %s:\n", min(n, len(xs)), title)
	for i, x := range xs {
		if i == n {
			break
		}
		fmt.Printf("  %2d. %s (%s) — %s\n", i+1, x.d.Deck.Name, x.d.Deck.Author, line(x.d))
	}
}
