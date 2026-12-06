package main

import (
	"context"
	"log/slog"
	"net/http"
	"os"

	"github.com/snehendu098/herdr/internal/service"
)

func main() {
	err := service.Run("orchestrator", func(context.Context, *http.ServeMux, service.Deps) error { return nil })
	if err != nil {
		slog.Error("exit", "err", err)
		os.Exit(1)
	}
}
