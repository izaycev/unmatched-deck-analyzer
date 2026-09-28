package store

import (
	"bytes"
	"context"
	"database/sql"
	"fmt"

	"umatch/internal/datauri"
)

// stripEmbeddedImages — миграция v4: ссылки вида data:…;base64 заменяются заглушкой,
// из сырых ответов вырезается содержимое встроенных картинок.
func stripEmbeddedImages(ctx context.Context, tx *sql.Tx) error {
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
	id  int64
	val string
}

func omitColumn(ctx context.Context, tx *sql.Tx, table, col string) error {
	rows, err := tx.QueryContext(ctx, fmt.Sprintf("SELECT rowid, %s FROM %s WHERE %s LIKE 'data:%%'", col, table, col))
	if err != nil {
		return err
	}
	var upd []rowText
	for rows.Next() {
		var r rowText
		if err := rows.Scan(&r.id, &r.val); err != nil {
			_ = rows.Close()
			return err
		}
		if v := datauri.Omit(r.val); v != r.val {
			upd = append(upd, rowText{r.id, v})
		}
	}
	if err := rows.Close(); err != nil {
		return err
	}
	for _, r := range upd {
		if _, err := tx.ExecContext(ctx, fmt.Sprintf("UPDATE %s SET %s = ? WHERE rowid = ?", table, col), r.val, r.id); err != nil {
			return err
		}
	}
	return nil
}

// stripGzipBodies обрабатывает сжатые тела ответов порциями, чтобы не держать всё в памяти.
func stripGzipBodies(ctx context.Context, tx *sql.Tx, table string) error {
	const batch = 200
	type rowBlob struct {
		id   int64
		body []byte
	}
	var last int64
	for {
		rows, err := tx.QueryContext(ctx, fmt.Sprintf("SELECT id, body FROM %s WHERE id > ? AND body IS NOT NULL ORDER BY id LIMIT %d", table, batch), last)
		if err != nil {
			return err
		}
		var n int
		var upd []rowBlob
		for rows.Next() {
			var r rowBlob
			if err := rows.Scan(&r.id, &r.body); err != nil {
				_ = rows.Close()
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
					_ = rows.Close()
					return err
				}
				upd = append(upd, rowBlob{r.id, gz})
			}
		}
		if err := rows.Close(); err != nil {
			return err
		}
		for _, r := range upd {
			if _, err := tx.ExecContext(ctx, fmt.Sprintf("UPDATE %s SET body = ? WHERE id = ?", table), r.body, r.id); err != nil {
				return err
			}
		}
		if n < batch {
			return nil
		}
	}
}
