// Package robots — небольшой разборщик robots.txt (RFC 9309): группы User-agent,
// Allow/Disallow с шаблонами * и $, Crawl-delay. Правило с самым длинным
// совпадением побеждает, при равенстве — Allow.
package robots

import (
	"bufio"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Rules — правила robots.txt, применимые к одному агенту.
type Rules struct {
	Agent      string        // группа, из которой взяты правила ("*" или имя агента)
	Allow      []string      // шаблоны Allow
	Disallow   []string      // шаблоны Disallow
	CrawlDelay time.Duration // 0 — не задан
}

type group struct {
	agents []string
	rules  Rules
}

// Parse разбирает robots.txt и возвращает правила для агента agent
// (сравнение по вхождению токена без учёта регистра); если отдельной группы нет — для "*".
// Если ни одной подходящей группы нет, возвращаются пустые правила (всё разрешено).
func Parse(body, agent string) Rules {
	var groups []*group
	var cur *group
	lastWasAgent := false
	sc := bufio.NewScanner(strings.NewReader(body))
	for sc.Scan() {
		line := sc.Text()
		if i := strings.IndexByte(line, '#'); i >= 0 {
			line = line[:i]
		}
		key, val, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		key = strings.ToLower(strings.TrimSpace(key))
		val = strings.TrimSpace(val)
		switch key {
		case "user-agent":
			if cur == nil || !lastWasAgent {
				cur = &group{}
				groups = append(groups, cur)
			}
			cur.agents = append(cur.agents, strings.ToLower(val))
			lastWasAgent = true
			continue
		case "allow":
			if cur != nil && val != "" {
				cur.rules.Allow = append(cur.rules.Allow, val)
			}
		case "disallow":
			if cur != nil && val != "" {
				cur.rules.Disallow = append(cur.rules.Disallow, val)
			}
		case "crawl-delay":
			if cur != nil {
				if f, err := strconv.ParseFloat(val, 64); err == nil && f >= 0 {
					cur.rules.CrawlDelay = time.Duration(f * float64(time.Second))
				}
			}
		}
		lastWasAgent = false
	}

	agent = strings.ToLower(agent)
	var star *group
	for _, g := range groups {
		for _, a := range g.agents {
			if a == "*" {
				if star == nil {
					star = g
				}
				continue
			}
			if agent != "" && strings.Contains(agent, a) {
				r := g.rules
				r.Agent = a
				return r
			}
		}
	}
	if star != nil {
		r := star.rules
		r.Agent = "*"
		return r
	}
	return Rules{Agent: "*"}
}

// Allowed сообщает, разрешён ли путь (с query-строкой) правилами.
func (r Rules) Allowed(path string) bool {
	best, allow := -1, true
	for _, p := range r.Disallow {
		if n := matchLen(p, path); n > best {
			best, allow = n, false
		}
	}
	for _, p := range r.Allow {
		if n := matchLen(p, path); n >= best && n >= 0 {
			best, allow = n, true
		}
	}
	return allow
}

// matchLen возвращает длину шаблона, если он совпадает с началом пути, иначе -1.
func matchLen(pattern, path string) int {
	if !strings.ContainsAny(pattern, "*$") {
		if strings.HasPrefix(path, pattern) {
			return len(pattern)
		}
		return -1
	}
	anchored := strings.HasSuffix(pattern, "$")
	p := strings.TrimSuffix(pattern, "$")
	parts := strings.Split(p, "*")
	for i := range parts {
		parts[i] = regexp.QuoteMeta(parts[i])
	}
	expr := "^" + strings.Join(parts, ".*")
	if anchored {
		expr += "$"
	}
	re, err := regexp.Compile(expr)
	if err != nil || !re.MatchString(path) {
		return -1
	}
	return len(pattern)
}
