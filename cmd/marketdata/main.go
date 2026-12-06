package main

import (
	"log/slog"
	"os"

	"github.com/snehendu098/herdr/internal/marketdata"
	"github.com/snehendu098/herdr/internal/service"
)

func main() {
	if err := service.Run("marketdata", marketdata.Register); err != nil {
		slog.Error("exit", "err", err)
		os.Exit(1)
	}
}
