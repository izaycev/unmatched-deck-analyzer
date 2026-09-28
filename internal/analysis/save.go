package analysis

import (
	"context"
	"database/sql"
	"math"
	"sort"
	"strings"
	"time"

	"umatch/internal/store"
)

// Save записывает результаты анализа в базу (старые результаты заменяются целиком).
func Save(ctx context.Context, st *store.Store, res *Result) error {
	tx, err := st.DB().BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	for _, t := range []string{"metric_defs", "deck_metrics", "deck_scores", "outliers", "quality_issues", "hero_groups"} {
		if _, err := tx.ExecContext(ctx, "DELETE FROM "+t); err != nil { //nolint:gosec // имя таблицы из константы
			return err
		}
	}
	sc := res.StrengthCorr
	if _, err := tx.ExecContext(ctx, `INSERT INTO analysis_runs(created_at, decks, baseline, prior_rate, strength_pearson, strength_spearman, strength_n, config_sources)
		VALUES(?,?,?,?,?,?,?,?)`, res.GeneratedAt.UTC().Format(time.RFC3339), len(res.Decks), len(res.BaselineIDs), res.PriorRate,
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
		if _, err := tx.ExecContext(ctx, `INSERT INTO metric_defs(key, label, grp, baseline_n, baseline_mean, baseline_sd, baseline_min, baseline_max, weight, win_pearson, win_spearman, win_n)
			VALUES(?,?,?,?,?,?,?,?,?,?,?,?)`, def.Key, def.Label, def.Group, n, mean, sd, lo, hi, w, nan(c.Pearson), nan(c.Spearman), nullZero(c.N)); err != nil {
			return err
		}
	}

	// Метрик больше миллиона строк: пишем пачками по batchRows строк в одном INSERT.
	const batchRows = 200
	placeholders := strings.TrimSuffix(strings.Repeat("(?,?,?,?,?),", batchRows), ",")
	mBatch, err := tx.PrepareContext(ctx, "INSERT INTO deck_metrics(deck_id, metric, value, z, pct) VALUES"+placeholders) //nolint:gosec // G202: только плейсхолдеры
	if err != nil {
		return err
	}
	defer func() { _ = mBatch.Close() }()
	mOne, err := tx.PrepareContext(ctx, "INSERT INTO deck_metrics(deck_id, metric, value, z, pct) VALUES(?,?,?,?,?)")
	if err != nil {
		return err
	}
	defer func() { _ = mOne.Close() }()
	pending := make([]any, 0, batchRows*5)
	flush := func(all bool) error {
		for len(pending) >= batchRows*5 {
			if _, err := mBatch.ExecContext(ctx, pending[:batchRows*5]...); err != nil {
				return err
			}
			pending = append(pending[:0], pending[batchRows*5:]...)
		}
		if all {
			for i := 0; i < len(pending); i += 5 {
				if _, err := mOne.ExecContext(ctx, pending[i:i+5]...); err != nil {
					return err
				}
			}
			pending = pending[:0]
		}
		return nil
	}
	oStmt, err := tx.PrepareContext(ctx, "INSERT INTO outliers(deck_id, metric, value, z, pct, reason) VALUES(?,?,?,?,?,?)")
	if err != nil {
		return err
	}
	defer func() { _ = oStmt.Close() }()
	qStmt, err := tx.PrepareContext(ctx, "INSERT INTO quality_issues(deck_id, kind, detail) VALUES(?,?,?)")
	if err != nil {
		return err
	}
	defer func() { _ = qStmt.Close() }()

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
			pending = append(pending, id, k, dr.Metrics[k], z, pct)
		}
		if err := flush(false); err != nil {
			return err
		}
		for _, o := range dr.Outliers {
			if _, err := oStmt.ExecContext(ctx, id, o.Metric, o.Value, o.Z, o.Pct, o.Reason); err != nil {
				return err
			}
		}
		for _, is := range dr.Issues {
			if _, err := qStmt.ExecContext(ctx, id, is.Kind, is.Detail); err != nil {
				return err
			}
		}
		var games, wins any
		if dr.Deck.IsOfficial {
			games, wins = dr.Games, dr.Wins
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO deck_scores(deck_id, is_baseline, strength, strength_pct, strength_rank, strength_n,
			likes, exposure_years, likes_per_year, rating, rating_rank, nearest_id, nearest_name, nearest_dist, group_key,
			outliers, issues, games, wins, win_rate) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
			id, b2i(dr.IsBaseline), fp(dr.Strength), fp(dr.StrengthPct), nullZero(strengthRank[id]), dr.StrengthN,
			dr.Likes, nullZeroF(dr.ExposureYears), fp(dr.LikesPerYear), fp(dr.Rating), nullZero(ratingRank[id]),
			nullStr(dr.NearestID), nullStr(dr.NearestName), fp(dr.NearestDist), nullStr(dr.GroupKey),
			len(dr.Outliers), len(dr.Issues), games, wins, fp(dr.WinRate)); err != nil {
			return err
		}
	}
	if err := flush(true); err != nil {
		return err
	}
	for _, g := range res.Groups {
		for _, id := range g.DeckIDs {
			if _, err := tx.ExecContext(ctx, "INSERT OR IGNORE INTO hero_groups(group_key, group_name, deck_id, is_official) VALUES(?,?,?,?)",
				g.Key, g.Name, id, b2i(id == g.Official)); err != nil {
				return err
			}
		}
	}
	return tx.Commit()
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
		return sql.NullString{}
	}
	return s
}

func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}
