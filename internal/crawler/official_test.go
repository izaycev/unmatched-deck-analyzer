package crawler

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"umatch/internal/parse"
)

func serveFixture(t *testing.T, w http.ResponseWriter, name string) {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "..", "testdata", "fixtures", name))
	if err != nil {
		t.Fatal(err)
	}
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write(b)
}

func TestOfficial(t *testing.T) {
	fs, srv := newFakeSite(t)
	fs.intercept = func(w http.ResponseWriter, r *http.Request) bool {
		switch r.URL.Path {
		case "/api/db/decks":
			serveFixture(t, w, "api_db_decks.json")
		case "/api/db/sets":
			serveFixture(t, w, "api_db_sets.json")
		case "/api/games/grid":
			serveFixture(t, w, "api_games_grid.json")
		default:
			return false
		}
		return true
	}
	// Дополнение из data/official: заполняем пустого Локи.
	dir := t.TempDir()
	loki := `{"name": "Loki", "slug": "loki", "set": "Battle of Legends, Volume Three", "setSlug": "battle-of-legends-volume-three",
	  "movement": 2, "heroes": [{"name": "Loki", "hp": 15, "attack_type": "ranged", "quantity": 1}], "sidekicks": [],
	  "cards": [{"title": "A", "type": "attack", "value": 3, "boost": 1, "quantity": 30, "characterName": "ANY"}]}`
	if err := os.WriteFile(filepath.Join(dir, "loki.json"), []byte(loki), 0o644); err != nil {
		t.Fatal(err)
	}

	e := newEnv(t, srv.URL)
	c := New(e.st, e.h, e.url, Options{})
	due, _ := c.OfficialDue(context.Background(), time.Hour)
	if !due {
		t.Fatal("в пустой базе официальные колоды нужно загрузить")
	}
	res, err := c.Official(context.Background(), dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Heroes) != 74 || res.Complete() != 60 || res.Matchups == 0 || len(res.Warnings) != 0 {
		t.Fatalf("итог: героев %d, полных %d, пар %d, предупреждения %v", len(res.Heroes), res.Complete(), res.Matchups, res.Warnings)
	}
	if n := count(t, e.st, "SELECT COUNT(*) FROM decks WHERE source = 'official' AND is_official = 1"); n != 74 {
		t.Errorf("официальных в базе: %d", n)
	}
	if n := count(t, e.st, "SELECT games FROM official_results WHERE hero_slug = 'medusa'"); n != 2623 {
		t.Errorf("партий Медузы: %d", n)
	}
	if n := count(t, e.st, "SELECT hp FROM heroes WHERE deck_id = 'umdb:loki'"); n != 15 {
		t.Errorf("Локи из файла: hp %d", n)
	}
	if n := count(t, e.st, "SELECT quantity FROM heroes WHERE deck_id = 'umdb:the-wayward-sisters'"); n != 3 {
		t.Errorf("Сёстры-ведьмы: %d фигурки", n)
	}
	if due, _ := c.OfficialDue(context.Background(), time.Hour); due {
		t.Error("сразу после загрузки обновление не нужно")
	}

	doc := RenderOfficialDoc(res)
	for _, want := range []string{"# Официальные герои", "[Medusa](", "61.7%", "Неполные колоды", "Chupacabra", "/api/db/decks", "Колод из файлов сейчас: 1"} {
		if !strings.Contains(doc, want) {
			t.Errorf("в docs/official.md нет %q", want)
		}
	}
	// Повторная загрузка не дублирует данные.
	if _, err := c.Official(context.Background(), dir); err != nil {
		t.Fatal(err)
	}
	if n := count(t, e.st, "SELECT COUNT(*) FROM decks WHERE source = 'official'"); n != 74 {
		t.Errorf("после повтора официальных: %d", n)
	}
}

func TestBundledOfficialRoster(t *testing.T) {
	dir := filepath.Join("..", "..", "data", "official")
	fixtureDir := filepath.Join("..", "..", "testdata", "fixtures")
	setsRaw, err := os.ReadFile(filepath.Join(fixtureDir, "api_db_sets.json"))
	if err != nil {
		t.Fatal(err)
	}
	sets, err := parse.OfficialSets(setsRaw)
	if err != nil {
		t.Fatal(err)
	}
	decksRaw, err := os.ReadFile(filepath.Join(fixtureDir, "api_db_decks.json"))
	if err != nil {
		t.Fatal(err)
	}
	items, err := parse.OfficialDecksList(decksRaw)
	if err != nil {
		t.Fatal(err)
	}
	files, err := readOfficialDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range files {
		items = append(items, file.raw)
	}
	stats, err := readOfficialCommunityStats(dir)
	if err != nil || stats == nil {
		t.Fatalf("статистика 1×1: %v", err)
	}
	decks := map[string]bool{}
	for i, item := range items {
		d, err := parse.OfficialDeck(item, "https://unmatched.cards", sets)
		if err != nil {
			t.Fatal(err)
		}
		if i >= len(items)-len(files) && (d.TotalCards() != 30 || len(d.Warnings) != 0 || d.FirstPublishedAt == nil) {
			t.Errorf("%s: %d карт, выход %v, замечания %v", d.Name, d.TotalCards(), d.FirstPublishedAt, d.Warnings)
		}
		slug := strings.TrimPrefix(d.ID, parse.OfficialPrefix)
		decks[slug] = parse.IsCompleteOfficial(d)
	}
	if len(decks) != 78 || len(stats.Heroes) != 78 {
		t.Fatalf("героев в каталоге %d, в статистике %d, ожидали 78", len(decks), len(stats.Heroes))
	}
	for slug, complete := range decks {
		record := stats.Heroes[slug]
		if !complete || record.Games < MinGamesForWinRate || record.WinRatePercent < 0 || record.WinRatePercent > 100 {
			t.Errorf("%s: полная колода %t, статистика %+v", slug, complete, record)
		}
	}
}
