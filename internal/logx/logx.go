// Package logx настраивает журналирование одновременно в консоль и в файл.
package logx

import (
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
)

// Setup создаёт логгер, пишущий в console и в файл dir/umatch.log (дописывая в конец).
// Возвращает функцию закрытия файла. Если dir пустой, пишет только в консоль.
func Setup(dir, level string, console io.Writer) (*slog.Logger, func() error, error) {
	lvl, err := ParseLevel(level)
	if err != nil {
		return nil, nil, err
	}
	closeFn := func() error { return nil }
	w := console
	if dir != "" {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return nil, nil, fmt.Errorf("создание каталога логов: %w", err)
		}
		f, err := os.OpenFile(filepath.Join(dir, "umatch.log"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
		if err != nil {
			return nil, nil, fmt.Errorf("открытие файла лога: %w", err)
		}
		w = io.MultiWriter(console, f)
		closeFn = f.Close
	}
	h := slog.NewTextHandler(w, &slog.HandlerOptions{Level: lvl})
	return slog.New(h), closeFn, nil
}

// ParseLevel переводит строку в уровень slog.
func ParseLevel(s string) (slog.Level, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "", "info":
		return slog.LevelInfo, nil
	case "debug":
		return slog.LevelDebug, nil
	case "warn", "warning":
		return slog.LevelWarn, nil
	case "error":
		return slog.LevelError, nil
	}
	return 0, fmt.Errorf("неизвестный уровень логирования %q (debug|info|warn|error)", s)
}

// Discard — логгер, который ничего не пишет (для тестов).
func Discard() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}
