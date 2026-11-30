package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/Fukui131/LeadBass/backend/internal/config"
	"github.com/Fukui131/LeadBass/backend/internal/database"
	"github.com/pressly/goose/v3"
	"github.com/pressly/goose/v3/lock"
)

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "usage: go run ./cmd/migrate {up|down|status}")
		os.Exit(2)
	}
	command := os.Args[1]
	switch command {
	case "up", "down", "status":
	default:
		fmt.Fprintln(os.Stderr, "usage: go run ./cmd/migrate {up|down|status}")
		os.Exit(2)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, command); err != nil {
		slog.Error("Migration command failed", "error", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, command string) error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	db, err := database.Open(cfg.DatabaseURL)
	if err != nil {
		return err
	}
	pool, err := db.DB()
	if err != nil {
		return err
	}
	defer pool.Close()
	if err := database.Ping(ctx, pool); err != nil {
		return errors.New("PostgreSQL is unavailable; check database settings")
	}

	locker, err := lock.NewPostgresSessionLocker()
	if err != nil {
		return err
	}
	provider, err := goose.NewProvider(goose.DialectPostgres, pool, os.DirFS("migrations"), goose.WithSessionLocker(locker))
	if errors.Is(err, goose.ErrNoMigrations) {
		fmt.Println("No migration files.")
		return nil
	}
	if err != nil {
		return err
	}

	switch command {
	case "up":
		applied, err := provider.Up(ctx)
		if err != nil {
			return err
		}
		fmt.Printf("Applied %d migration(s).\n", len(applied))
	case "down":
		rolledBack, err := provider.Down(ctx)
		if errors.Is(err, goose.ErrNoNextVersion) {
			fmt.Println("No migrations to roll back.")
			return nil
		}
		if err != nil {
			return err
		}
		fmt.Printf("Rolled back %s.\n", rolledBack.Source.Path)
	case "status":
		migrations, err := provider.Status(ctx)
		if err != nil {
			return err
		}
		for _, migration := range migrations {
			fmt.Printf("%s\t%s\n", migration.State, migration.Source.Path)
		}
	}
	return nil
}
