package crawler

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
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
	if len(res.Heroes) != 74 || res.Complete() != 58 || res.Matchups == 0 || len(res.Warnings) != 0 {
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
