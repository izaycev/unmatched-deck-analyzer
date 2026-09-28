// Package report строит HTML-отчёт одним самодостаточным файлом: данные, стили,
// скрипты и plotly.js встроены, отчёт открывается без интернета.
package report

import (
	"bytes"
	"database/sql/driver"
	_ "embed"
	"encoding/json"
	"fmt"
	"html/template"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"umatch/internal/results"
)

//go:embed assets/plotly.min.js
var plotlyJS string

//go:embed assets/report.css
var reportCSS string

//go:embed assets/report.js
var reportJS string

//go:embed assets/report.html.tmpl
var pageTmpl string

// Options — параметры отчёта.
type Options struct {
	BaseURL        string // https://unmatched.cards — для ссылок на колоды
	TopRating      int    // сколько колод в топе по рейтингу
	TopUnbalanced  int    // сколько колод в списке потенциально несбалансированных
	MinLikesForTop int
}

func (o *Options) defaults() {
	if o.TopRating <= 0 {
		o.TopRating = 100
	}
	if o.TopUnbalanced <= 0 {
		o.TopUnbalanced = 300
	}
	if o.MinLikesForTop <= 0 {
		o.MinLikesForTop = 3
	}
	o.BaseURL = strings.TrimRight(o.BaseURL, "/")
}

// Write строит отчёт и записывает его в path (через временный файл).
func Write(path string, d *results.Data, o Options) (int64, error) {
	b, err := Build(d, o)
	if err != nil {
		return 0, err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return 0, err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return 0, err
	}
	return int64(len(b)), os.Rename(tmp, path)
}

// Build возвращает HTML отчёта.
func Build(d *results.Data, o Options) ([]byte, error) {
	o.defaults()
	payload, err := json.Marshal(buildData(d, o))
	if err != nil {
		return nil, err
	}
	t, err := template.New("report").Parse(pageTmpl)
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	err = t.Execute(&buf, map[string]any{
		"Title":     "Баланс фанатских колод Unmatched",
		"Generated": time.Now().Format("2006-01-02 15:04"),
		"CSS":       template.CSS(reportCSS), //nolint:gosec // наш встроенный файл
		"Plotly":    template.JS(plotlyJS),   //nolint:gosec // встроенная библиотека
		"JS":        template.JS(reportJS),   //nolint:gosec // наш встроенный файл
		"Data":      template.JS(payload),    //nolint:gosec // json.Marshal экранирует <, >, &
	})
	return buf.Bytes(), err
}

// num — число для JSON: NaN и отсутствующие значения становятся null.
type num float64

func (n num) MarshalJSON() ([]byte, error) {
	f := float64(n)
	if math.IsNaN(f) || math.IsInf(f, 0) {
		return []byte("null"), nil
	}
	return []byte(fmt.Sprintf("%.4g", f)), nil
}

func nfv(v driver.Valuer) num {
	x, _ := v.Value()
	switch t := x.(type) {
	case float64:
		return num(t)
	case int64:
		return num(t)
	}
	return num(math.NaN())
}

type columns struct {
	ID       []string `json:"id"`
	Name     []string `json:"name"`
	Author   []string `json:"author"`
	Official []int    `json:"off"`
	Baseline []int    `json:"base"`
	Lang     []string `json:"lang"`
	Likes    []int    `json:"likes"`
	Rating   []num    `json:"rating"`
	LPY      []num    `json:"lpy"`
	Strength []num    `json:"str"`
	SPct     []num    `json:"spct"`
	HP       []num    `json:"hp"`
	Move     []num    `json:"mv"`
	Ranged   []int    `json:"rng"`
	Atk      []num    `json:"atk"`
	Def      []num    `json:"def"`
	Boost    []num    `json:"boost"`
	SkHP     []num    `json:"skhp"`
	Cards    []int    `json:"cards"`
	Sidekick []string `json:"sk"`
	Nearest  []string `json:"near"`
	Group    []string `json:"grp"`
	Out      []int    `json:"out"`
	Issues   []int    `json:"iss"`
	Updated  []string `json:"upd"`
	Win      []num    `json:"win"`
	Games    []num    `json:"games"`
	Short    []string `json:"why"`  // кратко о выбросах
	Path     []string `json:"path"` // путь на сайте
}

type hist struct {
	Key    string    `json:"key"`
	Label  string    `json:"label"`
	X      []float64 `json:"x"`      // центры интервалов
	Labels []string  `json:"labels"` // подписи интервалов для подсказок`
	Fan    []float64 `json:"fan"`
	Off    []float64 `json:"off"`
	FanN   int       `json:"fanN"`
	OffN   int       `json:"offN"`
	FanMed num       `json:"fanMed"`
	OffMed num       `json:"offMed"`
	FanP10 num       `json:"fanP10"`
	FanP90 num       `json:"fanP90"`
	OffP10 num       `json:"offP10"`
	OffP90 num       `json:"offP90"`
}

type corr struct {
	Label string `json:"label"`
	Rho   num    `json:"rho"`
	R     num    `json:"r"`
	N     int    `json:"n"`
	W     num    `json:"w"`
}

type unbalanced struct {
	I       int      `json:"i"`
	Reasons []string `json:"reasons"`
}

type group struct {
	Key      string `json:"key"`
	Name     string `json:"name"`
	Members  []int  `json:"m"`
	Official int    `json:"off"`
}

type issueCount struct {
	Kind  string `json:"kind"`
	Label string `json:"label"`
	Decks int    `json:"decks"`
}

type payload struct {
	Meta       map[string]any `json:"meta"`
	Decks      columns        `json:"decks"`
	Hists      []hist         `json:"hists"`
	Langs      [][2]any       `json:"langs"`
	Corr       []corr         `json:"corr"`
	Unbalanced []unbalanced   `json:"unbalanced"`
	TopRating  []int          `json:"topRating"`
	Groups     []group        `json:"groups"`
	Issues     []issueCount   `json:"issues"`
}

// Метрики на графиках распределений (в этом порядке).
var histMetrics = []string{"hero_hp", "hero_move", "total_hp", "attack_avg", "defense_avg", "boost_avg", "n_scheme", "cards_total", "strength"}

func buildData(d *results.Data, o Options) payload {
	p := payload{Meta: map[string]any{}}
	c := &p.Decks
	idx := map[string]int{}
	metric := func(x *results.Deck, k string) num {
		if v, _, ok := d.Metric(x, k); ok {
			return num(v)
		}
		return num(math.NaN())
	}
	authors, langs := map[string]bool{}, map[string]int{}
	fan, off, baseline := 0, 0, 0
	for i, x := range d.Decks {
		idx[x.ID] = i
		c.ID = append(c.ID, x.ID)
		c.Name = append(c.Name, x.Name)
		c.Author = append(c.Author, x.Author)
		c.Official = append(c.Official, b2i(x.IsOfficial()))
		c.Baseline = append(c.Baseline, b2i(x.IsBaseline))
		lang := x.Language
		if lang == "" {
			lang = "und"
		}
		c.Lang = append(c.Lang, lang)
		c.Likes = append(c.Likes, x.Likes)
		c.Rating = append(c.Rating, nfv(x.Rating))
		c.LPY = append(c.LPY, nfv(x.LikesPerYear))
		c.Strength = append(c.Strength, nfv(x.Strength))
		c.SPct = append(c.SPct, nfv(x.StrengthPct))
		c.HP = append(c.HP, metric(x, "hero_hp"))
		c.Move = append(c.Move, nfv(x.HeroMove))
		c.Ranged = append(c.Ranged, b2i(x.HeroRanged))
		c.Atk = append(c.Atk, metric(x, "attack_avg"))
		c.Def = append(c.Def, metric(x, "defense_avg"))
		c.Boost = append(c.Boost, metric(x, "boost_avg"))
		c.SkHP = append(c.SkHP, metric(x, "sidekick_hp_total"))
		c.Cards = append(c.Cards, x.TotalCards)
		c.Sidekick = append(c.Sidekick, x.Sidekicks)
		c.Nearest = append(c.Nearest, x.NearestName)
		c.Group = append(c.Group, x.GroupKey)
		c.Out = append(c.Out, x.Outliers)
		c.Issues = append(c.Issues, x.Issues)
		upd := x.Updated
		if len(upd) >= 10 {
			upd = upd[:10]
		}
		c.Updated = append(c.Updated, upd)
		c.Win = append(c.Win, nfv(x.WinRate))
		c.Games = append(c.Games, nfv(x.Games))
		c.Short = append(c.Short, "")
		c.Path = append(c.Path, strings.TrimPrefix(x.URL, o.BaseURL))
		if x.IsOfficial() {
			off++
			if x.IsBaseline {
				baseline++
			}
		} else {
			fan++
			if x.Author != "" {
				authors[strings.ToLower(x.Author)] = true
			}
			langs[lang]++
		}
	}

	// Причины выбросов: кратко — для таблицы, полностью — для списка несбалансированных.
	labels := map[string]string{}
	for _, m := range d.Metrics {
		labels[m.Key] = m.Label
	}
	full := map[int][]string{}
	maxZ := map[int]float64{}
	for _, ol := range d.Outliers {
		i, ok := idx[ol.DeckID]
		if !ok {
			continue
		}
		full[i] = append(full[i], ol.Reason)
		maxZ[i] = math.Max(maxZ[i], math.Abs(ol.Z))
		if n := strings.Count(c.Short[i], ";"); n < 3 {
			if c.Short[i] != "" {
				c.Short[i] += "; "
			}
			c.Short[i] += fmt.Sprintf("%s %s (z %+.1f)", strings.TrimSuffix(labels[ol.Metric], " (карт)"), trimNum(ol.Value), ol.Z)
		}
	}
	var unb []int
	for i := range full {
		if c.Official[i] == 0 {
			unb = append(unb, i)
		}
	}
	// Для сравнения: сколько официальных героев (эталон) с тем же числом выбросов.
	var fanOut, baseOut [3]int
	for i, x := range d.Decks {
		dst := &fanOut
		if x.IsOfficial() {
			if !x.IsBaseline {
				continue
			}
			dst = &baseOut
		}
		for k := range dst {
			if c.Out[i] > k {
				dst[k]++
			}
		}
	}
	sort.Slice(unb, func(a, b int) bool {
		ia, ib := unb[a], unb[b]
		if c.Out[ia] != c.Out[ib] {
			return c.Out[ia] > c.Out[ib]
		}
		if maxZ[ia] != maxZ[ib] {
			return maxZ[ia] > maxZ[ib]
		}
		return c.Likes[ia] > c.Likes[ib]
	})
	for k, i := range unb {
		if k >= o.TopUnbalanced {
			break
		}
		p.Unbalanced = append(p.Unbalanced, unbalanced{I: i, Reasons: full[i]})
	}

	// Топ по рейтингу.
	var rated []int
	for i := range c.ID {
		if c.Official[i] == 0 && !math.IsNaN(float64(c.Rating[i])) && c.Likes[i] >= o.MinLikesForTop {
			rated = append(rated, i)
		}
	}
	sort.SliceStable(rated, func(a, b int) bool { return c.Rating[rated[a]] > c.Rating[rated[b]] })
	if len(rated) > o.TopRating {
		rated = rated[:o.TopRating]
	}
	p.TopRating = rated

	// Распределения: фанатские против официального эталона.
	for _, k := range histMetrics {
		var fv, ov []float64
		label := labels[k]
		for i, x := range d.Decks {
			var v float64
			var ok bool
			if k == "strength" {
				v, ok = float64(c.Strength[i]), !math.IsNaN(float64(c.Strength[i]))
				label = "Оценка силы (эвристика)"
			} else {
				v, _, ok = d.Metric(x, k)
			}
			if !ok {
				continue
			}
			switch {
			case !x.IsOfficial():
				fv = append(fv, v)
			case x.IsBaseline:
				ov = append(ov, v)
			}
		}
		if len(fv)+len(ov) == 0 {
			continue
		}
		p.Hists = append(p.Hists, makeHist(k, label, fv, ov))
	}

	for l, n := range langs {
		p.Langs = append(p.Langs, [2]any{l, n})
	}
	sort.Slice(p.Langs, func(i, j int) bool { return p.Langs[i][1].(int) > p.Langs[j][1].(int) })

	for _, m := range d.Metrics {
		if m.WinN < 5 || !m.WinSpearman.Valid {
			continue
		}
		p.Corr = append(p.Corr, corr{Label: m.Label, Rho: num(m.WinSpearman.Float64), R: nfv(m.WinPearson), N: m.WinN, W: nfv(m.Weight)})
	}
	sort.Slice(p.Corr, func(i, j int) bool { return math.Abs(float64(p.Corr[i].Rho)) > math.Abs(float64(p.Corr[j].Rho)) })

	for _, g := range d.GroupList() {
		gr := group{Key: g[0].Key, Name: g[0].Name, Official: -1}
		for _, m := range g {
			i, ok := idx[m.DeckID]
			if !ok {
				continue
			}
			if m.IsOfficial {
				gr.Official = i
			} else {
				gr.Members = append(gr.Members, i)
			}
		}
		if len(gr.Members) > 0 {
			p.Groups = append(p.Groups, gr)
		}
	}

	counts := map[string]map[string]bool{}
	for _, is := range d.Issues {
		if counts[is.Kind] == nil {
			counts[is.Kind] = map[string]bool{}
		}
		counts[is.Kind][is.DeckID] = true
	}
	for k, ids := range counts {
		p.Issues = append(p.Issues, issueCount{Kind: k, Label: results.IssueLabel(k), Decks: len(ids)})
	}
	sort.Slice(p.Issues, func(i, j int) bool { return p.Issues[i].Decks > p.Issues[j].Decks })

	p.Meta = map[string]any{
		"baseURL":    o.BaseURL,
		"generated":  time.Now().Format("2006-01-02 15:04"),
		"analyzed":   d.Run.CreatedAt.Local().Format("2006-01-02 15:04"),
		"decks":      len(d.Decks),
		"fan":        fan,
		"official":   off,
		"baseline":   baseline,
		"authors":    len(authors),
		"languages":  len(langs),
		"rho":        nfv(d.Run.StrengthSpearman),
		"r":          nfv(d.Run.StrengthPearson),
		"rhoN":       d.Run.StrengthN,
		"priorRate":  num(d.Run.PriorRate),
		"unbalanced": len(unb),
		"fanOut":     fanOut,
		"baseOut":    baseOut,
		"minLikes":   o.MinLikesForTop,
		"config":     d.Run.ConfigSources,
	}
	return p
}

// makeHist строит гистограммы в процентах. Границы — по эталону и 1–99% фанатских значений,
// всё, что за ними, попадает в крайние столбцы («≤» и «≥»).
func makeHist(key, label string, fan, off []float64) hist {
	h := hist{Key: key, Label: label, FanN: len(fan), OffN: len(off)}
	all := append(append([]float64(nil), off...), quantiles(fan, 0.01, 0.99)...)
	lo, hi := math.Inf(1), math.Inf(-1)
	for _, v := range all {
		lo, hi = math.Min(lo, v), math.Max(hi, v)
	}
	if math.IsInf(lo, 0) {
		return h
	}
	integer := isInteger(fan) && isInteger(off)
	var edges []float64
	if integer {
		lo, hi = math.Floor(lo), math.Ceil(hi)
		step := math.Max(1, math.Ceil((hi-lo+1)/24))
		for v := lo; v <= hi+step/2; v += step {
			edges = append(edges, v)
		}
	} else {
		if hi-lo < 1e-9 {
			hi = lo + 1
		}
		n := 20
		step := (hi - lo) / float64(n)
		for i := 0; i <= n; i++ {
			edges = append(edges, lo+float64(i)*step)
		}
	}
	nb := len(edges)
	if !integer {
		nb--
	}
	bin := func(v float64) int {
		if integer {
			i := int((v - edges[0]) / (edges[1%len(edges)] - edges[0] + boolF(len(edges) == 1)))
			return clampInt(i, 0, nb-1)
		}
		i := int((v - edges[0]) / (edges[1] - edges[0]))
		return clampInt(i, 0, nb-1)
	}
	h.Fan, h.Off = make([]float64, nb), make([]float64, nb)
	for _, v := range fan {
		h.Fan[bin(v)]++
	}
	for _, v := range off {
		h.Off[bin(v)]++
	}
	for i := range h.Fan {
		h.Fan[i] = pct(h.Fan[i], len(fan))
		h.Off[i] = pct(h.Off[i], len(off))
	}
	for i := 0; i < nb; i++ {
		var l string
		switch {
		case integer && len(edges) > 1 && edges[1]-edges[0] > 1:
			l = fmt.Sprintf("%s–%s", trimNum(edges[i]), trimNum(edges[i]+edges[1]-edges[0]-1))
		case integer:
			l = trimNum(edges[i])
		default:
			l = fmt.Sprintf("%.2f–%.2f", edges[i], edges[i+1])
		}
		if i == 0 {
			l = "≤ " + l
		}
		if i == nb-1 {
			l = "≥ " + l
		}
		h.Labels = append(h.Labels, l)
		step := 1.0
		if len(edges) > 1 {
			step = edges[1] - edges[0]
		}
		if integer {
			h.X = append(h.X, edges[i]+(step-1)/2)
		} else {
			h.X = append(h.X, math.Round((edges[i]+step/2)*1000)/1000)
		}
	}
	q := func(xs []float64, p float64) num {
		if len(xs) == 0 {
			return num(math.NaN())
		}
		return num(quantiles(xs, p)[0])
	}
	h.FanMed, h.OffMed = q(fan, 0.5), q(off, 0.5)
	h.FanP10, h.FanP90 = q(fan, 0.1), q(fan, 0.9)
	h.OffP10, h.OffP90 = q(off, 0.1), q(off, 0.9)
	return h
}

func quantiles(xs []float64, ps ...float64) []float64 {
	if len(xs) == 0 {
		return nil
	}
	s := append([]float64(nil), xs...)
	sort.Float64s(s)
	out := make([]float64, len(ps))
	for i, p := range ps {
		out[i] = s[clampInt(int(math.Round(p*float64(len(s)-1))), 0, len(s)-1)]
	}
	return out
}

func isInteger(xs []float64) bool {
	for _, v := range xs {
		if v != math.Trunc(v) {
			return false
		}
	}
	return true
}

func pct(n float64, total int) float64 {
	if total == 0 {
		return 0
	}
	return math.Round(1000*n/float64(total)) / 10
}

func trimNum(v float64) string {
	if v == math.Trunc(v) {
		return fmt.Sprintf("%.0f", v)
	}
	return fmt.Sprintf("%.2f", v)
}

func clampInt(v, lo, hi int) int {
	return max(lo, min(hi, v))
}

func boolF(b bool) float64 {
	if b {
		return 1
	}
	return 0
}

func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}
