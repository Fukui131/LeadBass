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

const history = "leadbass.goose_db_version"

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
	target, dsn, err := config.LocalDatabase("leadbass_migrator")
	if err != nil {
		return err
	}
	if command == "down" && target.Database != "leadbass_test" && os.Getenv("ALLOW_LOCAL_DOWN") != "yes" {
		return errors.New("local down requires ALLOW_LOCAL_DOWN=yes")
	}
	db, err := database.Open(dsn, false)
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

	var safe bool
	err = pool.QueryRowContext(ctx, `SELECT current_database()=$1 AND current_setting('cluster_name')=$2
        AND current_setting('server_version_num')::integer / 10000=$3
        AND current_user='leadbass_migrator' AND session_user=current_user
        AND current_schema()='leadbass' AND NOT EXISTS (
            SELECT FROM pg_class WHERE relname='goose_db_version' AND
              (relnamespace <> 'leadbass'::regnamespace OR relowner <> current_user::regrole))
        AND EXISTS (SELECT FROM pg_namespace WHERE nspname='leadbass' AND nspowner=current_user::regrole)
        AND EXISTS (SELECT FROM pg_roles WHERE rolname=current_user AND NOT
            (rolsuper OR rolcreaterole OR rolcreatedb OR rolbypassrls OR rolreplication))
        AND NOT EXISTS (SELECT FROM pg_auth_members WHERE member=current_user::regrole)`,
		target.Database, target.Cluster, target.Major).Scan(&safe)
	if err != nil || !safe {
		return errors.New("unsafe migration target, ownership or history")
	}
	locker, err := lock.NewPostgresSessionLocker()
	if err != nil {
		return err
	}
	provider, err := goose.NewProvider(goose.DialectPostgres, pool, os.DirFS("migrations"), goose.WithTableName(history), goose.WithSessionLocker(locker))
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
			return database.Diagnose(err)
		}
		fmt.Printf("Applied %d migration(s).\n", len(applied))
	case "down":
		rolledBack, err := provider.Down(ctx)
		if errors.Is(err, goose.ErrNoNextVersion) {
			fmt.Println("No migrations to roll back.")
			return nil
		}
		if err != nil {
			return database.Diagnose(err)
		}
		fmt.Printf("Rolled back %s.\n", rolledBack.Source.Path)
	case "status":
		return showStatus(ctx, pool, provider)
	}
	return nil
}

func showStatus(ctx context.Context, pool *sql.DB, provider *goose.Provider) error {
	store, err := gooseDB.NewStore(goose.DialectPostgres, history)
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
	if err := tx.QueryRowContext(ctx, "SELECT to_regclass($1) IS NOT NULL", history).Scan(&exists); err != nil {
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
