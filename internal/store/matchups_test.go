package store

import (
	"context"
	"testing"
)

func TestWinRate(t *testing.T) {
	for _, tc := range []struct {
		wins, games int
		want        float64
	}{
		{0, 0, 0},
		{0, 10, 0},
		{5, 10, 0.5},
		{7, 8, 0.875},
		{8, 8, 1},
	} {
		if got := winRate(tc.wins, tc.games); got != tc.want {
			t.Errorf("winRate(%d, %d) = %v, want %v", tc.wins, tc.games, got, tc.want)
		}
	}
}

func TestMatchupMatrixIntegration(t *testing.T) {
	s := openIntegrationTest(t)
	ctx := context.Background()

	heroes, err := s.MatchupHeroes(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(heroes) == 0 {
		t.Skip("в базе нет официальных колод")
	}
	withStats := 0
	for _, hero := range heroes {
		if hero.Name == "" || hero.DeckID == "" {
			t.Fatalf("неполный герой: %+v", hero)
		}
		if hero.Games == 0 {
			if hero.WinRate != nil {
				t.Fatalf("винрейт без партий: %+v", hero)
			}
			continue
		}
		withStats++
		if hero.WinRate == nil || *hero.WinRate < 0 || *hero.WinRate > 1 {
			t.Fatalf("винрейт вне диапазона: %+v", hero)
		}
	}
	if withStats == 0 {
		t.Skip("в базе нет статистики матчапов")
	}

	matrix, err := s.MatchupMatrix(ctx, 30)
	if err != nil {
		t.Fatal(err)
	}
	if matrix.MinGames != 30 || len(matrix.Heroes) != len(heroes) {
		t.Fatalf("неожиданная матрица: min=%d heroes=%d", matrix.MinGames, len(matrix.Heroes))
	}
	if len(matrix.Cells) == 0 {
		t.Fatal("нет матчапов с порогом 30 партий")
	}
	for _, cell := range matrix.Cells {
		if cell.Games < 30 {
			t.Fatalf("клетка ниже порога: %+v", cell)
		}
		if cell.Wins > cell.Games {
			t.Fatalf("побед больше партий: %+v", cell)
		}
	}
}
