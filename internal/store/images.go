package store

import (
	"bytes"
	"context"
	"fmt"
	"github.com/jackc/pgx/v5"

	"umatch/internal/datauri"
)

// stripEmbeddedImages — миграция v4: ссылки вида data:…;base64 заменяются заглушкой,
// из сырых ответов вырезается содержимое встроенных картинок.
func stripEmbeddedImages(ctx context.Context, tx pgx.Tx) error {
	for _, table := range []string{"heroes", "cards"} {
		if err := omitColumn(ctx, tx, table, "image_url"); err != nil {
			return err
		}
	}
	for _, table := range []string{"raw_decks", "crawl_errors"} {
		if err := stripGzipBodies(ctx, tx, table); err != nil {
			return err
		}
	}
	return nil
}

type rowText struct {
	id  string
	val string
}

func omitColumn(ctx context.Context, tx pgx.Tx, table, col string) error {
	rows, err := tx.Query(ctx, fmt.Sprintf("SELECT ctid::text, %s FROM %s WHERE %s LIKE 'data:%%'", col, table, col))
	if err != nil {
		return err
	}
	var upd []rowText
	for rows.Next() {
		var r rowText
		if err := rows.Scan(&r.id, &r.val); err != nil {
			rows.Close()
			return err
		}
		if v := datauri.Omit(r.val); v != r.val {
			upd = append(upd, rowText{r.id, v})
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	for _, r := range upd {
		if _, err := tx.Exec(ctx, fmt.Sprintf("UPDATE %s SET %s = $1 WHERE ctid = $2::tid", table, col), r.val, r.id); err != nil {
			return err
		}
	}
	return nil
}

// stripGzipBodies обрабатывает сжатые тела ответов порциями, чтобы не держать всё в памяти.
func stripGzipBodies(ctx context.Context, tx pgx.Tx, table string) error {
	const batch = 200
	type rowBlob struct {
		id   int64
		body []byte
	}
	var last int64
	for {
		rows, err := tx.Query(ctx, fmt.Sprintf("SELECT id, body FROM %s WHERE id > $1 AND body IS NOT NULL ORDER BY id LIMIT %d", table, batch), last)
		if err != nil {
			return err
		}
		var n int
		var upd []rowBlob
		for rows.Next() {
			var r rowBlob
			if err := rows.Scan(&r.id, &r.body); err != nil {
				rows.Close()
				return err
			}
			n++
			last = r.id
			raw, err := Gunzip(r.body)
			if err != nil || !bytes.Contains(raw, []byte(";base64,")) {
				continue // не gzip или нечего вырезать — оставляем как есть
			}
			if out, removed := datauri.StripJSON(raw); removed > 0 {
				gz, err := Gzip(out)
				if err != nil {
					rows.Close()
					return err
				}
				upd = append(upd, rowBlob{r.id, gz})
			}
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
		for _, r := range upd {
			if _, err := tx.Exec(ctx, fmt.Sprintf("UPDATE %s SET body = $1 WHERE id = $2", table), r.body, r.id); err != nil {
				return err
			}
		}
		if n < batch {
			return nil
		}
	}
}
