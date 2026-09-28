package recon

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Маркеры автоматического раздела в docs/recon.md: всё между ними перезаписывается,
// остальной (ручной) текст файла сохраняется.
const (
	MarkerStart = "<!-- recon:auto:start -->"
	MarkerEnd   = "<!-- recon:auto:end -->"
)

// RenderMarkdown формирует автоматический раздел отчёта.
func RenderMarkdown(r *Result) string {
	var b strings.Builder
	w := func(format string, a ...any) { fmt.Fprintf(&b, format, a...) }

	w("## Автоматический отчёт `umatch recon`\n\n")
	w("Сгенерирован %s. Сайт: %s. User-Agent: `%s`.\n\n", r.GeneratedAt.Format("2006-01-02 15:04 MST"), r.BaseURL, r.UserAgent)

	w("### Защита от ботов\n\n")
	switch {
	case !r.Reached():
		w("Сайт не ответил ни на один запрос (сеть недоступна?) — выводы сделать нельзя.\n\n")
	case r.Blocked:
		w("**Обнаружена защита: %s.** Разведка остановлена, обходить защиту не пытаемся.\n\n", r.BlockReason)
	default:
		w("Признаков капчи или проверки браузера не найдено.\n\n")
	}

	w("### robots.txt\n\n")
	w("- Адрес: %s, HTTP %d, Content-Type `%s`\n", r.Robots.URL, r.Robots.Status, r.Robots.ContentType)
	w("- Вывод: %s\n", r.Robots.Note)
	if r.Robots.Error != "" {
		w("- Ошибка: %s\n", r.Robots.Error)
	}
	if r.Robots.CrawlDelay > 0 {
		w("- Crawl-delay: %v\n", r.Robots.CrawlDelay)
	}
	if len(r.Robots.PathChecks) > 0 {
		paths := make([]string, 0, len(r.Robots.PathChecks))
		for p := range r.Robots.PathChecks {
			paths = append(paths, p)
		}
		sort.Strings(paths)
		for _, p := range paths {
			w("- `%s`: %s\n", p, map[bool]string{true: "разрешено", false: "**запрещено**"}[r.Robots.PathChecks[p]])
		}
	}
	if r.Robots.Body != "" {
		w("\n```\n%s\n```\n", strings.TrimSpace(r.Robots.Body))
	}
	w("\n")

	w("### Ссылки на правовые и справочные страницы\n\n")
	switch {
	case len(r.Pages) == 0:
		w("Браузер не запускался — ссылки со страниц не собирались.\n\n")
	case len(r.LegalLinks) == 0:
		w("Ссылок на условия использования, политику приватности и т.п. на просмотренных страницах не найдено.\n\n")
	default:
		for _, l := range r.LegalLinks {
			w("- [%s](%s)\n", mdEscape(orDash(l.Text)), l.Href)
		}
		w("\nТекст этих страниц нужно прочитать человеку: автоматически условия не интерпретируются.\n\n")
	}

	w("### Признаки бэкенда\n\n")
	if len(r.BackendHints) == 0 {
		w("Специфичных сервисов (Firebase, GraphQL, Supabase и т.п.) не замечено.\n\n")
	} else {
		for _, h := range r.BackendHints {
			w("- %s\n", h)
		}
		w("\n")
	}

	w("### Эндпоинты с данными (браузер)\n\n")
	if len(r.Endpoints) == 0 {
		w("Браузер не записал запросов за данными.\n\n")
	} else {
		w("| Метод | Хост | Шаблон | Тип | Статусы | MIME | Раз | Страницы |\n|---|---|---|---|---|---|---|---|\n")
		for _, e := range r.Endpoints {
			w("| %s | %s | `%s` | %s | %s | %s | %d | %s |\n", e.Method, e.Host, e.Template, e.Kind,
				joinInts(e.Statuses), strings.Join(e.MimeTypes, ", "), e.Count, strings.Join(e.Pages, ", "))
		}
		w("\n")
	}

	w("### Страницы\n\n")
	for _, pc := range r.Pages {
		w("#### `%s`\n\n", pc.Path)
		w("- Заголовок: %q; итоговый адрес: %s; HTTP документа: %d; длина видимого текста: %d\n", pc.Title, pc.FinalURL, pc.DocStatus, pc.TextLength)
		if pc.Error != "" {
			w("- Ошибка: %s\n", pc.Error)
		}
		counts := map[string]int{}
		after := 0
		for _, rq := range pc.Requests {
			counts[orDash(rq.ResourceType)]++
			if rq.AfterScroll && isDataRequest(rq) {
				after++
			}
		}
		w("- Всего запросов: %d (%s)\n", len(pc.Requests), formatCounts(counts))
		if after > 0 {
			w("- После прокрутки вниз появилось запросов за данными: %d (похоже на подгрузку/пагинацию)\n", after)
		}
		var data []*RequestRecord
		for _, rq := range pc.Requests {
			if isDataRequest(rq) {
				data = append(data, rq)
			}
		}
		if len(data) > 0 {
			w("\n| # | Метод | URL | Статус | MIME | Байт | Тело |\n|---|---|---|---|---|---|---|\n")
			for _, rq := range data {
				w("| %d | %s | `%s` | %d | %s | %d | %s |\n", rq.Seq, rq.Method, truncate(rq.URL, 140), rq.Status, rq.MimeType, rq.EncodedBytes, orDash(rq.BodyFile))
			}
		}
		w("\n")
	}

	w("### Прямые запросы к API без браузера\n\n")
	if len(r.Probes) == 0 {
		w("Не выполнялись.\n\n")
	}
	for _, p := range r.Probes {
		w("#### %s\n\n", p.Name)
		w("- `GET %s` → HTTP %d, `%s`, %d байт, %d мс, попыток: %d\n", p.URL, p.Status, p.ContentType, p.Bytes, p.ElapsedMs, p.Attempts)
		if p.Error != "" {
			w("- Ошибка: %s\n", p.Error)
		}
		if p.TopLevel != "" {
			w("- Верхний уровень: %s\n", p.TopLevel)
		}
		if len(p.CacheHeaders) > 0 {
			keys := make([]string, 0, len(p.CacheHeaders))
			for k := range p.CacheHeaders {
				keys = append(keys, k)
			}
			sort.Strings(keys)
			for _, k := range keys {
				w("- `%s: %s`\n", k, p.CacheHeaders[k])
			}
		}
		if p.Conditional != "" {
			w("- Условные запросы: %s\n", p.Conditional)
		}
		if p.BodyFile != "" {
			w("- Сырой ответ: `%s`\n", p.BodyFile)
		}
		if len(p.Shape) > 0 {
			w("\n<details><summary>Структура JSON (%d путей)</summary>\n\n| Путь | Тип | Пример |\n|---|---|---|\n", len(p.Shape))
			for _, f := range p.Shape {
				w("| `%s` | %s | %s |\n", f.Path, strings.Join(f.Types, " \\| "), mdEscape(f.Example))
			}
			w("\n</details>\n")
		}
		w("\n")
	}

	if len(r.Warnings) > 0 {
		w("### Предупреждения\n\n")
		for _, s := range r.Warnings {
			w("- %s\n", s)
		}
		w("\n")
	}
	if len(r.Files) > 0 {
		w("### Сохранённые файлы\n\n")
		for _, f := range r.Files {
			w("- `%s`\n", f)
		}
		w("\n")
	}
	return b.String()
}

// UpdateFile заменяет автоматический раздел в файле (или дописывает его в конец),
// сохраняя ручной текст. Если файла нет — создаёт его с заголовком.
func UpdateFile(path, section string) error {
	block := MarkerStart + "\n" + section + MarkerEnd + "\n"
	old, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	var out string
	content := string(old)
	i := strings.Index(content, MarkerStart)
	j := strings.Index(content, MarkerEnd)
	switch {
	case len(old) == 0:
		out = "# Разведка сайта\n\n" + block
	case i >= 0 && j > i:
		rest := content[j+len(MarkerEnd):]
		rest = strings.TrimPrefix(rest, "\n")
		out = content[:i] + block + rest
	default:
		out = strings.TrimRight(content, "\n") + "\n\n" + block
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, []byte(out), 0o644)
}

func joinInts(xs []int) string {
	s := make([]string, len(xs))
	for i, x := range xs {
		s[i] = fmt.Sprint(x)
	}
	return strings.Join(s, ", ")
}

func formatCounts(m map[string]int) string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, len(keys))
	for i, k := range keys {
		parts[i] = fmt.Sprintf("%s: %d", k, m[k])
	}
	return strings.Join(parts, ", ")
}

func truncate(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n]) + "…"
	}
	return s
}

func orDash(s string) string {
	if strings.TrimSpace(s) == "" {
		return "—"
	}
	return s
}

func mdEscape(s string) string {
	return strings.NewReplacer("|", "\\|", "\n", " ").Replace(s)
}
