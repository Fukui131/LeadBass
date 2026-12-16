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
	"github.com/Fukui131/LeadBass/backend/internal/service"
	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

type stubStatistics struct{ err error }

func (s *stubStatistics) Summary(_ context.Context, actor uuid.UUID, zone string, _ time.Time) (service.Summary, error) {
	if actor.String() != testUserID || zone != "UTC" {
		return service.Summary{}, service.ErrInvalidStatistics
	}
	return service.Summary{Timezone: zone, ActiveLessons: 10}, s.err
}
func (s *stubStatistics) PracticeTime(_ context.Context, actor uuid.UUID, q service.PracticeTimeQuery, _ time.Time) (service.PracticeTime, error) {
	if actor.String() != testUserID || q.Menu != "first" || q.Unit != "day" || q.Timezone != "UTC" {
		return service.PracticeTime{}, service.ErrInvalidStatistics
	}
	return service.PracticeTime{Timezone: q.Timezone, From: q.From, To: q.To, Unit: q.Unit, Buckets: []service.Bucket{{From: q.From, To: q.To}}, ByMenu: []service.MenuTotal{}}, s.err
}
func TestStatisticsRoutes(t *testing.T) {
	key := newSigningKey(t)
	const issuer = "https://localhost.example/auth/v1"
	v, err := auth.New(t.Context(), issuer, jwksHandler(func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"keys": []any{jwk("test", key)}})
	}))
	if err != nil {
		t.Fatal(err)
	}
	token := func(role string, ttl time.Duration) string {
		return signJWT(t, key, jwt.SigningMethodES256, "test", jwt.MapClaims{"iss": issuer, "aud": "authenticated", "exp": time.Now().Add(ttl).Unix(), "role": role, "sub": testUserID})
	}
	good := token("authenticated", time.Minute)
	stub := &stubStatistics{}
	engine := New([]string{"http://localhost:3000"}, nil, v, nil, nil, stub)
	send := func(path, bearer, body string, status int, want string) {
		t.Helper()
		req := httptest.NewRequest("GET", "/api/v1/statistics/"+path, strings.NewReader(body))
		req.Header.Set("Authorization", bearer)
		w := httptest.NewRecorder()
		engine.ServeHTTP(w, req)
		if w.Code != status || w.Header().Get("Cache-Control") != "no-store" || w.Body.String() != want {
			t.Fatalf("%s HTTP %d %s", path, w.Code, w.Body)
		}
	}
	for path, result := range map[string]string{
		"summary?timezone=UTC": `{"timezone":"UTC","total_seconds":0,"session_count":0,"today_seconds":0,"week_seconds":0,"month_seconds":0,"streak_days":0,"completed_lessons":0,"active_lessons":10,"completion_percent":0}`,
		"practice-time?from=2024-02-29&to=2024-03-01&unit=day&timezone=UTC&practice_menu_id=first": `{"timezone":"UTC","from":"2024-02-29","to":"2024-03-01","unit":"day","buckets":[{"from":"2024-02-29","to":"2024-03-01","duration_seconds":0,"session_count":0}],"by_menu":[]}`,
	} {
		stub.err = nil
		send(path, good, "", 200, result)
		for _, bad := range []string{"", "Bearer invalid", token("authenticated", -time.Hour)} {
			send(path, bad, "", 401, `{"error":"unauthorized"}`)
		}
		send(path, token("anon", time.Minute), "", 403, `{"error":"forbidden"}`)
		send(path, good, `{"user_id":"other"}`, 400, `{"error":"validation_error"}`)
		for _, extra := range []string{"&user_id=" + uuid.NewString(), "&timezone=UTC", "&x", "&%zz"} {
			send(path+extra, good, "", 400, `{"error":"validation_error"}`)
		}
		stub.err = errors.New("private DB error")
		send(path, good, "", 500, `{"error":"internal_error"}`)
		stub.err = context.Canceled
		send(path, good, "", 503, `{"error":"service_unavailable"}`)
	}
}
