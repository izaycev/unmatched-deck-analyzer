package parse

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"umatch/internal/model"
)

// OfficialPrefix — префикс id официальных колод в базе, чтобы они не пересекались с id фанатских.
const OfficialPrefix = "umdb:"

// OfficialAuthor — автор официальных колод.
const OfficialAuthor = "Restoration Games"

// apiOfficialDeck — официальная колода в формате /api/db/decks (UmDb) и data/official/*.json.
type apiOfficialDeck struct {
	Name      flexString          `json:"name"`
	Slug      flexString          `json:"slug"`
	Set       flexString          `json:"set"`
	SetSlug   flexString          `json:"setSlug"`
	Movement  flexInt             `json:"movement"`
	Special   flexString          `json:"special"`
	Quote     flexString          `json:"quote"`
	Notes     flexString          `json:"notes"`
	Heroes    []apiOfficialFigure `json:"heroes"`
	Sidekicks []apiOfficialFigure `json:"sidekicks"`
	Cards     []apiOfficialCard   `json:"cards"`
}

type apiOfficialFigure struct {
	Name       flexString `json:"name"`
	HP         flexInt    `json:"hp"`
	AttackType flexString `json:"attack_type"`
	Quantity   flexInt    `json:"quantity"`
}

type apiOfficialCard struct {
	apiCard
	Image flexString `json:"image"`
}

// SetInfo — сведения о наборе из /api/db/sets.
type SetInfo struct {
	Slug        string
	Name        string
	ReleaseDate *time.Time
	Released    bool
}

// OfficialSets разбирает ответ /api/db/sets.
func OfficialSets(raw []byte) (map[string]SetInfo, error) {
	var resp struct {
		Sets []struct {
			Slug        flexString `json:"slug"`
			Name        flexString `json:"name"`
			ReleaseDate flexString `json:"releaseDate"`
			Released    flexBool   `json:"released"`
		} `json:"sets"`
	}
	if err := json.Unmarshal(raw, &resp); err != nil {
		return nil, fmt.Errorf("разбор наборов: %w", err)
	}
	out := make(map[string]SetInfo, len(resp.Sets))
	for _, s := range resp.Sets {
		si := SetInfo{Slug: string(s.Slug), Name: clean(string(s.Name)), Released: bool(s.Released)}
		si.ReleaseDate = parseTime(string(s.ReleaseDate), nil, "")
		out[si.Slug] = si
	}
	return out, nil
}

// OfficialDecksList разбирает ответ /api/db/decks: {"decks": [...], "total": N}.
func OfficialDecksList(raw []byte) ([]json.RawMessage, error) {
	var resp struct {
		Decks []json.RawMessage `json:"decks"`
	}
	if err := json.Unmarshal(raw, &resp); err != nil {
		return nil, fmt.Errorf("разбор официальных колод: %w", err)
	}
	if resp.Decks == nil {
		return nil, fmt.Errorf("в ответе /api/db/decks нет поля decks")
	}
	return resp.Decks, nil
}

// OfficialDeck разбирает одну официальную колоду. sets может быть nil.
func OfficialDeck(raw []byte, baseURL string, sets map[string]SetInfo) (*model.Deck, error) {
	var a apiOfficialDeck
	if err := json.Unmarshal(raw, &a); err != nil {
		return nil, fmt.Errorf("разбор официальной колоды: %w", err)
	}
	slug := strings.TrimSpace(string(a.Slug))
	if slug == "" {
		return nil, fmt.Errorf("у официальной колоды нет slug")
	}
	d := &model.Deck{
		ID:         OfficialPrefix + slug,
		Source:     model.SourceOfficial,
		IsOfficial: true,
		URL:        strings.TrimRight(baseURL, "/") + "/umdb/decks/" + slug,
		Name:       clean(string(a.Name)),
		Author:     OfficialAuthor,
		Language:   "en",
		SetName:    clean(string(a.Set)),
		Note:       strings.TrimSpace(string(a.Notes)),
	}
	if setSlug := strings.TrimSpace(string(a.SetSlug)); setSlug != "" {
		d.Tags = append(d.Tags, model.Tag{Slug: "set:" + setSlug, Name: d.SetName})
		if si, ok := sets[setSlug]; ok {
			d.FirstPublishedAt = si.ReleaseDate
			d.PublishedAt = si.ReleaseDate
			if !si.Released || si.ReleaseDate == nil {
				d.Warnings = append(d.Warnings, "набор ещё не вышел или без даты выхода")
			}
		}
	}

	for i, h := range a.Heroes {
		name := clean(string(h.Name))
		if name == "" {
			continue
		}
		qty := 1
		if h.Quantity.V != nil && *h.Quantity.V > 0 {
			qty = *h.Quantity.V
		}
		hero := model.Hero{
			Slot:     i,
			Name:     name,
			Quantity: qty,
			HP:       h.HP.V,
			Move:     a.Movement.V,
			Ranged:   isRanged(string(h.AttackType)),
		}
		if i == 0 {
			hero.Special = strings.TrimSpace(string(a.Special))
			hero.Quote = strings.TrimSpace(string(a.Quote))
		}
		d.Heroes = append(d.Heroes, hero)
	}
	for i, s := range a.Sidekicks {
		name := clean(string(s.Name))
		if name == "" {
			continue
		}
		qty := 1
		if s.Quantity.V != nil && *s.Quantity.V > 0 {
			qty = *s.Quantity.V
		}
		d.Sidekicks = append(d.Sidekicks, model.Sidekick{
			Slot:     i,
			Name:     name,
			HP:       s.HP.V,
			Quantity: qty,
			Ranged:   isRanged(string(s.AttackType)),
		})
	}
	if len(d.Heroes) == 0 {
		d.Warnings = append(d.Warnings, "UmDb: нет данных о герое")
	} else {
		h := d.Heroes[0]
		if h.HP == nil {
			d.Warnings = append(d.Warnings, "у героя не указано здоровье")
		}
		if h.Move == nil {
			d.Warnings = append(d.Warnings, "у героя не указано движение")
		}
	}

	for i, c := range a.Cards {
		ac := c.apiCard
		if ac.ImageURL == "" {
			ac.ImageURL = c.Image
		}
		d.Cards = append(d.Cards, convertCard(d, ac, i, false))
	}
	switch n := d.TotalCards(); {
	case len(d.Cards) == 0:
		d.Warnings = append(d.Warnings, "UmDb: список карт пуст — колода неполная")
	case n < 25:
		d.Warnings = append(d.Warnings, fmt.Sprintf("UmDb: в колоде %d %s — список карт неполный", n, CardsWord(n)))
	case n != 30:
		d.Warnings = append(d.Warnings, fmt.Sprintf("в колоде %d %s вместо 30", n, CardsWord(n)))
	}
	return d, nil
}

// IsCompleteOfficial — официальная колода пригодна как эталон для сравнения:
// есть герой со здоровьем и движением и почти полный список карт.
func IsCompleteOfficial(d *model.Deck) bool {
	h := d.MainHero()
	n := d.TotalCards()
	return h != nil && h.HP != nil && h.Move != nil && n >= 25 && n <= 40
}

func isRanged(s string) bool {
	return strings.EqualFold(strings.TrimSpace(s), "ranged")
}

// Matchup — партии официального героя против другого официального героя.
type Matchup struct {
	HeroSlug     string
	OpponentSlug string
	Games        int
	Wins         int
}

// GamesGrid разбирает /api/games/grid: матрицу партий между официальными героями.
// Строка grid — герой (id, name, slug), ключи-числа — id соперников, "total" — итог.
// Зеркальные матчи (герой против себя) пропускаются: в них нет информации о силе.
// Варианты героя с общим slug (Buffy с Giles / с Xander) объединяются.
func GamesGrid(raw []byte) ([]Matchup, error) {
	var resp struct {
		Grid []map[string]json.RawMessage `json:"grid"`
	}
	if err := json.Unmarshal(raw, &resp); err != nil {
		return nil, fmt.Errorf("разбор /api/games/grid: %w", err)
	}
	type row struct {
		id, slug string
		cells    map[string]json.RawMessage
	}
	rows := make([]row, 0, len(resp.Grid))
	slugByID := map[string]string{}
	for _, g := range resp.Grid {
		var id flexString
		var slug flexString
		_ = json.Unmarshal(g["id"], &id)
		_ = json.Unmarshal(g["slug"], &slug)
		if id == "" || slug == "" {
			continue
		}
		rows = append(rows, row{id: string(id), slug: string(slug), cells: g})
		slugByID[string(id)] = string(slug)
	}
	// Варианты одного героя (Buffy с Giles или с Xander) имеют общий slug колоды: складываем их.
	type pair struct{ hero, opp string }
	agg := map[pair]*Matchup{}
	var order []pair
	for _, r := range rows {
		for k, v := range r.cells {
			opp, ok := slugByID[k]
			if !ok || opp == r.slug {
				continue
			}
			var cell struct {
				Games flexInt `json:"total_games"`
				Wins  flexInt `json:"victories"`
			}
			if err := json.Unmarshal(v, &cell); err != nil || cell.Games.V == nil || *cell.Games.V == 0 {
				continue
			}
			p := pair{r.slug, opp}
			m := agg[p]
			if m == nil {
				m = &Matchup{HeroSlug: r.slug, OpponentSlug: opp}
				agg[p] = m
				order = append(order, p)
			}
			m.Games += *cell.Games.V
			if cell.Wins.V != nil {
				m.Wins += *cell.Wins.V
			}
		}
	}
	out := make([]Matchup, 0, len(order))
	for _, p := range order {
		out = append(out, *agg[p])
	}
	return out, nil
}
