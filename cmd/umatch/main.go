// Unmatched Deck Analyzer — сбор и анализ баланса фанатских колод Unmatched.
package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"

	"umatch/internal/cli"
)

func main() {
	// Ctrl+C корректно прерывает работу: сборщик сохранит прогресс и продолжит при следующем запуске.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	code := cli.Execute(ctx)
	stop()
	os.Exit(code)
}
