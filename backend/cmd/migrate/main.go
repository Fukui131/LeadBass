package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"github.com/Fukui131/LeadBass/backend/internal/config"
	"github.com/Fukui131/LeadBass/backend/internal/database"
	"github.com/pressly/goose/v3"
	gooseDB "github.com/pressly/goose/v3/database"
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
	db, err := database.Open(cfg.DatabaseURL, cfg.AppEnv == "production")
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
		return showStatus(ctx, pool, provider)
	}
	return nil
}

func showStatus(ctx context.Context, pool *sql.DB, provider *goose.Provider) error {
	store, err := gooseDB.NewStore(goose.DialectPostgres, goose.DefaultTablename)
	if err != nil {
		return err
	}
	tx, err := pool.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return errors.New("could not start a read-only transaction for goose status")
	}
	defer tx.Rollback()

	// Goose initializes the history table during Status when it is absent.
	var exists bool
	if err := tx.QueryRowContext(ctx, "SELECT to_regclass($1) IS NOT NULL", goose.DefaultTablename).Scan(&exists); err != nil {
		return errors.New("could not check the goose version table")
	}
	var output strings.Builder
	for _, source := range provider.ListSources() {
		state := goose.StatePending
		if exists {
			version, err := store.GetMigration(ctx, tx, source.Version)
			if err != nil && !errors.Is(err, gooseDB.ErrVersionNotFound) {
				return errors.New("could not read goose migration status")
			}
			if version != nil {
				state = goose.StateApplied
			}
		}
		fmt.Fprintf(&output, "%s\t%s\n", state, source.Path)
	}
	if err := tx.Commit(); err != nil {
		return errors.New("could not finish reading goose migration status")
	}
	fmt.Print(output.String())
	return nil
}
