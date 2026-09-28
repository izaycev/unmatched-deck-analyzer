package parse

import (
	"strings"
	"unicode"

	"umatch/internal/model"
)

// Слова, которыми авторы обозначают «любой боец» на разных языках.
var anyWords = map[string]bool{
	"ANY": true, "ALL": true, "ANY FIGHTER": true, "ANYONE": true, "EITHER": true, "BOTH": true, "EVERYONE": true,
	"ЛЮБОЙ": true, "ЛЮБОЙ БОЕЦ": true, "ВСЕ": true, "ВСЁ": true, "ЛЮБЫЕ": true, "ОБА": true,
	"БУДЬ-ХТО": true, "БУДЬ ХТО": true, "БУДЬ-ЯКИЙ": true, "БУДЬ ЯКИЙ": true, "УСІ": true, "ВСІ": true,
	"CUALQUIERA": true, "TODOS": true, "CUALQUIER": true, "QUALQUER": true, "QUALQUER UM": true,
	"TOUS": true, "TOUT": true, "N'IMPORTE QUI": true, "JEDER": true, "ALLE": true, "BELIEBIG": true,
	"IEDER": true, "IEDEREEN": true, "ELK": true, "KAŻDY": true, "DOWOLNY": true, "QUALSIASI": true,
	"TUTTI": true, "BÁRMELYIK": true, "BÁRKI": true, "MINDEN": true, "BÁRMELY": true,
}

// match — результат сопоставления имени на карте с бойцами колоды.
type match struct {
	to      model.Availability
	fighter string
	quality string // any | exact | fuzzy | guess | none
}

type fighterRef struct {
	role    model.Availability
	name    string
	norm    string
	compact string
	tokens  []string
}

func newRef(role model.Availability, name string) fighterRef {
	n := normName(name)
	return fighterRef{role: role, name: strings.TrimSpace(name), norm: n, compact: compact(n), tokens: tokens(n)}
}

// resolveFighter определяет, кому доступна карта, по полю characterName.
func resolveFighter(raw string, heroes []model.Hero, sidekicks []model.Sidekick) match {
	n := normName(raw)
	if n == "" || anyWords[n] || anyWords[strings.ReplaceAll(n, "-", " ")] {
		return match{to: model.ForAny, quality: "any"}
	}
	var refs []fighterRef
	for _, h := range heroes {
		if strings.TrimSpace(h.Name) != "" {
			refs = append(refs, newRef(model.ForHero, h.Name))
		}
	}
	for _, s := range sidekicks {
		if strings.TrimSpace(s.Name) != "" {
			refs = append(refs, newRef(model.ForSidekick, s.Name))
		}
	}

	// 1. Точное совпадение (без регистра, пробелов, пунктуации и артикля THE).
	c := compact(n)
	for _, r := range refs {
		if r.compact != "" && r.compact == c {
			return match{to: r.role, fighter: r.name, quality: "exact"}
		}
	}

	// 2. Нечёткое: вхождение или совпадение слов по префиксу (CPT. AMERICA ↔ Captain America,
	//    STORMTROOPER ↔ STORMTROOPERS, MANDO ↔ The Mandalorian).
	best, bestScore := -1, 0
	roles := map[model.Availability]bool{}
	for i, r := range refs {
		s := similarity(n, c, r)
		if s == 0 {
			continue
		}
		roles[r.role] = true
		if s > bestScore {
			best, bestScore = i, s
		}
	}
	if best >= 0 {
		// Имя на карте похоже и на героя, и на помощника («OAK & FOX») — карта для любого бойца.
		if roles[model.ForHero] && roles[model.ForSidekick] && sharesBoth(n, refs) {
			return match{to: model.ForAny, fighter: strings.TrimSpace(raw), quality: "fuzzy"}
		}
		return match{to: refs[best].role, fighter: refs[best].name, quality: "fuzzy"}
	}

	// 3. Не распознано. Если реального помощника нет, карта может быть только у героя.
	hasSidekick := false
	for _, s := range sidekicks {
		if s.Quantity > 0 {
			hasSidekick = true
		}
	}
	if !hasSidekick && len(heroes) > 0 {
		return match{to: model.ForHero, fighter: strings.TrimSpace(heroes[0].Name), quality: "guess"}
	}
	return match{to: model.ForUnknown, fighter: strings.TrimSpace(raw), quality: "none"}
}

// similarity — оценка похожести имени на карте на имя бойца (0 — не похоже).
func similarity(n, c string, r fighterRef) int {
	if len([]rune(c)) >= 3 && len([]rune(r.compact)) >= 3 && (strings.Contains(r.compact, c) || strings.Contains(c, r.compact)) {
		return 100 + min(len(c), len(r.compact))
	}
	score := 0
	for _, t := range tokens(n) {
		if len([]rune(t)) < 3 {
			continue
		}
		for _, rt := range r.tokens {
			if len([]rune(rt)) < 3 {
				continue
			}
			if strings.HasPrefix(rt, t) || strings.HasPrefix(t, rt) || commonPrefix(t, rt) >= 4 || singular(t) == singular(rt) {
				score += 10 + min(len(t), len(rt))
				break
			}
		}
	}
	return score
}

// sharesBoth — имя на карте содержит слова и героя, и помощника.
func sharesBoth(n string, refs []fighterRef) bool {
	hit := map[model.Availability]bool{}
	for _, t := range tokens(n) {
		for _, r := range refs {
			for _, rt := range r.tokens {
				if len([]rune(t)) >= 3 && (strings.HasPrefix(rt, t) || strings.HasPrefix(t, rt)) {
					hit[r.role] = true
				}
			}
		}
	}
	return hit[model.ForHero] && hit[model.ForSidekick]
}

// singular — грубое приведение английского слова к единственному числу: WOLVES → WOLF,
// HARPIES → HARPY, HEROES → HERO, OUTLAWS → OUTLAW.
func singular(s string) string {
	switch {
	case strings.HasSuffix(s, "VES") && len(s) > 4:
		return s[:len(s)-3] + "F"
	case strings.HasSuffix(s, "IES") && len(s) > 4:
		return s[:len(s)-3] + "Y"
	case strings.HasSuffix(s, "ES") && len(s) > 4:
		return s[:len(s)-2]
	case strings.HasSuffix(s, "S") && len(s) > 3:
		return s[:len(s)-1]
	}
	return s
}

func commonPrefix(a, b string) int {
	ra, rb := []rune(a), []rune(b)
	n := 0
	for n < len(ra) && n < len(rb) && ra[n] == rb[n] {
		n++
	}
	return n
}

// normName: верхний регистр, неразрывные пробелы и переводы строк → пробел, схлопывание пробелов,
// без ведущего артикля THE.
func normName(s string) string {
	s = strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) || r == ' ' || r == '​' {
			return ' '
		}
		return unicode.ToUpper(r)
	}, s)
	s = strings.Join(strings.Fields(s), " ")
	s = strings.TrimPrefix(s, "THE ")
	return s
}

// compact оставляет только буквы и цифры.
func compact(s string) string {
	var b strings.Builder
	for _, r := range s {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func tokens(s string) []string {
	return strings.FieldsFunc(s, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
}
