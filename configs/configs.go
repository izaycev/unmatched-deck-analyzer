// Package configs встраивает в программу конфигурацию анализа по умолчанию.
// Файлы *.toml в этом каталоге можно править: umatch analyze читает их с диска
// (--config-dir, по умолчанию configs/), а встроенные копии используются, если файлов нет.
package configs

import "embed"

// FS — встроенные keywords.toml и scoring.toml.
//
//go:embed *.toml
var FS embed.FS
