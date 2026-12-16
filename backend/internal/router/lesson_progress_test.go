package router

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Fukui131/LeadBass/backend/internal/auth"
	"github.com/Fukui131/LeadBass/backend/internal/model"
	"github.com/Fukui131/LeadBass/backend/internal/service"
	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
)

type stubProgress struct {
	created bool
	err     error
	calls   int
}

func (s *stubProgress) List(ctx context.Context, id uuid.UUID) ([]model.LessonProgress, error) {
	s.calls++
	return nil, s.err
}
func (s *stubProgress) Complete(ctx context.Context, id uuid.UUID, lesson int32) (model.LessonProgress, bool, error) {
	s.calls++
	if id.String() != testUserID || lesson != 8 {
		return model.LessonProgress{}, false, errors.New("unexpected input")
	}
	return model.LessonProgress{UserID: id, LessonID: lesson, CompletedAt: time.Date(2026, 12, 15, 10, 0, 0, 123456000, time.FixedZone("JST", 9*3600))}, s.created, s.err
}

func TestProgressRoutes(t *testing.T) {
	key := newSigningKey(t)
	const issuer = "https://project.supabase.example/auth/v1"
	const origin = "https://leadbass.example"
	v, err := auth.New(t.Context(), issuer, jwksHandler(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"keys": []any{jwk("test", key)}})
	}))
	if err != nil {
		t.Fatal(err)
	}
	bearer := signJWT(t, key, jwt.SigningMethodES256, "test", jwt.MapClaims{"iss": issuer, "aud": "authenticated", "exp": time.Now().Add(time.Minute).Unix(), "role": "authenticated", "sub": testUserID})
	stub := &stubProgress{}
	engine := New([]string{origin}, nil, v, stub, nil, nil)
	if len(engine.Routes()) != 10 {
		t.Fatal("unexpected number of routes")
	}
	const path = "/api/v1/lesson-progress"
	const valid = `{"completed":true}`
	const result = `{"lesson_id":8,"completed_at":"2026-12-15T01:00:00.123456Z"}`
	request := func(method, suffix, body, content string, code int, want string) {
		t.Helper()
		req := httptest.NewRequest(method, path+suffix, strings.NewReader(body))
		req.Header.Set("Authorization", bearer)
		req.Header.Set("Content-Type", content)
		w := httptest.NewRecorder()
		engine.ServeHTTP(w, req)
		if w.Code != code || w.Body.String() != want || w.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("unexpected %s %s status=%d response=%s", method, suffix, w.Code, w.Body.String())
		}
	}
	const bad = `{"error":"validation_error"}`
	for _, id := range []string{"0", "-1", "+1", "x", "1.5", "2147483648", "8?user_id=other"} {
		request("PUT", "/"+id, valid, "application/json", 400, bad)
	}
	for _, body := range []string{"", "null", "{}", "[]", `{"Completed":true}`, `{"completed":null}`, `{"completed":false}`, `{"completed":"true"}`, `{"completed":true,"user_id":"other"}`, `{"completed":true,"completed_at":1}`, `{"completed":true,"completed":true}`, valid + "{}", valid + strings.Repeat(" ", 1024)} {
		request("PUT", "/8", body, "application/json", 400, bad)
	}
	request("PUT", "/8", valid, "text/plain", 400, bad)
	request("GET", "?user_id=other", "", "", 400, bad)
	request("GET", "", valid, "application/json", 400, bad)
	if stub.calls != 0 {
		t.Fatal("invalid input reached service")
	}
	request("GET", "", "", "", 200, `{"items":[]}`)
	stub.created = true
	request("PUT", "/8", valid, "application/json; charset=utf-8", 201, result)
	stub.created = false
	request("PUT", "/8", valid, "application/json", 200, result)
	for _, tc := range []struct {
		err    error
		status int
		code   string
	}{
		{service.ErrLessonNotFound, 404, "not_found"},
		{errors.New("internal details"), 500, "internal_error"},
		{&pgconn.PgError{Code: "42501", Message: "private"}, 500, "internal_error"},
		{&pgconn.PgError{Code: "08006"}, 503, "service_unavailable"},
		{context.Canceled, 503, "service_unavailable"},
		{context.DeadlineExceeded, 503, "service_unavailable"},
	} {
		stub.err = tc.err
		request("PUT", "/8", valid, "application/json", tc.status, `{"error":"`+tc.code+`"}`)
	}
	for _, method := range []string{"GET", "PUT"} {
		url := path
		if method == "PUT" {
			url += "/8"
		}
		req := httptest.NewRequest("OPTIONS", url, nil)
		req.Header.Set("Origin", origin)
		req.Header.Set("Access-Control-Request-Method", method)
		req.Header.Set("Access-Control-Request-Headers", "authorization,content-type")
		w := httptest.NewRecorder()
		engine.ServeHTTP(w, req)
		headers := strings.ToLower(w.Header().Get("Access-Control-Allow-Headers"))
		if w.Code != 204 || w.Header().Get("Access-Control-Allow-Origin") != origin || !strings.Contains(w.Header().Get("Access-Control-Allow-Methods"), method) || !strings.Contains(headers, "authorization") || !strings.Contains(headers, "content-type") {
			t.Fatalf("preflight failed %s", method)
		}
	}
}
