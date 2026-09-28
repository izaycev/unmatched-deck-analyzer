package report

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"umatch/internal/results"
	"umatch/internal/testutil"
)

func TestReport(t *testing.T) {
	st := testutil.AnalyzedDB(t)
	d, err := results.Load(context.Background(), st)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "out", "report.html")
	n, err := Write(path, d, Options{BaseURL: "https://unmatched.cards"})
	if err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(path)
	html := string(b)
	if n < 4<<20 || !strings.Contains(html, "plotly.js v") {
		t.Errorf("plotly не встроен: %d байт", n)
	}
	for _, want := range []string{"<h2>Обзор базы</h2>", "эвристика", "id=\"chart-scatter\"", "id=\"all-table\"", "Версии одного героя"} {
		if !strings.Contains(html, want) {
			t.Errorf("в отчёте нет %q", want)
		}
	}
	if strings.Contains(html, "src=\"http") || strings.Contains(html, "href=\"http://") {
		t.Error("отчёт не должен загружать внешние ресурсы")
	}
	// Данные отчёта — корректный JSON внутри <script type="application/json">.
	start := strings.Index(html, `<script type="application/json" id="data">`)
	end := strings.Index(html[start:], "</script>")
	raw := html[start+len(`<script type="application/json" id="data">`) : start+end]
	var p payload
	if err := json.Unmarshal([]byte(raw), &p); err != nil {
		t.Fatalf("данные отчёта не JSON: %v", err)
	}
	if len(p.Decks.ID) != len(d.Decks) || len(p.Hists) == 0 || len(p.TopRating) == 0 || len(p.Unbalanced) == 0 || len(p.Groups) == 0 {
		t.Errorf("данные отчёта неполные: колод %d, гистограмм %d, топ %d, дисбаланс %d, групп %d",
			len(p.Decks.ID), len(p.Hists), len(p.TopRating), len(p.Unbalanced), len(p.Groups))
	}
	if p.Meta["rhoN"].(float64) < 50 {
		t.Errorf("нет проверки оценки силы: %v", p.Meta)
	}
	// Доли колод с выбросами: у официальных — по эталону, счётчики не растут с порогом.
	fanOut, _ := p.Meta["fanOut"].([]any)
	baseOut, _ := p.Meta["baseOut"].([]any)
	if len(fanOut) != 3 || len(baseOut) != 3 || fanOut[0].(float64) < fanOut[1].(float64) ||
		baseOut[0].(float64) > p.Meta["baseline"].(float64) || fanOut[0].(float64) != p.Meta["unbalanced"].(float64) {
		t.Errorf("доли выбросов: фанатские %v, официальные %v, meta %v", fanOut, baseOut, p.Meta)
	}
}

func TestMakeHist(t *testing.T) {
	h := makeHist("hero_hp", "Здоровье", []float64{10, 12, 14, 14, 100}, []float64{12, 14, 16})
	if len(h.X) != len(h.Fan) || len(h.Labels) != len(h.Fan) {
		t.Fatalf("размеры не совпадают: %+v", h)
	}
	sum := 0.0
	for _, v := range h.Fan {
		sum += v
	}
	if sum < 99.9 || sum > 100.1 {
		t.Errorf("проценты фанатских не дают 100: %v", sum)
	}
	if !strings.HasPrefix(h.Labels[len(h.Labels)-1], "≥") {
		t.Errorf("выброс 100 должен попасть в крайний столбец: %v", h.Labels)
	}
}
