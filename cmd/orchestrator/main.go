package main

import (
	"context"
	"log/slog"
	"net/http"
	"os"

	"github.com/snehendu098/herdr/internal/hcs/relay"
	"github.com/snehendu098/herdr/internal/orchestrator"
	"github.com/snehendu098/herdr/internal/service"
)

func main() {
	err := service.Run("orchestrator", func(ctx context.Context, mux *http.ServeMux, deps service.Deps) error {
		if err := orchestrator.Register(ctx, mux, deps); err != nil {
			return err
		}
		relay.Start(ctx, deps)
		return nil
	})
	if err != nil {
		slog.Error("exit", "err", err)
		os.Exit(1)
	}
}
