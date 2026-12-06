package main

import (
	"context"
	"log/slog"
	"net/http"
	"os"

	"github.com/snehendu098/herdr/internal/hcs"
	"github.com/snehendu098/herdr/internal/marketdata"
	"github.com/snehendu098/herdr/internal/pricebot"
	"github.com/snehendu098/herdr/internal/service"
)

func main() {
	if err := service.Run("marketdata", register); err != nil {
		slog.Error("exit", "err", err)
		os.Exit(1)
	}
}

func register(ctx context.Context, mux *http.ServeMux, deps service.Deps) error {
	if err := marketdata.Register(ctx, mux, deps); err != nil {
		return err
	}
	publisher, err := hcs.New(ctx, hcs.ConfigFromEnv(deps.Env))
	if err != nil {
		return err
	}
	return pricebot.Register(publisher)(ctx, mux, deps)
}
