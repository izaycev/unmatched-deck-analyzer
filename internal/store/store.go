// Package store — база PostgreSQL: колоды, бойцы, карты, сырые ответы и состояние сбора.
package store

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

	"umatch/internal/datauri"
	"umatch/internal/model"
)

// Store — открытый пул PostgreSQL.
type Store struct {
	db *pgxpool.Pool
}

// Open открывает PostgreSQL и применяет миграции.
func Open(ctx context.Context, databaseURL string) (*Store, error) {
	if databaseURL == "" || (!strings.Contains(databaseURL, "=") && !strings.Contains(databaseURL, "://")) {
		databaseURL = strings.TrimSpace(os.Getenv("UMATCH_DATABASE_URL"))
		if databaseURL == "" {
			databaseURL = "postgres://umatch:umatch@127.0.0.1:5432/umatch?sslmode=disable"
		}
	}
	config, err := pgxpool.ParseConfig(databaseURL)
	if err != nil {
		return nil, fmt.Errorf("настройка PostgreSQL: %w", err)
	}
	if v := strings.TrimSpace(os.Getenv("UMATCH_DB_MAX_CONNS")); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 {
			return nil, fmt.Errorf("UMATCH_DB_MAX_CONNS должен быть положительным числом")
		}
		config.MaxConns = int32(n)
	}
	if v := strings.TrimSpace(os.Getenv("UMATCH_DB_MIN_CONNS")); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 0 {
			return nil, fmt.Errorf("UMATCH_DB_MIN_CONNS должен быть неотрицательным числом")
		}
		config.MinConns = int32(n)
	}
	db, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		return nil, fmt.Errorf("подключение к PostgreSQL: %w", err)
	}
	if err := db.Ping(ctx); err != nil {
		db.Close()
		return nil, fmt.Errorf("проверка PostgreSQL: %w", err)
	}
	s := &Store{db: db}
	if err := s.migrate(ctx, databaseURL); err != nil {
		db.Close()
		return nil, err
	}
	return s, nil
}

// Close закрывает пул базы.
func (s *Store) Close() error { s.db.Close(); return nil }

// DB — доступ к пулу для аналитических запросов.
func (s *Store) DB() *pgxpool.Pool { return s.db }

func (s *Store) migrate(ctx context.Context, databaseURL string) error {
	stdDB := stdlib.OpenDB(*mustPgxConfig(databaseURL))
	defer stdDB.Close()
	if err := goose.SetDialect("postgres"); err != nil {
		return err
	}
	_, file, _, _ := runtime.Caller(0)
	migrationDir := filepath.Join(filepath.Dir(file), "..", "..", "migrations")
	if err := goose.UpContext(ctx, stdDB, migrationDir); err != nil {
		return fmt.Errorf("миграции PostgreSQL: %w", err)
	}
	return nil
}

func mustPgxConfig(databaseURL string) *pgx.ConnConfig {
	config, err := pgx.ParseConfig(databaseURL)
	if err != nil {
		panic(err)
	}
	return config
}

// Meta читает значение из таблицы meta ("" — нет значения).
func (s *Store) Meta(ctx context.Context, key string) (string, error) {
	var v string
	err := s.db.QueryRow(ctx, "SELECT value FROM meta WHERE key = $1", key).Scan(&v)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	return v, err
}

// SetMeta записывает значение в таблицу meta.
func (s *Store) SetMeta(ctx context.Context, key, value string) error {
	_, err := s.db.Exec(ctx, `INSERT INTO meta(key, value) VALUES($1, $2)
		ON CONFLICT(key) DO UPDATE SET value = excluded.value`, key, value)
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
	q := "SELECT id, change_key, likes FROM decks WHERE id = ANY($1)"
	rows, err := s.db.Query(ctx, q, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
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
	tx pgx.Tx
}

// Begin начинает транзакцию.
func (s *Store) Begin(ctx context.Context) (*Tx, error) {
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return nil, err
	}
	return &Tx{tx: tx}, nil
}

// Commit фиксирует транзакцию.
func (t *Tx) Commit() error { return t.tx.Commit(context.Background()) }

// Rollback откатывает транзакцию (безопасно вызывать после Commit).
func (t *Tx) Rollback() { _ = t.tx.Rollback(context.Background()) }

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
	_, err = t.tx.Exec(ctx, `
INSERT INTO decks (id, source, is_official, url, version_id, version_name, name, author, language,
	created_at, updated_at, published_at, first_published_at, likes, bgg_link, cardback_url, set_name, note,
	total_cards, change_key, first_seen_at, fetched_at, missing_since, warnings)
VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19,$20,$21,$22,NULL,$23)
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
		if _, err := t.tx.Exec(ctx, "DELETE FROM "+tbl+" WHERE deck_id = $1", d.ID); err != nil { //nolint:gosec // имя таблицы из константы
			return err
		}
	}
	for _, tag := range d.Tags {
		if _, err := t.tx.Exec(ctx, `INSERT INTO deck_tags(deck_id, slug, name) VALUES($1,$2,$3)
			ON CONFLICT (deck_id, slug) DO NOTHING`, d.ID, tag.Slug, tag.Name); err != nil {
			return err
		}
	}
	for _, h := range d.Heroes {
		qty := h.Quantity
		if qty <= 0 {
			qty = 1
		}
		if _, err := t.tx.Exec(ctx, `INSERT INTO heroes(deck_id, slot, name, quantity, hp, move, is_ranged, special_ability, quote, image_url)
			VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)
			ON CONFLICT (deck_id, slot) DO UPDATE SET name=excluded.name, quantity=excluded.quantity,
			hp=excluded.hp, move=excluded.move, is_ranged=excluded.is_ranged,
			special_ability=excluded.special_ability, quote=excluded.quote, image_url=excluded.image_url`, d.ID, h.Slot, h.Name, qty, intPtr(h.HP), intPtr(h.Move), boolInt(h.Ranged),
			nullStr(h.Special), nullStr(h.Quote), nullStr(h.ImageURL)); err != nil {
			return err
		}
	}
	for _, sk := range d.Sidekicks {
		if _, err := t.tx.Exec(ctx, `INSERT INTO sidekicks(deck_id, slot, name, hp, hp_assumed, quantity, is_ranged, quote)
			VALUES($1,$2,$3,$4,$5,$6,$7,$8)
			ON CONFLICT (deck_id, slot) DO UPDATE SET name=excluded.name, hp=excluded.hp,
			hp_assumed=excluded.hp_assumed, quantity=excluded.quantity, is_ranged=excluded.is_ranged, quote=excluded.quote`, d.ID, sk.Slot, sk.Name, intPtr(sk.HP), boolInt(sk.HPAssumed), sk.Quantity,
			boolInt(sk.Ranged), nullStr(sk.Quote)); err != nil {
			return err
		}
	}
	for _, c := range d.Cards {
		if _, err := t.tx.Exec(ctx, `INSERT INTO cards(deck_id, idx, title, type, raw_type, value, value_raw, boost,
			quantity, character_name, available_to, fighter, basic_text, immediate_text, during_text, after_text, image_url, is_extra)
			VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18)`, d.ID, c.Index, c.Title, string(c.Type), nullStr(c.RawType), intPtr(c.Value),
			nullStr(c.ValueRaw), intPtr(c.Boost), c.Quantity, nullStr(c.CharacterRaw), string(c.AvailableTo),
			nullStr(c.Fighter), nullStr(c.BasicText), nullStr(c.ImmediateText), nullStr(c.DuringText),
			nullStr(c.AfterText), nullStr(c.ImageURL), boolInt(c.Extra)); err != nil {
			return fmt.Errorf("карта %q колоды %s: %w", c.Title, d.ID, err)
		}
	}
	for i, r := range d.RuleCards {
		if _, err := t.tx.Exec(ctx, "INSERT INTO rule_cards(deck_id, idx, title, content) VALUES($1,$2,$3,$4)", d.ID, i, r.Title, r.Content); err != nil {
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
	_, err := t.tx.Exec(ctx, `INSERT INTO deck_versions(version_id, deck_id, version_name, created_at, updated_at, published)
		VALUES($1,$2,$3,$4,$5,$6) ON CONFLICT(version_id) DO UPDATE SET deck_id=excluded.deck_id,
		version_name=COALESCE(excluded.version_name, deck_versions.version_name), created_at=COALESCE(excluded.created_at, deck_versions.created_at),
		updated_at=COALESCE(excluded.updated_at, deck_versions.updated_at), published=excluded.published`,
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
	_, err = t.tx.Exec(ctx, `INSERT INTO raw_decks(deck_id, source, change_key, url, fetched_at, sha256, encoding, body)
		VALUES($1,$2,$3,$4,$5,$6,'gzip',$7) ON CONFLICT(deck_id, change_key) DO UPDATE SET source=excluded.source,
		url=excluded.url, fetched_at=excluded.fetched_at, sha256=excluded.sha256, body=excluded.body`,
		deckID, raw.Source, changeKey, raw.URL, ts, hex.EncodeToString(sum[:]), gz)
	return err
}

// TouchDeck обновляет колоду, которая не изменилась: лайки, время проверки, признак присутствия.
// Если изменились лайки, перезаписывается и сырой ответ текущей версии.
func (t *Tx) TouchDeck(ctx context.Context, id, changeKey string, likes int, likesChanged bool, raw RawInfo, now time.Time) error {
	ts := now.UTC().Format(time.RFC3339)
	if _, err := t.tx.Exec(ctx, "UPDATE decks SET likes = $1, fetched_at = $2, missing_since = NULL WHERE id = $3", likes, ts, id); err != nil {
		return err
	}
	if likesChanged && len(raw.Body) > 0 {
		return t.saveRaw(ctx, id, changeKey, raw, ts)
	}
	return nil
}

// MarkSeen отмечает колоду как встреченную в запуске. Возвращает false, если она уже встречалась.
func (t *Tx) MarkSeen(ctx context.Context, runID int64, deckID string) (bool, error) {
	res, err := t.tx.Exec(ctx, `INSERT INTO crawl_seen(run_id, deck_id) VALUES($1,$2)
		ON CONFLICT (run_id, deck_id) DO NOTHING`, runID, deckID)
	if err != nil {
		return false, err
	}
	return res.RowsAffected() == 1, nil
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
	_, err := t.tx.Exec(ctx, "INSERT INTO crawl_errors(run_id, deck_id, stage, message, at, body) VALUES($1,$2,$3,$4,$5,$6)",
		runID, nullStr(deckID), stage, msg, now.UTC().Format(time.RFC3339), gz)
	return err
}

// LogPage записывает загруженную страницу списка.
func (t *Tx) LogPage(ctx context.Context, runID int64, start, perPage, items int, elapsed time.Duration, now time.Time) error {
	_, err := t.tx.Exec(ctx, `INSERT INTO crawl_pages(run_id, start_at, per_page, items, elapsed_ms, fetched_at)
		VALUES($1,$2,$3,$4,$5,$6)
		ON CONFLICT (run_id, start_at, per_page) DO UPDATE SET items=excluded.items,
		elapsed_ms=excluded.elapsed_ms, fetched_at=excluded.fetched_at`, runID, start, perPage, items, elapsed.Milliseconds(), now.UTC().Format(time.RFC3339))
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
	err := s.db.QueryRow(ctx, "SELECT body FROM raw_decks WHERE deck_id = $1 ORDER BY fetched_at DESC, id DESC LIMIT 1", deckID).Scan(&body)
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
	if _, err := t.tx.Exec(ctx, "DELETE FROM official_matchups"); err != nil {
		return err
	}
	ts := now.UTC().Format(time.RFC3339)
	for _, m := range ms {
		if _, err := t.tx.Exec(ctx, `INSERT INTO official_matchups(hero_slug, opponent_slug, games, wins, fetched_at)
			VALUES($1,$2,$3,$4,$5)
			ON CONFLICT (hero_slug, opponent_slug) DO UPDATE SET games=excluded.games,
			wins=excluded.wins, fetched_at=excluded.fetched_at`, m.HeroSlug, m.OpponentSlug, m.Games, m.Wins, ts); err != nil {
			return err
		}
	}
	return nil
}
