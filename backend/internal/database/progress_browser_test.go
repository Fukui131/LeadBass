//go:build integration && browser

package database_test

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"os"
	"testing"
	"time"

	"github.com/Fukui131/LeadBass/backend/internal/service"
	"github.com/google/uuid"
)

// Only the calendar fixture has a frozen clock. UI practice uses real time.
type browserStatistics struct {
	*service.StatisticsService
	calendar uuid.UUID
}

func (s browserStatistics) clock(actor uuid.UUID, now time.Time) time.Time {
	if actor == s.calendar {
		return instant("2024-03-01T12:00:00Z")
	}
	return now
}
func (s browserStatistics) Summary(ctx context.Context, actor uuid.UUID, zone string, now time.Time) (service.Summary, error) {
	return s.StatisticsService.Summary(ctx, actor, zone, s.clock(actor, now))
}
func (s browserStatistics) PracticeTime(ctx context.Context, actor uuid.UUID, q service.PracticeTimeQuery, now time.Time) (service.PracticeTime, error) {
	return s.StatisticsService.PracticeTime(ctx, actor, q, s.clock(actor, now))
}

// This server exists only in the opt-in test binary. JWTs are transferred in a
// private temporary directory, never in a route, URL, command line or log.
func TestProgressBrowser(t *testing.T) {
	api, owner := connections(t)
	a, b := fixture(t, owner), fixture(t, owner)
	calendar := fixture(t, owner)
	app := testServer(t, api, "http://127.0.0.1:43817", browserStatistics{service.NewStatisticsService(service.NewUserService(api)), calendar})
	listener, err := net.Listen("tcp", "127.0.0.1:8081")
	must(t, err)
	server := http.Server{Handler: app, ReadHeaderTimeout: 5 * time.Second}
	defer server.Close()
	stopped := make(chan error, 1)
	go func() { stopped <- server.Serve(listener) }()
	sessions, err := json.Marshal([]map[string]string{
		{"id": a.String(), "token": app.sign(a, false)},
		{"id": b.String(), "token": app.sign(b, false)},
		{"id": calendar.String(), "token": app.sign(calendar, false)},
	})
	must(t, err)
	must(t, os.WriteFile("/browser/sessions.tmp", sessions, 0600))
	must(t, os.Rename("/browser/sessions.tmp", "/browser/sessions"))
	deadline := time.After(2 * time.Minute)
	tick := time.NewTicker(100 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case err := <-stopped:
			t.Fatal(err)
		case <-deadline:
			t.Fatal("browser did not finish")
		case <-tick.C:
			data, err := os.ReadFile("/browser/result")
			if errors.Is(err, os.ErrNotExist) {
				continue
			}
			must(t, err)
			if string(data) != "passed" {
				t.Fatal("browser test failed")
			}
			assertRecords(t, owner, a, 1, 2, 24)
			check(t, owner, `SELECT count(*) FILTER (WHERE status='completed')=22
				AND count(*) FILTER (WHERE status='interrupted')=2
				AND count(*) FILTER (WHERE practice_menu_id='walk' AND status='interrupted'
				    AND ended_at-started_at > (duration_seconds+1)*interval '1 second')=1
				FROM leadbass.practice_sessions WHERE user_id=?`, a)
			assertRecords(t, owner, b, 0, 0, 0)
			check(t, owner, "SELECT count(*)=2 FROM leadbass.lesson_progress WHERE user_id=? AND lesson_id IN (1,8)", a)
			assertRecords(t, owner, calendar, 1, 0, 2)
			check(t, owner, "SELECT count(*)=1 FROM leadbass.users WHERE id<>?", calendar)
			check(t, owner, "SELECT count(*)=2 FROM leadbass.users")
			return
		}
	}
}
