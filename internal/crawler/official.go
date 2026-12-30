package crawler

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"umatch/internal/model"
	"umatch/internal/parse"
	"umatch/internal/source"
	"umatch/internal/store"
)

const metaOfficialFetched = "official_fetched_at"

// OfficialHero — строка сводки по официальному герою (для docs/official.md и вывода).
type OfficialHero struct {
	Deck     *model.Deck
	Source   string // umdb | file
	Complete bool   // пригодна как эталон для сравнения
	Games    int    // партии на сайте (без зеркальных)
	Wins     int
}

// OfficialResult — итог загрузки официальных колод.
type OfficialResult struct {
	FetchedAt time.Time
	Heroes    []OfficialHero
	Matchups  int
	Warnings  []string
	community *officialCommunityStats
}

// Complete — сколько колод пригодно как эталон.
func (r *OfficialResult) Complete() int {
	n := 0
	for _, h := range r.Heroes {
		if h.Complete {
			n++
		}
	}
	return n
}

// OfficialDue сообщает, пора ли обновить официальные колоды (раз в maxAge).
func (c *Crawler) OfficialDue(ctx context.Context, maxAge time.Duration) (bool, error) {
	v, err := c.st.Meta(ctx, metaOfficialFetched)
	if err != nil || v == "" {
		return true, err
	}
	t, err := time.Parse(time.RFC3339, v)
	if err != nil {
		return true, nil //nolint:nilerr // испорченная отметка — просто обновляем
	}
	return c.opts.Now().Sub(t) > maxAge, nil
}

// Official загружает официальные колоды из UmDb (/api/db/decks), даты выхода наборов
// (/api/db/sets), статистику партий (/api/games/grid) и дополнения из каталога dir
// (data/official/*.json; файлы заменяют колоды UmDb с тем же slug). Всего 3 запроса.
func (c *Crawler) Official(ctx context.Context, dir string) (*OfficialResult, error) {
	log := c.opts.Logger
	if err := c.checkRobots(ctx); err != nil {
		return nil, err
	}
	res := &OfficialResult{FetchedAt: c.opts.Now()}
	now := res.FetchedAt

	var sets map[string]parse.SetInfo
	if raw, _, err := c.api.GetJSON(ctx, source.PathOfficialSets); err != nil {
		res.Warnings = append(res.Warnings, "наборы (/api/db/sets) не загружены: "+err.Error())
	} else if sets, err = parse.OfficialSets(raw); err != nil {
		res.Warnings = append(res.Warnings, err.Error())
	}

	type entry struct {
		d      *model.Deck
		raw    []byte
		url    string
		source string
	}
	bySlug := map[string]*entry{}
	raw, u, err := c.api.GetJSON(ctx, source.PathOfficialDecks)
	if err != nil {
		return nil, fmt.Errorf("официальные колоды (/api/db/decks): %w", err)
	}
	items, err := parse.OfficialDecksList(raw)
	if err != nil {
		return nil, err
	}
	for _, it := range items {
		d, err := parse.OfficialDeck(it, c.api.BaseURL(), sets)
		if err != nil {
			res.Warnings = append(res.Warnings, err.Error())
			continue
		}
		bySlug[d.ID] = &entry{d: d, raw: it, url: u, source: "umdb"}
	}
	log.Info("официальные колоды UmDb", "count", len(bySlug))

	files, err := readOfficialDir(dir)
	if err != nil {
		return nil, err
	}
	res.community, err = readOfficialCommunityStats(dir)
	if err != nil {
		return nil, err
	}
	for _, f := range files {
		d, err := parse.OfficialDeck(f.raw, c.api.BaseURL(), sets)
		if err != nil {
			res.Warnings = append(res.Warnings, f.path+": "+err.Error())
			continue
		}
		if _, ok := bySlug[d.ID]; ok {
			log.Info("колода из файла заменяет данные UmDb", "file", f.path, "deck", d.Name)
		}
		bySlug[d.ID] = &entry{d: d, raw: f.raw, url: "file://" + f.path, source: "file"}
	}

	var matchups []parse.Matchup
	if raw, _, err := c.api.GetJSON(ctx, source.PathGamesGrid); err != nil {
		res.Warnings = append(res.Warnings, "статистика партий (/api/games/grid) не загружена: "+err.Error())
	} else if matchups, err = parse.GamesGrid(raw); err != nil {
		res.Warnings = append(res.Warnings, err.Error())
	}
	games := map[string][2]int{}
	sm := make([]store.Matchup, 0, len(matchups))
	for _, m := range matchups {
		g := games[m.HeroSlug]
		games[m.HeroSlug] = [2]int{g[0] + m.Games, g[1] + m.Wins}
		sm = append(sm, store.Matchup{HeroSlug: m.HeroSlug, OpponentSlug: m.OpponentSlug, Games: m.Games, Wins: m.Wins})
	}
	res.Matchups = len(sm)

	tx, err := c.st.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	for _, e := range bySlug {
		sum := sha256.Sum256(e.raw)
		key := "sha:" + hex.EncodeToString(sum[:8])
		if err := tx.SaveDeck(ctx, e.d, key, store.RawInfo{Source: e.source, URL: e.url, Body: e.raw}, now); err != nil {
			return nil, err
		}
		slug := strings.TrimPrefix(e.d.ID, parse.OfficialPrefix)
		g := games[slug]
		res.Heroes = append(res.Heroes, OfficialHero{Deck: e.d, Source: e.source, Complete: parse.IsCompleteOfficial(e.d), Games: g[0], Wins: g[1]})
	}
	if len(sm) > 0 {
		if err := tx.SaveMatchups(ctx, sm, now); err != nil {
			return nil, err
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	if err := c.st.SetMeta(ctx, metaOfficialFetched, now.UTC().Format(time.RFC3339)); err != nil {
		return nil, err
	}
	sort.Slice(res.Heroes, func(i, j int) bool { return res.Heroes[i].Deck.Name < res.Heroes[j].Deck.Name })
	for _, w := range res.Warnings {
		log.Warn(w)
	}
	log.Info("официальные колоды сохранены", "всего", len(res.Heroes), "пригодны как эталон", res.Complete(), "пар героев в статистике", res.Matchups)
	return res, nil
}

type officialFile struct {
	path string
	raw  []byte
}

// readOfficialDir читает data/official/*.json: одна колода в файле или {"decks": [...]}.
func readOfficialDir(dir string) ([]officialFile, error) {
	if dir == "" {
		return nil, nil
	}
	paths, err := filepath.Glob(filepath.Join(dir, "*.json"))
	if err != nil {
		return nil, err
	}
	sort.Strings(paths)
	var out []officialFile
	for _, p := range paths {
		b, err := os.ReadFile(p)
		if err != nil {
			return nil, err
		}
		if !json.Valid(b) {
			return nil, fmt.Errorf("%s: файл не JSON", p)
		}
		if items, err := parse.OfficialDecksList(b); err == nil {
			for _, it := range items {
				out = append(out, officialFile{path: p, raw: it})
			}
			continue
		}
		out = append(out, officialFile{path: p, raw: b})
	}
	return out, nil
}
