// Package parse превращает ответы API unmatched.cards в нормализованную модель.
package parse

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"umatch/internal/datauri"
	"umatch/internal/model"
)

// apiDeck — колода в формате /api/decks и /api/decks/{id}.
type apiDeck struct {
	ID               flexString   `json:"id"`
	FamilyID         flexString   `json:"family_id"`
	VersionID        flexString   `json:"version_id"`
	VersionName      flexString   `json:"version_name"`
	Name             flexString   `json:"name"`
	User             flexString   `json:"user"`
	Likes            flexInt      `json:"likes"`
	Tags             tagList      `json:"tags"`
	Note             flexString   `json:"note"`
	BGGLink          flexString   `json:"bgg_link"`
	CreatedOn        flexString   `json:"created_on"`
	UpdatedOn        flexString   `json:"updated_on"`
	PublishedOn      flexString   `json:"published_on"`
	FirstPublishedOn flexString   `json:"deck_first_published_on"`
	DeckData         *apiDeckData `json:"deck_data"`
	Versions         []apiVersion `json:"versions"`
}

type apiVersion struct {
	ID          flexString `json:"id"`
	Name        flexString `json:"name"`
	VersionName flexString `json:"version_name"`
	CreatedOn   flexString `json:"created_on"`
	UpdatedOn   flexString `json:"updated_on"`
	Published   flexBool   `json:"published"`
}

type apiDeckData struct {
	Name            flexString      `json:"name"`
	Appearance      *apiAppearance  `json:"appearance"`
	Hero            *apiHero        `json:"hero"`
	Sidekick        *apiSidekick    `json:"sidekick"`
	Cards           []apiCard       `json:"cards"`
	ExtraCards      []apiCard       `json:"extraCards"`
	ExtraCharacters []apiCharacters `json:"extraCharacters"`
	RuleCards       []apiRuleCard   `json:"ruleCards"`
}

type apiAppearance struct {
	CardbackURL flexString `json:"cardbackUrl"`
}

type apiHero struct {
	Name           flexString `json:"name"`
	HP             flexInt    `json:"hp"`
	Move           flexInt    `json:"move"`
	IsRanged       flexBool   `json:"isRanged"`
	SpecialAbility flexString `json:"specialAbility"`
	Quote          flexString `json:"quote"`
	TokenImageURL  flexString `json:"tokenImageUrl"`
}

type apiSidekick struct {
	Name     flexString `json:"name"`
	HP       flexInt    `json:"hp"`
	Quantity flexInt    `json:"quantity"`
	IsRanged flexBool   `json:"isRanged"`
	Quote    flexString `json:"quote"`
}

type apiCharacters struct {
	Hero     *apiHero     `json:"hero"`
	Sidekick *apiSidekick `json:"sidekick"`
}

type apiCard struct {
	Title         flexString `json:"title"`
	Type          flexString `json:"type"`
	Value         flexInt    `json:"value"`
	Boost         flexInt    `json:"boost"`
	Quantity      flexInt    `json:"quantity"`
	CharacterName flexString `json:"characterName"`
	BasicText     flexString `json:"basicText"`
	ImmediateText flexString `json:"immediateText"`
	DuringText    flexString `json:"duringText"`
	AfterText     flexString `json:"afterText"`
	ImageURL      flexString `json:"imageUrl"`
}

type apiRuleCard struct {
	Title   flexString `json:"title"`
	Content flexString `json:"content"`
}

// FanDeck разбирает одну фанатскую колоду (элемент списка /api/decks или ответ /api/decks/{id}).
func FanDeck(raw []byte, baseURL string) (*model.Deck, error) {
	var a apiDeck
	if err := json.Unmarshal(raw, &a); err != nil {
		return nil, fmt.Errorf("разбор колоды: %w", err)
	}
	id := strings.TrimSpace(string(a.FamilyID))
	if id == "" {
		id = strings.TrimSpace(string(a.ID))
	}
	if id == "" {
		return nil, fmt.Errorf("у колоды нет id/family_id")
	}
	d := &model.Deck{
		ID:          id,
		Source:      model.SourceFan,
		URL:         strings.TrimRight(baseURL, "/") + "/decks/" + id,
		VersionID:   strings.TrimSpace(string(a.VersionID)),
		VersionName: strings.TrimSpace(string(a.VersionName)),
		Name:        clean(string(a.Name)),
		Author:      strings.TrimSpace(string(a.User)),
		BGGLink:     strings.TrimSpace(string(a.BGGLink)),
		Note:        strings.TrimSpace(string(a.Note)),
	}
	if a.Likes.V != nil {
		d.Likes = *a.Likes.V
	}
	for _, t := range a.Tags {
		slug := strings.TrimSpace(t.Slug)
		if slug == "" {
			slug = strings.ToLower(strings.TrimSpace(t.Name))
		}
		d.Tags = append(d.Tags, model.Tag{Slug: slug, Name: strings.TrimSpace(t.Name)})
	}
	d.CreatedAt = parseTime(string(a.CreatedOn), d, "created_on")
	d.UpdatedAt = parseTime(string(a.UpdatedOn), d, "updated_on")
	d.PublishedAt = parseTime(string(a.PublishedOn), d, "published_on")
	d.FirstPublishedAt = parseTime(string(a.FirstPublishedOn), d, "deck_first_published_on")
	for _, v := range a.Versions {
		d.Versions = append(d.Versions, model.Version{
			ID:        strings.TrimSpace(string(v.ID)),
			Name:      clean(string(v.Name)),
			Label:     strings.TrimSpace(string(v.VersionName)),
			CreatedAt: parseTime(string(v.CreatedOn), nil, ""),
			UpdatedAt: parseTime(string(v.UpdatedOn), nil, ""),
			Published: bool(v.Published),
		})
	}

	if a.DeckData == nil {
		d.Warnings = append(d.Warnings, "нет deck_data — колода пустая")
		return d, nil
	}
	dd := a.DeckData
	if d.Name == "" {
		d.Name = clean(string(dd.Name))
	}
	if dd.Appearance != nil {
		d.CardbackURL = strings.TrimSpace(string(dd.Appearance.CardbackURL))
	}

	// Бойцы: основной герой и помощник, затем дополнительные пары из extraCharacters.
	addFighters(d, dd.Hero, dd.Sidekick, 0)
	for i, ec := range dd.ExtraCharacters {
		addFighters(d, ec.Hero, ec.Sidekick, i+1)
	}
	if len(d.Heroes) == 0 {
		d.Warnings = append(d.Warnings, "нет героя")
	}

	idx := 0
	for _, c := range dd.Cards {
		d.Cards = append(d.Cards, convertCard(d, c, idx, false))
		idx++
	}
	for _, c := range dd.ExtraCards {
		d.Cards = append(d.Cards, convertCard(d, c, idx, true))
		idx++
	}
	for _, r := range dd.RuleCards {
		if strings.TrimSpace(string(r.Title)) == "" && strings.TrimSpace(string(r.Content)) == "" {
			continue
		}
		d.RuleCards = append(d.RuleCards, model.RuleCard{Title: clean(string(r.Title)), Content: strings.TrimSpace(string(r.Content))})
	}
	if len(d.Cards) == 0 {
		d.Warnings = append(d.Warnings, "нет карт")
	} else if n := d.TotalCards(); n != 30 {
		d.Warnings = append(d.Warnings, fmt.Sprintf("в колоде %d %s вместо 30", n, CardsWord(n)))
	}
	d.Language = DetectLanguage(d.AllText())
	return d, nil
}

// addFighters добавляет героя и помощника. Пустые заглушки редактора
// ({name: "Sidekick", quantity: 0}, {name: ""}) помощником не считаются.
func addFighters(d *model.Deck, h *apiHero, s *apiSidekick, slot int) {
	if h != nil && clean(string(h.Name)) != "" {
		hero := model.Hero{
			Slot:     slot,
			Name:     clean(string(h.Name)),
			Quantity: 1,
			HP:       h.HP.V,
			Move:     h.Move.V,
			Ranged:   bool(h.IsRanged),
			Special:  strings.TrimSpace(string(h.SpecialAbility)),
			Quote:    strings.TrimSpace(string(h.Quote)),
			ImageURL: datauri.Omit(strings.TrimSpace(string(h.TokenImageURL))),
		}
		if slot == 0 {
			if hero.HP == nil {
				d.Warnings = append(d.Warnings, "у героя не указано здоровье")
			}
			if hero.Move == nil {
				d.Warnings = append(d.Warnings, "у героя не указано движение")
			}
		}
		d.Heroes = append(d.Heroes, hero)
	}
	if s == nil {
		return
	}
	name := clean(string(s.Name))
	qty := 0
	if s.Quantity.V != nil {
		qty = *s.Quantity.V
	}
	if name == "" || qty <= 0 {
		return
	}
	sk := model.Sidekick{
		Slot:     slot,
		Name:     name,
		HP:       s.HP.V,
		Quantity: qty,
		Ranged:   bool(s.IsRanged),
		Quote:    strings.TrimSpace(string(s.Quote)),
	}
	if sk.HP == nil {
		// На официальных картах у помощников-«миньонов» здоровье не печатается: у каждого по 1.
		one := 1
		sk.HP, sk.HPAssumed = &one, true
	}
	d.Sidekicks = append(d.Sidekicks, sk)
}

func convertCard(d *model.Deck, c apiCard, idx int, extra bool) model.Card {
	rawType := strings.TrimSpace(string(c.Type))
	card := model.Card{
		Index:         idx,
		Title:         clean(string(c.Title)),
		Type:          normType(rawType),
		RawType:       rawType,
		Value:         c.Value.V,
		ValueRaw:      c.Value.Raw,
		Boost:         c.Boost.V,
		CharacterRaw:  string(c.CharacterName),
		BasicText:     strings.TrimSpace(string(c.BasicText)),
		ImmediateText: strings.TrimSpace(string(c.ImmediateText)),
		DuringText:    strings.TrimSpace(string(c.DuringText)),
		AfterText:     strings.TrimSpace(string(c.AfterText)),
		ImageURL:      datauri.Omit(strings.TrimSpace(string(c.ImageURL))),
		Extra:         extra,
	}
	name := card.Title
	if name == "" {
		name = fmt.Sprintf("#%d", idx+1)
		d.Warnings = append(d.Warnings, fmt.Sprintf("карта %s без названия", name))
	}
	if c.Quantity.V != nil {
		card.Quantity = *c.Quantity.V
	} else {
		card.Quantity = 1
		d.Warnings = append(d.Warnings, fmt.Sprintf("карта «%s»: не указано количество, принято 1", name))
	}
	if card.Type == model.UnknownType {
		d.Warnings = append(d.Warnings, fmt.Sprintf("карта «%s»: неизвестный тип %q", name, rawType))
	}
	if card.Type != model.Scheme && card.Type != model.UnknownType && card.Value == nil {
		d.Warnings = append(d.Warnings, fmt.Sprintf("карта «%s» (%s): значение не число (%q)", name, card.Type, card.ValueRaw))
	}
	m := resolveFighter(card.CharacterRaw, d.Heroes, d.Sidekicks)
	card.AvailableTo, card.Fighter = m.to, m.fighter
	switch m.quality {
	case "none":
		d.Warnings = append(d.Warnings, fmt.Sprintf("карта «%s»: боец %q не распознан", name, strings.TrimSpace(card.CharacterRaw)))
	case "guess":
		d.Warnings = append(d.Warnings, fmt.Sprintf("карта «%s»: боец %q не найден, отнесена к герою (помощника нет)", name, strings.TrimSpace(card.CharacterRaw)))
	}
	return card
}

func normType(s string) model.CardType {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "attack", "атака":
		return model.Attack
	case "defence", "defense", "защита":
		return model.Defense
	case "versatile", "универсальная":
		return model.Versatile
	case "scheme", "схема":
		return model.Scheme
	}
	return model.UnknownType
}

// clean убирает переводы строк, неразрывные и двойные пробелы.
func clean(s string) string {
	s = strings.NewReplacer(" ", " ", "\r", " ", "\n", " ", "\t", " ").Replace(s)
	return strings.Join(strings.Fields(s), " ")
}

var timeLayouts = []string{time.RFC1123, time.RFC1123Z, time.RFC3339, "2006-01-02T15:04:05", "2006-01-02 15:04:05", "2006-01-02"}

// parseTime разбирает даты сайта (RFC 1123 в GMT) и ISO-форматы; пустая строка — nil.
func parseTime(s string, d *model.Deck, field string) *time.Time {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil
	}
	for _, l := range timeLayouts {
		if t, err := time.Parse(l, s); err == nil {
			t = t.UTC()
			return &t
		}
	}
	if d != nil {
		d.Warnings = append(d.Warnings, fmt.Sprintf("не удалось разобрать дату %s=%q", field, s))
	}
	return nil
}

// ChangeKey — признак изменения колоды: версия и время обновления.
func ChangeKey(d *model.Deck) string {
	u := ""
	if d.UpdatedAt != nil {
		u = d.UpdatedAt.Format(time.RFC3339)
	}
	return d.VersionID + "|" + u
}

// CardsWord — «карта», «карты» или «карт» для числа n.
func CardsWord(n int) string {
	n %= 100
	switch {
	case n >= 11 && n <= 14:
		return "карт"
	case n%10 == 1:
		return "карта"
	case n%10 >= 2 && n%10 <= 4:
		return "карты"
	}
	return "карт"
}
