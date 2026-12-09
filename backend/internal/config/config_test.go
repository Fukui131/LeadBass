package config

import (
	"net/url"
	"strings"
	"testing"
)

func TestDatabaseURL(t *testing.T) {
	t.Setenv("DATABASE_URL", "")
	t.Setenv("DB_HOST", "db")
	t.Setenv("DB_PORT", "5432")
	t.Setenv("DB_USER", "dev")
	t.Setenv("DB_PASSWORD", "test:pass@word")
	t.Setenv("DB_NAME", "example/db")
	t.Setenv("DB_SSLMODE", "disable")

	local, err := databaseURL("development")
	if err != nil {
		t.Fatal(err)
	}
	dsn, err := url.Parse(local)
	if err != nil {
		t.Fatal(err)
	}
	password, _ := dsn.User.Password()
	if dsn.Host != "db:5432" || dsn.User.Username() != "dev" || password != "test:pass@word" ||
		dsn.EscapedPath() != "/example%2Fdb" || dsn.Query().Get("sslmode") != "disable" {
		t.Fatal("local database settings were not preserved")
	}

	for _, tt := range []struct {
		dsn     string
		timeout string
	}{
		{"", ""},
		{"postgres://db.example/db", ""},
		{"postgres://user:fixture@db.example/db?sslmode=require", ""},
		{"postgres://db.example/db?sslmode=verify-full&sslmode=disable", ""},
		{"postgres://db.example/db?sslmode=verify-full", ""},
		{"postgres://db.example/db?sslmode=verify-full&sslrootcert=system", ""},
		{"postgres://db.example/db?sslmode=verify-full&sslrootcert=ca.crt&host=localhost", ""},
		{"postgres://db.example,localhost/db?sslmode=verify-full&sslrootcert=ca.crt", ""},
		{"postgres://db.example/db?sslmode=verify-full&sslrootcert=ca.crt&connect_timeout=0", ""},
		{"postgresql://db.example/db?sslmode=verify-full&sslrootcert=certs%2Fsupabase-ca.crt", "5"},
		{"postgresql://db.example/db?sslmode=verify-full&sslrootcert=certs/supabase-ca.crt&connect_timeout=8", "8"},
	} {
		t.Setenv("DATABASE_URL", tt.dsn)
		got, err := databaseURL("production")
		if tt.timeout == "" {
			if err == nil || strings.Contains(err.Error(), "fixture") {
				t.Fatal("insecure production URL must yield a sanitized error")
			}
			continue
		}
		parsed, parseErr := url.Parse(got)
		if err != nil || parseErr != nil || parsed.Hostname() != "db.example" ||
			parsed.Query().Get("connect_timeout") != tt.timeout ||
			parsed.Query().Get("sslrootcert") != "certs/supabase-ca.crt" {
			t.Fatalf("production URL must keep the endpoint and CA with a connection timeout: %v", err)
		}
	}

	t.Setenv("DATABASE_URL", "postgres://db.example/db?sslmode=disable")
	if _, err := databaseURL("development"); err == nil {
		t.Error("an explicit database URL also requires certificate verification in development")
	}
}

func TestSupabaseIssuer(t *testing.T) {
	for _, tt := range []struct {
		url    string
		issuer string
	}{
		{"", ""},
		{"https://project.supabase.co", "https://project.supabase.co/auth/v1"},
		{"https://project.supabase.co/", "https://project.supabase.co/auth/v1"},
	} {
		got, err := supabaseIssuer(tt.url)
		if err != nil || got != tt.issuer {
			t.Fatalf("supabaseIssuer(%q) = %q, %v", tt.url, got, err)
		}
	}
	for _, raw := range []string{"http://project.supabase.co", "https://project.supabase.co/path",
		"https://project.supabase.co?token=fixture", "https://user:fixture@project.supabase.co", "https://project.supabase.co/#"} {
		if _, err := supabaseIssuer(raw); err == nil || strings.Contains(err.Error(), "fixture") {
			t.Error("invalid Supabase URL must yield a sanitized error")
		}
	}
}

func TestDatabasePasswordPlaceholder(t *testing.T) {
	for _, placeholder := range []string{"[YOUR-PASSWORD]", "%5BYOUR-PASSWORD%5D", "<encoded-password>"} {
		_, err := verifiedDatabaseURL("postgres://app:" + placeholder + "@example.com:5432/db?sslmode=verify-full&sslrootcert=ca.crt")
		if err == nil || !strings.Contains(err.Error(), "password placeholder") || strings.Contains(err.Error(), placeholder) {
			t.Fatal("expected a safe password placeholder diagnosis")
		}
	}

	dsn, err := verifiedDatabaseURL("postgres://app:actual%40%23%25%24@db.example/db?sslmode=verify-full&sslrootcert=ca.crt")
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := url.Parse(dsn)
	if err != nil {
		t.Fatal("expected a valid verified database URL")
	}
	if password, _ := parsed.User.Password(); password != "actual@#%$" {
		t.Fatal("encoded database password was not preserved")
	}
}
