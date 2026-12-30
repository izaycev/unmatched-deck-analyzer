// Package analysis считает метрики колод, сравнивает их с официальными героями и между собой,
// строит эвристическую «оценку силы», байесовский рейтинг и проверки качества данных.
package analysis

import (
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"unicode"

	"github.com/BurntSushi/toml"

	"umatch/configs"
)

// Config — настройки анализа из configs/keywords.toml и configs/scoring.toml.
type Config struct {
	Categories      []Category
	Scoring         Scoring
	Sources         []string // откуда прочитаны файлы (для отчёта)
	officialEffects map[string]officialEffectRecord
}

type officialEffectRecord struct {
	DeckHash string  `json:"deckHash"`
	Metrics  Metrics `json:"metrics"`
}

//go:embed official-effects.json
var officialEffectsJSON []byte

// Category — категория ключевых действий.
type Category struct {
	Key      string   `toml:"key"`
	Label    string   `toml:"label"`
	Fields   []string `toml:"fields"`
	Patterns []string `toml:"patterns"`

	pats   []pattern
	fields map[string]bool
}

// pattern — скомпилированный шаблон и литерал, который обязан встретиться в тексте:
// быстрая проверка strings.Contains отсекает большинство текстов до запуска regexp.
type pattern struct {
	literal string
	re      *regexp.Regexp
}

// Match сообщает, есть ли в тексте (в нижнем регистре) действие этой категории.
func (c *Category) Match(lower string) bool {
	for _, p := range c.pats {
		if p.literal != "" && !strings.Contains(lower, p.literal) {
			continue
		}
		if p.re.MatchString(lower) {
			return true
		}
	}
	return false
}

// Scoring — scoring.toml.
type Scoring struct {
	Baseline struct {
		MinCards int `toml:"min_cards"`
		MaxCards int `toml:"max_cards"`
		MinCount int `toml:"min_count"`
		// MinSDCounts — минимальный разброс для метрик-счётчиков карт (состав, эффекты).
		MinSDCounts float64 `toml:"min_sd_counts"`
	} `toml:"baseline"`
	Outliers struct {
		ZThreshold float64  `toml:"z_threshold"`
		Metrics    []string `toml:"metrics"`
	} `toml:"outliers"`
	Rating struct {
		PriorYears      float64 `toml:"prior_years"`
		MinExposureDays float64 `toml:"min_exposure_days"`
		MinLikesForTop  int     `toml:"min_likes_for_top"`
	} `toml:"rating"`
	Nearest struct {
		Features []string `toml:"features"`
	} `toml:"nearest"`
	Strength struct {
		Weights map[string]float64 `toml:"weights"`
	} `toml:"strength"`
	Groups struct {
		MinSize int `toml:"min_size"`
	} `toml:"groups"`
	Validation struct {
		MinGames int `toml:"min_games"`
	} `toml:"validation"`
}

var validFields = map[string]bool{"basic": true, "immediate": true, "during": true, "after": true}

// LoadConfig читает конфигурацию из каталога dir; отсутствующие файлы берутся из встроенных.
func LoadConfig(dir string) (*Config, error) {
	cfg := &Config{}
	read := func(name string) ([]byte, error) {
		if dir != "" {
			p := filepath.Join(dir, name)
			b, err := os.ReadFile(p)
			if err == nil {
				cfg.Sources = append(cfg.Sources, p)
				return b, nil
			}
			if !errors.Is(err, fs.ErrNotExist) {
				return nil, err
			}
		}
		cfg.Sources = append(cfg.Sources, "встроенный "+name)
		return configs.FS.ReadFile(name)
	}

	kb, err := read("keywords.toml")
	if err != nil {
		return nil, err
	}
	var kw struct {
		Category []Category `toml:"category"`
	}
	if _, err := toml.Decode(string(kb), &kw); err != nil {
		return nil, fmt.Errorf("keywords.toml: %w", err)
	}
	seen := map[string]bool{}
	for i := range kw.Category {
		c := &kw.Category[i]
		c.Key = strings.TrimSpace(c.Key)
		if c.Key == "" || seen[c.Key] {
			return nil, fmt.Errorf("keywords.toml: пустой или повторяющийся key у категории %q", c.Label)
		}
		seen[c.Key] = true
		if c.Label == "" {
			c.Label = c.Key
		}
		if len(c.Patterns) == 0 {
			return nil, fmt.Errorf("keywords.toml: у категории %s нет patterns", c.Key)
		}
		for _, p := range c.Patterns {
			if _, err := regexp.Compile("(?i)" + p); err != nil {
				return nil, fmt.Errorf("keywords.toml, категория %s, шаблон %q: %w", c.Key, p, err)
			}
			// Тексты сравниваются в нижнем регистре. Флаг (?i) заметно замедляет Go regexp,
			// поэтому он включается, только если в шаблоне есть заглавные буквы.
			expr := p
			if hasUpperLiteral(p) {
				expr = "(?i)" + p
			}
			pt := pattern{re: regexp.MustCompile(expr)}
			if !hasUpperLiteral(p) {
				lit, _ := regexp.MustCompile(strings.TrimPrefix(p, `\b`)).LiteralPrefix()
				pt.literal = lit
			}
			c.pats = append(c.pats, pt)
		}
		c.fields = map[string]bool{}
		for _, f := range c.Fields {
			if !validFields[f] {
				return nil, fmt.Errorf("keywords.toml, категория %s: неизвестное поле %q (basic, immediate, during, after)", c.Key, f)
			}
			c.fields[f] = true
		}
		if len(c.fields) == 0 {
			for f := range validFields {
				c.fields[f] = true
			}
		}
	}
	cfg.Categories = kw.Category
	var snapshot struct {
		KeywordsHash string                          `json:"keywordsHash"`
		Decks        map[string]officialEffectRecord `json:"decks"`
	}
	if err := json.Unmarshal(officialEffectsJSON, &snapshot); err != nil {
		return nil, fmt.Errorf("official-effects.json: %w", err)
	}
	hash := sha256.Sum256(kb)
	if snapshot.KeywordsHash == hex.EncodeToString(hash[:]) {
		cfg.officialEffects = snapshot.Decks
	}

	sb, err := read("scoring.toml")
	if err != nil {
		return nil, err
	}
	if _, err := toml.Decode(string(sb), &cfg.Scoring); err != nil {
		return nil, fmt.Errorf("scoring.toml: %w", err)
	}
	cfg.defaults()
	return cfg, cfg.validate()
}

// hasUpperLiteral — есть ли в шаблоне заглавные буквы вне escape-последовательностей (\pL, \D и т.п.).
func hasUpperLiteral(p string) bool {
	rs := []rune(p)
	for i := 0; i < len(rs); i++ {
		if rs[i] == '\\' {
			i++
			if i < len(rs) && (rs[i] == 'p' || rs[i] == 'P') && i+1 < len(rs) && rs[i+1] == '{' {
				for i < len(rs) && rs[i] != '}' {
					i++
				}
			} else if i < len(rs) && (rs[i] == 'p' || rs[i] == 'P') {
				i++ // \pL: одна буква класса
			}
			continue
		}
		if unicode.IsUpper(rs[i]) {
			return true
		}
	}
	return false
}

func (c *Config) defaults() {
	s := &c.Scoring
	if s.Baseline.MinCards == 0 {
		s.Baseline.MinCards = 25
	}
	if s.Baseline.MaxCards == 0 {
		s.Baseline.MaxCards = 40
	}
	if s.Baseline.MinCount == 0 {
		s.Baseline.MinCount = 10
	}
	if s.Baseline.MinSDCounts == 0 {
		s.Baseline.MinSDCounts = 1
	}
	if s.Outliers.ZThreshold == 0 {
		s.Outliers.ZThreshold = 2
	}
	if s.Rating.PriorYears == 0 {
		s.Rating.PriorYears = 1
	}
	if s.Rating.MinExposureDays == 0 {
		s.Rating.MinExposureDays = 30
	}
	if s.Groups.MinSize == 0 {
		s.Groups.MinSize = 2
	}
	if s.Validation.MinGames == 0 {
		s.Validation.MinGames = 30
	}
}

// validate проверяет, что все упомянутые метрики существуют.
func (c *Config) validate() error {
	known := map[string]bool{}
	for _, m := range c.Metrics() {
		known[m.Key] = true
	}
	var errs []error
	check := func(where string, keys []string) {
		for _, k := range keys {
			if !known[k] {
				errs = append(errs, fmt.Errorf("scoring.toml, %s: неизвестная метрика %q", where, k))
			}
		}
	}
	check("[outliers] metrics", c.Scoring.Outliers.Metrics)
	check("[nearest] features", c.Scoring.Nearest.Features)
	for k := range c.Scoring.Strength.Weights {
		check("[strength.weights]", []string{k})
	}
	return errors.Join(errs...)
}

// MetricDef — описание метрики.
type MetricDef struct {
	Key   string
	Label string
	Group string // состав | значения | бойцы | эффекты | особая способность
}

// Metrics — все метрики: фиксированные и по категориям эффектов.
func (c *Config) Metrics() []MetricDef {
	out := append([]MetricDef(nil), baseMetrics...)
	for _, cat := range c.Categories {
		out = append(out, MetricDef{Key: "kw_" + cat.Key, Label: cat.Label + " (карт)", Group: "эффекты"})
	}
	for _, cat := range c.Categories {
		out = append(out, MetricDef{Key: "special_" + cat.Key, Label: cat.Label + " (в способности героя)", Group: "особая способность"})
	}
	return out
}

// Label возвращает подпись метрики.
func (c *Config) Label(key string) string {
	for _, m := range c.Metrics() {
		if m.Key == key {
			return m.Label
		}
	}
	return key
}

var baseMetrics = []MetricDef{
	{"cards_total", "Карт в колоде", "состав"},
	{"n_attack", "Атак", "состав"},
	{"n_defense", "Защит", "состав"},
	{"n_versatile", "Универсальных", "состав"},
	{"n_scheme", "Схем", "состав"},
	{"hero_only_cards", "Карт только для героя", "состав"},
	{"sidekick_only_cards", "Карт только для помощника", "состав"},
	{"any_cards", "Карт для любого бойца", "состав"},
	{"attack_sum", "Сумма значений атаки", "значения"},
	{"attack_avg", "Средняя атака", "значения"},
	{"defense_sum", "Сумма значений защиты", "значения"},
	{"defense_avg", "Средняя защита", "значения"},
	{"boost_sum", "Сумма усилений (boost)", "значения"},
	{"boost_avg", "Средний boost", "значения"},
	{"hero_attack_avg", "Средняя атака героя", "значения"},
	{"hero_defense_avg", "Средняя защита героя", "значения"},
	{"sidekick_attack_avg", "Средняя атака помощника", "значения"},
	{"sidekick_defense_avg", "Средняя защита помощника", "значения"},
	{"hero_hp", "Здоровье героя", "бойцы"},
	{"hero_move", "Движение", "бойцы"},
	{"hero_ranged", "Герой дальнего боя", "бойцы"},
	{"sidekick_count", "Помощников (фигурок)", "бойцы"},
	{"sidekick_hp_total", "Здоровье помощников, всего", "бойцы"},
	{"sidekick_ranged", "Помощник дальнего боя", "бойцы"},
	{"total_hp", "Здоровье всех бойцов", "бойцы"},
	{"effects_immediate", "Карт с эффектом «сразу»", "эффекты"},
	{"effects_during", "Карт с эффектом «во время боя»", "эффекты"},
	{"effects_after", "Карт с эффектом «после боя»", "эффекты"},
}
