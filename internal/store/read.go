package store

import (
	"context"
	"encoding/json"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"umatch/internal/model"
)

// LoadDecks читает из базы все колоды с бойцами и картами (без сырых ответов).
func (s *Store) LoadDecks(ctx context.Context) ([]*model.Deck, error) {
	rows, err := s.db.Query(ctx, `SELECT id, source, is_official, url, COALESCE(version_id, ''), name,
		COALESCE(author, ''), COALESCE(language, ''), likes, COALESCE(set_name, ''),
		created_at, updated_at, published_at, first_published_at, missing_since, warnings FROM decks ORDER BY id`)
	if err != nil {
		return nil, err
	}
	var decks []*model.Deck
	byID := map[string]*model.Deck{}
	for rows.Next() {
		d := &model.Deck{}
		var off int
		var created, updated, published, first, missing pgtype.Text
		var warnings string
		if err := rows.Scan(&d.ID, &d.Source, &off, &d.URL, &d.VersionID, &d.Name, &d.Author, &d.Language, &d.Likes,
			&d.SetName, &created, &updated, &published, &first, &missing, &warnings); err != nil {
			rows.Close()
			return nil, err
		}
		d.IsOfficial = off == 1
		d.CreatedAt, d.UpdatedAt, d.PublishedAt = parseTS(created), parseTS(updated), parseTS(published)
		d.FirstPublishedAt, d.MissingSince = parseTS(first), parseTS(missing)
		_ = json.Unmarshal([]byte(warnings), &d.Warnings)
		decks = append(decks, d)
		byID[d.ID] = d
	}
	if err := closeRows(rows); err != nil {
		return nil, err
	}

	rows, err = s.db.Query(ctx, `SELECT deck_id, slot, name, quantity, hp, move, is_ranged, COALESCE(special_ability, '')
		FROM heroes ORDER BY deck_id, slot`)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var id string
		var h model.Hero
		var hp, mv pgtype.Int8
		var ranged int
		if err := rows.Scan(&id, &h.Slot, &h.Name, &h.Quantity, &hp, &mv, &ranged, &h.Special); err != nil {
			rows.Close()
			return nil, err
		}
		h.HP, h.Move, h.Ranged = nullInt(hp), nullInt(mv), ranged == 1
		if d := byID[id]; d != nil {
			d.Heroes = append(d.Heroes, h)
		}
	}
	if err := closeRows(rows); err != nil {
		return nil, err
	}

	rows, err = s.db.Query(ctx, `SELECT deck_id, slot, name, hp, hp_assumed, quantity, is_ranged FROM sidekicks ORDER BY deck_id, slot`)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var id string
		var sk model.Sidekick
		var hp pgtype.Int8
		var assumed, ranged int
		if err := rows.Scan(&id, &sk.Slot, &sk.Name, &hp, &assumed, &sk.Quantity, &ranged); err != nil {
			rows.Close()
			return nil, err
		}
		sk.HP, sk.HPAssumed, sk.Ranged = nullInt(hp), assumed == 1, ranged == 1
		if d := byID[id]; d != nil {
			d.Sidekicks = append(d.Sidekicks, sk)
		}
	}
	if err := closeRows(rows); err != nil {
		return nil, err
	}

	rows, err = s.db.Query(ctx, `SELECT deck_id, idx, title, type, COALESCE(raw_type, ''), value, COALESCE(value_raw, ''), boost,
		quantity, COALESCE(character_name, ''), available_to, COALESCE(fighter, ''), COALESCE(basic_text, ''),
		COALESCE(immediate_text, ''), COALESCE(during_text, ''), COALESCE(after_text, ''), is_extra
		FROM cards ORDER BY deck_id, idx`)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var id, typ, avail string
		var c model.Card
		var value, boost pgtype.Int8
		var extra int
		if err := rows.Scan(&id, &c.Index, &c.Title, &typ, &c.RawType, &value, &c.ValueRaw, &boost, &c.Quantity,
			&c.CharacterRaw, &avail, &c.Fighter, &c.BasicText, &c.ImmediateText, &c.DuringText, &c.AfterText, &extra); err != nil {
			rows.Close()
			return nil, err
		}
		c.Type, c.AvailableTo, c.Extra = model.CardType(typ), model.Availability(avail), extra == 1
		c.Value, c.Boost = nullInt(value), nullInt(boost)
		if d := byID[id]; d != nil {
			d.Cards = append(d.Cards, c)
		}
	}
	if err := closeRows(rows); err != nil {
		return nil, err
	}
	return decks, nil
}

// WinRecord — партии и победы официального героя.
type WinRecord struct {
	Games, Wins int
}

// OfficialWinRates возвращает статистику партий официальных героев по id колоды (umdb:<slug>).
func (s *Store) OfficialWinRates(ctx context.Context, prefix string) (map[string]WinRecord, error) {
	rows, err := s.db.Query(ctx, "SELECT hero_slug, games, wins FROM official_results")
	if err != nil {
		return nil, err
	}
	out := map[string]WinRecord{}
	for rows.Next() {
		var slug string
		var w WinRecord
		if err := rows.Scan(&slug, &w.Games, &w.Wins); err != nil {
			rows.Close()
			return nil, err
		}
		out[prefix+slug] = w
	}
	return out, closeRows(rows)
}

func closeRows(rows pgx.Rows) error {
	rows.Close()
	return rows.Err()
}

func parseTS(s pgtype.Text) *time.Time {
	if !s.Valid || s.String == "" {
		return nil
	}
	t, err := time.Parse(time.RFC3339, s.String)
	if err != nil {
		return nil
	}
	return &t
}

func nullInt(n pgtype.Int8) *int {
	if !n.Valid {
		return nil
	}
	v := int(n.Int64)
	return &v
}
