package analysis

import (
	"context"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"umatch/internal/model"
	"umatch/internal/parse"
	"umatch/internal/store"
)

const base = "https://unmatched.cards"

func fixture(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "..", "testdata", "fixtures", name))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func testConfig(t *testing.T) *Config {
	t.Helper()
	cfg, err := LoadConfig(filepath.Join("..", "..", "configs"))
	if err != nil {
		t.Fatal(err)
	}
	return cfg
}

func TestSupplementalOfficialEffects(t *testing.T) {
	cfg := testConfig(t)
	paths, err := filepath.Glob(filepath.Join("..", "..", "data", "official", "*.json"))
	if err != nil {
		t.Fatal(err)
	}
	var count int
	for _, path := range paths {
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		items, err := parse.OfficialDecksList(raw)
		if err != nil {
			t.Fatal(err)
		}
		for _, item := range items {
			d, err := parse.OfficialDeck(item, base, nil)
			if err != nil {
				t.Fatal(err)
			}
			m, _ := DeckMetrics(d, cfg)
			for _, key := range []string{"effects_immediate", "effects_during", "effects_after", "kw_draw", "kw_cancel"} {
				if _, ok := m[key]; !ok {
					t.Errorf("%s: нет метрики %s", d.ID, key)
				}
			}
			if d.ID == "umdb:loki" {
				if m["kw_draw"] != 6 || m["effects_during"] != 16 {
					t.Errorf("Локи: %+v", m)
				}
				d.Cards[0].Quantity--
				changed, _ := DeckMetrics(d, cfg)
				if _, ok := changed["kw_draw"]; ok {
					t.Error("снимок не подходит для изменённой колоды")
				}
			}
			count++
		}
	}
	if count != 19 || len(cfg.officialEffects) != count {
		t.Errorf("колод %d, записей в снимке %d, ожидали 19", count, len(cfg.officialEffects))
	}
}

// fixtureDecks — настоящие фанатские колоды из фикстур и все официальные колоды UmDb.
func fixtureDecks(t *testing.T) ([]*model.Deck, map[string]store.WinRecord) {
	t.Helper()
	var decks []*model.Deck
	seen := map[string]bool{}
	add := func(raw []byte) {
		d, err := parse.FanDeck(raw, base)
		if err != nil {
			t.Fatal(err)
		}
		if !seen[d.ID] {
			seen[d.ID] = true
			decks = append(decks, d)
		}
	}
	for _, f := range []string{"api_decks_updated_page1.json", "api_decks_page1.json"} {
		var p struct{ Decks []json.RawMessage }
		if err := json.Unmarshal(fixture(t, f), &p); err != nil {
			t.Fatal(err)
		}
		for _, r := range p.Decks {
			add(r)
		}
	}
	add(fixture(t, "api_deck_pWdg.json"))
	add(fixture(t, "api_deck_42MIJM.json"))

	sets, _ := parse.OfficialSets(fixture(t, "api_db_sets.json"))
	items, _ := parse.OfficialDecksList(fixture(t, "api_db_decks.json"))
	for _, it := range items {
		d, err := parse.OfficialDeck(it, base, sets)
		if err != nil {
			t.Fatal(err)
		}
		decks = append(decks, d)
	}
	ms, err := parse.GamesGrid(fixture(t, "api_games_grid.json"))
	if err != nil {
		t.Fatal(err)
	}
	wins := map[string]store.WinRecord{}
	for _, m := range ms {
		w := wins[parse.OfficialPrefix+m.HeroSlug]
		w.Games += m.Games
		w.Wins += m.Wins
		wins[parse.OfficialPrefix+m.HeroSlug] = w
	}
	return decks, wins
}

func near(a, b float64) bool { return math.Abs(a-b) < 1e-3 }

func TestDarthVaderMetrics(t *testing.T) {
	cfg := testConfig(t)
	d, err := parse.FanDeck(fixture(t, "api_deck_pWdg.json"), base)
	if err != nil {
		t.Fatal(err)
	}
	m, issues := DeckMetrics(d, cfg)
	want := map[string]float64{
		"cards_total": 30, "n_attack": 15, "n_defense": 2, "n_versatile": 9, "n_scheme": 4,
		"attack_avg": 86.0 / 24, "defense_avg": 27.0 / 11, "boost_avg": 46.0 / 30,
		"hero_hp": 18, "hero_move": 2, "hero_ranged": 0, "sidekick_count": 3, "sidekick_hp_total": 3, "total_hp": 21,
		"hero_only_cards": 16, "sidekick_only_cards": 3, "any_cards": 11,
		"kw_draw": 8, "kw_cancel": 3, "kw_discard_opponent": 6, "kw_damage_outside": 5,
	}
	for k, v := range want {
		if got, ok := m[k]; !ok || !near(got, v) {
			t.Errorf("%s = %v (есть: %v), ожидали %v", k, got, ok, v)
		}
	}
	if len(issues) != 0 {
		t.Errorf("неожиданные замечания: %+v", issues)
	}
}

func TestKeywordsLanguages(t *testing.T) {
	cfg := testConfig(t)
	cases := map[string][]string{
		"Draw 2 cards. Your opponent discards 1 card.":                 {"draw", "discard_opponent"},
		"Возьмите 2 карты. Противник сбрасывает 1 карту.":              {"draw", "discard_opponent"},
		"Нанесите 2 урона бойцу соперника.":                            {"damage_outside"},
		"Восстановите 3 здоровья. Получите 1 дополнительное действие.": {"heal", "extra_action"},
		"Візьміть 1 карту.":                                            {"draw"},
		"Отмените все эффекты на карте соперника.":                     {"cancel"},
		"This card's effects cannot be cancelled.":                     nil,
		"Move each of your fighters up to 3 spaces.":                   {"extra_move"},
	}
	for text, want := range cases {
		got := MatchCategories(text, cfg)
		for _, w := range want {
			if !contains(got, w) {
				t.Errorf("%q: нет категории %s (нашлись %v)", text, w, got)
			}
		}
		if want == nil && len(got) > 0 {
			t.Errorf("%q: лишние категории %v", text, got)
		}
	}
}

func contains(xs []string, s string) bool {
	for _, x := range xs {
		if x == s {
			return true
		}
	}
	return false
}

func TestConfigErrors(t *testing.T) {
	dir := t.TempDir()
	write := func(name, body string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("keywords.toml", "[[category]]\nkey = \"x\"\npatterns = ['(']\n")
	if _, err := LoadConfig(dir); err == nil || !strings.Contains(err.Error(), "шаблон") {
		t.Errorf("битый шаблон должен давать понятную ошибку: %v", err)
	}
	write("keywords.toml", "[[category]]\nkey = \"x\"\npatterns = ['abc']\n")
	write("scoring.toml", "[strength.weights]\nno_such_metric = 1.0\n")
	if _, err := LoadConfig(dir); err == nil || !strings.Contains(err.Error(), "no_such_metric") {
		t.Errorf("неизвестная метрика должна давать ошибку: %v", err)
	}
	// Без файлов на диске берутся встроенные.
	cfg, err := LoadConfig(t.TempDir())
	if err != nil || len(cfg.Categories) == 0 || !strings.HasPrefix(cfg.Sources[0], "встроенный") {
		t.Errorf("встроенная конфигурация: %v %+v", err, cfg)
	}
}

func TestStats(t *testing.T) {
	d := NewDist([]float64{1, 2, 3, 4, 5})
	if !near(d.Mean, 3) || !near(d.SD, math.Sqrt(2.5)) || !near(d.Percentile(3), 50) || !near(d.Percentile(10), 100) {
		t.Errorf("распределение: %+v, pct(3)=%v", d, d.Percentile(3))
	}
	rare := NewDist([]float64{0, 0, 0, 0, 1})
	rare.SDFloor = 1
	if !near(rare.Z(3), 2.8) {
		t.Errorf("z с нижней границей разброса: %v", rare.Z(3))
	}
	if !near(Pearson([]float64{1, 2, 3}, []float64{2, 4, 6}), 1) || !near(Spearman([]float64{1, 2, 3, 4}, []float64{1, 4, 9, 100}), 1) {
		t.Error("корреляции")
	}
	if !math.IsNaN(Pearson([]float64{1, 1, 1}, []float64{1, 2, 3})) {
		t.Error("корреляция с постоянным рядом не определена")
	}
	if !near(Median([]float64{3, 1, 2, 10}), 2.5) {
		t.Error("медиана")
	}
}

func TestBayesRating(t *testing.T) {
	cfg := testConfig(t)
	now := time.Date(2026, 9, 28, 0, 0, 0, 0, time.UTC)
	ago := func(days int) *time.Time { t := now.AddDate(0, 0, -days); return &t }
	mk := func(id string, likes int, pub *time.Time) *model.Deck {
		return &model.Deck{ID: id, Source: model.SourceFan, Likes: likes, FirstPublishedAt: pub}
	}
	decks := []*model.Deck{
		mk("fresh", 3, ago(7)),        // 3 лайка за неделю
		mk("classic", 100, ago(1095)), // 100 лайков за 3 года
		mk("old", 2, ago(2000)),
	}
	for i := range 30 {
		decks = append(decks, mk("bg"+string(rune('a'+i)), 5, ago(700)))
	}
	res := Run(decks, nil, cfg, now)
	fresh, classic := res.ByID["fresh"], res.ByID["classic"]
	if *fresh.LikesPerYear <= *classic.LikesPerYear {
		t.Fatalf("без сглаживания свежая колода должна быть «лучше»: %v vs %v", *fresh.LikesPerYear, *classic.LikesPerYear)
	}
	if *fresh.Rating >= *classic.Rating {
		t.Errorf("байесовский рейтинг: свежая %v должна быть ниже классической %v", *fresh.Rating, *classic.Rating)
	}
	if res.PriorRate <= 0 {
		t.Error("средний темп лайков не посчитан")
	}
}

func TestRunOnFixtures(t *testing.T) {
	cfg := testConfig(t)
	decks, wins := fixtureDecks(t)
	res := Run(decks, wins, cfg, time.Date(2026, 9, 28, 12, 0, 0, 0, time.UTC))
	if len(res.BaselineIDs) != 59 {
		t.Fatalf("эталон: %d колод, ожидали 59", len(res.BaselineIDs))
	}
	if res.StrengthCorr.N < 50 || math.IsNaN(res.StrengthCorr.Spearman) {
		t.Errorf("проверка оценки силы: %+v", res.StrengthCorr)
	}
	mikasa := res.ByID["6mj9"]
	found := false
	for _, o := range mikasa.Outliers {
		if o.Metric == "hero_move" && o.Z > 2 && strings.Contains(o.Reason, "выше") {
			found = true
		}
	}
	if !found {
		t.Errorf("движение 6 у Микасы должно быть выбросом: %+v", mikasa.Outliers)
	}
	vader := res.ByID["pWdg"]
	if vader.Strength == nil || vader.NearestID == "" || !strings.HasPrefix(vader.NearestID, parse.OfficialPrefix) || vader.Rating == nil {
		t.Errorf("Вейдер: %+v", vader)
	}
	// Фанатский Invisible Man в одной группе с официальным.
	var inv *Group
	for i := range res.Groups {
		if res.Groups[i].Key == "INVISIBLEMAN" {
			inv = &res.Groups[i]
		}
	}
	if inv == nil || inv.Official != "umdb:invisible-man" || inv.Fan != 1 {
		t.Errorf("группа Invisible Man: %+v", inv)
	}
	// Фанатский Invisible Man — официальная колода с одним изменённым boost.
	if !hasKind(res.ByID["erMGV"].Issues, "official_rework") {
		t.Errorf("переделка официальной колоды не найдена: %+v", res.ByID["erMGV"].Issues)
	}
	// У колод без героя и карт оценки силы нет.
	if res.ByID["umdb:blackbeard"].Strength != nil || res.ByID["umdb:blackbeard"].NearestID != "" {
		t.Error("у пустой колоды Blackbeard не должно быть оценки силы")
	}
	// Колоды на неподдерживаемых языках: метрики эффектов не считаются.
	hu := res.ByID["92zJP"]
	if _, ok := hu.Metrics["kw_draw"]; ok || !hasKind(hu.Issues, "language_unsupported") {
		t.Errorf("венгерская колода: %+v", hu.Issues)
	}
	// Официальные неполные колоды не входят в эталон и отмечены.
	if res.ByID["umdb:loki"].IsBaseline || !hasKind(res.ByID["umdb:loki"].Issues, "incomplete_official") {
		t.Error("Локи должен быть неполным")
	}
	if w := res.ByID["umdb:medusa"].WinRate; w == nil || !near(*w, 1619.0/2623) {
		t.Errorf("доля побед Медузы: %v", w)
	}
}

func TestDuplicates(t *testing.T) {
	cfg := testConfig(t)
	a, err := parse.FanDeck(fixture(t, "api_deck_pWdg.json"), base)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := parse.FanDeck(fixture(t, "api_deck_pWdg.json"), base)
	b.ID = "copy"
	res := Run([]*model.Deck{a, b}, nil, cfg, time.Now())
	if !hasKind(res.ByID["copy"].Issues, "duplicate_content") || !hasKind(res.ByID["pWdg"].Issues, "duplicate_name") {
		t.Errorf("дубликаты не найдены: %+v", res.ByID["copy"].Issues)
	}
}

func hasKind(is []Issue, kind string) bool {
	for _, i := range is {
		if i.Kind == kind {
			return true
		}
	}
	return false
}

func TestSaveAndGroupKey(t *testing.T) {
	if os.Getenv("UMATCH_TEST_DATABASE_URL") == "" {
		t.Skip("UMATCH_TEST_DATABASE_URL не задан")
	}

	cfg := testConfig(t)
	decks, wins := fixtureDecks(t)
	res := Run(decks, wins, cfg, time.Now())
	st, err := store.Open(context.Background(), os.Getenv("UMATCH_TEST_DATABASE_URL"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = st.Close() }()
	if err := Save(context.Background(), st, res); err != nil {
		t.Fatal(err)
	}
	if err := Save(context.Background(), st, res); err != nil { // повторный запуск заменяет результаты
		t.Fatal(err)
	}
	var scores, runs, baseline int
	_ = st.DB().QueryRow(context.Background(), "SELECT COUNT(*) FROM deck_scores").Scan(&scores)
	_ = st.DB().QueryRow(context.Background(), "SELECT COUNT(*) FROM analysis_runs").Scan(&runs)
	_ = st.DB().QueryRow(context.Background(), "SELECT COUNT(*) FROM deck_scores WHERE is_baseline = 1").Scan(&baseline)
	if scores != len(decks) || runs != 2 || baseline != 59 {
		t.Errorf("deck_scores %d (ожидали %d), запусков %d, эталон %d", scores, len(decks), runs, baseline)
	}
	for in, want := range map[string]string{"The Knight (Hollow Knight)": "KNIGHT", "the knight": "KNIGHT", "Darth Vader": "DARTHVADER", "Сир Денатрий": "СИРДЕНАТРИЙ"} {
		if got := GroupKey(in); got != want {
			t.Errorf("GroupKey(%q) = %q, ожидали %q", in, got, want)
		}
	}
}
