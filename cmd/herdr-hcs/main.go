package main

import (
	"context"
	"errors"
	"fmt"
	"os"

	"github.com/snehendu098/herdr/internal/config"
	"github.com/snehendu098/herdr/internal/db"
	"github.com/snehendu098/herdr/internal/hcs"
	"github.com/snehendu098/herdr/internal/identity"
)

const USAGE = "usage: herdr-hcs prices-topic | identity <fundName>"

func main() {
	if err := run(context.Background(), os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string) error {
	if len(args) == 0 || (args[0] == "identity" && len(args) != 2) {
		return errors.New(USAGE)
	}
	svc, closeAll, err := connect(ctx)
	if err != nil {
		return err
	}
	defer closeAll()
	switch args[0] {
	case "prices-topic":
		topic, err := svc.EnsurePricesTopic(ctx)
		fmt.Println(topic)
		return err
	case "identity":
		uaid, topic, err := svc.Ensure(ctx, args[1])
		fmt.Printf("uaid=%s\ndecisionsTopic=%s\n", uaid, topic)
		return err
	}
	return errors.New(USAGE)
}

func connect(ctx context.Context) (*identity.Service, func(), error) {
	env := config.FromOS()
	dbURL := env.Required("DATABASE_URL")
	if err := env.Err(); err != nil {
		return nil, nil, err
	}
	pool, err := db.Connect(ctx, dbURL)
	if err != nil {
		return nil, nil, err
	}
	client, err := hcs.New(ctx, hcs.ConfigFromEnv(env))
	if err == nil {
		err = db.Migrate(ctx, pool)
	}
	if err != nil {
		pool.Close()
		return nil, nil, err
	}
	closeAll := func() { _ = client.Close(); pool.Close() }
	return &identity.Service{DB: pool, HCS: client, Model: env.String("HERDR_AGENT_MODEL", "")}, closeAll, nil
}
