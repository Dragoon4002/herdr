package main

import (
	"log/slog"
	"os"

	"github.com/snehendu098/herdr/internal/orchestrator"
	"github.com/snehendu098/herdr/internal/service"
)

func main() {
	err := service.Run("orchestrator", orchestrator.Register)
	if err != nil {
		slog.Error("exit", "err", err)
		os.Exit(1)
	}
}
