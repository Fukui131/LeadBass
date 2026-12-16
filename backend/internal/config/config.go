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
	SupabaseJWTIssuer  string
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

	appEnv := env("APP_ENV", "development")
	if appEnv != "production" && (os.Getenv("DB_USER") != "leadbass_api" || os.Getenv("DB_PASSWORD") == "" || os.Getenv("DATABASE_URL") != "") {
		return Config{}, errors.New("local API requires leadbass_api credentials and no DATABASE_URL")
	}
	dsn, err := databaseURL(appEnv)
	if err != nil {
		return Config{}, err
	}
	issuer, err := supabaseIssuer(strings.TrimSpace(os.Getenv("SUPABASE_URL")))
	if err != nil {
		return Config{}, err
	}

	return Config{
		AppEnv:             appEnv,
		Port:               port,
		DatabaseURL:        dsn,
		SupabaseJWTIssuer:  issuer,
		CORSAllowedOrigins: origins,
	}, nil
}

func supabaseIssuer(raw string) (string, error) {
	if raw == "" {
		return "", nil
	}
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Scheme != "https" || parsed.Hostname() == "" ||
		parsed.User != nil || (parsed.Path != "" && parsed.Path != "/") ||
		parsed.ForceQuery || parsed.RawQuery != "" || strings.Contains(raw, "#") {
		return "", errors.New("SUPABASE_URL must be the HTTPS project origin")
	}
	return strings.TrimSuffix(parsed.String(), "/") + "/auth/v1", nil
}

func databaseURL(appEnv string) (string, error) {
	if dsn := os.Getenv("DATABASE_URL"); dsn != "" {
		return verifiedDatabaseURL(dsn)
	}
	if appEnv == "production" {
		return "", errors.New("production requires DATABASE_URL")
	}

	name := env("DB_NAME", "leadbass")
	local := url.URL{
		Scheme:   "postgres",
		Host:     net.JoinHostPort(env("DB_HOST", "localhost"), env("DB_PORT", "5432")),
		User:     url.UserPassword(os.Getenv("DB_USER"), os.Getenv("DB_PASSWORD")),
		Path:     "/" + name,
		RawPath:  "/" + url.PathEscape(name),
		RawQuery: url.Values{"sslmode": {env("DB_SSLMODE", "require")}}.Encode(),
	}
	return local.String(), nil
}

func verifiedDatabaseURL(raw string) (string, error) {
	if hasPasswordPlaceholder(raw) {
		return "", errors.New("DATABASE_URL still contains a password placeholder. Use the project's existing database password")
	}
	dsn, err := url.Parse(raw)
	if err != nil {
		return "", errors.New("could not parse DATABASE_URL. Percent-encode reserved characters in the database password")
	}
	if (dsn.Scheme != "postgres" && dsn.Scheme != "postgresql") ||
		dsn.Hostname() == "" || strings.Contains(dsn.Host, ",") || strings.Contains(raw, "#") {
		return "", errors.New("DATABASE_URL must be a PostgreSQL URL with one host")
	}
	params, err := url.ParseQuery(dsn.RawQuery)
	if err != nil || params.Has("host") || params.Has("port") || params.Has("service") {
		return "", errors.New("DATABASE_URL must use the host and port in the URL authority")
	}
	sslModes := params["sslmode"]
	if len(sslModes) != 1 || sslModes[0] != "verify-full" {
		return "", errors.New("DATABASE_URL requires sslmode=verify-full")
	}
	certs := params["sslrootcert"]
	if len(certs) != 1 || strings.TrimSpace(certs[0]) == "" || certs[0] == "system" {
		return "", errors.New("DATABASE_URL requires sslrootcert pointing to a CA certificate file")
	}
	if !params.Has("connect_timeout") {
		params.Set("connect_timeout", "5")
	} else {
		timeout, err := strconv.Atoi(params.Get("connect_timeout"))
		if len(params["connect_timeout"]) != 1 || err != nil || timeout < 1 {
			return "", errors.New("DATABASE_URL connect_timeout must be a positive number of seconds")
		}
	}
	dsn.RawQuery = params.Encode()
	return dsn.String(), nil
}

func hasPasswordPlaceholder(raw string) bool {
	_, rest, _ := strings.Cut(raw, "://")
	authority, _, _ := strings.Cut(rest, "/")
	userEnd := strings.LastIndexByte(authority, '@')
	if userEnd < 0 {
		return false
	}
	_, rawPassword, found := strings.Cut(authority[:userEnd], ":")
	if !found {
		return false
	}
	password, err := url.PathUnescape(rawPassword)
	if err != nil {
		return false
	}
	switch strings.ToLower(password) {
	case "[your-password]", "[your-db-password]", "[your-database-password]",
		"[password]", "<password>", "<encoded-password>":
		return true
	}
	return false
}

func env(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}
