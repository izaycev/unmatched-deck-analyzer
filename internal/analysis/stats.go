package analysis

import (
	"math"
	"sort"
)

// Dist — распределение метрики у эталона (официальных героев).
type Dist struct {
	N    int
	Mean float64
	SD   float64
	Min  float64
	Max  float64
	// SDFloor — нижняя граница разброса при расчёте z. Для метрик-счётчиков карт — 1 карта:
	// иначе редкая у официальных героев механика (в среднем 0,04 карты) давала бы z = +8 за одну карту.
	SDFloor float64
	sorted  []float64
}

// NewDist строит распределение по значениям.
func NewDist(xs []float64) Dist {
	d := Dist{N: len(xs)}
	if d.N == 0 {
		return d
	}
	d.sorted = append([]float64(nil), xs...)
	sort.Float64s(d.sorted)
	d.Min, d.Max = d.sorted[0], d.sorted[d.N-1]
	d.Mean = mean(xs)
	d.SD = stddev(xs, d.Mean)
	return d
}

// Z — стандартизованное отклонение. Если разброса у эталона нет, z = 0 для равного значения
// и ±(порог+1) для отличающегося — такая метрика всё равно заметно выделяется.
func (d Dist) Z(x float64) float64 {
	if d.N == 0 {
		return 0
	}
	sd := math.Max(d.SD, d.SDFloor)
	if sd < 1e-9 {
		switch {
		case x > d.Mean+1e-9:
			return 3
		case x < d.Mean-1e-9:
			return -3
		}
		return 0
	}
	return (x - d.Mean) / sd
}

// Percentile — доля эталонных значений меньше x (равные считаются наполовину), в процентах.
func (d Dist) Percentile(x float64) float64 {
	if d.N == 0 {
		return 0
	}
	lo := sort.SearchFloat64s(d.sorted, x)
	hi := sort.Search(len(d.sorted), func(i int) bool { return d.sorted[i] > x })
	return 100 * (float64(lo) + float64(hi-lo)/2) / float64(d.N)
}

func mean(xs []float64) float64 {
	if len(xs) == 0 {
		return 0
	}
	s := 0.0
	for _, x := range xs {
		s += x
	}
	return s / float64(len(xs))
}

// stddev — выборочное стандартное отклонение (n−1).
func stddev(xs []float64, m float64) float64 {
	if len(xs) < 2 {
		return 0
	}
	s := 0.0
	for _, x := range xs {
		s += (x - m) * (x - m)
	}
	return math.Sqrt(s / float64(len(xs)-1))
}

// Median — медиана.
func Median(xs []float64) float64 {
	if len(xs) == 0 {
		return math.NaN()
	}
	s := append([]float64(nil), xs...)
	sort.Float64s(s)
	n := len(s)
	if n%2 == 1 {
		return s[n/2]
	}
	return (s[n/2-1] + s[n/2]) / 2
}

// Pearson — коэффициент корреляции Пирсона (NaN, если не определён).
func Pearson(x, y []float64) float64 {
	if len(x) != len(y) || len(x) < 3 {
		return math.NaN()
	}
	mx, my := mean(x), mean(y)
	var sxy, sxx, syy float64
	for i := range x {
		dx, dy := x[i]-mx, y[i]-my
		sxy += dx * dy
		sxx += dx * dx
		syy += dy * dy
	}
	if sxx == 0 || syy == 0 {
		return math.NaN()
	}
	return sxy / math.Sqrt(sxx*syy)
}

// Spearman — ранговая корреляция Спирмена (Пирсон по рангам с учётом равных значений).
func Spearman(x, y []float64) float64 {
	return Pearson(ranks(x), ranks(y))
}

func ranks(xs []float64) []float64 {
	idx := make([]int, len(xs))
	for i := range idx {
		idx[i] = i
	}
	sort.Slice(idx, func(a, b int) bool { return xs[idx[a]] < xs[idx[b]] })
	r := make([]float64, len(xs))
	for i := 0; i < len(idx); {
		j := i
		for j+1 < len(idx) && xs[idx[j+1]] == xs[idx[i]] {
			j++
		}
		avg := float64(i+j)/2 + 1
		for k := i; k <= j; k++ {
			r[idx[k]] = avg
		}
		i = j + 1
	}
	return r
}
