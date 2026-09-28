// Package crawler — сбор фанатских колод с unmatched.cards в локальную базу.
//
// Список /api/decks отдаёт колоды целиком (с deck_data), поэтому колоды собираются
// постранично, без отдельного запроса на каждую. Прогресс (позиция в списке) сохраняется
// в базе вместе с данными каждой страницы: прерванный запуск продолжается с того же места.
package crawler

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"umatch/internal/httpc"
	"umatch/internal/model"
	"umatch/internal/parse"
	"umatch/internal/source"
	"umatch/internal/store"
)

// Режимы запуска.
const (
	ModeFull        = "full"        // пройти весь список
	ModeIncremental = "incremental" // остановиться, когда пойдут только неизменённые колоды
	ModeIDs         = "ids"         // только указанные колоды
)

const metaLastFullListing = "last_full_listing_at"

// Options — параметры сбора.
type Options struct {
	PerPage            int      // колод на странице списка
	MinPerPage         int      // до какого размера уменьшать страницу при таймаутах
	Limit              int      // обработать не больше N колод (0 — без ограничения)
	Full               bool     // полный проход вместо инкрементального
	Restart            bool     // не продолжать прерванный запуск, а начать заново
	IDs                []string // собрать только эти колоды (id колоды или версии)
	StopAfterUnchanged int      // инкрементальный режим: сколько страниц подряд без изменений до остановки
	ListRetries        int      // повторов для запроса страницы списка (дальше — уменьшение страницы)
	ListTimeout        time.Duration
	UserAgent          string
	Logger             *slog.Logger
	Now                func() time.Time
}

func (o *Options) defaults() {
	if o.PerPage <= 0 {
		o.PerPage = 50
	}
	if o.MinPerPage <= 0 {
		o.MinPerPage = 10
	}
	if o.StopAfterUnchanged <= 0 {
		o.StopAfterUnchanged = 2
	}
	if o.ListRetries < 0 {
		o.ListRetries = 0
	}
	if o.Logger == nil {
		o.Logger = slog.Default()
	}
	if o.Now == nil {
		o.Now = time.Now
	}
}

// Summary — итог запуска.
type Summary struct {
	Run      store.Run
	Duration time.Duration
	Resumed  bool
	Counts   store.Counts
}

// Crawler собирает колоды.
type Crawler struct {
	st      *store.Store
	api     *source.Client // обычные запросы (колоды, robots.txt)
	listAPI *source.Client // страницы списка: меньше повторов, при неудаче — уменьшаем страницу
	opts    Options

	robotsOK bool
}

// New создаёт сборщик. Оба клиента используют общий ограничитель скорости h.
func New(st *store.Store, h *httpc.Client, baseURL string, opts Options) *Crawler {
	opts.defaults()
	api := source.New(h, baseURL)
	return &Crawler{st: st, api: api, listAPI: api.WithHTTP(h.WithRetries(opts.ListRetries, opts.ListTimeout)), opts: opts}
}

// ErrRobots — robots.txt запрещает сбор.
var ErrRobots = errors.New("robots.txt сайта запрещает доступ к API колод — сбор остановлен")

// Run выполняет сбор.
func (c *Crawler) Run(ctx context.Context) (*Summary, error) {
	start := c.opts.Now()
	if err := c.checkRobots(ctx); err != nil {
		return nil, err
	}

	var sum *Summary
	var err error
	if len(c.opts.IDs) > 0 {
		sum, err = c.runIDs(ctx)
	} else {
		sum, err = c.runList(ctx)
	}
	if sum != nil {
		sum.Duration = c.opts.Now().Sub(start)
		if counts, cerr := c.st.Counts(context.WithoutCancel(ctx)); cerr == nil {
			sum.Counts = counts
		}
	}
	return sum, err
}

// checkRobots проверяет robots.txt один раз за время жизни сборщика.
func (c *Crawler) checkRobots(ctx context.Context) error {
	if c.robotsOK {
		return nil
	}
	rules, present, err := c.api.Robots(ctx, c.opts.UserAgent)
	switch {
	case err != nil:
		return fmt.Errorf("не удалось проверить robots.txt: %w", err)
	case present && (!rules.Allowed("/api/decks") || !rules.Allowed("/api/decks/x") || !rules.Allowed("/api/db/decks")):
		return ErrRobots
	case present && rules.CrawlDelay > 0:
		c.opts.Logger.Warn("robots.txt задаёт Crawl-delay — учтите его в UMATCH_RATE", "crawl_delay", rules.CrawlDelay)
	}
	c.robotsOK = true
	return nil
}

// runList — постраничный проход по списку колод.
func (c *Crawler) runList(ctx context.Context) (*Summary, error) {
	log := c.opts.Logger
	sum := &Summary{}
	run, err := c.st.ActiveRun(ctx, "decks")
	if err != nil {
		return nil, err
	}
	if run != nil && c.opts.Restart {
		log.Warn("прерванный запуск отменён, начинаем заново", "run", run.ID, "offset", run.NextOffset)
		if err := c.st.FinishRun(ctx, run, store.RunFailed, "отменён (--restart)", c.opts.Now()); err != nil {
			return nil, err
		}
		run = nil
	}
	if run != nil {
		sum.Resumed = true
		log.Info("продолжаем прерванный запуск", "run", run.ID, "mode", run.Mode, "offset", run.NextOffset,
			"обработано", run.Seen, "всего на сайте", run.TotalReported)
	} else {
		mode := ModeIncremental
		last, err := c.st.Meta(ctx, metaLastFullListing)
		if err != nil {
			return nil, err
		}
		if c.opts.Full || last == "" {
			mode = ModeFull
		}
		perPage := c.opts.PerPage
		if c.opts.Limit > 0 && c.opts.Limit < perPage {
			perPage = c.opts.Limit
		}
		run = &store.Run{Kind: "decks", Mode: mode, StartedAt: c.opts.Now(), PerPage: perPage}
		if err := c.st.CreateRun(ctx, run); err != nil {
			return nil, err
		}
		if mode == ModeFull {
			log.Info("полный проход списка колод", "run", run.ID, "per_page", perPage)
		} else {
			log.Info("инкрементальное обновление: сначала новые и изменённые колоды", "run", run.ID, "последний полный проход", last)
		}
	}

	processed := 0 // колод обработано в этом вызове (для --limit)
	unchangedPages, dupPages := 0, 0
	var pageTimes []time.Duration

	for {
		if err := ctx.Err(); err != nil {
			sum.Run = *run
			return sum, err
		}
		page := run.NextOffset/run.PerPage + 1
		p, err := c.listAPI.ListDecks(ctx, page, run.PerPage)
		if err != nil {
			if ctx.Err() != nil {
				sum.Run = *run
				return sum, ctx.Err()
			}
			if errors.Is(err, httpc.ErrBlocked) {
				_ = c.st.FinishRun(context.WithoutCancel(ctx), run, store.RunFailed, err.Error(), c.opts.Now())
				sum.Run = *run
				return sum, err
			}
			// Медленный или тяжёлый запрос: уменьшаем страницу вдвое. Позиция кратна новому размеру.
			if (httpc.IsTimeout(err) || isServerError(err)) && run.PerPage/2 >= c.opts.MinPerPage && run.NextOffset%(run.PerPage/2) == 0 {
				run.PerPage /= 2
				log.Warn("страница списка не загрузилась — уменьшаем размер страницы", "err", err, "per_page", run.PerPage)
				continue
			}
			// Состояние сохранено: следующий запуск продолжит с этой позиции.
			sum.Run = *run
			return sum, fmt.Errorf("страница %d списка: %w (прогресс сохранён, повторный запуск продолжит)", page, err)
		}
		pageTimes = append(pageTimes, p.Elapsed)

		// Сервер мог ограничить размер страницы: подстраиваемся по первой странице.
		if run.NextOffset == 0 && len(p.Decks) > 0 && len(p.Decks) < run.PerPage && p.Total > len(p.Decks) {
			log.Warn("сервер вернул меньше колод, чем просили — считаем это пределом размера страницы",
				"просили", run.PerPage, "получили", len(p.Decks))
			run.PerPage = len(p.Decks)
		}

		stats, err := c.savePage(ctx, run, p, &processed)
		if err != nil {
			sum.Run = *run
			return sum, err
		}
		log.Info(progressLine(run, page, stats, p, pageTimes))

		// Условия остановки.
		limitHit := c.opts.Limit > 0 && processed >= c.opts.Limit
		end := len(p.Decks) == 0 || len(p.Decks) < run.PerPage || (p.Total > 0 && run.NextOffset >= p.Total)
		if stats.changed == 0 {
			unchangedPages++
		} else {
			unchangedPages = 0
		}
		if len(p.Decks) > 0 && stats.dups == len(p.Decks) {
			dupPages++
		} else {
			dupPages = 0
		}
		switch {
		case dupPages >= 3:
			msg := "пагинация не продвигается: три страницы подряд повторяют уже полученные колоды"
			_ = c.st.FinishRun(context.WithoutCancel(ctx), run, store.RunFailed, msg, c.opts.Now())
			sum.Run = *run
			return sum, errors.New(msg)
		case limitHit:
			err := c.st.FinishRun(ctx, run, store.RunLimited, fmt.Sprintf("остановлено по --limit %d", c.opts.Limit), c.opts.Now())
			sum.Run = *run
			return sum, err
		case end:
			return sum, c.finishList(ctx, run, sum, p.Total)
		case run.Mode == ModeIncremental && unchangedPages >= c.opts.StopAfterUnchanged:
			log.Info("дальше идут колоды без изменений — инкрементальное обновление завершено", "страниц без изменений", unchangedPages)
			err := c.st.FinishRun(ctx, run, store.RunDone, "инкрементальное обновление", c.opts.Now())
			sum.Run = *run
			return sum, err
		}
	}
}

func (c *Crawler) finishList(ctx context.Context, run *store.Run, sum *Summary, total int) error {
	log := c.opts.Logger
	now := c.opts.Now()
	msg := "список пройден полностью"
	if run.Mode == ModeFull || run.Mode == ModeIncremental {
		// Дошли до конца списка — это полный проход при любом режиме.
		n, err := c.st.MarkMissing(ctx, run.ID, now)
		if err != nil {
			return err
		}
		run.Missing = n
		if n > 0 {
			log.Warn("колоды пропали с сайта (удалены или скрыты); в базе они сохранены с отметкой missing_since", "count", n)
		}
		if err := c.st.SetMeta(ctx, metaLastFullListing, now.UTC().Format(time.RFC3339)); err != nil {
			return err
		}
		if total > 0 && run.Seen < total {
			msg = fmt.Sprintf("получено %d колод из %d заявленных сайтом: часть могла сместиться в списке во время сбора — повторный запуск (инкрементальный) их догрузит", run.Seen, total)
			log.Warn(msg)
		}
	}
	err := c.st.FinishRun(ctx, run, store.RunDone, msg, now)
	sum.Run = *run
	return err
}

type pageStats struct {
	newN, updated, unchanged, dups, errors int
	changed                                int
}

// savePage сохраняет страницу списка одной транзакцией вместе с прогрессом запуска.
func (c *Crawler) savePage(ctx context.Context, run *store.Run, p *source.DeckPage, processed *int) (pageStats, error) {
	var st pageStats
	now := c.opts.Now()
	log := c.opts.Logger

	// Разбираем заранее, чтобы одним запросом узнать, какие колоды уже есть в базе.
	type item struct {
		raw []byte
		d   *model.Deck
		err error
	}
	items := make([]item, 0, len(p.Decks))
	ids := make([]string, 0, len(p.Decks))
	for _, raw := range p.Decks {
		if c.opts.Limit > 0 && *processed+len(items) >= c.opts.Limit {
			break
		}
		d, err := parse.FanDeck(raw, c.api.BaseURL())
		items = append(items, item{raw: raw, d: d, err: err})
		if d != nil {
			ids = append(ids, d.ID)
		}
	}
	known, err := c.st.KnownDecks(ctx, ids)
	if err != nil {
		return st, err
	}

	tx, err := c.st.Begin(ctx)
	if err != nil {
		return st, err
	}
	defer tx.Rollback()
	for _, it := range items {
		*processed++
		if it.err != nil {
			st.errors++
			log.Warn("колода не разобрана", "err", it.err)
			if err := tx.LogError(ctx, run.ID, deckIDFromRaw(it.raw), "parse", it.err.Error(), it.raw, now); err != nil {
				return st, err
			}
			continue
		}
		d := it.d
		first, err := tx.MarkSeen(ctx, run.ID, d.ID)
		if err != nil {
			return st, err
		}
		if !first {
			st.dups++
			continue
		}
		key := parse.ChangeKey(d)
		raw := store.RawInfo{Source: "list", URL: p.URL, Body: it.raw}
		k, exists := known[d.ID]
		switch {
		case exists && k.ChangeKey == key:
			st.unchanged++
			if err := tx.TouchDeck(ctx, d.ID, key, d.Likes, k.Likes != d.Likes, raw, now); err != nil {
				return st, err
			}
		default:
			if exists {
				st.updated++
			} else {
				st.newN++
			}
			if err := tx.SaveDeck(ctx, d, key, raw, now); err != nil {
				return st, err
			}
			log.Debug("колода сохранена", "id", d.ID, "name", d.Name, "new", !exists)
		}
	}
	st.changed = st.newN + st.updated
	run.Pages++
	if err := tx.LogPage(ctx, run.ID, run.NextOffset, run.PerPage, len(p.Decks), p.Elapsed, now); err != nil {
		return st, err
	}
	run.NextOffset += len(p.Decks)
	run.TotalReported = p.Total
	run.Seen += st.newN + st.updated + st.unchanged
	run.New += st.newN
	run.Updated += st.updated
	run.Unchanged += st.unchanged
	run.Duplicates += st.dups
	run.Errors += st.errors
	if err := tx.SaveRun(ctx, run); err != nil {
		return st, err
	}
	return st, tx.Commit()
}

// runIDs собирает указанные колоды отдельными запросами /api/decks/{id}.
func (c *Crawler) runIDs(ctx context.Context) (*Summary, error) {
	log := c.opts.Logger
	run := &store.Run{Kind: "ids", Mode: ModeIDs, StartedAt: c.opts.Now(), PerPage: 1}
	if err := c.st.CreateRun(ctx, run); err != nil {
		return nil, err
	}
	sum := &Summary{}
	ids := c.opts.IDs
	if c.opts.Limit > 0 && len(ids) > c.opts.Limit {
		ids = ids[:c.opts.Limit]
	}
	for i, id := range ids {
		body, err := c.api.Deck(ctx, id)
		now := c.opts.Now()
		if err != nil {
			if ctx.Err() != nil || errors.Is(err, httpc.ErrBlocked) {
				_ = c.st.FinishRun(context.WithoutCancel(ctx), run, store.RunFailed, err.Error(), now)
				sum.Run = *run
				return sum, err
			}
			run.Errors++
			log.Warn("колода не загружена", "id", id, "err", err)
			continue
		}
		d, perr := parse.FanDeck(body, c.api.BaseURL())
		var known map[string]store.KnownDeck
		if perr == nil {
			// До начала транзакции: у базы одно соединение.
			if known, err = c.st.KnownDecks(ctx, []string{d.ID}); err != nil {
				return sum, err
			}
		}
		tx, err := c.st.Begin(ctx)
		if err != nil {
			return sum, err
		}
		if perr != nil {
			run.Errors++
			err = tx.LogError(ctx, run.ID, id, "parse", perr.Error(), body, now)
		} else {
			if _, ok := known[d.ID]; ok {
				run.Updated++
			} else {
				run.New++
			}
			run.Seen++
			err = tx.SaveDeck(ctx, d, parse.ChangeKey(d), store.RawInfo{Source: "deck", URL: c.api.DeckURL(id), Body: body}, now)
		}
		if err == nil {
			err = tx.SaveRun(ctx, run)
		}
		if err == nil {
			err = tx.Commit()
		}
		tx.Rollback()
		if err != nil {
			return sum, err
		}
		if d != nil {
			log.Info(fmt.Sprintf("[%d/%d] %s «%s» (%s)", i+1, len(ids), d.ID, d.Name, d.Author))
		}
	}
	err := c.st.FinishRun(ctx, run, store.RunDone, "", c.opts.Now())
	sum.Run = *run
	return sum, err
}

func progressLine(run *store.Run, page int, st pageStats, p *source.DeckPage, times []time.Duration) string {
	var b strings.Builder
	fmt.Fprintf(&b, "стр. %d: %d", page, run.NextOffset)
	if p.Total > 0 {
		fmt.Fprintf(&b, "/%d (%.1f%%)", p.Total, 100*float64(run.NextOffset)/float64(p.Total))
	}
	fmt.Fprintf(&b, " · новых %d, обновлено %d, без изменений %d", st.newN, st.updated, st.unchanged)
	if st.dups > 0 {
		fmt.Fprintf(&b, ", повторов %d", st.dups)
	}
	if st.errors > 0 {
		fmt.Fprintf(&b, ", ошибок %d", st.errors)
	}
	fmt.Fprintf(&b, " · %.1f с", p.Elapsed.Seconds())
	if p.Total > run.NextOffset && len(times) > 0 && run.PerPage > 0 {
		var sumT time.Duration
		for _, t := range times {
			sumT += t
		}
		avg := sumT / time.Duration(len(times))
		left := (p.Total - run.NextOffset + run.PerPage - 1) / run.PerPage
		fmt.Fprintf(&b, " · до конца полного прохода ≈ %s", humanDuration(avg*time.Duration(left)))
	}
	return b.String()
}

func humanDuration(d time.Duration) string {
	d = d.Round(time.Minute)
	h, m := int(d.Hours()), int(d.Minutes())%60
	switch {
	case h > 0:
		return fmt.Sprintf("%d ч %d мин", h, m)
	case m > 0:
		return fmt.Sprintf("%d мин", m)
	}
	return "меньше минуты"
}

func isServerError(err error) bool {
	var se *httpc.StatusError
	return errors.As(err, &se) && se.Status >= 500
}

func deckIDFromRaw(raw []byte) string {
	var v struct {
		ID       string `json:"id"`
		FamilyID string `json:"family_id"`
	}
	_ = json.Unmarshal(raw, &v)
	if v.FamilyID != "" {
		return v.FamilyID
	}
	return v.ID
}
