package analysis

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"math"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode"

	"umatch/internal/model"
	"umatch/internal/store"
)

// Issue — проблема качества данных.
type Issue struct {
	DeckID string
	Kind   string
	Detail string
}

// Outlier — метрика колоды, сильно отличающаяся от официальных героев.
type Outlier struct {
	Metric string
	Label  string
	Value  float64
	Z      float64
	Pct    float64
	Reason string
}

// DeckResult — итог анализа одной колоды.
type DeckResult struct {
	Deck        *model.Deck
	Metrics     Metrics
	Z           map[string]float64
	Pct         map[string]float64
	IsBaseline  bool
	Strength    *float64 // эвристическая оценка силы (0 — средний официальный герой)
	StrengthPct *float64 // перцентиль оценки среди официальных героев
	StrengthN   int      // по скольким метрикам посчитана оценка

	Likes         int
	ExposureYears float64
	LikesPerYear  *float64
	Rating        *float64 // байесовский рейтинг: лайков в год со сглаживанием

	NearestID   string
	NearestName string
	NearestDist *float64

	GroupKey string
	Outliers []Outlier
	Issues   []Issue

	Games   int
	Wins    int
	WinRate *float64 // только для официальных героев с достаточным числом партий
}

// Group — версии одного героя.
type Group struct {
	Key      string
	Name     string
	DeckIDs  []string // фанатские и официальная (если есть)
	Fan      int
	Official string // id официальной колоды или ""
}

// Correlation — связь метрики с реальной долей побед официальных героев.
type Correlation struct {
	Metric   string
	Label    string
	Weight   float64
	Pearson  float64
	Spearman float64
	N        int
}

// Result — итог анализа.
type Result struct {
	GeneratedAt  time.Time
	Config       *Config
	Decks        []*DeckResult
	ByID         map[string]*DeckResult
	Baseline     map[string]Dist
	BaselineIDs  []string
	PriorRate    float64 // средний темп лайков по базе, лайков в год
	Groups       []Group
	Correlations []Correlation
	StrengthCorr Correlation
}

// Run выполняет анализ. wins — статистика партий официальных героев по id колоды.
func Run(decks []*model.Deck, wins map[string]store.WinRecord, cfg *Config, now time.Time) *Result {
	res := &Result{GeneratedAt: now, Config: cfg, ByID: map[string]*DeckResult{}, Baseline: map[string]Dist{}}
	sc := cfg.Scoring

	// 1. Метрики и первичные проверки. Считаются параллельно: колоды независимы.
	type computed struct {
		m      Metrics
		issues []Issue
	}
	all := make([]computed, len(decks))
	var wg sync.WaitGroup
	next := make(chan int, len(decks))
	for i := range decks {
		next <- i
	}
	close(next)
	for range runtime.NumCPU() {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range next {
				m, is := DeckMetrics(decks[i], cfg)
				all[i] = computed{m, is}
			}
		}()
	}
	wg.Wait()
	for i, d := range decks {
		m, issues := all[i].m, all[i].issues
		dr := &DeckResult{Deck: d, Metrics: m, Z: map[string]float64{}, Pct: map[string]float64{}, Likes: d.Likes}
		for _, is := range issues {
			is.DeckID = d.ID
			dr.Issues = append(dr.Issues, is)
		}
		for _, w := range d.Warnings {
			dr.Issues = append(dr.Issues, Issue{DeckID: d.ID, Kind: warningKind(w), Detail: w})
		}
		if d.MissingSince != nil {
			dr.Issues = append(dr.Issues, Issue{DeckID: d.ID, Kind: "missing", Detail: "колоды больше нет в списке на сайте (с " + d.MissingSince.Format("2006-01-02") + ")"})
		}
		if d.IsOfficial {
			n, okN := m["cards_total"]
			_, okHP := m["hero_hp"]
			_, okMv := m["hero_move"]
			dr.IsBaseline = okN && okHP && okMv && n >= float64(sc.Baseline.MinCards) && n <= float64(sc.Baseline.MaxCards)
			if w, ok := wins[d.ID]; ok {
				dr.Games, dr.Wins = w.Games, w.Wins
				if w.Games >= sc.Validation.MinGames {
					r := float64(w.Wins) / float64(w.Games)
					dr.WinRate = &r
				}
			}
		}
		res.Decks = append(res.Decks, dr)
		res.ByID[d.ID] = dr
		if dr.IsBaseline {
			res.BaselineIDs = append(res.BaselineIDs, d.ID)
		}
	}

	// 2. Эталонные распределения и z-score.
	for _, def := range cfg.Metrics() {
		var xs []float64
		for _, id := range res.BaselineIDs {
			if v, ok := res.ByID[id].Metrics[def.Key]; ok {
				xs = append(xs, v)
			}
		}
		if len(xs) >= sc.Baseline.MinCount {
			d := NewDist(xs)
			if isCountMetric(def) {
				d.SDFloor = sc.Baseline.MinSDCounts
			}
			res.Baseline[def.Key] = d
		}
	}
	for _, dr := range res.Decks {
		for k, v := range dr.Metrics {
			if dist, ok := res.Baseline[k]; ok {
				dr.Z[k] = dist.Z(v)
				dr.Pct[k] = dist.Percentile(v)
			}
		}
	}

	// 3. Оценка силы — только для колод, у которых есть герой со здоровьем и карты.
	for _, dr := range res.Decks {
		if !dr.comparable() {
			continue
		}
		var s, wsum float64
		n := 0
		for k, w := range sc.Strength.Weights {
			z, ok := dr.Z[k]
			if !ok || w == 0 {
				continue
			}
			s += w * clamp(z, -4, 4)
			wsum += math.Abs(w)
			n++
		}
		if n > 0 && wsum > 0 {
			v := s / wsum
			dr.Strength, dr.StrengthN = &v, n
		}
	}
	var baseStrength []float64
	for _, id := range res.BaselineIDs {
		if s := res.ByID[id].Strength; s != nil {
			baseStrength = append(baseStrength, *s)
		}
	}
	sd := NewDist(baseStrength)
	for _, dr := range res.Decks {
		if dr.Strength != nil && sd.N > 0 {
			p := sd.Percentile(*dr.Strength)
			dr.StrengthPct = &p
		}
	}

	// 4. Выбросы.
	for _, dr := range res.Decks {
		for _, k := range sc.Outliers.Metrics {
			z, ok := dr.Z[k]
			if !ok || math.Abs(z) <= sc.Outliers.ZThreshold {
				continue
			}
			o := Outlier{Metric: k, Label: cfg.Label(k), Value: dr.Metrics[k], Z: z, Pct: dr.Pct[k]}
			o.Reason = outlierReason(o, res.Baseline[k])
			dr.Outliers = append(dr.Outliers, o)
		}
		sort.Slice(dr.Outliers, func(i, j int) bool { return math.Abs(dr.Outliers[i].Z) > math.Abs(dr.Outliers[j].Z) })
	}

	// 5. Ближайший официальный герой.
	for _, dr := range res.Decks {
		if !dr.comparable() {
			continue
		}
		bestID, best := "", math.Inf(1)
		for _, id := range res.BaselineIDs {
			if id == dr.Deck.ID {
				continue
			}
			if d, ok := distance(dr, res.ByID[id], sc.Nearest.Features); ok && d < best {
				bestID, best = id, d
			}
		}
		if bestID != "" {
			dr.NearestID, dr.NearestName = bestID, res.ByID[bestID].Deck.Name
			dr.NearestDist = &best
		}
	}

	// 6. Байесовский рейтинг по лайкам (только фанатские колоды).
	res.PriorRate = likesRating(res.Decks, sc, now)

	// 7. Версии одного героя и дубликаты.
	res.Groups = buildGroups(res.Decks, sc.Groups.MinSize)
	findDuplicates(res.Decks)

	// 8. Проверка оценки силы на реальных партиях официальных героев.
	res.Correlations, res.StrengthCorr = validate(res, cfg)
	return res
}

// comparable — у колоды достаточно данных для оценки силы и поиска похожего героя.
func (dr *DeckResult) comparable() bool {
	_, hp := dr.Metrics["hero_hp"]
	n, cards := dr.Metrics["cards_total"]
	return hp && cards && n > 0
}

// warningKind сопоставляет замечание разбора с видом проблемы.
func warningKind(w string) string {
	switch {
	case strings.Contains(w, "не распознан"):
		return "unrecognized_fighter"
	case strings.Contains(w, "отнесена к герою"):
		return "guessed_fighter"
	case strings.Contains(w, "неизвестный тип"):
		return "unknown_type"
	case strings.Contains(w, "не число"):
		return "non_numeric_value"
	case strings.Contains(w, "вместо 30"):
		return "not_30_cards"
	case strings.Contains(w, "UmDb"):
		return "incomplete_official"
	case strings.Contains(w, "набор ещё не вышел"):
		return "unreleased"
	case strings.Contains(w, "дат"):
		return "bad_date"
	case strings.Contains(w, "здоровье") || strings.Contains(w, "движение") || strings.Contains(w, "нет героя"):
		return "missing_field"
	}
	return "parse_warning"
}

func outlierReason(o Outlier, d Dist) string {
	dir := "выше"
	if o.Z < 0 {
		dir = "ниже"
	}
	share := o.Pct
	if o.Z < 0 {
		share = 100 - o.Pct
	}
	return fmt.Sprintf("%s: %s — %s, чем у %.0f%% официальных героев (у них %s–%s, в среднем %s; z = %+.1f)",
		o.Label, num(o.Value), dir, share, num(d.Min), num(d.Max), num(d.Mean), o.Z)
}

func num(v float64) string {
	if v == math.Trunc(v) {
		return fmt.Sprintf("%.0f", v)
	}
	return fmt.Sprintf("%.1f", v)
}

// distance — среднеквадратичное расстояние по z-score общих признаков.
func distance(a, b *DeckResult, features []string) (float64, bool) {
	var s float64
	n := 0
	for _, f := range features {
		za, ok1 := a.Z[f]
		zb, ok2 := b.Z[f]
		if !ok1 || !ok2 {
			continue
		}
		s += (za - zb) * (za - zb)
		n++
	}
	if n == 0 || n*2 < len(features) {
		return 0, false
	}
	return math.Sqrt(s / float64(n)), true
}

// likesRating считает байесовский рейтинг по лайкам: темп лайков в год, сглаженный к среднему
// по базе (как будто у каждой колоды есть ещё prior_years лет со средним темпом).
func likesRating(decks []*DeckResult, sc Scoring, now time.Time) float64 {
	minExp := sc.Rating.MinExposureDays / 365.25
	var sumLikes, sumExp float64
	var fans []*DeckResult
	for _, dr := range decks {
		if dr.Deck.IsOfficial {
			continue
		}
		start := firstNonNil(dr.Deck.FirstPublishedAt, dr.Deck.PublishedAt, dr.Deck.CreatedAt)
		exp := minExp
		if start != nil {
			exp = math.Max(now.Sub(*start).Hours()/24/365.25, minExp)
		}
		dr.ExposureYears = exp
		raw := float64(dr.Likes) / exp
		dr.LikesPerYear = &raw
		sumLikes += float64(dr.Likes)
		sumExp += exp
		fans = append(fans, dr)
	}
	if sumExp == 0 {
		return 0
	}
	mu := sumLikes / sumExp
	m := sc.Rating.PriorYears
	for _, dr := range fans {
		r := (float64(dr.Likes) + mu*m) / (dr.ExposureYears + m)
		dr.Rating = &r
	}
	return mu
}

func firstNonNil(ts ...*time.Time) *time.Time {
	for _, t := range ts {
		if t != nil {
			return t
		}
	}
	return nil
}

// GroupKey нормализует имя героя: верхний регистр, без пояснений в скобках, артикля THE
// и пунктуации. «The Knight (Hollow Knight)» и «the knight» дают один ключ.
func GroupKey(name string) string {
	s := strings.ToUpper(name)
	for {
		i := strings.IndexAny(s, "([")
		if i < 0 {
			break
		}
		j := strings.IndexAny(s[i:], ")]")
		if j < 0 {
			s = s[:i]
			break
		}
		s = s[:i] + " " + s[i+j+1:]
	}
	s = strings.Join(strings.Fields(s), " ")
	s = strings.TrimPrefix(s, "THE ")
	var b strings.Builder
	for _, r := range s {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func buildGroups(decks []*DeckResult, minSize int) []Group {
	byKey := map[string]*Group{}
	names := map[string]map[string]int{}
	for _, dr := range decks {
		name := dr.Deck.Name
		if h := dr.Deck.MainHero(); h != nil && h.Name != "" {
			name = h.Name
		}
		key := GroupKey(name)
		if key == "" {
			continue
		}
		dr.GroupKey = key
		g := byKey[key]
		if g == nil {
			g = &Group{Key: key}
			byKey[key] = g
			names[key] = map[string]int{}
		}
		g.DeckIDs = append(g.DeckIDs, dr.Deck.ID)
		if dr.Deck.IsOfficial {
			g.Official = dr.Deck.ID
			names[key][dr.Deck.Name] += 1000 // имя официального героя в приоритете
		} else {
			g.Fan++
			names[key][strings.TrimSpace(name)]++
		}
	}
	var out []Group
	for key, g := range byKey {
		// Группа — это несколько фанатских версий или фанатская версия официального героя.
		if g.Fan < minSize && (g.Fan < 1 || g.Official == "") {
			continue
		}
		best, bestN := "", -1
		for n, c := range names[key] {
			if c > bestN || (c == bestN && n < best) {
				best, bestN = n, c
			}
		}
		g.Name = best
		out = append(out, *g)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Fan != out[j].Fan {
			return out[i].Fan > out[j].Fan
		}
		return out[i].Key < out[j].Key
	})
	// Колодам вне групп ключ не нужен.
	inGroup := map[string]bool{}
	for _, g := range out {
		inGroup[g.Key] = true
	}
	for _, dr := range decks {
		if !inGroup[dr.GroupKey] {
			dr.GroupKey = ""
		}
	}
	return out
}

// findDuplicates ищет копии: одинаковое содержимое (герой и карты) или одинаковые название и автор.
func findDuplicates(decks []*DeckResult) {
	byHash := map[string][]*DeckResult{}
	byName := map[string][]*DeckResult{}
	official := map[string]*DeckResult{}
	for _, dr := range decks {
		if dr.Deck.IsOfficial {
			if h := contentHash(dr.Deck); h != "" {
				official[h] = dr
			}
		}
	}
	// Индекс названий карт официальных колод — чтобы находить переделки официальных героев.
	titleIdx := map[string][]*DeckResult{}
	titleCount := map[*DeckResult]int{}
	for _, dr := range decks {
		if dr.Deck.IsOfficial {
			ts := cardTitles(dr.Deck)
			titleCount[dr] = len(ts)
			for t := range ts {
				titleIdx[t] = append(titleIdx[t], dr)
			}
		}
	}
	for _, dr := range decks {
		if dr.Deck.IsOfficial {
			continue
		}
		h := contentHash(dr.Deck)
		if o := official[h]; h != "" && o != nil {
			dr.Issues = append(dr.Issues, Issue{DeckID: dr.Deck.ID, Kind: "official_copy",
				Detail: "те же герой и карты, что у официальной колоды " + o.Deck.Name})
		} else if o, same, total := closestOfficial(dr.Deck, titleIdx, titleCount); o != nil {
			dr.Issues = append(dr.Issues, Issue{DeckID: dr.Deck.ID, Kind: "official_rework",
				Detail: fmt.Sprintf("переделка официальной колоды %s: совпадают названия %d из %d карт, но числа отличаются", o.Deck.Name, same, total)})
		}
		if h != "" {
			byHash[h] = append(byHash[h], dr)
		}
		if dr.Deck.Author != "" {
			k := GroupKey(dr.Deck.Name) + "|" + strings.ToLower(dr.Deck.Author)
			byName[k] = append(byName[k], dr)
		}
	}
	mark := func(groups map[string][]*DeckResult, kind, text string) {
		for _, g := range groups {
			if len(g) < 2 {
				continue
			}
			for _, dr := range g {
				var others []string
				for _, o := range g {
					if o != dr {
						others = append(others, o.Deck.ID)
					}
				}
				sort.Strings(others)
				if len(others) > 5 {
					others = append(others[:5], fmt.Sprintf("и ещё %d", len(others)-5))
				}
				dr.Issues = append(dr.Issues, Issue{DeckID: dr.Deck.ID, Kind: kind, Detail: text + strings.Join(others, ", ")})
			}
		}
	}
	mark(byHash, "duplicate_content", "те же герой и карты, что у: ")
	mark(byName, "duplicate_name", "то же название у того же автора: ")
}

// cardTitles — множество названий карт колоды (в нижнем регистре).
func cardTitles(d *model.Deck) map[string]bool {
	out := map[string]bool{}
	for _, c := range d.Cards {
		if t := strings.ToLower(strings.TrimSpace(c.Title)); t != "" {
			out[t] = true
		}
	}
	return out
}

// closestOfficial находит официальную колоду, с которой совпадает не меньше 80% названий карт
// (в обе стороны). Так находятся фанатские переделки официальных героев.
func closestOfficial(d *model.Deck, idx map[string][]*DeckResult, counts map[*DeckResult]int) (*DeckResult, int, int) {
	titles := cardTitles(d)
	if len(titles) < 5 {
		return nil, 0, 0
	}
	hits := map[*DeckResult]int{}
	for t := range titles {
		for _, o := range idx[t] {
			hits[o]++
		}
	}
	var best *DeckResult
	bestN, bestTotal := 0, 0
	for o, n := range hits {
		total := max(len(titles), counts[o])
		if float64(n) >= 0.8*float64(total) && n > bestN {
			best, bestN, bestTotal = o, n, total
		}
	}
	return best, bestN, bestTotal
}

func contentHash(d *model.Deck) string {
	if len(d.Cards) == 0 {
		return ""
	}
	var parts []string
	for _, c := range d.Cards {
		value := ip(c.Value)
		if c.Type == model.Scheme {
			value = "-" // у схем значения нет; редактор сайта иногда ставит 1
		}
		parts = append(parts, fmt.Sprintf("%s|%s|%s|%s|%d", strings.ToLower(strings.TrimSpace(c.Title)), c.Type, value, ip(c.Boost), c.Quantity))
	}
	sort.Strings(parts)
	h := d.MainHero()
	head := ""
	if h != nil {
		head = fmt.Sprintf("%s|%s|%s|%v", strings.ToLower(h.Name), ip(h.HP), ip(h.Move), h.Ranged)
	}
	sum := sha256.Sum256([]byte(head + "\n" + strings.Join(parts, "\n")))
	return hex.EncodeToString(sum[:])
}

func ip(p *int) string {
	if p == nil {
		return "-"
	}
	return fmt.Sprint(*p)
}

// validate считает корреляцию метрик и оценки силы с долей побед официальных героев.
func validate(res *Result, cfg *Config) ([]Correlation, Correlation) {
	var ids []string
	for _, id := range res.BaselineIDs {
		if res.ByID[id].WinRate != nil {
			ids = append(ids, id)
		}
	}
	corr := func(key, label string, get func(*DeckResult) (float64, bool)) Correlation {
		var xs, ys []float64
		for _, id := range ids {
			dr := res.ByID[id]
			if v, ok := get(dr); ok {
				xs = append(xs, v)
				ys = append(ys, *dr.WinRate)
			}
		}
		return Correlation{Metric: key, Label: label, Weight: cfg.Scoring.Strength.Weights[key], Pearson: Pearson(xs, ys), Spearman: Spearman(xs, ys), N: len(xs)}
	}
	var out []Correlation
	for _, def := range cfg.Metrics() {
		if _, ok := res.Baseline[def.Key]; !ok {
			continue
		}
		k := def.Key
		c := corr(k, def.Label, func(dr *DeckResult) (float64, bool) { v, ok := dr.Metrics[k]; return v, ok })
		if !math.IsNaN(c.Spearman) {
			out = append(out, c)
		}
	}
	sort.Slice(out, func(i, j int) bool { return math.Abs(out[i].Spearman) > math.Abs(out[j].Spearman) })
	strength := corr("strength", "Оценка силы", func(dr *DeckResult) (float64, bool) {
		if dr.Strength == nil {
			return 0, false
		}
		return *dr.Strength, true
	})
	return out, strength
}

// isCountMetric — метрика считает карты (копии): для неё разброс меньше одной карты не имеет смысла.
func isCountMetric(def MetricDef) bool {
	return def.Group == "состав" || def.Group == "эффекты"
}

func clamp(v, lo, hi float64) float64 {
	return math.Max(lo, math.Min(hi, v))
}
