// Package store — локальная база SQLite: колоды, бойцы, карты, сырые ответы и состояние сбора.
package store

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	_ "github.com/ncruces/go-sqlite3/driver" // драйвер SQLite на чистом Go (без CGO)
	_ "github.com/ncruces/go-sqlite3/embed"  // встроенная сборка SQLite

	"umatch/internal/datauri"
	"umatch/internal/model"
)

// Store — открытая база.
type Store struct {
	db *sql.DB
}

// Open открывает (или создаёт) базу и применяет миграции.
func Open(ctx context.Context, path string) (*Store, error) {
	if dir := filepath.Dir(path); dir != "" {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return nil, fmt.Errorf("каталог базы: %w", err)
		}
	}
	db, err := openRaw(path)
	if err != nil {
		return nil, err
	}
	// Несколько соединений: чтение не ждёт открытой транзакции записи (WAL),
	// а одновременные записи дожидаются друг друга благодаря busy_timeout.
	db.SetMaxOpenConns(4)
	s := &Store{db: db}
	if err := s.migrate(ctx); err != nil {
		_ = db.Close()
		return nil, err
	}
	return s, nil
}

// openRaw открывает файл SQLite с нужными настройками, без миграций.
func openRaw(path string) (*sql.DB, error) {
	esc := strings.NewReplacer("%", "%25", " ", "%20", "?", "%3F", "#", "%23").Replace(filepath.ToSlash(path))
	dsn := "file:" + esc + "?_pragma=journal_mode(WAL)&_pragma=foreign_keys(1)&_pragma=busy_timeout(10000)&_pragma=synchronous(NORMAL)"
	return sql.Open("sqlite3", dsn)
}

// Close закрывает базу.
func (s *Store) Close() error { return s.db.Close() }

// DB — доступ к базе для аналитических запросов.
func (s *Store) DB() *sql.DB { return s.db }

func (s *Store) migrate(ctx context.Context) error {
	var v int
	if err := s.db.QueryRowContext(ctx, "PRAGMA user_version").Scan(&v); err != nil {
		return fmt.Errorf("версия схемы: %w", err)
	}
	if v > len(migrations) {
		return fmt.Errorf("база создана более новой версией программы (схема %d, известно %d)", v, len(migrations))
	}
	for i := v; i < len(migrations); i++ {
		m := migrations[i]
		tx, err := s.db.BeginTx(ctx, nil)
		if err != nil {
			return err
		}
		if m.sql != "" {
			if _, err := tx.ExecContext(ctx, m.sql); err != nil {
				_ = tx.Rollback()
				return fmt.Errorf("миграция %d: %w", i+1, err)
			}
		}
		if m.fn != nil {
			if err := m.fn(ctx, tx); err != nil {
				_ = tx.Rollback()
				return fmt.Errorf("миграция %d: %w", i+1, err)
			}
		}
		if _, err := tx.ExecContext(ctx, fmt.Sprintf("PRAGMA user_version = %d", i+1)); err != nil {
			_ = tx.Rollback()
			return err
		}
		if err := tx.Commit(); err != nil {
			return err
		}
	}
	if v < len(migrations) {
		return s.compactIfSparse(ctx)
	}
	return nil
}

// compactIfSparse сжимает файл базы (VACUUM), если после миграции в нём много пустого места.
func (s *Store) compactIfSparse(ctx context.Context) error {
	var pages, free, size int64
	for q, dst := range map[string]*int64{"PRAGMA page_count": &pages, "PRAGMA freelist_count": &free, "PRAGMA page_size": &size} {
		if err := s.db.QueryRowContext(ctx, q).Scan(dst); err != nil {
			return err
		}
	}
	if free*size < 16<<20 || free*4 < pages {
		return nil
	}
	if _, err := s.db.ExecContext(ctx, "VACUUM"); err != nil {
		return fmt.Errorf("сжатие базы: %w", err)
	}
	return nil
}

// Meta читает значение из таблицы meta ("" — нет значения).
func (s *Store) Meta(ctx context.Context, key string) (string, error) {
	var v string
	err := s.db.QueryRowContext(ctx, "SELECT value FROM meta WHERE key = ?", key).Scan(&v)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return v, err
}

// SetMeta записывает значение в таблицу meta.
func (s *Store) SetMeta(ctx context.Context, key, value string) error {
	_, err := s.db.ExecContext(ctx, "INSERT INTO meta(key, value) VALUES(?, ?) ON CONFLICT(key) DO UPDATE SET value = excluded.value", key, value)
	return err
}

// KnownDeck — что база знает о колоде (для инкрементального обновления).
type KnownDeck struct {
	ChangeKey string
	Likes     int
}

// KnownDecks возвращает сведения о колодах с указанными id.
func (s *Store) KnownDecks(ctx context.Context, ids []string) (map[string]KnownDeck, error) {
	out := make(map[string]KnownDeck, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	// Только плейсхолдеры, значения передаются параметрами.
	q := "SELECT id, change_key, likes FROM decks WHERE id IN (?" + strings.Repeat(",?", len(ids)-1) + ")" //nolint:gosec // G202: конкатенируются только «?»
	args := make([]any, len(ids))
	for i, id := range ids {
		args[i] = id
	}
	rows, err := s.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var id string
		var k KnownDeck
		if err := rows.Scan(&id, &k.ChangeKey, &k.Likes); err != nil {
			return nil, err
		}
		out[id] = k
	}
	return out, rows.Err()
}

// Tx — транзакция записи.
type Tx struct {
	tx *sql.Tx
}

// Begin начинает транзакцию.
func (s *Store) Begin(ctx context.Context) (*Tx, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	return &Tx{tx: tx}, nil
}

// Commit фиксирует транзакцию.
func (t *Tx) Commit() error { return t.tx.Commit() }

// Rollback откатывает транзакцию (безопасно вызывать после Commit).
func (t *Tx) Rollback() { _ = t.tx.Rollback() }

// RawInfo — откуда получен сырой ответ.
type RawInfo struct {
	Source string // list | deck | umdb | file
	URL    string
	Body   []byte // как пришло с сайта; встроенные картинки вырезаются при сохранении (см. datauri)
}

// SaveDeck сохраняет колоду целиком: строку decks, бойцов, карты, теги, версии и сырой ответ.
// Нормализованные строки колоды перезаписываются.
func (t *Tx) SaveDeck(ctx context.Context, d *model.Deck, changeKey string, raw RawInfo, now time.Time) error {
	warnings, err := json.Marshal(nonNil(d.Warnings))
	if err != nil {
		return err
	}
	ts := now.UTC().Format(time.RFC3339)
	_, err = t.tx.ExecContext(ctx, `
INSERT INTO decks (id, source, is_official, url, version_id, version_name, name, author, language,
	created_at, updated_at, published_at, first_published_at, likes, bgg_link, cardback_url, set_name, note,
	total_cards, change_key, first_seen_at, fetched_at, missing_since, warnings)
VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,NULL,?)
ON CONFLICT(id) DO UPDATE SET
	source=excluded.source, is_official=excluded.is_official, url=excluded.url,
	version_id=excluded.version_id, version_name=excluded.version_name, name=excluded.name,
	author=excluded.author, language=excluded.language, created_at=excluded.created_at,
	updated_at=excluded.updated_at, published_at=excluded.published_at,
	first_published_at=excluded.first_published_at, likes=excluded.likes, bgg_link=excluded.bgg_link,
	cardback_url=excluded.cardback_url, set_name=excluded.set_name, note=excluded.note,
	total_cards=excluded.total_cards, change_key=excluded.change_key, fetched_at=excluded.fetched_at,
	missing_since=NULL, warnings=excluded.warnings`,
		d.ID, d.Source, boolInt(d.IsOfficial), d.URL, nullStr(d.VersionID), nullStr(d.VersionName), d.Name,
		nullStr(d.Author), nullStr(d.Language), timeStr(d.CreatedAt), timeStr(d.UpdatedAt), timeStr(d.PublishedAt),
		timeStr(d.FirstPublishedAt), d.Likes, nullStr(d.BGGLink), nullStr(d.CardbackURL), nullStr(d.SetName),
		nullStr(d.Note), d.TotalCards(), changeKey, ts, ts, string(warnings))
	if err != nil {
		return fmt.Errorf("колода %s: %w", d.ID, err)
	}
	for _, tbl := range []string{"deck_tags", "heroes", "sidekicks", "cards", "rule_cards"} {
		if _, err := t.tx.ExecContext(ctx, "DELETE FROM "+tbl+" WHERE deck_id = ?", d.ID); err != nil { //nolint:gosec // имя таблицы из константы
			return err
		}
	}
	for _, tag := range d.Tags {
		if _, err := t.tx.ExecContext(ctx, "INSERT OR IGNORE INTO deck_tags(deck_id, slug, name) VALUES(?,?,?)", d.ID, tag.Slug, tag.Name); err != nil {
			return err
		}
	}
	for _, h := range d.Heroes {
		qty := h.Quantity
		if qty <= 0 {
			qty = 1
		}
		if _, err := t.tx.ExecContext(ctx, `INSERT OR REPLACE INTO heroes(deck_id, slot, name, quantity, hp, move, is_ranged, special_ability, quote, image_url)
			VALUES(?,?,?,?,?,?,?,?,?,?)`, d.ID, h.Slot, h.Name, qty, intPtr(h.HP), intPtr(h.Move), boolInt(h.Ranged),
			nullStr(h.Special), nullStr(h.Quote), nullStr(h.ImageURL)); err != nil {
			return err
		}
	}
	for _, sk := range d.Sidekicks {
		if _, err := t.tx.ExecContext(ctx, `INSERT OR REPLACE INTO sidekicks(deck_id, slot, name, hp, hp_assumed, quantity, is_ranged, quote)
			VALUES(?,?,?,?,?,?,?,?)`, d.ID, sk.Slot, sk.Name, intPtr(sk.HP), boolInt(sk.HPAssumed), sk.Quantity,
			boolInt(sk.Ranged), nullStr(sk.Quote)); err != nil {
			return err
		}
	}
	stmt, err := t.tx.PrepareContext(ctx, `INSERT INTO cards(deck_id, idx, title, type, raw_type, value, value_raw, boost,
		quantity, character_name, available_to, fighter, basic_text, immediate_text, during_text, after_text, image_url, is_extra)
		VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`)
	if err != nil {
		return err
	}
	defer func() { _ = stmt.Close() }()
	for _, c := range d.Cards {
		if _, err := stmt.ExecContext(ctx, d.ID, c.Index, c.Title, string(c.Type), nullStr(c.RawType), intPtr(c.Value),
			nullStr(c.ValueRaw), intPtr(c.Boost), c.Quantity, nullStr(c.CharacterRaw), string(c.AvailableTo),
			nullStr(c.Fighter), nullStr(c.BasicText), nullStr(c.ImmediateText), nullStr(c.DuringText),
			nullStr(c.AfterText), nullStr(c.ImageURL), boolInt(c.Extra)); err != nil {
			return fmt.Errorf("карта %q колоды %s: %w", c.Title, d.ID, err)
		}
	}
	for i, r := range d.RuleCards {
		if _, err := t.tx.ExecContext(ctx, "INSERT INTO rule_cards(deck_id, idx, title, content) VALUES(?,?,?,?)", d.ID, i, r.Title, r.Content); err != nil {
			return err
		}
	}
	if d.VersionID != "" {
		if err := t.saveVersion(ctx, d.ID, model.Version{ID: d.VersionID, Label: d.VersionName, UpdatedAt: d.UpdatedAt, Published: true}); err != nil {
			return err
		}
	}
	for _, v := range d.Versions {
		if err := t.saveVersion(ctx, d.ID, v); err != nil {
			return err
		}
	}
	if len(raw.Body) > 0 {
		return t.saveRaw(ctx, d.ID, changeKey, raw, ts)
	}
	return nil
}

func (t *Tx) saveVersion(ctx context.Context, deckID string, v model.Version) error {
	if v.ID == "" {
		return nil
	}
	_, err := t.tx.ExecContext(ctx, `INSERT INTO deck_versions(version_id, deck_id, version_name, created_at, updated_at, published)
		VALUES(?,?,?,?,?,?) ON CONFLICT(version_id) DO UPDATE SET deck_id=excluded.deck_id,
		version_name=COALESCE(excluded.version_name, version_name), created_at=COALESCE(excluded.created_at, created_at),
		updated_at=COALESCE(excluded.updated_at, updated_at), published=excluded.published`,
		v.ID, deckID, nullStr(v.Label), timeStr(v.CreatedAt), timeStr(v.UpdatedAt), boolInt(v.Published))
	return err
}

func (t *Tx) saveRaw(ctx context.Context, deckID, changeKey string, raw RawInfo, ts string) error {
	sum := sha256.Sum256(raw.Body) // хеш исходного ответа
	body, _ := datauri.StripJSON(raw.Body)
	gz, err := Gzip(body)
	if err != nil {
		return err
	}
	_, err = t.tx.ExecContext(ctx, `INSERT INTO raw_decks(deck_id, source, change_key, url, fetched_at, sha256, encoding, body)
		VALUES(?,?,?,?,?,?,'gzip',?) ON CONFLICT(deck_id, change_key) DO UPDATE SET source=excluded.source,
		url=excluded.url, fetched_at=excluded.fetched_at, sha256=excluded.sha256, body=excluded.body`,
		deckID, raw.Source, changeKey, raw.URL, ts, hex.EncodeToString(sum[:]), gz)
	return err
}

// TouchDeck обновляет колоду, которая не изменилась: лайки, время проверки, признак присутствия.
// Если изменились лайки, перезаписывается и сырой ответ текущей версии.
func (t *Tx) TouchDeck(ctx context.Context, id, changeKey string, likes int, likesChanged bool, raw RawInfo, now time.Time) error {
	ts := now.UTC().Format(time.RFC3339)
	if _, err := t.tx.ExecContext(ctx, "UPDATE decks SET likes = ?, fetched_at = ?, missing_since = NULL WHERE id = ?", likes, ts, id); err != nil {
		return err
	}
	if likesChanged && len(raw.Body) > 0 {
		return t.saveRaw(ctx, id, changeKey, raw, ts)
	}
	return nil
}

// MarkSeen отмечает колоду как встреченную в запуске. Возвращает false, если она уже встречалась.
func (t *Tx) MarkSeen(ctx context.Context, runID int64, deckID string) (bool, error) {
	res, err := t.tx.ExecContext(ctx, "INSERT OR IGNORE INTO crawl_seen(run_id, deck_id) VALUES(?,?)", runID, deckID)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n == 1, err
}

// LogError записывает ошибку разбора или загрузки.
func (t *Tx) LogError(ctx context.Context, runID int64, deckID, stage, msg string, body []byte, now time.Time) error {
	var gz []byte
	if len(body) > 0 {
		body, _ = datauri.StripJSON(body)
		var err error
		if gz, err = Gzip(body); err != nil {
			return err
		}
	}
	_, err := t.tx.ExecContext(ctx, "INSERT INTO crawl_errors(run_id, deck_id, stage, message, at, body) VALUES(?,?,?,?,?,?)",
		runID, nullStr(deckID), stage, msg, now.UTC().Format(time.RFC3339), gz)
	return err
}

// LogPage записывает загруженную страницу списка.
func (t *Tx) LogPage(ctx context.Context, runID int64, start, perPage, items int, elapsed time.Duration, now time.Time) error {
	_, err := t.tx.ExecContext(ctx, `INSERT OR REPLACE INTO crawl_pages(run_id, start_at, per_page, items, elapsed_ms, fetched_at)
		VALUES(?,?,?,?,?,?)`, runID, start, perPage, items, elapsed.Milliseconds(), now.UTC().Format(time.RFC3339))
	return err
}

// Gzip сжимает данные.
func Gzip(b []byte) ([]byte, error) {
	var buf bytes.Buffer
	w := gzip.NewWriter(&buf)
	if _, err := w.Write(b); err != nil {
		return nil, err
	}
	if err := w.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// Gunzip распаковывает данные.
func Gunzip(b []byte) ([]byte, error) {
	r, err := gzip.NewReader(bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	defer func() { _ = r.Close() }()
	return io.ReadAll(r)
}

// RawDeck возвращает последний сырой ответ по колоде.
func (s *Store) RawDeck(ctx context.Context, deckID string) ([]byte, error) {
	var body []byte
	err := s.db.QueryRowContext(ctx, "SELECT body FROM raw_decks WHERE deck_id = ? ORDER BY fetched_at DESC, id DESC LIMIT 1", deckID).Scan(&body)
	if err != nil {
		return nil, err
	}
	return Gunzip(body)
}

func nullStr(s string) any {
	if s == "" {
		return nil
	}
	return s
}

func intPtr(p *int) any {
	if p == nil {
		return nil
	}
	return *p
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

func timeStr(t *time.Time) any {
	if t == nil {
		return nil
	}
	return t.UTC().Format(time.RFC3339)
}

func nonNil(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

// Matchup — партии официального героя против другого (для SaveMatchups).
type Matchup struct {
	HeroSlug, OpponentSlug string
	Games, Wins            int
}

// SaveMatchups заменяет статистику партий официальных героев.
func (t *Tx) SaveMatchups(ctx context.Context, ms []Matchup, now time.Time) error {
	if _, err := t.tx.ExecContext(ctx, "DELETE FROM official_matchups"); err != nil {
		return err
	}
	ts := now.UTC().Format(time.RFC3339)
	for _, m := range ms {
		if _, err := t.tx.ExecContext(ctx, `INSERT OR REPLACE INTO official_matchups(hero_slug, opponent_slug, games, wins, fetched_at)
			VALUES(?,?,?,?,?)`, m.HeroSlug, m.OpponentSlug, m.Games, m.Wins, ts); err != nil {
			return err
		}
	}
	return nil
}
