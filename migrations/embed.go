// Package migrations содержит SQL-миграции PostgreSQL приложения.
package migrations

import "embed"

// FS содержит файлы Goose в порядке номеров версий.
//
//go:embed *.sql
var FS embed.FS
