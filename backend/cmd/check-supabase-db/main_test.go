package main

import (
	"strings"
	"testing"
)

func TestSessionPoolerHost(t *testing.T) {
	const issuer = "https://project.supabase.co/auth/v1"
	for _, tt := range []struct {
		dsn  string
		want string
	}{
		{"postgresql://app.project:fixture@pooler.example.pooler.supabase.com:5432/postgres", "pooler.example.pooler.supabase.com"},
		{"postgresql://app.project:fixture@localhost:5432/postgres", ""},
		{"postgresql://app.other:fixture@pooler.example.pooler.supabase.com:5432/postgres", ""},
		{"postgresql://app.project:fixture@pooler.example.pooler.supabase.com:6543/postgres", ""},
		{"postgresql://app.project:fixture@pooler.example.pooler.supabase.com:5432/postgres?user=app.other", ""},
		{"postgresql://app.project:fixture@pooler.example.pooler.supabase.com:5432/postgres?password=override", ""},
		{"postgresql://app.project@pooler.example.pooler.supabase.com:5432/postgres", ""},
	} {
		got, err := sessionPoolerHost(tt.dsn, issuer)
		if tt.want == "" {
			if err == nil || strings.Contains(err.Error(), "fixture") {
				t.Fatal("invalid target must yield a sanitized error")
			}
		} else if err != nil || got != tt.want {
			t.Fatalf("Session Pooler was rejected: %v", err)
		}
	}
}
