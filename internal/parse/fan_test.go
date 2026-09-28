package parse

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"umatch/internal/model"
)

const base = "https://unmatched.cards"

func fixture(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "..", "testdata", "fixtures", name))
	if err != nil {
		t.Fatalf("нет фикстуры %s: %v", name, err)
	}
	return b
}

// listDecks разбирает все колоды из фикстуры списка.
func listDecks(t *testing.T, name string) map[string]*model.Deck {
	t.Helper()
	var page struct {
		Decks []json.RawMessage `json:"decks"`
	}
	if err := json.Unmarshal(fixture(t, name), &page); err != nil {
		t.Fatal(err)
	}
	out := map[string]*model.Deck{}
	for _, raw := range page.Decks {
		d, err := FanDeck(raw, base)
		if err != nil {
			t.Fatalf("колода не разобралась: %v", err)
		}
		out[d.ID] = d
	}
	return out
}

func cardFor(t *testing.T, d *model.Deck, character string) model.Card {
	t.Helper()
	for _, c := range d.Cards {
		if c.CharacterRaw == character {
			return c
		}
	}
	t.Fatalf("в колоде %s нет карты с бойцом %q", d.ID, character)
	return model.Card{}
}

func TestDarthVader(t *testing.T) {
	d, err := FanDeck(fixture(t, "api_deck_pWdg.json"), base)
	if err != nil {
		t.Fatal(err)
	}
	if d.ID != "pWdg" || d.VersionID != "-OGFDGG" || d.Author != "JackNorth" || d.URL != base+"/decks/pWdg" {
		t.Errorf("шапка колоды: %+v", d)
	}
	h := d.MainHero()
	if h == nil || h.Name != "DARTH VADER" || *h.HP != 18 || *h.Move != 2 || h.Ranged {
		t.Fatalf("герой: %+v", h)
	}
	if len(d.Sidekicks) != 1 {
		t.Fatalf("помощники: %+v", d.Sidekicks)
	}
	sk := d.Sidekicks[0]
	if sk.Name != "STORMTROOPERS" || sk.Quantity != 3 || !sk.HPAssumed || *sk.HP != 1 || !sk.Ranged {
		t.Errorf("помощник: %+v", sk)
	}
	if d.TotalCards() != 30 || d.Language != "en" {
		t.Errorf("карт %d, язык %s", d.TotalCards(), d.Language)
	}
	if len(d.Versions) < 5 {
		t.Errorf("ожидали историю версий, получили %d", len(d.Versions))
	}
	if d.CreatedAt == nil || d.CreatedAt.Year() != 2023 {
		t.Errorf("дата создания: %v", d.CreatedAt)
	}
	if c := cardFor(t, d, "STORMTROOPERS"); c.AvailableTo != model.ForSidekick {
		t.Errorf("карта помощника: %+v", c)
	}
	if c := cardFor(t, d, "ANY"); c.AvailableTo != model.ForAny {
		t.Errorf("карта для любого: %+v", c)
	}
	for _, c := range d.Cards {
		if c.Type == model.Scheme && c.Value != nil {
			t.Errorf("у схемы %q не должно быть значения", c.Title)
		}
		if c.Type == model.UnknownType {
			t.Errorf("тип карты %q не распознан: %q", c.Title, c.RawType)
		}
	}
	if len(d.Warnings) != 0 {
		t.Errorf("неожиданные замечания: %v", d.Warnings)
	}
}

func TestVersionIDResolvesToFamily(t *testing.T) {
	d, err := FanDeck(fixture(t, "api_deck_42MIJM.json"), base)
	if err != nil {
		t.Fatal(err)
	}
	// 42MIJM — ID версии; колода называется lDOM.
	if d.ID != "lDOM" || d.VersionID != "42MIJM" {
		t.Errorf("id=%s version=%s", d.ID, d.VersionID)
	}
	if c := cardFor(t, d, "MANDO"); c.AvailableTo != model.ForHero || c.Fighter != "The Mandalorian" {
		t.Errorf("MANDO → %+v", c)
	}
	if c := cardFor(t, d, "THE CHILD"); c.AvailableTo != model.ForSidekick {
		t.Errorf("THE CHILD → %+v", c)
	}
}

func TestRealListQuirks(t *testing.T) {
	decks := listDecks(t, "api_decks_updated_page1.json")
	if len(decks) != 20 {
		t.Fatalf("ожидали 20 колод, получили %d", len(decks))
	}
	cases := []struct {
		deck, character string
		want            model.Availability
	}{
		{"kg1K", "CPT. AMERICA", model.ForHero},     // сокращение
		{"dM_7", "MR.BLACK", model.ForSidekick},     // пунктуация
		{"x5Oe", "ВСЕ ", model.ForAny},              // «все» с неразрывным пробелом
		{"X38M", "БУДЬ-ХТО", model.ForAny},          // «любой» по-украински
		{"rB4yG", "IEDER", model.ForAny},            // «любой» по-нидерландски
		{"rB4yG", "MILO", model.ForSidekick},        // помощник из extraCharacters
		{"rB4yG", "STANLEY", model.ForHero},         // герой из extraCharacters
		{"ZYxNo", "JURGEN", model.ForSidekick},      // часть имени
		{"wXrn", "ONCE-LER  ", model.ForHero},       // мусорные пробелы
		{"XgkB", "CHARM", model.ForHero},            // не распознано, но помощника нет
		{"G1Zgd", "WAR MACHINE", model.ForSidekick}, // помощник
	}
	for _, c := range cases {
		d := decks[c.deck]
		if d == nil {
			t.Fatalf("нет колоды %s", c.deck)
		}
		if got := cardFor(t, d, c.character).AvailableTo; got != c.want {
			t.Errorf("%s: %q → %s, ожидали %s", c.deck, c.character, got, c.want)
		}
	}
	langs := map[string]string{"x5Oe": "ru", "X38M": "uk", "DOXjn": "uk", "DO7nD": "es", "92zJP": "hu", "rB4yG": "nl", "JAXJe": "en"}
	for id, want := range langs {
		if got := decks[id].Language; got != want {
			t.Errorf("язык %s = %s, ожидали %s", id, got, want)
		}
	}
	// Колоды не из 30 карт отмечаются.
	for id, n := range map[string]int{"kg1K": 24, "x5Oe": 31, "XgkB": 40} {
		d := decks[id]
		if d.TotalCards() != n || !hasWarning(d, "вместо 30") {
			t.Errorf("%s: карт %d, замечания %v", id, d.TotalCards(), d.Warnings)
		}
	}
	// Заглушки помощника ({name: "Sidekick", quantity: 0}) помощником не считаются.
	if len(decks["--84"].Sidekicks) != 0 || len(decks["kg1K"].Sidekicks) != 0 {
		t.Errorf("заглушка помощника принята за помощника")
	}
	// Дополнительные бойцы из extraCharacters.
	if d := decks["G1Zgd"]; len(d.Heroes) != 5 {
		t.Errorf("Iron Man: героев %d", len(d.Heroes))
	}
}

func TestAllFixturesParse(t *testing.T) {
	for _, f := range []string{"api_decks_page1.json", "api_decks_updated_page1.json"} {
		for id, d := range listDecks(t, f) {
			if d.MainHero() == nil {
				t.Errorf("%s: нет героя", id)
			}
			if d.Name == "" || d.VersionID == "" || d.UpdatedAt == nil {
				t.Errorf("%s: пустые обязательные поля %+v", id, d)
			}
		}
	}
}

func hasWarning(d *model.Deck, sub string) bool {
	for _, w := range d.Warnings {
		if strings.Contains(w, sub) {
			return true
		}
	}
	return false
}

func TestFlexFields(t *testing.T) {
	raw := `{"family_id":"x1","version_id":"v","name":" Test\n","likes":"7","tags":["a","b"],
	 "updated_on":"2024-01-02T03:04:05Z",
	 "deck_data":{"hero":{"name":"H","hp":"16","move":2.0,"isRanged":"true","specialAbility":null},
	  "sidekick":{"name":"S","hp":"","quantity":"2","isRanged":false},
	  "cards":[{"title":"X","type":"Defence","value":"X","boost":"1","quantity":null,"characterName":"S"},
	           {"title":"Y","type":"weird","value":2,"boost":0,"quantity":3,"characterName":"nobody"}]}}`
	d, err := FanDeck([]byte(raw), base)
	if err != nil {
		t.Fatal(err)
	}
	h := d.MainHero()
	if d.Name != "Test" || d.Likes != 7 || len(d.Tags) != 2 || *h.HP != 16 || *h.Move != 2 || !h.Ranged {
		t.Errorf("гибкие поля: %+v %+v", d, h)
	}
	if !d.Sidekicks[0].HPAssumed || d.Sidekicks[0].Quantity != 2 {
		t.Errorf("помощник: %+v", d.Sidekicks[0])
	}
	x := d.Cards[0]
	if x.Type != model.Defense || x.Value != nil || x.ValueRaw != "X" || x.Quantity != 1 || x.AvailableTo != model.ForSidekick {
		t.Errorf("карта X: %+v", x)
	}
	if d.Cards[1].Type != model.UnknownType || d.Cards[1].AvailableTo != model.ForUnknown {
		t.Errorf("карта Y: %+v", d.Cards[1])
	}
	for _, sub := range []string{"не указано количество", "неизвестный тип", "не число", "не распознан"} {
		if !hasWarning(d, sub) {
			t.Errorf("нет замечания %q: %v", sub, d.Warnings)
		}
	}
}

func TestResolveFighterBoth(t *testing.T) {
	heroes := []model.Hero{{Name: "Oak"}}
	sks := []model.Sidekick{{Name: "Fox", Quantity: 1}}
	if m := resolveFighter("OAK & FOX", heroes, sks); m.to != model.ForAny {
		t.Errorf("карта с именами обоих бойцов: %+v", m)
	}
	if m := resolveFighter("fox", heroes, sks); m.to != model.ForSidekick {
		t.Errorf("fox: %+v", m)
	}
	// Единственное и множественное число: WOLF ↔ Wolves (Ancient Leshen).
	if m := resolveFighter("WOLF", []model.Hero{{Name: "Ancient Leshen"}}, []model.Sidekick{{Name: "Wolves", Quantity: 2}}); m.to != model.ForSidekick {
		t.Errorf("WOLF → %+v", m)
	}
}

func TestCardsWord(t *testing.T) {
	for n, want := range map[int]string{1: "карта", 2: "карты", 4: "карты", 5: "карт", 11: "карт", 21: "карта", 22: "карты", 30: "карт", 31: "карта", 34: "карты"} {
		if got := CardsWord(n); got != want {
			t.Errorf("CardsWord(%d) = %s, ожидали %s", n, got, want)
		}
	}
}

func TestDetectLanguage(t *testing.T) {
	cases := map[string][]string{
		"en":  {"Draw 1 card. If you won the combat, draw 2 cards instead."},
		"ru":  {"Возьмите 1 карту. Если вы выиграли бой, возьмите ещё 2 карты."},
		"uk":  {"Візьміть 1 карту. Якщо ви виграли бій, візьміть ще 2 карти."},
		"und": {"OK"},
	}
	for want, texts := range cases {
		if got := DetectLanguage(texts); got != want {
			t.Errorf("DetectLanguage(%q) = %s, ожидали %s", texts, got, want)
		}
	}
}
