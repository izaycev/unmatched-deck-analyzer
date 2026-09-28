package results

// IssueLabels — подписи видов проблем данных (quality_issues.kind).
var IssueLabels = map[string]string{
	"missing_hero":         "нет героя",
	"missing_hp":           "не указано здоровье героя",
	"missing_move":         "не указано движение",
	"missing_field":        "пустые поля",
	"no_cards":             "нет карт",
	"no_texts":             "нет текстов карт",
	"language_unsupported": "язык не поддержан словарём эффектов",
	"unrecognized_fighter": "карта: боец не распознан",
	"guessed_fighter":      "карта: боец угадан (отнесена к герою)",
	"unknown_type":         "карта: неизвестный тип",
	"non_numeric_value":    "карта: значение не число",
	"not_30_cards":         "в колоде не 30 карт",
	"incomplete_official":  "неполная официальная колода",
	"unreleased":           "набор ещё не вышел",
	"extra_fighters":       "есть доп. бойцы или формы",
	"duplicate_content":    "дубликат по содержимому",
	"official_copy":        "копия официальной колоды",
	"official_rework":      "переделка официальной колоды",
	"duplicate_name":       "то же название у того же автора",
	"missing":              "пропала с сайта",
	"bad_date":             "не разобрана дата",
	"parse_warning":        "прочие замечания разбора",
}

// IssueLabel возвращает подпись вида проблемы.
func IssueLabel(kind string) string {
	if l, ok := IssueLabels[kind]; ok {
		return l
	}
	return kind
}
