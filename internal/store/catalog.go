package store

import (
	"context"
	"errors"
	"strconv"

	"github.com/jackc/pgx/v5"
)

type DeckSort string

const (
	SortLikes    DeckSort = "likes"
	SortName     DeckSort = "name"
	SortRating   DeckSort = "rating"
	SortStrength DeckSort = "strength"
	SortUpdated  DeckSort = "updated"
)

var deckSortColumns = map[DeckSort]string{
	SortLikes: "d.likes", SortName: "d.name", SortRating: "sc.rating",
	SortStrength: "sc.strength", SortUpdated: "d.updated_at",
}

func (s DeckSort) Valid() bool {
	_, ok := deckSortColumns[s]
	return ok
}

var (
	ErrDeckNotFound    = errors.New("колода не найдена")
	errInvalidDeckSort = errors.New("недопустимая сортировка колод")
)

type DeckFilter struct {
	Source, Language, Search string
	Sort                     DeckSort
	Ascending                bool
	Limit, Offset            int
}

type DeckSummary struct {
	ID         string   `json:"id"`
	Name       string   `json:"name"`
	Source     string   `json:"source"`
	Author     string   `json:"author"`
	Language   string   `json:"language"`
	Likes      int      `json:"likes"`
	TotalCards int      `json:"total_cards"`
	UpdatedAt  string   `json:"updated_at"`
	URL        string   `json:"url"`
	Rating     *float64 `json:"rating"`
	Strength   *float64 `json:"strength"`
}

func (s *Store) ListDecks(ctx context.Context, filter DeckFilter) ([]DeckSummary, int, error) {
	column, ok := deckSortColumns[filter.Sort]
	if !ok {
		return nil, 0, errInvalidDeckSort
	}
	direction := "DESC"
	if filter.Ascending {
		direction = "ASC"
	}

	from := " FROM decks d LEFT JOIN deck_scores sc ON sc.deck_id=d.id WHERE 1=1"
	var args []any
	if filter.Source != "" {
		args = append(args, filter.Source)
		from += " AND d.source=$" + strconv.Itoa(len(args))
	}
	if filter.Language != "" {
		args = append(args, filter.Language)
		from += " AND d.language=$" + strconv.Itoa(len(args))
	}
	if filter.Search != "" {
		args = append(args, "%"+filter.Search+"%")
		p := "$" + strconv.Itoa(len(args))
		from += " AND (d.name ILIKE " + p + " OR d.author ILIKE " + p + ")"
	}

	var total int
	if err := s.db.QueryRow(ctx, "SELECT COUNT(*)"+from, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	q := `SELECT d.id,d.name,d.source,COALESCE(d.author,''),COALESCE(d.language,''),d.likes,
		COALESCE(d.total_cards,0),COALESCE(d.updated_at,''),d.url,sc.rating,sc.strength` + from +
		" ORDER BY " + column + " " + direction + " NULLS LAST,d.id ASC LIMIT $" + strconv.Itoa(len(args)+1) + " OFFSET $" + strconv.Itoa(len(args)+2)
	rows, err := s.db.Query(ctx, q, append(args, filter.Limit, filter.Offset)...)
	if err != nil {
		return nil, 0, err
	}
	items, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (DeckSummary, error) {
		var d DeckSummary
		err := row.Scan(&d.ID, &d.Name, &d.Source, &d.Author, &d.Language, &d.Likes,
			&d.TotalCards, &d.UpdatedAt, &d.URL, &d.Rating, &d.Strength)
		return d, err
	})
	return items, total, err
}

type DeckDetails struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Source      string `json:"source"`
	Author      string `json:"author"`
	Language    string `json:"language"`
	Likes       int    `json:"likes"`
	TotalCards  int    `json:"total_cards"`
	UpdatedAt   string `json:"updated_at"`
	URL         string `json:"url"`
	VersionName string `json:"version_name"`
}

func (s *Store) GetDeckDetails(ctx context.Context, id string) (DeckDetails, error) {
	d := DeckDetails{ID: id}
	err := s.db.QueryRow(ctx, `SELECT name,source,COALESCE(author,''),COALESCE(language,''),likes,
		COALESCE(total_cards,0),COALESCE(updated_at,''),url,COALESCE(version_name,'') FROM decks WHERE id=$1`, id).
		Scan(&d.Name, &d.Source, &d.Author, &d.Language, &d.Likes, &d.TotalCards, &d.UpdatedAt, &d.URL, &d.VersionName)
	if errors.Is(err, pgx.ErrNoRows) {
		return d, ErrDeckNotFound
	}
	return d, err
}

type DeckMetric struct {
	Key        string   `json:"key"`
	Label      string   `json:"label"`
	Value      float64  `json:"value"`
	Z          *float64 `json:"z"`
	Percentile *float64 `json:"percentile"`
}

func (s *Store) DeckMetrics(ctx context.Context, id string) ([]DeckMetric, error) {
	var exists bool
	if err := s.db.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM decks WHERE id=$1)", id).Scan(&exists); err != nil {
		return nil, err
	}
	if !exists {
		return nil, ErrDeckNotFound
	}
	rows, err := s.db.Query(ctx, `SELECT dm.metric,dm.value,dm.z,dm.pct,COALESCE(md.label,'')
		FROM deck_metrics dm LEFT JOIN metric_defs md ON md.key=dm.metric WHERE dm.deck_id=$1 ORDER BY dm.metric`, id)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (DeckMetric, error) {
		var m DeckMetric
		err := row.Scan(&m.Key, &m.Value, &m.Z, &m.Percentile, &m.Label)
		return m, err
	})
}

type RankedDeck struct {
	Rank         int      `json:"rank"`
	ID           string   `json:"id"`
	Name         string   `json:"name"`
	Likes        int      `json:"likes"`
	Rating       *float64 `json:"rating"`
	Strength     *float64 `json:"strength"`
	RatingRank   int      `json:"rating_rank"`
	StrengthRank int      `json:"strength_rank"`
}

func (s *Store) Rankings(ctx context.Context, sort DeckSort, limit, offset int) ([]RankedDeck, int, error) {
	column, ok := deckSortColumns[sort]
	if !ok {
		return nil, 0, errInvalidDeckSort
	}

	var total int
	if err := s.db.QueryRow(ctx, "SELECT COUNT(*) FROM decks d LEFT JOIN deck_scores sc ON sc.deck_id=d.id WHERE d.source='fan'").Scan(&total); err != nil {
		return nil, 0, err
	}
	q := `SELECT d.id,d.name,d.likes,sc.rating,sc.strength,COALESCE(sc.rating_rank,0),COALESCE(sc.strength_rank,0)
		FROM decks d LEFT JOIN deck_scores sc ON sc.deck_id=d.id WHERE d.source='fan' ORDER BY ` + column + ` DESC NULLS LAST,d.id ASC LIMIT $1 OFFSET $2`
	rows, err := s.db.Query(ctx, q, limit, offset)
	if err != nil {
		return nil, 0, err
	}
	rank := offset
	items, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (RankedDeck, error) {
		rank++
		d := RankedDeck{Rank: rank}
		err := row.Scan(&d.ID, &d.Name, &d.Likes, &d.Rating, &d.Strength, &d.RatingRank, &d.StrengthRank)
		return d, err
	})
	return items, total, err
}

type CatalogStats struct {
	Decks         int `json:"decks"`
	FanDecks      int `json:"fan_decks"`
	OfficialDecks int `json:"official_decks"`
	MissingDecks  int `json:"missing_decks"`
	Authors       int `json:"authors"`
	Cards         int `json:"cards"`
	AnalyzedDecks int `json:"analyzed_decks"`
}

func (s *Store) CatalogStats(ctx context.Context) (CatalogStats, error) {
	var stats CatalogStats
	err := s.db.QueryRow(ctx, `SELECT COUNT(*),COUNT(*) FILTER(WHERE source='fan'),
		COUNT(*) FILTER(WHERE source='official'),COUNT(*) FILTER(WHERE missing_since IS NOT NULL),
		COUNT(DISTINCT author),(SELECT COUNT(*) FROM cards),(SELECT COUNT(*) FROM deck_scores) FROM decks`).
		Scan(&stats.Decks, &stats.FanDecks, &stats.OfficialDecks, &stats.MissingDecks, &stats.Authors, &stats.Cards, &stats.AnalyzedDecks)
	return stats, err
}
