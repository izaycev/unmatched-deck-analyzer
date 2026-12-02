package analysis

import (
	"context"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"umatch/internal/store"
)

// Save записывает результаты анализа в базу (старые результаты заменяются целиком).
func Save(ctx context.Context, st *store.Store, res *Result) error {
	tx, err := st.DB().Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	for _, table := range []string{"metric_defs", "deck_metrics", "deck_scores", "outliers", "quality_issues", "hero_groups"} {
		if _, err := tx.Exec(ctx, "DELETE FROM "+table); err != nil { //nolint:gosec // имя таблицы из константы
			return err
		}
	}

	sc := res.StrengthCorr
	if _, err := tx.Exec(ctx, "UPDATE analysis_runs SET is_current=false"); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO analysis_runs(created_at, decks, baseline, prior_rate, strength_pearson, strength_spearman, strength_n, config_sources, is_current)
		VALUES($1,$2,$3,$4,$5,$6,$7,$8,true)`, res.GeneratedAt.UTC().Format(time.RFC3339), len(res.Decks), len(res.BaselineIDs), res.PriorRate,
		nan(sc.Pearson), nan(sc.Spearman), sc.N, strings.Join(res.Config.Sources, "; ")); err != nil {
		return err
	}

	corr := map[string]Correlation{}
	for _, c := range res.Correlations {
		corr[c.Metric] = c
	}
	for _, def := range res.Config.Metrics() {
		d, ok := res.Baseline[def.Key]
		c := corr[def.Key]
		var n, mean, sd, lo, hi any
		if ok {
			n, mean, sd, lo, hi = d.N, d.Mean, d.SD, d.Min, d.Max
		}
		var w any
		if v, ok := res.Config.Scoring.Strength.Weights[def.Key]; ok {
			w = v
		}
		if _, err := tx.Exec(ctx, `INSERT INTO metric_defs(key, label, grp, baseline_n, baseline_mean, baseline_sd, baseline_min, baseline_max, weight, win_pearson, win_spearman, win_n)
			VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12)`, def.Key, def.Label, def.Group, n, mean, sd, lo, hi, w, nan(c.Pearson), nan(c.Spearman), nullZero(c.N)); err != nil {
			return err
		}
	}

	metricRows := make([][]any, 0)
	strengthRank := ranks2(res.Decks, func(d *DeckResult) *float64 {
		if d.Deck.IsOfficial {
			return nil
		}
		return d.Strength
	})
	ratingRank := ranks2(res.Decks, func(d *DeckResult) *float64 { return d.Rating })

	for _, dr := range res.Decks {
		id := dr.Deck.ID
		keys := make([]string, 0, len(dr.Metrics))
		for k := range dr.Metrics {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			var z, pct any
			if v, ok := dr.Z[k]; ok {
				z, pct = v, dr.Pct[k]
			}
			metricRows = append(metricRows, []any{id, k, dr.Metrics[k], z, pct})
		}
		for _, o := range dr.Outliers {
			if _, err := tx.Exec(ctx, `INSERT INTO outliers(deck_id, metric, value, z, pct, reason)
				VALUES($1,$2,$3,$4,$5,$6)`, id, o.Metric, o.Value, o.Z, o.Pct, o.Reason); err != nil {
				return err
			}
		}
		for _, is := range dr.Issues {
			if _, err := tx.Exec(ctx, `INSERT INTO quality_issues(deck_id, kind, detail)
				VALUES($1,$2,$3)`, id, is.Kind, is.Detail); err != nil {
				return err
			}
		}
		var games, wins any
		if dr.Deck.IsOfficial {
			games, wins = dr.Games, dr.Wins
		}
		if _, err := tx.Exec(ctx, `INSERT INTO deck_scores(deck_id, is_baseline, strength, strength_pct, strength_rank, strength_n,
			likes, exposure_years, likes_per_year, rating, rating_rank, nearest_id, nearest_name, nearest_dist, group_key,
			outliers, issues, games, wins, win_rate) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19,$20)`,
			id, b2i(dr.IsBaseline), fp(dr.Strength), fp(dr.StrengthPct), nullZero(strengthRank[id]), dr.StrengthN,
			dr.Likes, nullZeroF(dr.ExposureYears), fp(dr.LikesPerYear), fp(dr.Rating), nullZero(ratingRank[id]),
			nullStr(dr.NearestID), nullStr(dr.NearestName), fp(dr.NearestDist), nullStr(dr.GroupKey),
			len(dr.Outliers), len(dr.Issues), games, wins, fp(dr.WinRate)); err != nil {
			return err
		}
	}
	if _, err := tx.CopyFrom(ctx, pgx.Identifier{"deck_metrics"}, []string{"deck_id", "metric", "value", "z", "pct"}, pgx.CopyFromRows(metricRows)); err != nil {
		return err
	}
	for _, g := range res.Groups {
		for _, id := range g.DeckIDs {
			if _, err := tx.Exec(ctx, `INSERT INTO hero_groups(group_key, group_name, deck_id, is_official)
				VALUES($1,$2,$3,$4) ON CONFLICT (group_key, deck_id) DO NOTHING`, g.Key, g.Name, id, b2i(id == g.Official)); err != nil {
				return err
			}
		}
	}
	return tx.Commit(ctx)
}

// ranks2 — места по убыванию значения (1 — наибольшее) для колод, у которых оно есть.
func ranks2(decks []*DeckResult, get func(*DeckResult) *float64) map[string]int {
	type kv struct {
		id string
		v  float64
	}
	var xs []kv
	for _, d := range decks {
		if p := get(d); p != nil {
			xs = append(xs, kv{d.Deck.ID, *p})
		}
	}
	sort.SliceStable(xs, func(i, j int) bool { return xs[i].v > xs[j].v })
	out := make(map[string]int, len(xs))
	for i, x := range xs {
		out[x.id] = i + 1
	}
	return out
}

func fp(p *float64) any {
	if p == nil || math.IsNaN(*p) {
		return nil
	}
	return *p
}

func nan(v float64) any {
	if math.IsNaN(v) {
		return nil
	}
	return v
}

func nullZero(n int) any {
	if n == 0 {
		return nil
	}
	return n
}

func nullZeroF(v float64) any {
	if v == 0 {
		return nil
	}
	return v
}

func nullStr(s string) any {
	if s == "" {
		return nil
	}
	return s
}

func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}
