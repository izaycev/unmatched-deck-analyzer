package crawler

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"umatch/internal/model"
)

// MinGamesForWinRate — сколько партий нужно, чтобы показывать долю побед.
const MinGamesForWinRate = 30

// WriteOfficialDoc записывает список официальных героев в markdown (docs/official.md).
func WriteOfficialDoc(path string, r *OfficialResult) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, []byte(RenderOfficialDoc(r)), 0o644)
}

// RenderOfficialDoc формирует список официальных героев.
func RenderOfficialDoc(r *OfficialResult) string {
	var b strings.Builder
	w := func(format string, a ...any) { fmt.Fprintf(&b, format, a...) }
	var complete, incomplete, files []OfficialHero
	for _, h := range r.Heroes {
		if h.Complete {
			complete = append(complete, h)
		} else {
			incomplete = append(incomplete, h)
		}
		if h.Source == "file" {
			files = append(files, h)
		}
	}

	w("# Официальные герои\n\n")
	w("> Файл создан командой `umatch official` %s. Не правьте его вручную: он перезаписывается.\n\n", r.FetchedAt.Format("2006-01-02 15:04"))
	w("**Откуда данные.** Всё взято с unmatched.cards, из раздела UmDb:\n\n")
	w("- `GET /api/db/decks` — колоды: герои, помощники, движение, карты;\n")
	w("- `GET /api/db/sets` — наборы и даты выхода;\n")
	w("- `GET /api/games/grid` — партии между официальными героями, которые игроки записали на сайте.\n\n")
	w("Колоды из `data/official/*.json` заменяют данные UmDb с тем же slug или добавляют новых героев. Колод из файлов сейчас: %d.\n\n", len(files))
	w("**Итого.** Колод: %d. Эталон для сравнения: %d (есть герой со здоровьем и движением и от 25 до 40 карт). Неполных: %d. ", len(r.Heroes), len(complete), len(incomplete))
	w("Пар героев со статистикой партий: %d.\n\n", r.Matchups)
	w("Доля побед считается по записям игроков, без зеркальных матчей. Варианты одного героя (Buffy с Giles и с Xander) объединены. Доля показана, если партий не меньше %d. ", MinGamesForWinRate)
	w("Это реальные партии, но выборка не случайная: записывают энтузиасты, уровень игроков разный.\n\n")

	w("## Эталонные колоды\n\n")
	w("| Герой | Набор | Выход | Здоровье | Движение | Бой | Помощники | Карт: атака / защита / универс. / схема | Партий | Доля побед |\n")
	w("|---|---|---|---|---|---|---|---|---|---|\n")
	for _, h := range complete {
		d := h.Deck
		hero := d.MainHero()
		w("| %s | %s | %s | %s | %s | %s | %s | %s | %d | %s |\n",
			heroTitle(d), orDash(d.SetName), releaseYear(d), heroHP(hero), intOrDash(hero.Move), attackType(hero.Ranged),
			sidekicks(d), cardSplit(d), h.Games, winRate(h))
	}

	w("\n## Неполные колоды\n\n")
	if len(incomplete) == 0 {
		w("Нет.\n")
	} else {
		w("В сравнении не участвуют: в UmDb не хватает данных. В основном это наборы 2025 года и ещё не вышедшие. Их можно дополнить файлами в `data/official/` (см. ниже).\n\n")
		w("| Герой | Набор | Что не так |\n|---|---|---|\n")
		for _, h := range incomplete {
			w("| %s | %s | %s |\n", heroTitle(h.Deck), orDash(h.Deck.SetName), strings.Join(h.Deck.Warnings, "; "))
		}
	}

	w("\n## Как добавить или исправить героя\n\n")
	w("Положите JSON в `data/official/<slug>.json` в формате UmDb и запустите `umatch official`. ")
	w("Для анализа хватает чисел: тексты карт можно не заполнять.\n\n")
	w("```json\n")
	w(`{
  "name": "Example Hero", "slug": "example-hero", "set": "Example Set", "setSlug": "example-set",
  "movement": 2, "special": "",
  "heroes":    [{"name": "Example Hero", "hp": 16, "attack_type": "melee", "quantity": 1}],
  "sidekicks": [{"name": "Helper", "hp": 6, "attack_type": "ranged", "quantity": 1}],
  "cards": [
    {"title": "Strike", "type": "attack",    "value": 4, "boost": 2, "quantity": 3, "characterName": "ANY"},
    {"title": "Parry",  "type": "defense",   "value": 3, "boost": 1, "quantity": 3, "characterName": "EXAMPLE HERO"},
    {"title": "Plan",   "type": "scheme",    "value": null, "boost": 3, "quantity": 2, "characterName": "ANY"}
  ]
}
`)
	w("```\n")
	return b.String()
}

func heroTitle(d *model.Deck) string {
	return fmt.Sprintf("[%s](%s)", d.Name, d.URL)
}

func heroHP(h *model.Hero) string {
	if h == nil || h.HP == nil {
		return "—"
	}
	if h.Quantity > 1 {
		return fmt.Sprintf("%d ×%d", *h.HP, h.Quantity)
	}
	return fmt.Sprint(*h.HP)
}

func intOrDash(p *int) string {
	if p == nil {
		return "—"
	}
	return fmt.Sprint(*p)
}

func attackType(ranged bool) string {
	if ranged {
		return "дальний"
	}
	return "ближний"
}

func sidekicks(d *model.Deck) string {
	var parts []string
	for _, h := range d.Heroes {
		if h.Slot > 0 {
			parts = append(parts, fmt.Sprintf("%s (доп. герой, %s)", h.Name, heroHP(&h)))
		}
	}
	for _, s := range d.Sidekicks {
		hp := "—"
		if s.HP != nil {
			hp = fmt.Sprint(*s.HP)
		}
		if s.Quantity > 1 {
			parts = append(parts, fmt.Sprintf("%s ×%d (%s)", s.Name, s.Quantity, hp))
		} else {
			parts = append(parts, fmt.Sprintf("%s (%s)", s.Name, hp))
		}
	}
	if len(parts) == 0 {
		return "—"
	}
	return strings.Join(parts, ", ")
}

func cardSplit(d *model.Deck) string {
	n := map[model.CardType]int{}
	for _, c := range d.Cards {
		if !c.Extra {
			n[c.Type] += c.Quantity
		}
	}
	return fmt.Sprintf("%d: %d / %d / %d / %d", d.TotalCards(), n[model.Attack], n[model.Defense], n[model.Versatile], n[model.Scheme])
}

func releaseYear(d *model.Deck) string {
	if d.FirstPublishedAt == nil {
		return "—"
	}
	return d.FirstPublishedAt.Format("2006")
}

func winRate(h OfficialHero) string {
	if h.Games < MinGamesForWinRate {
		return "—"
	}
	return fmt.Sprintf("%.1f%%", 100*float64(h.Wins)/float64(h.Games))
}

func orDash(s string) string {
	if strings.TrimSpace(s) == "" {
		return "—"
	}
	return s
}
