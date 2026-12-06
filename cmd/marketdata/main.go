package main

import (
	"log/slog"
	"os"
	"time"

	"github.com/snehendu098/herdr/internal/marketdata"
	"github.com/snehendu098/herdr/internal/service"
)

func main() {
	// pgx decodes timestamptz into time.Local; the API contract is UTC.
	time.Local = time.UTC
	if err := service.Run("marketdata", marketdata.Register); err != nil {
		slog.Error("exit", "err", err)
		os.Exit(1)
	}
}
