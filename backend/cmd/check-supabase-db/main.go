package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/Fukui131/LeadBass/backend/internal/config"
	"github.com/Fukui131/LeadBass/backend/internal/database"
	"gorm.io/gorm"
)

func main() {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := run(ctx); err != nil {
		slog.Error("Supabase PostgreSQL check failed", "error", err)
		os.Exit(1)
	}
}

func run(ctx context.Context) error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	host, err := sessionPoolerHost(cfg.DatabaseURL, cfg.SupabaseJWTIssuer)
	if err != nil {
		return err
	}

	db, err := database.Open(cfg.DatabaseURL, true)
	if err != nil {
		return err
	}
	pool, err := db.DB()
	if err != nil {
		return errors.New("could not access PostgreSQL pool")
	}
	defer pool.Close()
	if err := pool.PingContext(ctx); err != nil {
		return fmt.Errorf("PostgreSQL ping failed: %w", database.Diagnose(err))
	}
	var one int
	err = db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		return tx.Raw("SELECT 1").Scan(&one).Error
	}, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return fmt.Errorf("PostgreSQL read-only query failed: %w", database.Diagnose(err))
	}
	if one != 1 {
		return errors.New("PostgreSQL SELECT 1 returned an unexpected result")
	}
	fmt.Printf("Supabase Session Pooler %s:5432: TLS verify-full, PingContext and read-only SELECT 1 passed.\n", host)
	return nil
}

func sessionPoolerHost(dsn string, issuer string) (string, error) {
	project, err := url.Parse(issuer)
	if err != nil {
		return "", errors.New("SUPABASE_URL must identify the Supabase project")
	}
	ref, ok := strings.CutSuffix(project.Hostname(), ".supabase.co")
	if !ok || ref == "" || strings.Contains(ref, ".") {
		return "", errors.New("SUPABASE_URL must identify the Supabase project")
	}

	endpoint, err := url.Parse(dsn)
	if err != nil {
		return "", errors.New("could not parse DATABASE_URL")
	}
	if !strings.HasSuffix(endpoint.Hostname(), ".pooler.supabase.com") || endpoint.Port() != "5432" {
		return "", errors.New("DATABASE_URL must use the Session Pooler host and port 5432 shown in Connect")
	}
	if endpoint.User == nil || !strings.HasSuffix(endpoint.User.Username(), "."+ref) || endpoint.Query().Has("user") {
		return "", errors.New("DATABASE_URL username must match Connect for the configured Supabase project")
	}
	password, set := endpoint.User.Password()
	if !set || password == "" || endpoint.Query().Has("password") {
		return "", errors.New("DATABASE_URL needs the existing database password in the URI credentials")
	}
	return endpoint.Hostname(), nil
}
