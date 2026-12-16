package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/Fukui131/LeadBass/backend/internal/auth"
	"github.com/Fukui131/LeadBass/backend/internal/config"
	"github.com/Fukui131/LeadBass/backend/internal/database"
	"github.com/Fukui131/LeadBass/backend/internal/router"
	"github.com/Fukui131/LeadBass/backend/internal/service"
	"github.com/gin-gonic/gin"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx); err != nil {
		slog.Error("API stopped with an error", "error", err)
		os.Exit(1)
	}
}

func run(ctx context.Context) error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	production := cfg.AppEnv == "production"
	if production {
		gin.SetMode(gin.ReleaseMode)
	}

	db, err := database.Open(cfg.DatabaseURL, production)
	if err != nil {
		return err
	}
	pool, err := db.DB()
	if err != nil {
		return err
	}
	defer pool.Close()

	ping := func(ctx context.Context) error {
		return database.Ping(ctx, pool)
	}
	if err := ping(ctx); err != nil {
		slog.Warn("PostgreSQL is unavailable at startup")
	}

	verifier, err := auth.New(ctx, cfg.SupabaseJWTIssuer, nil)
	if err != nil {
		return err
	}

	users := service.NewUserService(db)
	progress := service.NewLessonProgressService(users)
	practice := service.NewPracticeSessionService(users)
	server := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           router.New(cfg.CORSAllowedOrigins, ping, verifier, progress, practice, service.NewStatisticsService(users)),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	serverError := make(chan error, 1)
	go func() {
		slog.Info("Starting LeadBass API", "address", server.Addr, "environment", cfg.AppEnv)
		serverError <- server.ListenAndServe()
	}()

	select {
	case err := <-serverError:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	case <-ctx.Done():
		shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := server.Shutdown(shutdown); err != nil {
			_ = server.Close()
			return err
		}
		slog.Info("LeadBass API stopped")
		return nil
	}
}
