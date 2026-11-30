package config

import (
	"errors"
	"net"
	"net/url"
	"os"
	"strconv"
	"strings"

	"github.com/joho/godotenv"
)

type Config struct {
	AppEnv             string
	Port               string
	DatabaseURL        string
	CORSAllowedOrigins []string
}

func Load() (Config, error) {
	if err := godotenv.Load(); err != nil && !errors.Is(err, os.ErrNotExist) {
		return Config{}, errors.New("could not load .env")
	}

	port := env("PORT", "8080")
	if number, err := strconv.Atoi(port); err != nil || number < 1 || number > 65535 {
		return Config{}, errors.New("PORT must be between 1 and 65535")
	}

	origins := strings.Split(env("CORS_ALLOWED_ORIGINS", "http://localhost:3000,http://127.0.0.1:3000"), ",")
	for i, origin := range origins {
		origin = strings.TrimSpace(origin)
		parsed, err := url.Parse(origin)
		if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") ||
			parsed.Hostname() == "" || parsed.User != nil || parsed.Path != "" ||
			parsed.ForceQuery || parsed.RawQuery != "" || strings.ContainsAny(origin, "*#") {
			return Config{}, errors.New("CORS_ALLOWED_ORIGINS must contain comma-separated HTTP(S) origins")
		}
		origins[i] = origin
	}

	return Config{
		AppEnv:             env("APP_ENV", "development"),
		Port:               port,
		DatabaseURL:        databaseURL(),
		CORSAllowedOrigins: origins,
	}, nil
}

func databaseURL() string {
	if dsn := os.Getenv("DATABASE_URL"); dsn != "" {
		return dsn
	}

	name := env("DB_NAME", "leadbass")
	dsn := url.URL{
		Scheme:   "postgres",
		Host:     net.JoinHostPort(env("DB_HOST", "localhost"), env("DB_PORT", "5432")),
		User:     url.UserPassword(env("DB_USER", "leadbass"), os.Getenv("DB_PASSWORD")),
		Path:     "/" + name,
		RawPath:  "/" + url.PathEscape(name),
		RawQuery: url.Values{"sslmode": {env("DB_SSLMODE", "require")}}.Encode(),
	}
	return dsn.String()
}

func env(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}
