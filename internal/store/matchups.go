package store

import (
	"context"
	"strings"

	"github.com/jackc/pgx/v5"
)

// MatchupHero — официальный герой со статистикой партий против остальных героев.
// Если записанных партий нет, Games и Wins равны нулю, а WinRate — nil.
type MatchupHero struct {
	Slug      string   `json:"slug"`
	Name      string   `json:"name"`
	DeckID    string   `json:"deck_id"`
	Games     int      `json:"games"`
	Wins      int      `json:"wins"`
	WinRate   *float64 `json:"win_rate"`
	Opponents int      `json:"opponents"`
}

// MatchupCell — результат партий одного героя против другого.
// Games и Wins считаются со стороны Hero.
type MatchupCell struct {
	Hero     string  `json:"hero"`
	Opponent string  `json:"opponent"`
	Games    int     `json:"games"`
	Wins     int     `json:"wins"`
	WinRate  float64 `json:"win_rate"`
}

// MatchupMatrix — список героев и отфильтрованные по числу партий пары.
type MatchupMatrix struct {
	MinGames int           `json:"min_games"`
	Heroes   []MatchupHero `json:"heroes"`
	Cells    []MatchupCell `json:"cells"`
}

func winRate(wins, games int) float64 {
	if games <= 0 {
		return 0
	}
	return float64(wins) / float64(games)
}

// MatchupHeroes возвращает всех официальных героев, включая тех, у кого ещё
// нет записанных партий: так список совпадает с каталогом официальных колод.
// Суммы считаются по всем матчапам, независимо от фильтра клеток.
func (s *Store) MatchupHeroes(ctx context.Context) ([]MatchupHero, error) {
	rows, err := s.db.Query(ctx, `SELECT d.id,d.name,COALESCE(m.games,0),COALESCE(m.wins,0),
		COALESCE(m.opponents,0)
		FROM decks d
		LEFT JOIN (
			SELECT hero_slug,SUM(games)::int AS games,SUM(wins)::int AS wins,
				COUNT(DISTINCT opponent_slug) AS opponents
			FROM official_matchups GROUP BY hero_slug
		) m ON d.id='umdb:'||m.hero_slug
		WHERE d.source='official'
		ORDER BY COALESCE(m.games,0) DESC,d.name`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (MatchupHero, error) {
		var h MatchupHero
		err := row.Scan(&h.DeckID, &h.Name, &h.Games, &h.Wins, &h.Opponents)
		h.Slug = strings.TrimPrefix(h.DeckID, "umdb:")
		if h.Games > 0 {
			rate := winRate(h.Wins, h.Games)
			h.WinRate = &rate
		}
		return h, err
	})
}

// MatchupCells возвращает пары героев с числом партий не меньше minGames.
func (s *Store) MatchupCells(ctx context.Context, minGames int) ([]MatchupCell, error) {
	rows, err := s.db.Query(ctx, `SELECT hero_slug,opponent_slug,games,wins
		FROM official_matchups WHERE games >= $1 ORDER BY hero_slug,opponent_slug`, minGames)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (MatchupCell, error) {
		var c MatchupCell
		err := row.Scan(&c.Hero, &c.Opponent, &c.Games, &c.Wins)
		c.WinRate = winRate(c.Wins, c.Games)
		return c, err
	})
}

// MatchupMatrix собирает героев и пары для страницы матчапов.
func (s *Store) MatchupMatrix(ctx context.Context, minGames int) (MatchupMatrix, error) {
	heroes, err := s.MatchupHeroes(ctx)
	if err != nil {
		return MatchupMatrix{}, err
	}
	cells, err := s.MatchupCells(ctx, minGames)
	if err != nil {
		return MatchupMatrix{}, err
	}
	return MatchupMatrix{MinGames: minGames, Heroes: heroes, Cells: cells}, nil
}
