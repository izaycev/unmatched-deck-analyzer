// Package results читает из базы итоги анализа для отчётов и выгрузок.
package results

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"umatch/internal/store"
)

// ErrNoAnalysis — анализ ещё не запускался.
var ErrNoAnalysis = errors.New("в базе нет результатов анализа: сначала запустите «umatch analyze»")

// Run — сведения о последнем запуске анализа.
type Run struct {
	CreatedAt        time.Time
	Decks            int
	Baseline         int
	PriorRate        float64
	StrengthPearson  sql.NullFloat64
	StrengthSpearman sql.NullFloat64
	StrengthN        int
	ConfigSources    string
}

// MetricDef — метрика и её распределение у эталона.
type MetricDef struct {
	Key, Label, Group  string
	BaselineN          int
	Mean, SD, Min, Max sql.NullFloat64
	Weight             sql.NullFloat64
	WinPearson         sql.NullFloat64
	WinSpearman        sql.NullFloat64
	WinN               int
}

// Deck — колода со всеми итогами анализа.
type Deck struct {
	ID, URL, Source, Name, Author, Language string
	Tags                                    string
	SetName, VersionName                    string
	Created, Updated, FirstPublished        string
	MissingSince                            string
	Likes, TotalCards                       int

	Hero       string
	HeroHP     sql.NullInt64
	HeroQty    int
	HeroMove   sql.NullInt64
	HeroRanged bool
	Sidekicks  string

	IsBaseline    bool
	Strength      sql.NullFloat64
	StrengthPct   sql.NullFloat64
	StrengthRank  sql.NullInt64
	LikesPerYear  sql.NullFloat64
	Rating        sql.NullFloat64
	RatingRank    sql.NullInt64
	ExposureYears sql.NullFloat64
	NearestID     string
	NearestName   string
	NearestDist   sql.NullFloat64
	GroupKey      string
	Outliers      int
	Issues        int
	Games         sql.NullInt64
	WinRate       sql.NullFloat64

	// Значения и z-score метрик по индексу из Data.MetricIndex (NaN — нет значения).
	Values []float64
	Z      []float64
}

// IsOfficial — официальная колода.
func (d *Deck) IsOfficial() bool { return d.Source == "official" }

// Outlier — выброс.
type Outlier struct {
	DeckID, Metric, Reason string
	Value, Z               float64
	Pct                    sql.NullFloat64
}

// Issue — проблема данных.
type Issue struct {
	DeckID, Kind, Detail string
}

// GroupMember — колода в группе версий одного героя.
type GroupMember struct {
	Key, Name, DeckID string
	IsOfficial        bool
}

// Data — всё, что нужно отчёту и выгрузке (кроме карт — их много, они читаются потоком).
type Data struct {
	Run         Run
	Metrics     []MetricDef
	MetricIndex map[string]int
	Decks       []*Deck
	ByID        map[string]*Deck
	Outliers    []Outlier
	Issues      []Issue
	Groups      []GroupMember
}

// Metric возвращает значение метрики колоды (ok=false, если его нет).
func (d *Data) Metric(deck *Deck, key string) (v, z float64, ok bool) {
	i, found := d.MetricIndex[key]
	if !found || math.IsNaN(deck.Values[i]) {
		return 0, 0, false
	}
	return deck.Values[i], deck.Z[i], true
}

// Load читает итоги анализа из базы.
func Load(ctx context.Context, st *store.Store) (*Data, error) {
	db := st.DB()
	d := &Data{MetricIndex: map[string]int{}, ByID: map[string]*Deck{}}

	var created string
	err := db.QueryRowContext(ctx, `SELECT created_at, decks, baseline, COALESCE(prior_rate, 0), strength_pearson, strength_spearman,
		COALESCE(strength_n, 0), COALESCE(config_sources, '') FROM analysis_runs ORDER BY id DESC LIMIT 1`).
		Scan(&created, &d.Run.Decks, &d.Run.Baseline, &d.Run.PriorRate, &d.Run.StrengthPearson, &d.Run.StrengthSpearman,
			&d.Run.StrengthN, &d.Run.ConfigSources)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNoAnalysis
	}
	if err != nil {
		return nil, err
	}
	d.Run.CreatedAt, _ = time.Parse(time.RFC3339, created)

	rows, err := db.QueryContext(ctx, `SELECT key, label, grp, COALESCE(baseline_n, 0), baseline_mean, baseline_sd, baseline_min, baseline_max,
		weight, win_pearson, win_spearman, COALESCE(win_n, 0) FROM metric_defs ORDER BY rowid`)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var m MetricDef
		if err := rows.Scan(&m.Key, &m.Label, &m.Group, &m.BaselineN, &m.Mean, &m.SD, &m.Min, &m.Max, &m.Weight,
			&m.WinPearson, &m.WinSpearman, &m.WinN); err != nil {
			_ = rows.Close()
			return nil, err
		}
		d.MetricIndex[m.Key] = len(d.Metrics)
		d.Metrics = append(d.Metrics, m)
	}
	if err := closeRows(rows); err != nil {
		return nil, err
	}

	rows, err = db.QueryContext(ctx, `SELECT d.id, d.url, d.source, d.name, COALESCE(d.author, ''), COALESCE(d.language, ''),
		COALESCE((SELECT group_concat(COALESCE(name, slug), ', ') FROM deck_tags t WHERE t.deck_id = d.id), ''),
		COALESCE(d.set_name, ''), COALESCE(d.version_name, ''), COALESCE(d.created_at, ''), COALESCE(d.updated_at, ''),
		COALESCE(d.first_published_at, ''), COALESCE(d.missing_since, ''), d.likes, d.total_cards,
		COALESCE(h.name, ''), h.hp, COALESCE(h.quantity, 1), h.move, COALESCE(h.is_ranged, 0),
		COALESCE((SELECT group_concat(s.name || CASE WHEN s.quantity > 1 THEN ' ×' || s.quantity ELSE '' END ||
			COALESCE(' (' || s.hp || ')', ''), ', ') FROM sidekicks s WHERE s.deck_id = d.id AND (s.slot = 0 OR d.source = 'official')), ''),
		COALESCE(sc.is_baseline, 0), sc.strength, sc.strength_pct, sc.strength_rank, sc.likes_per_year, sc.rating, sc.rating_rank,
		sc.exposure_years, COALESCE(sc.nearest_id, ''), COALESCE(sc.nearest_name, ''), sc.nearest_dist, COALESCE(sc.group_key, ''),
		COALESCE(sc.outliers, 0), COALESCE(sc.issues, 0), sc.games, sc.win_rate
		FROM decks d
		LEFT JOIN heroes h ON h.deck_id = d.id AND h.slot = 0
		LEFT JOIN deck_scores sc ON sc.deck_id = d.id
		ORDER BY d.source ASC, d.likes DESC, d.name COLLATE NOCASE`)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		x := &Deck{}
		var ranged, baseline int
		if err := rows.Scan(&x.ID, &x.URL, &x.Source, &x.Name, &x.Author, &x.Language, &x.Tags, &x.SetName, &x.VersionName,
			&x.Created, &x.Updated, &x.FirstPublished, &x.MissingSince, &x.Likes, &x.TotalCards,
			&x.Hero, &x.HeroHP, &x.HeroQty, &x.HeroMove, &ranged, &x.Sidekicks,
			&baseline, &x.Strength, &x.StrengthPct, &x.StrengthRank, &x.LikesPerYear, &x.Rating, &x.RatingRank,
			&x.ExposureYears, &x.NearestID, &x.NearestName, &x.NearestDist, &x.GroupKey,
			&x.Outliers, &x.Issues, &x.Games, &x.WinRate); err != nil {
			_ = rows.Close()
			return nil, err
		}
		x.HeroRanged, x.IsBaseline = ranged == 1, baseline == 1
		x.Values = nanSlice(len(d.Metrics))
		x.Z = nanSlice(len(d.Metrics))
		d.Decks = append(d.Decks, x)
		d.ByID[x.ID] = x
	}
	if err := closeRows(rows); err != nil {
		return nil, err
	}

	rows, err = db.QueryContext(ctx, "SELECT deck_id, metric, value, z FROM deck_metrics")
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var id, key string
		var v float64
		var z sql.NullFloat64
		if err := rows.Scan(&id, &key, &v, &z); err != nil {
			_ = rows.Close()
			return nil, err
		}
		x, i := d.ByID[id], -1
		if idx, ok := d.MetricIndex[key]; ok {
			i = idx
		}
		if x == nil || i < 0 {
			continue
		}
		x.Values[i] = v
		if z.Valid {
			x.Z[i] = z.Float64
		}
	}
	if err := closeRows(rows); err != nil {
		return nil, err
	}

	rows, err = db.QueryContext(ctx, "SELECT deck_id, metric, value, z, pct, reason FROM outliers ORDER BY deck_id, abs(z) DESC")
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var o Outlier
		if err := rows.Scan(&o.DeckID, &o.Metric, &o.Value, &o.Z, &o.Pct, &o.Reason); err != nil {
			_ = rows.Close()
			return nil, err
		}
		d.Outliers = append(d.Outliers, o)
	}
	if err := closeRows(rows); err != nil {
		return nil, err
	}

	rows, err = db.QueryContext(ctx, "SELECT deck_id, kind, COALESCE(detail, '') FROM quality_issues ORDER BY deck_id, kind")
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var is Issue
		if err := rows.Scan(&is.DeckID, &is.Kind, &is.Detail); err != nil {
			_ = rows.Close()
			return nil, err
		}
		d.Issues = append(d.Issues, is)
	}
	if err := closeRows(rows); err != nil {
		return nil, err
	}

	rows, err = db.QueryContext(ctx, "SELECT group_key, group_name, deck_id, is_official FROM hero_groups ORDER BY group_key, is_official DESC")
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var g GroupMember
		var off int
		if err := rows.Scan(&g.Key, &g.Name, &g.DeckID, &off); err != nil {
			_ = rows.Close()
			return nil, err
		}
		g.IsOfficial = off == 1
		d.Groups = append(d.Groups, g)
	}
	if err := closeRows(rows); err != nil {
		return nil, err
	}
	if len(d.Decks) == 0 {
		return nil, fmt.Errorf("база пуста: сначала соберите колоды (umatch crawl)")
	}
	return d, nil
}

// Card — карта для выгрузки.
type Card struct {
	DeckID, DeckName, Title, Type, CharacterName, AvailableTo, Fighter string
	Index, Quantity                                                    int
	Value, Boost                                                       sql.NullInt64
	ValueRaw                                                           string
	Basic, Immediate, During, After, ImageURL                          string
	Extra                                                              bool
}

// EachCard перебирает все карты (по колодам и порядку).
func EachCard(ctx context.Context, st *store.Store, fn func(Card) error) error {
	rows, err := st.DB().QueryContext(ctx, `SELECT c.deck_id, d.name, c.idx, c.title, c.type, c.value, COALESCE(c.value_raw, ''), c.boost,
		c.quantity, COALESCE(c.character_name, ''), c.available_to, COALESCE(c.fighter, ''), COALESCE(c.basic_text, ''),
		COALESCE(c.immediate_text, ''), COALESCE(c.during_text, ''), COALESCE(c.after_text, ''), COALESCE(c.image_url, ''), c.is_extra
		FROM cards c JOIN decks d ON d.id = c.deck_id ORDER BY d.source ASC, d.likes DESC, d.name COLLATE NOCASE, c.deck_id, c.idx`)
	if err != nil {
		return err
	}
	for rows.Next() {
		var c Card
		var extra int
		if err := rows.Scan(&c.DeckID, &c.DeckName, &c.Index, &c.Title, &c.Type, &c.Value, &c.ValueRaw, &c.Boost, &c.Quantity,
			&c.CharacterName, &c.AvailableTo, &c.Fighter, &c.Basic, &c.Immediate, &c.During, &c.After, &c.ImageURL, &extra); err != nil {
			_ = rows.Close()
			return err
		}
		c.Extra = extra == 1
		if err := fn(c); err != nil {
			_ = rows.Close()
			return err
		}
	}
	return closeRows(rows)
}

// GroupList — группы версий (по ключу) в порядке убывания числа фанатских версий.
func (d *Data) GroupList() [][]GroupMember {
	by := map[string][]GroupMember{}
	for _, g := range d.Groups {
		by[g.Key] = append(by[g.Key], g)
	}
	out := make([][]GroupMember, 0, len(by))
	for _, g := range by {
		out = append(out, g)
	}
	fan := func(g []GroupMember) int {
		n := 0
		for _, m := range g {
			if !m.IsOfficial {
				n++
			}
		}
		return n
	}
	sort.Slice(out, func(i, j int) bool {
		if fi, fj := fan(out[i]), fan(out[j]); fi != fj {
			return fi > fj
		}
		return strings.ToLower(out[i][0].Name) < strings.ToLower(out[j][0].Name)
	})
	return out
}

func closeRows(rows *sql.Rows) error {
	err := rows.Err()
	if cerr := rows.Close(); err == nil {
		err = cerr
	}
	return err
}

func nanSlice(n int) []float64 {
	s := make([]float64, n)
	for i := range s {
		s[i] = math.NaN()
	}
	return s
}
