package analysis

import (
	"strings"

	"umatch/internal/model"
)

// Metrics — значения метрик одной колоды. Отсутствующая метрика (например, средняя атака
// помощника, если помощника нет) просто не записывается.
type Metrics map[string]float64

// Get возвращает значение и признак наличия.
func (m Metrics) Get(k string) (float64, bool) {
	v, ok := m[k]
	return v, ok
}

// Языки, для которых словарь эффектов даёт осмысленный результат.
var keywordLanguages = map[string]bool{"en": true, "ru": true, "uk": true}

// DeckMetrics считает метрики колоды. Второй результат — замечания для проверки качества.
func DeckMetrics(d *model.Deck, cfg *Config) (Metrics, []Issue) {
	m := Metrics{}
	var issues []Issue

	// Состав и значения. Атаковать можно атаками и универсальными, защищаться — защитами и универсальными.
	var total, nAtk, nDef, nVers, nSch, heroOnly, skOnly, anyN float64
	var atk, def, heroAtk, heroDef, skAtk, skDef, boost acc
	var immediate, during, after float64
	textChars := 0
	for _, c := range d.Cards {
		if c.Extra || c.Quantity <= 0 {
			continue
		}
		q := float64(c.Quantity)
		total += q
		switch c.Type {
		case model.Attack:
			nAtk += q
		case model.Defense:
			nDef += q
		case model.Versatile:
			nVers += q
		case model.Scheme:
			nSch += q
		}
		switch c.AvailableTo {
		case model.ForHero:
			heroOnly += q
		case model.ForSidekick:
			skOnly += q
		case model.ForAny:
			anyN += q
		}
		forHero := c.AvailableTo != model.ForSidekick
		forSidekick := c.AvailableTo == model.ForSidekick || c.AvailableTo == model.ForAny
		if c.Value != nil {
			v := float64(*c.Value)
			if c.Type == model.Attack || c.Type == model.Versatile {
				atk.add(v, q)
				if forHero {
					heroAtk.add(v, q)
				}
				if forSidekick {
					skAtk.add(v, q)
				}
			}
			if c.Type == model.Defense || c.Type == model.Versatile {
				def.add(v, q)
				if forHero {
					heroDef.add(v, q)
				}
				if forSidekick {
					skDef.add(v, q)
				}
			}
		}
		if c.Boost != nil {
			boost.add(float64(*c.Boost), q)
		}
		if c.ImmediateText != "" {
			immediate += q
		}
		if c.DuringText != "" {
			during += q
		}
		if c.AfterText != "" {
			after += q
		}
		textChars += len(c.BasicText) + len(c.ImmediateText) + len(c.DuringText) + len(c.AfterText)
	}
	if total > 0 {
		m["cards_total"] = total
		m["n_attack"], m["n_defense"], m["n_versatile"], m["n_scheme"] = nAtk, nDef, nVers, nSch
		m["hero_only_cards"], m["sidekick_only_cards"], m["any_cards"] = heroOnly, skOnly, anyN
		if !d.IsOfficial || textChars > 0 {
			m["effects_immediate"], m["effects_during"], m["effects_after"] = immediate, during, after
		}
	}
	atk.put(m, "attack_sum", "attack_avg")
	def.put(m, "defense_sum", "defense_avg")
	boost.put(m, "boost_sum", "boost_avg")
	heroAtk.put(m, "", "hero_attack_avg")
	heroDef.put(m, "", "hero_defense_avg")

	// Бойцы: основной герой (с учётом числа фигурок) и помощники основной пары.
	if h := d.MainHero(); h != nil {
		qty := max(h.Quantity, 1)
		if h.HP != nil {
			m["hero_hp"] = float64(*h.HP * qty)
		} else {
			issues = append(issues, Issue{Kind: "missing_hp", Detail: "у героя не указано здоровье"})
		}
		if h.Move != nil {
			m["hero_move"] = float64(*h.Move)
		} else {
			issues = append(issues, Issue{Kind: "missing_move", Detail: "у героя не указано движение"})
		}
		m["hero_ranged"] = b2f(h.Ranged)
	} else {
		issues = append(issues, Issue{Kind: "missing_hero", Detail: "нет героя"})
	}
	var skCount, skHP float64
	skRanged := false
	for _, s := range d.Sidekicks {
		if !d.IsOfficial && s.Slot != 0 {
			continue // у фанатских колод помощники из extraCharacters — обычно формы/замены
		}
		skCount += float64(s.Quantity)
		if s.HP != nil {
			skHP += float64(*s.HP * s.Quantity)
		}
		skRanged = skRanged || s.Ranged
	}
	m["sidekick_count"] = skCount
	m["sidekick_hp_total"] = skHP
	m["sidekick_ranged"] = b2f(skRanged)
	if skCount > 0 {
		skAtk.put(m, "", "sidekick_attack_avg")
		skDef.put(m, "", "sidekick_defense_avg")
	}
	if hp, ok := m["hero_hp"]; ok {
		m["total_hp"] = hp + skHP
	}
	if len(d.Heroes) > 1 {
		issues = append(issues, Issue{Kind: "extra_fighters", Detail: "есть дополнительные бойцы или формы героя: здоровье и число бойцов считаются по основной паре"})
	}

	// Текстовые эвристики.
	if total == 0 {
		issues = append(issues, Issue{Kind: "no_cards", Detail: "нет карт"})
		return m, issues
	}
	switch {
	case !keywordLanguages[d.Language]:
		issues = append(issues, Issue{Kind: "language_unsupported", Detail: "язык «" + orUnknown(d.Language) + "»: словарь эффектов его не поддерживает, метрики эффектов не считаются"})
	case textChars == 0:
		if snapshot, ok := cfg.officialEffects[d.ID]; d.IsOfficial && ok && snapshot.DeckHash == contentHash(d) {
			for key, value := range snapshot.Metrics {
				m[key] = value
			}
			break
		}
		issues = append(issues, Issue{Kind: "no_texts", Detail: "у карт нет текстов (возможно, только картинки): метрики эффектов не считаются"})
	default:
		for key, v := range keywordCounts(d, cfg) {
			m[key] = v
		}
	}
	return m, issues
}

// keywordCounts считает копии карт, в текстах которых встречается категория действия,
// и отмечает категории в особой способности героя.
func keywordCounts(d *model.Deck, cfg *Config) Metrics {
	out := Metrics{}
	for i := range cfg.Categories {
		out["kw_"+cfg.Categories[i].Key] = 0
		out["special_"+cfg.Categories[i].Key] = 0
	}
	type field struct{ name, text string }
	for _, c := range d.Cards {
		if c.Extra || c.Quantity <= 0 {
			continue
		}
		texts := [4]field{
			{"basic", strings.ToLower(c.BasicText)}, {"immediate", strings.ToLower(c.ImmediateText)},
			{"during", strings.ToLower(c.DuringText)}, {"after", strings.ToLower(c.AfterText)},
		}
		for i := range cfg.Categories {
			cat := &cfg.Categories[i]
			for _, f := range texts {
				if f.text != "" && cat.fields[f.name] && cat.Match(f.text) {
					out["kw_"+cat.Key] += float64(c.Quantity)
					break
				}
			}
		}
	}
	var special strings.Builder
	for _, h := range d.Heroes {
		special.WriteString(h.Special)
		special.WriteByte('\n')
	}
	if s := strings.ToLower(special.String()); strings.TrimSpace(s) != "" {
		for i := range cfg.Categories {
			if cfg.Categories[i].Match(s) {
				out["special_"+cfg.Categories[i].Key] = 1
			}
		}
	}
	return out
}

// MatchCategories возвращает ключи категорий, найденных в тексте (для проверки словаря).
func MatchCategories(text string, cfg *Config) []string {
	var out []string
	text = strings.ToLower(text)
	for i := range cfg.Categories {
		if cfg.Categories[i].Match(text) {
			out = append(out, cfg.Categories[i].Key)
		}
	}
	return out
}

// acc — накопитель суммы и взвешенного среднего.
type acc struct{ sum, n float64 }

func (a *acc) add(v, q float64) { a.sum += v * q; a.n += q }

func (a acc) put(m Metrics, sumKey, avgKey string) {
	if a.n == 0 {
		return
	}
	if sumKey != "" {
		m[sumKey] = a.sum
	}
	m[avgKey] = a.sum / a.n
}

func b2f(b bool) float64 {
	if b {
		return 1
	}
	return 0
}

func orUnknown(s string) string {
	if s == "" || s == "und" {
		return "не определён"
	}
	return s
}
