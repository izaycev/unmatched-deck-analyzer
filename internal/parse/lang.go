package parse

import (
	"strings"
	"unicode"
)

// DetectLanguage грубо определяет язык колоды по текстам карт: сначала по алфавиту,
// для латиницы — по частым служебным словам. Возвращает код ISO 639-1 или "und".
func DetectLanguage(texts []string) string {
	var latin, cyr, han, kana, hangul, greek, other int
	var sb strings.Builder
	for _, t := range texts {
		sb.WriteString(t)
		sb.WriteByte(' ')
		for _, r := range t {
			switch {
			case !unicode.IsLetter(r):
			case unicode.Is(unicode.Latin, r):
				latin++
			case unicode.Is(unicode.Cyrillic, r):
				cyr++
			case unicode.Is(unicode.Hiragana, r) || unicode.Is(unicode.Katakana, r):
				kana++
			case unicode.Is(unicode.Han, r):
				han++
			case unicode.Is(unicode.Hangul, r):
				hangul++
			case unicode.Is(unicode.Greek, r):
				greek++
			default:
				other++
			}
		}
	}
	total := latin + cyr + han + kana + hangul + greek + other
	if total < 20 {
		return "und"
	}
	text := strings.ToLower(sb.String())
	switch {
	case kana*10 > total:
		return "ja"
	case hangul*2 > total:
		return "ko"
	case han*2 > total:
		return "zh"
	case greek*2 > total:
		return "el"
	case cyr*2 > total:
		return cyrillicLang(text)
	case latin*2 > total:
		return latinLang(text)
	}
	return "und"
}

func cyrillicLang(text string) string {
	uk := strings.Count(text, "і") + strings.Count(text, "ї") + strings.Count(text, "є") + strings.Count(text, "ґ")
	ru := strings.Count(text, "ы") + strings.Count(text, "э") + strings.Count(text, "ъ") + strings.Count(text, "ё")
	if uk > ru {
		return "uk"
	}
	return "ru"
}

// Частые служебные слова. Порядок языков важен при равенстве очков: английский первый.
var stopwords = []struct {
	lang  string
	words []string
}{
	{"en", []string{"the", "and", "you", "your", "of", "to", "if", "this", "card", "draw", "cards", "damage", "fighter", "opponent", "may", "each", "when", "after", "combat", "move", "an", "is", "in", "with", "then"}},
	{"es", []string{"el", "la", "de", "que", "y", "en", "los", "las", "un", "una", "tu", "carta", "cartas", "daño", "roba", "si", "del", "por", "con", "combate", "oponente", "luchador", "al", "su"}},
	{"fr", []string{"le", "la", "les", "de", "des", "et", "vous", "votre", "un", "une", "carte", "cartes", "dégâts", "piochez", "si", "du", "au", "combattant", "adversaire", "combat", "est", "pour", "sur"}},
	{"de", []string{"der", "die", "das", "und", "du", "dein", "deine", "ein", "eine", "karte", "karten", "schaden", "ziehe", "wenn", "den", "dem", "des", "kämpfer", "gegner", "kampf", "mit", "zu", "auf", "ist"}},
	{"pt", []string{"o", "a", "os", "as", "de", "do", "da", "e", "você", "seu", "sua", "um", "uma", "carta", "cartas", "dano", "compre", "se", "no", "na", "combate", "oponente", "lutador", "com", "para"}},
	{"it", []string{"il", "lo", "la", "le", "di", "del", "della", "e", "tu", "tuo", "tua", "un", "una", "carta", "carte", "danni", "pesca", "se", "nel", "combattimento", "avversario", "combattente", "con", "per"}},
	{"nl", []string{"de", "het", "een", "en", "je", "jouw", "van", "kaart", "kaarten", "schade", "trek", "als", "tegenstander", "vechter", "gevecht", "met", "op", "is", "naar", "dan"}},
	{"pl", []string{"i", "w", "z", "na", "się", "karta", "karty", "kart", "obrażenia", "dobierz", "jeśli", "przeciwnik", "wojownik", "walki", "walka", "do", "po", "od", "oraz", "jest"}},
	{"hu", []string{"a", "az", "és", "egy", "lapot", "lap", "kártya", "sebzést", "húzz", "ha", "ellenfél", "harcos", "harc", "után", "meg", "nem", "van", "minden"}},
}

func latinLang(text string) string {
	words := strings.FieldsFunc(text, func(r rune) bool { return !unicode.IsLetter(r) && r != '\'' })
	counts := map[string]int{}
	for _, w := range words {
		counts[w]++
	}
	best, bestScore := "und", 0
	for _, sw := range stopwords {
		score := 0
		for _, w := range sw.words {
			score += counts[w]
		}
		if score > bestScore {
			best, bestScore = sw.lang, score
		}
	}
	if bestScore < 3 {
		return "und"
	}
	return best
}
