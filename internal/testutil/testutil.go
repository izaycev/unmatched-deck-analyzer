// Package testutil собирает тестовую базу из сохранённых ответов сайта (testdata/fixtures).
package testutil

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"umatch/internal/analysis"
	"umatch/internal/parse"
	"umatch/internal/store"
)

// Root — корень репозитория.
func Root() string {
	_, file, _, _ := runtime.Caller(0)
	return filepath.Join(filepath.Dir(file), "..", "..")
}

// Fixture читает файл из testdata/fixtures.
func Fixture(t testing.TB, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(Root(), "testdata", "fixtures", name))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// AnalyzedDB создаёт базу с настоящими фанатскими колодами из фикстур, всеми официальными
// колодами UmDb и статистикой партий, и сохраняет в неё результаты анализа.
func AnalyzedDB(t testing.TB) *store.Store {
	t.Helper()
	if os.Getenv("UMATCH_TEST_DATABASE_URL") == "" {
		t.Skip("UMATCH_TEST_DATABASE_URL не задан")
	}
	ctx := context.Background()
	st, err := store.Open(ctx, os.Getenv("UMATCH_TEST_DATABASE_URL"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	now := time.Date(2026, 9, 28, 12, 0, 0, 0, time.UTC)
	tx, err := st.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	seen := map[string]bool{}
	saveFan := func(raw []byte) {
		d, err := parse.FanDeck(raw, "https://unmatched.cards")
		if err != nil {
			t.Fatal(err)
		}
		if seen[d.ID] {
			return
		}
		seen[d.ID] = true
		if err := tx.SaveDeck(ctx, d, parse.ChangeKey(d), store.RawInfo{Source: "list", URL: "fixture", Body: raw}, now); err != nil {
			t.Fatal(err)
		}
	}
	for _, f := range []string{"api_decks_updated_page1.json", "api_decks_page1.json"} {
		var p struct{ Decks []json.RawMessage }
		if err := json.Unmarshal(Fixture(t, f), &p); err != nil {
			t.Fatal(err)
		}
		for _, r := range p.Decks {
			saveFan(r)
		}
	}
	saveFan(Fixture(t, "api_deck_pWdg.json"))
	saveFan(Fixture(t, "api_deck_42MIJM.json"))

	sets, _ := parse.OfficialSets(Fixture(t, "api_db_sets.json"))
	items, _ := parse.OfficialDecksList(Fixture(t, "api_db_decks.json"))
	for _, it := range items {
		d, err := parse.OfficialDeck(it, "https://unmatched.cards", sets)
		if err != nil {
			t.Fatal(err)
		}
		if err := tx.SaveDeck(ctx, d, "fixture", store.RawInfo{Source: "umdb", URL: "fixture", Body: it}, now); err != nil {
			t.Fatal(err)
		}
	}
	ms, err := parse.GamesGrid(Fixture(t, "api_games_grid.json"))
	if err != nil {
		t.Fatal(err)
	}
	sm := make([]store.Matchup, 0, len(ms))
	for _, m := range ms {
		sm = append(sm, store.Matchup{HeroSlug: m.HeroSlug, OpponentSlug: m.OpponentSlug, Games: m.Games, Wins: m.Wins})
	}
	if err := tx.SaveMatchups(ctx, sm, now); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}

	cfg, err := analysis.LoadConfig(filepath.Join(Root(), "configs"))
	if err != nil {
		t.Fatal(err)
	}
	decks, err := st.LoadDecks(ctx)
	if err != nil {
		t.Fatal(err)
	}
	wins, err := st.OfficialWinRates(ctx, parse.OfficialPrefix)
	if err != nil {
		t.Fatal(err)
	}
	if err := analysis.Save(ctx, st, analysis.Run(decks, wins, cfg, now)); err != nil {
		t.Fatal(err)
	}
	return st
}
