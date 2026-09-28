package store

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"umatch/internal/datauri"
	"umatch/internal/model"
)

func openTest(t *testing.T) (*Store, string) {
	t.Helper()
	p := filepath.Join(t.TempDir(), "sub dir", "t.db") // пробел в пути тоже должен работать
	s, err := Open(context.Background(), p)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s, p
}

func sampleDeck(version string, cards int) *model.Deck {
	hp, mv, v, b := 15, 2, 3, 1
	d := &model.Deck{ID: "abcd", Source: model.SourceFan, URL: "u", VersionID: version, Name: "Test", Author: "me",
		Tags:      []model.Tag{{Slug: "t", Name: "T"}},
		Heroes:    []model.Hero{{Name: "H", HP: &hp, Move: &mv}},
		Sidekicks: []model.Sidekick{{Name: "S", HP: &hp, Quantity: 1}},
		Warnings:  []string{"w"},
	}
	for i := range cards {
		d.Cards = append(d.Cards, model.Card{Index: i, Title: "c", Type: model.Attack, Value: &v, Boost: &b, Quantity: 3, AvailableTo: model.ForAny})
	}
	return d
}

func TestReopenKeepsSchema(t *testing.T) {
	s, p := openTest(t)
	_ = s.Close()
	s2, err := Open(context.Background(), p)
	if err != nil {
		t.Fatalf("повторное открытие: %v", err)
	}
	_ = s2.Close()
}

func TestSaveDeckReplacesRows(t *testing.T) {
	s, _ := openTest(t)
	ctx := context.Background()
	now := time.Now()
	save := func(d *model.Deck, key string) {
		tx, err := s.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback()
		if err := tx.SaveDeck(ctx, d, key, RawInfo{Source: "list", URL: "u", Body: []byte(`{"id":"abcd","v":"` + key + `"}`)}, now); err != nil {
			t.Fatal(err)
		}
		if err := tx.Commit(); err != nil {
			t.Fatal(err)
		}
	}
	save(sampleDeck("v1", 10), "v1|x")
	save(sampleDeck("v2", 4), "v2|y")
	var cards, raws, total int
	_ = s.DB().QueryRow("SELECT COUNT(*) FROM cards WHERE deck_id='abcd'").Scan(&cards)
	_ = s.DB().QueryRow("SELECT COUNT(*) FROM raw_decks WHERE deck_id='abcd'").Scan(&raws)
	_ = s.DB().QueryRow("SELECT total_cards FROM decks WHERE id='abcd'").Scan(&total)
	if cards != 4 || raws != 2 || total != 12 {
		t.Errorf("карт %d (ожидали 4), сырых %d (ожидали 2), total %d (ожидали 12)", cards, raws, total)
	}
	raw, err := s.RawDeck(ctx, "abcd")
	if err != nil || string(raw) != `{"id":"abcd","v":"v2|y"}` {
		t.Errorf("последний сырой ответ: %s %v", raw, err)
	}
	known, err := s.KnownDecks(ctx, []string{"abcd", "none"})
	if err != nil || len(known) != 1 || known["abcd"].ChangeKey != "v2|y" {
		t.Errorf("KnownDecks: %+v %v", known, err)
	}
}

func TestGzipRoundTrip(t *testing.T) {
	in := []byte(`{"ключ":"значение"}`)
	gz, err := Gzip(in)
	if err != nil {
		t.Fatal(err)
	}
	out, err := Gunzip(gz)
	if err != nil || string(out) != string(in) {
		t.Errorf("gzip: %s %v", out, err)
	}
}

func TestMigrateFromV1(t *testing.T) {
	p := filepath.Join(t.TempDir(), "v1.db")
	// База первой версии схемы с одной колодой.
	s, err := openRaw(p)
	if err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{migrations[0].sql, "PRAGMA user_version = 1",
		`INSERT INTO decks(id, source, url, name, change_key, first_seen_at, fetched_at) VALUES('d1','fan','u','D','k','t','t')`,
		`INSERT INTO heroes(deck_id, slot, name, hp) VALUES('d1', 0, 'H', 12)`} {
		if _, err := s.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	_ = s.Close()

	st, err := Open(context.Background(), p)
	if err != nil {
		t.Fatalf("миграция v1 → v2: %v", err)
	}
	defer func() { _ = st.Close() }()
	var qty int
	if err := st.DB().QueryRow("SELECT quantity FROM heroes WHERE deck_id = 'd1'").Scan(&qty); err != nil || qty != 1 {
		t.Errorf("quantity после миграции: %d %v", qty, err)
	}
	var n int
	if err := st.DB().QueryRow("SELECT COUNT(*) FROM official_results").Scan(&n); err != nil {
		t.Errorf("нет представления official_results: %v", err)
	}
}

func TestEmbeddedImagesStripped(t *testing.T) {
	img := "data:image/png;base64," + strings.Repeat("iVBORw0KGgo=", 200) // 2400 символов base64
	body := []byte(`{"id":"abcd","cards":[{"imageUrl":"` + img + `"}]}`)
	ctx := context.Background()

	// База схемы v3 со встроенной картинкой в карте и в сыром ответе.
	p := filepath.Join(t.TempDir(), "v3.db")
	db, err := openRaw(p)
	if err != nil {
		t.Fatal(err)
	}
	gz, _ := Gzip(body)
	qs := []string{migrations[0].sql, migrations[1].sql, migrations[2].sql, "PRAGMA user_version = 3",
		`INSERT INTO decks(id, source, url, name, change_key, first_seen_at, fetched_at) VALUES('d1','fan','u','D','k','t','t')`}
	for _, q := range qs {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := db.Exec(`INSERT INTO cards(deck_id, idx, title, type, quantity, available_to, image_url) VALUES('d1', 0, 'C', 'attack', 1, 'any', ?)`, img); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO raw_decks(deck_id, source, change_key, url, fetched_at, sha256, encoding, body) VALUES('d1','list','k','u','t','x','gzip',?)`, gz); err != nil {
		t.Fatal(err)
	}
	_ = db.Close()

	s, err := Open(ctx, p)
	if err != nil {
		t.Fatalf("миграция v3 → v4: %v", err)
	}
	defer func() { _ = s.Close() }()
	var url string
	_ = s.DB().QueryRow("SELECT image_url FROM cards WHERE deck_id = 'd1'").Scan(&url)
	if url != "data:image/png;umatch-omitted=2400," {
		t.Errorf("ссылка на картинку после миграции: %.60q", url)
	}
	raw, err := s.RawDeck(ctx, "d1")
	if err != nil || string(raw) != `{"id":"abcd","cards":[{"imageUrl":"data:image/png;umatch-omitted=2400,"}]}` {
		t.Errorf("сырой ответ после миграции: %.120s %v", raw, err)
	}

	// Новые колоды сохраняются уже без картинок, хеш — от исходного ответа.
	d := sampleDeck("v1", 1)
	d.Cards[0].ImageURL = datauri.Omit(img)
	tx, err := s.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	if err := tx.SaveDeck(ctx, d, "v1|x", RawInfo{Source: "list", URL: "u", Body: body}, time.Now()); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	raw, _ = s.RawDeck(ctx, "abcd")
	var sum string
	_ = s.DB().QueryRow("SELECT sha256 FROM raw_decks WHERE deck_id = 'abcd'").Scan(&sum)
	want := sha256.Sum256(body)
	if strings.Contains(string(raw), "iVBOR") || sum != hex.EncodeToString(want[:]) {
		t.Errorf("новая колода: %.120s, sha256 %s", raw, sum)
	}
}
