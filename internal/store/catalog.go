package store

import (
	"context"
	"errors"
	"strconv"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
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
	SetName    string   `json:"set_name,omitempty"`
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
		from += " AND (d.name ILIKE " + p + " OR d.author ILIKE " + p + " OR d.set_name ILIKE " + p + ")"
	}

	var total int
	if err := s.db.QueryRow(ctx, "SELECT COUNT(*)"+from, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	q := `SELECT d.id,d.name,d.source,COALESCE(d.author,''),COALESCE(d.set_name,''),COALESCE(d.language,''),d.likes,
		COALESCE(d.total_cards,0),COALESCE(d.updated_at,''),d.url,sc.rating,sc.strength` + from +
		" ORDER BY " + column + " " + direction + " NULLS LAST,d.id ASC LIMIT $" + strconv.Itoa(len(args)+1) + " OFFSET $" + strconv.Itoa(len(args)+2)
	rows, err := s.db.Query(ctx, q, append(args, filter.Limit, filter.Offset)...)
	if err != nil {
		return nil, 0, err
	}
	items, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (DeckSummary, error) {
		var d DeckSummary
		err := row.Scan(&d.ID, &d.Name, &d.Source, &d.Author, &d.SetName, &d.Language, &d.Likes,
			&d.TotalCards, &d.UpdatedAt, &d.URL, &d.Rating, &d.Strength)
		return d, err
	})
	return items, total, err
}

type DeckDetails struct {
	ID           string   `json:"id"`
	Name         string   `json:"name"`
	Source       string   `json:"source"`
	Author       string   `json:"author"`
	SetName      string   `json:"set_name,omitempty"`
	Language     string   `json:"language"`
	Likes        int      `json:"likes"`
	TotalCards   int      `json:"total_cards"`
	UpdatedAt    string   `json:"updated_at"`
	URL          string   `json:"url"`
	VersionName  string   `json:"version_name"`
	MissingSince string   `json:"missing_since"`
	Rating       *float64 `json:"rating"`
	Strength     *float64 `json:"strength"`
	StrengthPct  *float64 `json:"strength_pct"`
	NearestID    string   `json:"nearest_id"`
	NearestName  string   `json:"nearest_name"`
	NearestDist  *float64 `json:"nearest_dist"`
	Outliers     int      `json:"outliers"`
	Issues       int      `json:"issues"`
	Games        *int     `json:"games"`
	Wins         *int     `json:"wins"`
	WinRate      *float64 `json:"win_rate"`
}

func (s *Store) GetDeckDetails(ctx context.Context, id string) (DeckDetails, error) {
	d := DeckDetails{ID: id}
	err := s.db.QueryRow(ctx, `SELECT d.name,d.source,COALESCE(d.author,''),COALESCE(d.set_name,''),COALESCE(d.language,''),d.likes,
		COALESCE(d.total_cards,0),COALESCE(d.updated_at,''),d.url,COALESCE(d.version_name,''),COALESCE(d.missing_since,''),
		sc.rating,sc.strength,sc.strength_pct,COALESCE(sc.nearest_id,''),COALESCE(sc.nearest_name,''),sc.nearest_dist,
		COALESCE(sc.outliers,0),COALESCE(sc.issues,0),sc.games,sc.wins,sc.win_rate
		FROM decks d LEFT JOIN deck_scores sc ON sc.deck_id=d.id WHERE d.id=$1`, id).
		Scan(&d.Name, &d.Source, &d.Author, &d.SetName, &d.Language, &d.Likes, &d.TotalCards, &d.UpdatedAt, &d.URL,
			&d.VersionName, &d.MissingSince, &d.Rating, &d.Strength, &d.StrengthPct, &d.NearestID, &d.NearestName,
			&d.NearestDist, &d.Outliers, &d.Issues, &d.Games, &d.Wins, &d.WinRate)
	if errors.Is(err, pgx.ErrNoRows) {
		return d, ErrDeckNotFound
	}
	return d, err
}

type HeroDetail struct {
	Slot     int    `json:"slot"`
	Name     string `json:"name"`
	Quantity int    `json:"quantity"`
	HP       *int   `json:"hp"`
	Move     *int   `json:"move"`
	Ranged   bool   `json:"ranged"`
	Special  string `json:"special"`
	Quote    string `json:"quote"`
	ImageURL string `json:"image_url"`
}

type SidekickDetail struct {
	Slot      int    `json:"slot"`
	Name      string `json:"name"`
	Quantity  int    `json:"quantity"`
	HP        *int   `json:"hp"`
	HPAssumed bool   `json:"hp_assumed"`
	Ranged    bool   `json:"ranged"`
	Quote     string `json:"quote"`
}

type CardDetail struct {
	Index         int    `json:"index"`
	Title         string `json:"title"`
	Type          string `json:"type"`
	RawType       string `json:"raw_type"`
	Value         *int   `json:"value"`
	ValueRaw      string `json:"value_raw"`
	Boost         *int   `json:"boost"`
	Quantity      int    `json:"quantity"`
	CharacterName string `json:"character_name"`
	AvailableTo   string `json:"available_to"`
	Fighter       string `json:"fighter"`
	BasicText     string `json:"basic_text"`
	ImmediateText string `json:"immediate_text"`
	DuringText    string `json:"during_text"`
	AfterText     string `json:"after_text"`
	ImageURL      string `json:"image_url"`
	Extra         bool   `json:"extra"`
}

type DeckOutlier struct {
	Metric     string   `json:"metric"`
	Label      string   `json:"label"`
	Value      float64  `json:"value"`
	Z          float64  `json:"z"`
	Percentile *float64 `json:"percentile"`
	Reason     string   `json:"reason"`
}

type DeckIssue struct {
	Kind   string `json:"kind"`
	Detail string `json:"detail"`
}

type DeckComposition struct {
	Heroes    []HeroDetail     `json:"heroes"`
	Sidekicks []SidekickDetail `json:"sidekicks"`
	Cards     []CardDetail     `json:"cards"`
	Outliers  []DeckOutlier    `json:"outliers"`
	Issues    []DeckIssue      `json:"issues"`
}

func (s *Store) DeckComposition(ctx context.Context, id string) (DeckComposition, error) {
	var exists bool
	if err := s.db.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM decks WHERE id=$1)", id).Scan(&exists); err != nil {
		return DeckComposition{}, err
	}
	if !exists {
		return DeckComposition{}, ErrDeckNotFound
	}

	out := DeckComposition{
		Heroes:    []HeroDetail{},
		Sidekicks: []SidekickDetail{},
		Cards:     []CardDetail{},
		Outliers:  []DeckOutlier{},
		Issues:    []DeckIssue{},
	}

	heroes, err := s.db.Query(ctx, `SELECT slot,name,quantity,hp,move,is_ranged,COALESCE(special_ability,''),
		COALESCE(quote,''),COALESCE(image_url,'') FROM heroes WHERE deck_id=$1 ORDER BY slot`, id)
	if err != nil {
		return out, err
	}
	out.Heroes, err = pgx.CollectRows(heroes, func(row pgx.CollectableRow) (HeroDetail, error) {
		var h HeroDetail
		var hp, move pgtype.Int8
		var ranged int
		err := row.Scan(&h.Slot, &h.Name, &h.Quantity, &hp, &move, &ranged, &h.Special, &h.Quote, &h.ImageURL)
		h.HP, h.Move, h.Ranged = nullInt(hp), nullInt(move), ranged == 1
		return h, err
	})
	if err != nil {
		return out, err
	}

	sidekicks, err := s.db.Query(ctx, `SELECT slot,name,quantity,hp,hp_assumed,is_ranged,COALESCE(quote,'')
		FROM sidekicks WHERE deck_id=$1 ORDER BY slot`, id)
	if err != nil {
		return out, err
	}
	out.Sidekicks, err = pgx.CollectRows(sidekicks, func(row pgx.CollectableRow) (SidekickDetail, error) {
		var sk SidekickDetail
		var hp pgtype.Int8
		var assumed, ranged int
		err := row.Scan(&sk.Slot, &sk.Name, &sk.Quantity, &hp, &assumed, &ranged, &sk.Quote)
		sk.HP, sk.HPAssumed, sk.Ranged = nullInt(hp), assumed == 1, ranged == 1
		return sk, err
	})
	if err != nil {
		return out, err
	}

	cards, err := s.db.Query(ctx, `SELECT idx,title,type,COALESCE(raw_type,''),value,COALESCE(value_raw,''),boost,
		quantity,COALESCE(character_name,''),available_to,COALESCE(fighter,''),COALESCE(basic_text,''),
		COALESCE(immediate_text,''),COALESCE(during_text,''),COALESCE(after_text,''),COALESCE(image_url,''),is_extra
		FROM cards WHERE deck_id=$1 ORDER BY idx`, id)
	if err != nil {
		return out, err
	}
	out.Cards, err = pgx.CollectRows(cards, func(row pgx.CollectableRow) (CardDetail, error) {
		var c CardDetail
		var value, boost pgtype.Int8
		var extra int
		err := row.Scan(&c.Index, &c.Title, &c.Type, &c.RawType, &value, &c.ValueRaw, &boost, &c.Quantity,
			&c.CharacterName, &c.AvailableTo, &c.Fighter, &c.BasicText, &c.ImmediateText, &c.DuringText, &c.AfterText, &c.ImageURL, &extra)
		c.Value, c.Boost, c.Extra = nullInt(value), nullInt(boost), extra == 1
		return c, err
	})
	if err != nil {
		return out, err
	}

	outliers, err := s.db.Query(ctx, `SELECT o.metric,COALESCE(md.label,''),o.value,o.z,o.pct,o.reason
		FROM outliers o LEFT JOIN metric_defs md ON md.key=o.metric WHERE o.deck_id=$1 ORDER BY o.metric`, id)
	if err != nil {
		return out, err
	}
	out.Outliers, err = pgx.CollectRows(outliers, func(row pgx.CollectableRow) (DeckOutlier, error) {
		var o DeckOutlier
		err := row.Scan(&o.Metric, &o.Label, &o.Value, &o.Z, &o.Percentile, &o.Reason)
		return o, err
	})
	if err != nil {
		return out, err
	}

	issues, err := s.db.Query(ctx, `SELECT kind,COALESCE(detail,'') FROM quality_issues WHERE deck_id=$1 ORDER BY kind`, id)
	if err != nil {
		return out, err
	}
	out.Issues, err = pgx.CollectRows(issues, func(row pgx.CollectableRow) (DeckIssue, error) {
		var issue DeckIssue
		err := row.Scan(&issue.Kind, &issue.Detail)
		return issue, err
	})
	return out, err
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
