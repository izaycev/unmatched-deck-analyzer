// Package export выгружает результаты в Excel (один файл, несколько листов) и CSV (файл на лист).
package export

import (
	"context"
	"encoding/csv"
	"fmt"
	"github.com/jackc/pgx/v5/pgtype"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"time"

	"umatch/internal/analysis"
	"umatch/internal/results"
	"umatch/internal/store"
	"umatch/internal/xlsx"
)

// Column — столбец таблицы: ключ для CSV, заголовок для Excel, ширина.
type Column struct {
	Key   string
	Title string
	Width float64
}

// Files — что получилось.
type Files struct {
	XLSX string
	CSV  []string
	Rows map[string]int
}

// sink пишет строки одной таблицы сразу в CSV и в лист Excel.
type sink struct {
	csvFile *os.File
	csv     *csv.Writer
	sheet   *xlsx.Sheet
	rows    int
}

func (s *sink) row(vals ...any) error {
	if s.sheet != nil {
		if err := s.sheet.Row(vals...); err != nil {
			return err
		}
	}
	if s.csv != nil {
		rec := make([]string, len(vals))
		for i, v := range vals {
			rec[i] = csvValue(v)
		}
		if err := s.csv.Write(rec); err != nil {
			return err
		}
	}
	s.rows++
	return nil
}

func (s *sink) close() error {
	if s.csv == nil {
		return nil
	}
	s.csv.Flush()
	if err := s.csv.Error(); err != nil {
		return err
	}
	return s.csvFile.Close()
}

func csvValue(v any) string {
	switch t := v.(type) {
	case nil:
		return ""
	case string:
		return t
	case bool:
		if t {
			return "1"
		}
		return "0"
	case int:
		return strconv.Itoa(t)
	case int64:
		return strconv.FormatInt(t, 10)
	case float64:
		if math.IsNaN(t) || math.IsInf(t, 0) {
			return ""
		}
		return strconv.FormatFloat(t, 'f', -1, 64)
	}
	return fmt.Sprint(v)
}

// Options — куда писать.
type Options struct {
	OutDir   string // out/
	XLSXName string // umatch.xlsx
	CSV      bool   // писать ли CSV в out/csv/
	XLSX     bool   // писать ли Excel
}

// Run выгружает результаты анализа.
func Run(ctx context.Context, st *store.Store, d *results.Data, o Options) (*Files, error) {
	if o.XLSXName == "" {
		o.XLSXName = "umatch.xlsx"
	}
	files := &Files{Rows: map[string]int{}}
	csvDir := filepath.Join(o.OutDir, "csv")
	if err := os.MkdirAll(o.OutDir, 0o755); err != nil {
		return nil, err
	}
	if o.CSV {
		if err := os.MkdirAll(csvDir, 0o755); err != nil {
			return nil, err
		}
	}
	var xw *xlsx.Writer
	var xf *os.File
	var tmp string
	if o.XLSX {
		files.XLSX = filepath.Join(o.OutDir, o.XLSXName)
		tmp = files.XLSX + ".tmp"
		f, err := os.Create(tmp)
		if err != nil {
			return nil, err
		}
		xf = f
		xw = xlsx.New(f)
	}
	fail := func(err error) (*Files, error) {
		if xf != nil {
			_ = xf.Close()
			_ = os.Remove(tmp)
		}
		return nil, err
	}

	open := func(name, title string, cols []Column) (*sink, error) {
		s := &sink{}
		if o.CSV {
			p := filepath.Join(csvDir, name+".csv")
			f, err := os.Create(p)
			if err != nil {
				return nil, err
			}
			// BOM — чтобы Excel сразу открыл UTF-8 (кириллицу) правильно.
			if _, err := f.WriteString("\ufeff"); err != nil {
				return nil, err
			}
			s.csvFile, s.csv = f, csv.NewWriter(f)
			keys := make([]string, len(cols))
			for i, c := range cols {
				keys[i] = c.Key
			}
			if err := s.csv.Write(keys); err != nil {
				return nil, err
			}
			files.CSV = append(files.CSV, p)
		}
		if xw != nil {
			titles := make([]string, len(cols))
			widths := make([]float64, len(cols))
			for i, c := range cols {
				titles[i], widths[i] = c.Title, c.Width
			}
			sh, err := xw.NewSheet(title, titles, widths)
			if err != nil {
				return nil, err
			}
			s.sheet = sh
		}
		return s, nil
	}
	tables := []struct {
		name, title string
		fn          func(context.Context, *store.Store, *results.Data, opener) (int, error)
	}{
		{"decks", "decks", writeDecks},
		{"cards", "cards", writeCards},
		{"metrics", "metrics", writeMetrics},
		{"outliers", "outliers", writeOutliers},
		{"versions", "versions", writeVersions},
		{"quality", "quality", writeQuality},
		{"metric_defs", "metric_defs", writeMetricDefs},
		{"about", "about", writeAbout},
	}
	for _, t := range tables {
		n, err := t.fn(ctx, st, d, func(cols []Column) (*sink, error) { return open(t.name, t.title, cols) })
		if err != nil {
			return fail(fmt.Errorf("лист %s: %w", t.name, err))
		}
		files.Rows[t.name] = n
	}
	if xw != nil {
		if err := xw.Close(); err != nil {
			return fail(err)
		}
		if err := xf.Close(); err != nil {
			return fail(err)
		}
		if err := os.Rename(tmp, files.XLSX); err != nil {
			return nil, err
		}
	}
	return files, nil
}

// opener открывает таблицу (CSV-файл и лист Excel) с указанными столбцами.
type opener = func([]Column) (*sink, error)

func nf(v pgtype.Float8) any {
	if !v.Valid {
		return nil
	}
	return v.Float64
}

// nfr — число с округлением до n знаков.
func nfr(v pgtype.Float8, n int) any {
	if !v.Valid {
		return nil
	}
	return round(v.Float64, n)
}

func ni(v pgtype.Int8) any {
	if !v.Valid {
		return nil
	}
	return v.Int64
}

func nz(s string) any {
	if s == "" {
		return nil
	}
	return s
}

func date(s string) any {
	if len(s) >= 10 {
		return s[:10]
	}
	return nz(s)
}

func writeDecks(_ context.Context, _ *store.Store, d *results.Data, open opener) (int, error) {
	cols := []Column{
		{"id", "ID", 12}, {"name", "Колода", 32}, {"author", "Автор", 18}, {"source", "Источник", 10},
		{"is_baseline", "Эталон", 8}, {"language", "Язык", 7}, {"tags", "Теги", 30}, {"set", "Набор", 24},
		{"version", "Версия", 12}, {"created", "Создана", 11}, {"updated", "Обновлена", 11}, {"first_published", "Опубликована", 12},
		{"likes", "Лайки", 8}, {"cards_total", "Карт", 7}, {"hero", "Герой", 24}, {"hero_hp", "Здоровье", 9},
		{"hero_qty", "Фигурок героя", 8}, {"hero_move", "Движение", 9}, {"hero_ranged", "Дальний бой", 9}, {"sidekicks", "Помощники", 28},
		{"strength", "Оценка силы (эвристика)", 12}, {"strength_pct", "Сильнее % официальных", 12}, {"strength_rank", "Место по силе", 10},
		{"rating", "Рейтинг (лайков/год, байес)", 12}, {"rating_rank", "Место по рейтингу", 10}, {"likes_per_year", "Лайков в год", 10},
		{"exposure_years", "Лет на сайте", 9}, {"nearest_official", "Ближайший официальный", 22}, {"nearest_distance", "Расстояние", 9},
		{"group", "Группа версий", 18}, {"outliers", "Выбросов", 8}, {"issues", "Проблем данных", 8},
		{"games", "Партий (офиц.)", 9}, {"win_rate", "Доля побед (офиц.)", 10}, {"missing_since", "Пропала с сайта", 12}, {"url", "Ссылка", 40},
	}
	s, err := open(cols)
	if err != nil {
		return 0, err
	}
	for _, x := range d.Decks {
		if err := s.row(x.ID, x.Name, nz(x.Author), x.Source, x.IsBaseline, nz(x.Language), nz(x.Tags), nz(x.SetName),
			nz(x.VersionName), date(x.Created), date(x.Updated), date(x.FirstPublished), x.Likes, x.TotalCards,
			nz(x.Hero), ni(x.HeroHP), x.HeroQty, ni(x.HeroMove), x.HeroRanged, nz(x.Sidekicks),
			nfr(x.Strength, 3), nfr(x.StrengthPct, 1), ni(x.StrengthRank), nfr(x.Rating, 3), ni(x.RatingRank), nfr(x.LikesPerYear, 3),
			nfr(x.ExposureYears, 2), nz(x.NearestName), nfr(x.NearestDist, 3), nz(x.GroupKey), x.Outliers, x.Issues,
			ni(x.Games), nfr(x.WinRate, 4), date(x.MissingSince), x.URL); err != nil {
			return 0, err
		}
	}
	return s.rows, s.close()
}

func writeCards(ctx context.Context, st *store.Store, _ *results.Data, open opener) (int, error) {
	cols := []Column{
		{"deck_id", "ID колоды", 12}, {"deck_name", "Колода", 28}, {"idx", "№", 5}, {"title", "Карта", 26}, {"type", "Тип", 10},
		{"value", "Значение", 9}, {"value_raw", "Значение (текст)", 9}, {"boost", "Boost", 7}, {"quantity", "Копий", 7},
		{"character_name", "Боец на карте", 16}, {"available_to", "Кому доступна", 10}, {"fighter", "Сопоставлено с", 18},
		{"basic_text", "Эффект", 40}, {"immediate_text", "Сразу", 40}, {"during_text", "Во время боя", 40},
		{"after_text", "После боя", 40}, {"is_extra", "Вне колоды", 8}, {"image_url", "Картинка", 30},
	}
	s, err := open(cols)
	if err != nil {
		return 0, err
	}
	err = results.EachCard(ctx, st, func(c results.Card) error {
		return s.row(c.DeckID, c.DeckName, c.Index+1, c.Title, c.Type, ni(c.Value), nz(c.ValueRaw), ni(c.Boost), c.Quantity,
			nz(c.CharacterName), c.AvailableTo, nz(c.Fighter), nz(c.Basic), nz(c.Immediate), nz(c.During), nz(c.After),
			c.Extra, nz(c.ImageURL))
	})
	if err != nil {
		return 0, err
	}
	return s.rows, s.close()
}

// writeMetrics — широкая таблица: колода × метрики (значения), затем z-score метрик с эталоном.
func writeMetrics(_ context.Context, _ *store.Store, d *results.Data, open opener) (int, error) {
	cols := []Column{{"deck_id", "ID", 12}, {"name", "Колода", 28}, {"source", "Источник", 10}, {"is_baseline", "Эталон", 8}}
	var zIdx []int
	for _, m := range d.Metrics {
		cols = append(cols, Column{m.Key, m.Label, 11})
	}
	for i, m := range d.Metrics {
		if m.BaselineN > 0 && m.Group != "особая способность" {
			zIdx = append(zIdx, i)
			cols = append(cols, Column{"z_" + m.Key, "z: " + m.Label, 9})
		}
	}
	s, err := open(cols)
	if err != nil {
		return 0, err
	}
	for _, x := range d.Decks {
		vals := []any{x.ID, x.Name, x.Source, x.IsBaseline}
		for _, v := range x.Values {
			vals = append(vals, round(v, 4))
		}
		for _, i := range zIdx {
			vals = append(vals, round(x.Z[i], 3))
		}
		if err := s.row(vals...); err != nil {
			return 0, err
		}
	}
	return s.rows, s.close()
}

func round(v float64, n int) float64 {
	if math.IsNaN(v) {
		return v
	}
	p := math.Pow(10, float64(n))
	return math.Round(v*p) / p
}

func writeOutliers(_ context.Context, _ *store.Store, d *results.Data, open opener) (int, error) {
	cols := []Column{
		{"deck_id", "ID", 12}, {"name", "Колода", 28}, {"author", "Автор", 16}, {"source", "Источник", 10},
		{"metric", "Метрика", 16}, {"label", "Подпись", 26}, {"value", "Значение", 9}, {"z", "z", 7},
		{"official_pct", "Перцентиль среди официальных", 12}, {"reason", "Причина", 90},
	}
	s, err := open(cols)
	if err != nil {
		return 0, err
	}
	labels := map[string]string{}
	for _, m := range d.Metrics {
		labels[m.Key] = m.Label
	}
	list := append([]results.Outlier(nil), d.Outliers...)
	sort.SliceStable(list, func(i, j int) bool {
		a, b := d.ByID[list[i].DeckID], d.ByID[list[j].DeckID]
		if a != nil && b != nil && a.Outliers != b.Outliers {
			return a.Outliers > b.Outliers
		}
		if list[i].DeckID != list[j].DeckID {
			return list[i].DeckID < list[j].DeckID
		}
		return math.Abs(list[i].Z) > math.Abs(list[j].Z)
	})
	for _, o := range list {
		x := d.ByID[o.DeckID]
		name, author, src := "", "", ""
		if x != nil {
			name, author, src = x.Name, x.Author, x.Source
		}
		if err := s.row(o.DeckID, name, nz(author), src, o.Metric, labels[o.Metric], round(o.Value, 3), round(o.Z, 2), nfr(o.Pct, 1), o.Reason); err != nil {
			return 0, err
		}
	}
	return s.rows, s.close()
}

// writeVersions — версии одного героя рядом, с отклонением силы от медианы группы.
func writeVersions(_ context.Context, _ *store.Store, d *results.Data, open opener) (int, error) {
	cols := []Column{
		{"group", "Группа", 18}, {"group_name", "Герой", 22}, {"fan_versions", "Фанатских версий", 9}, {"deck_id", "ID", 12},
		{"name", "Колода", 28}, {"author", "Автор", 16}, {"is_official", "Официальная", 9},
		{"hero_hp", "Здоровье", 8}, {"hero_move", "Движение", 8}, {"hero_ranged", "Дальний бой", 8},
		{"sidekick_hp_total", "Здоровье помощников", 9}, {"attack_avg", "Средняя атака", 8}, {"defense_avg", "Средняя защита", 8},
		{"boost_avg", "Средний boost", 8}, {"cards_total", "Карт", 6}, {"strength", "Оценка силы", 9},
		{"strength_vs_median", "Сила − медиана группы", 10}, {"likes", "Лайки", 7}, {"rating", "Рейтинг", 8},
		{"updated", "Обновлена", 11}, {"outliers", "Выбросов", 8}, {"url", "Ссылка", 40},
	}
	s, err := open(cols)
	if err != nil {
		return 0, err
	}
	for _, g := range d.GroupList() {
		var strengths []float64
		fan := 0
		for _, m := range g {
			if x := d.ByID[m.DeckID]; x != nil && x.Strength.Valid && !x.IsOfficial() {
				strengths = append(strengths, x.Strength.Float64)
			}
			if !m.IsOfficial {
				fan++
			}
		}
		med := math.NaN()
		if len(strengths) > 0 {
			med = analysis.Median(strengths)
		}
		for _, m := range g {
			x := d.ByID[m.DeckID]
			if x == nil {
				continue
			}
			metric := func(k string) any {
				if v, _, ok := d.Metric(x, k); ok {
					return round(v, 3)
				}
				return nil
			}
			delta := any(nil)
			if x.Strength.Valid && !math.IsNaN(med) {
				delta = round(x.Strength.Float64-med, 3)
			}
			if err := s.row(m.Key, m.Name, fan, x.ID, x.Name, nz(x.Author), m.IsOfficial, ni(x.HeroHP), ni(x.HeroMove), x.HeroRanged,
				metric("sidekick_hp_total"), metric("attack_avg"), metric("defense_avg"), metric("boost_avg"), x.TotalCards,
				nfr(x.Strength, 3), delta, x.Likes, nfr(x.Rating, 3), date(x.Updated), x.Outliers, x.URL); err != nil {
				return 0, err
			}
		}
	}
	return s.rows, s.close()
}

func writeQuality(_ context.Context, _ *store.Store, d *results.Data, open opener) (int, error) {
	cols := []Column{{"deck_id", "ID", 12}, {"name", "Колода", 28}, {"source", "Источник", 10}, {"kind", "Вид", 20},
		{"kind_label", "Проблема", 32}, {"detail", "Подробности", 90}, {"url", "Ссылка", 40}}
	s, err := open(cols)
	if err != nil {
		return 0, err
	}
	for _, is := range d.Issues {
		x := d.ByID[is.DeckID]
		name, src, url := "", "", ""
		if x != nil {
			name, src, url = x.Name, x.Source, x.URL
		}
		if err := s.row(is.DeckID, name, src, is.Kind, results.IssueLabel(is.Kind), nz(is.Detail), url); err != nil {
			return 0, err
		}
	}
	return s.rows, s.close()
}

func writeMetricDefs(_ context.Context, _ *store.Store, d *results.Data, open opener) (int, error) {
	cols := []Column{{"key", "Метрика", 22}, {"label", "Подпись", 36}, {"group", "Группа", 16}, {"baseline_n", "Эталон: колод", 9},
		{"baseline_mean", "Эталон: среднее", 10}, {"baseline_sd", "Эталон: разброс", 10}, {"baseline_min", "Эталон: мин", 9},
		{"baseline_max", "Эталон: макс", 9}, {"weight", "Вес в оценке силы", 9}, {"win_spearman", "Связь с победами (Спирмен)", 11},
		{"win_pearson", "Связь с победами (Пирсон)", 11}, {"win_n", "Героев в проверке", 9}}
	s, err := open(cols)
	if err != nil {
		return 0, err
	}
	for _, m := range d.Metrics {
		if err := s.row(m.Key, m.Label, m.Group, m.BaselineN, nfr(m.Mean, 3), nfr(m.SD, 3), nfr(m.Min, 3), nfr(m.Max, 3), nf(m.Weight),
			nfr(m.WinSpearman, 3), nfr(m.WinPearson, 3), m.WinN); err != nil {
			return 0, err
		}
	}
	return s.rows, s.close()
}

func writeAbout(_ context.Context, _ *store.Store, d *results.Data, open opener) (int, error) {
	s, err := open([]Column{{"key", "Параметр", 34}, {"value", "Значение", 110}})
	if err != nil {
		return 0, err
	}
	fan, off := 0, 0
	for _, x := range d.Decks {
		if x.IsOfficial() {
			off++
		} else {
			fan++
		}
	}
	rows := [][2]any{
		{"Выгрузка создана", time.Now().Format("2006-01-02 15:04")},
		{"Анализ выполнен", d.Run.CreatedAt.Local().Format("2006-01-02 15:04")},
		{"Колод всего", len(d.Decks)},
		{"Фанатских колод", fan},
		{"Официальных колод", off},
		{"Эталон (полные официальные колоды)", d.Run.Baseline},
		{"Средний темп лайков, лайков в год", round(d.Run.PriorRate, 3)},
		{"Связь оценки силы с долей побед официальных героев (Спирмен)", nfr(d.Run.StrengthSpearman, 3)},
		{"Героев в проверке оценки силы", d.Run.StrengthN},
		{"Настройки анализа", d.Run.ConfigSources},
		{"Важно", "«Оценка силы» — эвристика по параметрам колоды, а не результат реальных партий. Методика — docs/analysis.md."},
		{"Данные", "Собрано с unmatched.cards для личного анализа. Не публикуйте колоды и не делайте из них зеркало сайта."},
	}
	for _, r := range rows {
		if err := s.row(r[0], r[1]); err != nil {
			return 0, err
		}
	}
	return s.rows, s.close()
}
