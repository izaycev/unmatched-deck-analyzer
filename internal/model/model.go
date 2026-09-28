// Package model — нормализованная модель колоды: колода, герои, помощники, карты.
// Не зависит от формата API сайта: разбор ответов — в пакете parse.
package model

import "time"

// CardType — тип карты.
type CardType string

// Типы карт. На сайте защита пишется по-британски (defence) — приводим к defense.
const (
	Attack      CardType = "attack"
	Defense     CardType = "defense"
	Versatile   CardType = "versatile"
	Scheme      CardType = "scheme"
	UnknownType CardType = "unknown"
)

// Availability — кому доступна карта.
type Availability string

// Варианты доступности карты.
const (
	ForAny      Availability = "any"      // любому бойцу
	ForHero     Availability = "hero"     // только герою
	ForSidekick Availability = "sidekick" // только помощнику
	ForUnknown  Availability = "unknown"  // имя бойца на карте не распознано
)

// Источники колод.
const (
	SourceFan      = "fan"      // фанатская колода с unmatched.cards
	SourceOfficial = "official" // официальная колода (UmDb или data/official)
)

// Tag — тег колоды.
type Tag struct {
	Slug string
	Name string
}

// Deck — колода (для фанатских — текущая опубликованная версия).
type Deck struct {
	ID               string // family_id на сайте
	Source           string // fan | official
	IsOfficial       bool
	URL              string
	VersionID        string
	VersionName      string
	Name             string
	Author           string
	Language         string // определяется по текстам карт
	Tags             []Tag
	CreatedAt        *time.Time
	UpdatedAt        *time.Time
	PublishedAt      *time.Time
	FirstPublishedAt *time.Time
	Likes            int
	BGGLink          string
	CardbackURL      string
	SetName          string     // для официальных: название набора
	Note             string     // примечание автора
	MissingSince     *time.Time // с какого момента колоды нет в списке на сайте

	Heroes    []Hero     // Heroes[0] — основной герой, остальные — из extraCharacters
	Sidekicks []Sidekick // Sidekicks[0] — основной помощник (может отсутствовать)
	Cards     []Card
	RuleCards []RuleCard

	Versions []Version // известные версии (из ответа /api/decks/{id})
	Warnings []string  // замечания разбора: пустые поля, нераспознанные бойцы и т.п.
}

// Version — версия фанатской колоды.
type Version struct {
	ID        string
	Name      string
	Label     string // version_name
	CreatedAt *time.Time
	UpdatedAt *time.Time
	Published bool
}

// Hero — герой.
type Hero struct {
	Slot     int // 0 — основной, 1+ — дополнительные бойцы
	Name     string
	Quantity int  // сколько таких фигурок (у Сестёр-ведьм — 3); у фанатских всегда 1
	HP       *int // здоровье одной фигурки
	Move     *int
	Ranged   bool
	Special  string // текст особой способности
	Quote    string
	ImageURL string
}

// Sidekick — помощник.
type Sidekick struct {
	Slot      int
	Name      string
	HP        *int // здоровье одного помощника
	HPAssumed bool // здоровье не указано на сайте и принято за 1
	Quantity  int
	Ranged    bool
	Quote     string
}

// Card — карта колоды.
type Card struct {
	Index         int
	Title         string
	Type          CardType
	RawType       string
	Value         *int   // nil у схем и если значение не число
	ValueRaw      string // исходное значение, если оно не число (например, "X")
	Boost         *int
	Quantity      int
	CharacterRaw  string // как написано на сайте
	AvailableTo   Availability
	Fighter       string // имя бойца, с которым сопоставлена карта
	BasicText     string // эффект без момента срабатывания
	ImmediateText string // «сразу»
	DuringText    string // «во время боя»
	AfterText     string // «после боя»
	ImageURL      string
	Extra         bool // карта вне колоды (extraCards): в 30 карт не входит
}

// RuleCard — карта правил.
type RuleCard struct {
	Title   string
	Content string
}

// TotalCards — число карт в колоде с учётом копий (без карт вне колоды).
func (d *Deck) TotalCards() int {
	n := 0
	for _, c := range d.Cards {
		if !c.Extra {
			n += c.Quantity
		}
	}
	return n
}

// MainHero возвращает основного героя или nil.
func (d *Deck) MainHero() *Hero {
	for i := range d.Heroes {
		if d.Heroes[i].Slot == 0 {
			return &d.Heroes[i]
		}
	}
	return nil
}

// AllText — все тексты колоды (для определения языка и эвристик).
func (d *Deck) AllText() []string {
	var out []string
	for _, h := range d.Heroes {
		out = append(out, h.Special)
	}
	for _, c := range d.Cards {
		out = append(out, c.Title, c.BasicText, c.ImmediateText, c.DuringText, c.AfterText)
	}
	for _, r := range d.RuleCards {
		out = append(out, r.Title, r.Content)
	}
	return out
}
