package parse

import (
	"strings"
	"testing"

	"umatch/internal/model"
)

func officialDecks(t *testing.T) map[string]*model.Deck {
	t.Helper()
	sets, err := OfficialSets(fixture(t, "api_db_sets.json"))
	if err != nil {
		t.Fatal(err)
	}
	items, err := OfficialDecksList(fixture(t, "api_db_decks.json"))
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]*model.Deck{}
	for _, it := range items {
		d, err := OfficialDeck(it, base, sets)
		if err != nil {
			t.Fatal(err)
		}
		out[strings.TrimPrefix(d.ID, OfficialPrefix)] = d
	}
	return out
}

func TestOfficialDecks(t *testing.T) {
	decks := officialDecks(t)
	if len(decks) != 74 {
		t.Fatalf("официальных колод %d, ожидали 74", len(decks))
	}
	m := decks["medusa"]
	h := m.MainHero()
	if m.ID != "umdb:medusa" || !m.IsOfficial || m.Source != model.SourceOfficial || m.Author != OfficialAuthor {
		t.Errorf("шапка: %+v", m)
	}
	if *h.HP != 16 || *h.Move != 3 || !h.Ranged || h.Quantity != 1 || h.Special == "" {
		t.Errorf("Медуза: %+v", h)
	}
	if len(m.Sidekicks) != 1 || m.Sidekicks[0].Name != "Harpies" || m.Sidekicks[0].Quantity != 3 || *m.Sidekicks[0].HP != 1 || m.Sidekicks[0].HPAssumed {
		t.Errorf("Гарпии: %+v", m.Sidekicks)
	}
	if m.TotalCards() != 30 || m.SetName != "Battle of Legends, Volume One" || m.FirstPublishedAt == nil || m.FirstPublishedAt.Year() != 2019 {
		t.Errorf("карты/набор: %d %q %v", m.TotalCards(), m.SetName, m.FirstPublishedAt)
	}
	if !IsCompleteOfficial(m) {
		t.Error("Медуза должна быть полной")
	}
	if ws := decks["the-wayward-sisters"].MainHero(); ws.Quantity != 3 || *ws.HP != 6 {
		t.Errorf("Сёстры-ведьмы: %+v", ws)
	}
	// Карта «SQUIRREL» у Белки: имя похоже сразу на двух «героев» — Squirrel Girl и Squirrels.
	for _, c := range decks["squirrel-girl"].Cards {
		if c.AvailableTo == model.ForUnknown {
			t.Errorf("Белка: карта %q не распознана", c.Title)
		}
	}
	complete := 0
	for _, d := range decks {
		if IsCompleteOfficial(d) {
			complete++
		}
	}
	if complete != 59 {
		t.Errorf("полных официальных колод %d, ожидали 59", complete)
	}
	loki := decks["loki"]
	if IsCompleteOfficial(loki) || !hasWarning(loki, "список карт пуст") {
		t.Errorf("Локи в UmDb пустой: %v", loki.Warnings)
	}
	for slug, size := range map[string]int{"daredevil": 22, "elektra": 20, "black-widow": 31, "buffy": 35, "geralt-of-rivia": 36} {
		d := decks[slug]
		if d.TotalCards() != size || !IsCompleteOfficial(d) || hasWarning(d, "в колоде") {
			t.Errorf("%s: %d карт, замечания %v", slug, d.TotalCards(), d.Warnings)
		}
	}
}

func TestGamesGrid(t *testing.T) {
	ms, err := GamesGrid(fixture(t, "api_games_grid.json"))
	if err != nil {
		t.Fatal(err)
	}
	games, wins := 0, 0
	heroes := map[string]bool{}
	for _, m := range ms {
		heroes[m.HeroSlug] = true
		if m.HeroSlug == m.OpponentSlug {
			t.Fatalf("зеркальный матч не должен попадать: %+v", m)
		}
		if m.HeroSlug == "medusa" {
			games += m.Games
			wins += m.Wins
		}
	}
	// 61 строка матрицы, но Buffy и Yennefer & Triss записаны двумя вариантами — героев 59.
	if len(heroes) != 59 {
		t.Errorf("героев в статистике %d, ожидали 59", len(heroes))
	}
	if games != 2623 || wins != 1619 {
		t.Errorf("Медуза: %d партий, %d побед; ожидали 2623 и 1619 (без зеркального матча)", games, wins)
	}
	// Симметрия: партии A против B = партии B против A.
	idx := map[[2]string]Matchup{}
	for _, m := range ms {
		idx[[2]string{m.HeroSlug, m.OpponentSlug}] = m
	}
	for _, m := range ms {
		r, ok := idx[[2]string{m.OpponentSlug, m.HeroSlug}]
		if !ok || r.Games != m.Games {
			t.Fatalf("несимметричная пара %+v / %+v", m, r)
		}
	}
}
