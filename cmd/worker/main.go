package main

import (
	"log/slog"
	"os"

	"github.com/fredele20/nimbus/internal/app"
)

func main() {
	if err := app.RunWorker(); err != nil {
		slog.Error("background worker terminated", "error", err)
		os.Exit(1)
	}
}
