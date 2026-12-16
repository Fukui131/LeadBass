package router

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestHealth(t *testing.T) {
	engine := New([]string{"http://localhost:3000"}, func(context.Context) error {
		t.Fatal("health must not ping PostgreSQL")
		return nil
	}, nil, nil, nil, nil)
	response := httptest.NewRecorder()
	engine.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/v1/health", nil))

	if response.Code != http.StatusOK || response.Body.String() != `{"status":"ok"}` {
		t.Fatalf("got HTTP %d with body %q", response.Code, response.Body.String())
	}
	if contentType := response.Header().Get("Content-Type"); contentType != "application/json; charset=utf-8" {
		t.Errorf("unexpected Content-Type %q", contentType)
	}
}

func TestReady(t *testing.T) {
	for _, tc := range []struct {
		name string
		err  error
		code int
		body string
	}{
		{"available", nil, http.StatusOK, `{"status":"ok"}`},
		{"unavailable", errors.New("internal DB error"), http.StatusServiceUnavailable, `{"status":"unavailable"}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodGet, "/api/v1/ready", nil)
			engine := New([]string{"http://localhost:3000"}, func(ctx context.Context) error {
				if ctx != request.Context() {
					t.Error("ping must use the HTTP request context")
				}
				return tc.err
			}, nil, nil, nil, nil)
			response := httptest.NewRecorder()
			engine.ServeHTTP(response, request)

			if response.Code != tc.code || response.Body.String() != tc.body {
				t.Fatalf("got HTTP %d with body %q", response.Code, response.Body.String())
			}
		})
	}
}
