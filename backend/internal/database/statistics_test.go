//go:build integration

package database_test

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Fukui131/LeadBass/backend/internal/database"
	"github.com/Fukui131/LeadBass/backend/internal/model"
	"github.com/Fukui131/LeadBass/backend/internal/repository"
	"github.com/Fukui131/LeadBass/backend/internal/service"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

func statsGet(t *testing.T, api testAPI, token, path string, status int, out any) {
	t.Helper()
	req := httptest.NewRequest("GET", "/api/v1/statistics/"+path, nil)
	req.Header.Set("Authorization", "Bearer "+token)
	w := httptest.NewRecorder()
	api.ServeHTTP(w, req)
	if w.Code != status || w.Header().Get("Cache-Control") != "no-store" || strings.Contains(w.Body.String(), "user_id") {
		t.Fatalf("%s HTTP %d %s", path, w.Code, w.Body)
	}
	if out != nil {
		must(t, json.Unmarshal(w.Body.Bytes(), out))
	}
}

// Compare complete fixture rows (including registration times), catalog,
// role attributes, table/column privileges and policies without logging rows.
func statsFingerprint(t *testing.T, db *gorm.DB) string {
	t.Helper()
	var fingerprint string
	must(t, db.Raw(`SELECT md5(string_agg(r,'|' ORDER BY r)) FROM (
 SELECT row_to_json(x)::text r FROM leadbass.users x
 UNION ALL SELECT row_to_json(x)::text FROM leadbass.lesson_progress x
 UNION ALL SELECT row_to_json(x)::text FROM leadbass.practice_sessions x
 UNION ALL SELECT row_to_json(x)::text FROM leadbass.lessons x
 UNION ALL SELECT row_to_json(x)::text FROM leadbass.practice_menus x
 UNION ALL SELECT row_to_json(x)::text FROM information_schema.columns x WHERE table_schema='leadbass'
 UNION ALL SELECT row_to_json(x)::text FROM information_schema.column_privileges x WHERE table_schema='leadbass'
 UNION ALL SELECT row_to_json(x)::text FROM pg_policies x WHERE schemaname='leadbass'
 UNION ALL SELECT row_to_json(x)::text FROM pg_indexes x WHERE schemaname='leadbass'
 UNION ALL SELECT row_to_json(x)::text FROM pg_roles x WHERE rolname IN ('leadbass_api','leadbass_migrator')
 UNION ALL SELECT row(relname,relrowsecurity,relacl)::text FROM pg_class WHERE relnamespace='leadbass'::regnamespace
 UNION ALL SELECT row_to_json(x)::text FROM pg_constraint x WHERE connamespace='leadbass'::regnamespace
 ) all_rows`).Row().Scan(&fingerprint))
	return fingerprint
}

func TestStatisticsHTTP(t *testing.T) {
	db, owner := connections(t)
	pool, err := db.DB()
	must(t, err)
	pool.SetMaxOpenConns(1)
	a, b, c := fixture(t, owner), fixture(t, owner), fixture(t, owner)
	api := progressAPI(t, db, "http://localhost:3000")
	ta, tb, tc := api.sign(a, false), api.sign(b, false), api.sign(c, false)
	const period = "practice-time?from=2025-01-01&to=2025-01-04"
	for _, path := range []string{"summary?timezone=", "summary?timezone=Local", "summary?timezone=Etc%2FGMT%2B3", "summary?timezone=Bad%2FPlace", "summary?from=x", "practice-time", "practice-time?from=2024-02-30&to=2024-03-01", "practice-time?from=2024-01-01&to=2025-01-02", period + "&unit=year", period + "&practice_menu_id=BAD", period + "&unit=", period + "&user_id=" + a.String()} {
		statsGet(t, api, tc, path, 400, nil)
	}
	ctx := t.Context()
	for _, item := range []struct {
		token, id string
		status    int
	}{{ta, "1", 201}, {ta, "1", 200}, {ta, "2", 201}, {ta, "3", 201}, {tb, "3", 201}} {
		if got := api.request(ctx, item.token, "/"+item.id, completion).Code; got != item.status {
			t.Fatal(got)
		}
	}
	id := uuid.New()
	api.expectSession(t, ta, "", sessionJSON(id, 60), 201)
	api.expectSession(t, ta, "", sessionJSON(id, 60), 200)
	api.expectSession(t, ta, "", sessionJSON(id, 61), 409)
	api.expectSession(t, ta, "", sessionJSON(uuid.New(), 10), 400)
	partial := strings.NewReplacer("completed", "interrupted", "first", "walk", "duration_seconds\":1", "duration_seconds\":2", "00:00:02Z", "00:00:05Z").Replace(sessionJSON(id, 60))
	api.expectSession(t, tb, "", partial, 201)
	before := statsFingerprint(t, owner)
	summary := func(token string) service.Summary {
		var got service.Summary
		statsGet(t, api, token, "summary", 200, &got)
		return got
	}
	for _, item := range []struct {
		token            string
		seconds, lessons int64
	}{{ta, 1, 3}, {tb, 2, 1}, {tc, 0, 0}, {ta, 1, 3}} {
		s := summary(item.token)
		if s.Timezone != "Asia/Tokyo" || s.TotalSeconds != item.seconds || s.ActiveLessons != 10 || s.CompletedLessons != item.lessons || s.CompletionPercent != float64(item.lessons*10) || s.SessionCount != min(item.seconds, 1) {
			t.Fatal(s)
		}
		var got service.PracticeTime
		statsGet(t, api, item.token, period, 200, &got)
		if len(got.Buckets) != 3 || got.Buckets[1].DurationSeconds != item.seconds || got.Buckets[0].DurationSeconds != 0 || got.Buckets[2].DurationSeconds != 0 || got.ByMenu == nil || len(got.ByMenu) != int(s.SessionCount) {
			t.Fatal(got)
		}
	}
	var leap service.PracticeTime
	statsGet(t, api, tc, "practice-time?from=2024-01-01&to=2025-01-01", 200, &leap)
	if len(leap.Buckets) != 366 || leap.Buckets[59].From != "2024-02-29" {
		t.Fatal("leap year")
	}
	assertRecords(t, owner, c, 0, 0, 0)
	check(t, db, "SELECT count(*)=0 FROM leadbass.practice_sessions")
	must(t, database.WithUserTransaction(ctx, db, b, func(tx *gorm.DB) error {
		rows, err := (repository.StatisticsRepository{}).Days(ctx, tx, a, "UTC", time.Date(2025, 1, 5, 0, 0, 0, 0, time.UTC), nil)
		if len(rows) != 0 {
			t.Fatal("RLS did not suppress other actor")
		}
		return err
	}, &sql.TxOptions{ReadOnly: true}))
	state(t, db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec("SELECT set_config('leadbass.user_id','invalid',true)").Error; err != nil {
			return err
		}
		_, err := (repository.StatisticsRepository{}).Days(ctx, tx, a, "UTC", time.Date(2025, 1, 5, 0, 0, 0, 0, time.UTC), nil)
		return err
	}), "22P02")
	pool.SetMaxOpenConns(5)
	var wg sync.WaitGroup
	s := service.NewStatisticsService(service.NewUserService(db))
	for i := range 24 {
		wg.Go(func() {
			got, err := s.Summary(ctx, []uuid.UUID{a, b, c}[i%3], "UTC", time.Date(2025, 1, 2, 6, 0, 0, 0, time.UTC))
			if err != nil || got.TotalSeconds != []int64{1, 2, 0}[i%3] || got.CompletedLessons != []int64{3, 1, 0}[i%3] {
				t.Error(got, err)
			}
		})
	}
	wg.Wait()
	if statsFingerprint(t, owner) != before {
		t.Fatal("read changed fixtures or catalog")
	}
	t.Cleanup(func() {
		must(t, owner.Exec("UPDATE leadbass.lessons SET is_active=true").Error)
		must(t, owner.Exec("DELETE FROM leadbass.lessons WHERE id=11").Error)
		must(t, owner.Exec("UPDATE leadbass.practice_menus SET is_active=true WHERE id='first'").Error)
	})
	must(t, owner.Exec("INSERT INTO leadbass.lessons(id) VALUES (11)").Error)
	if got := summary(ta); got.CompletionPercent != 27.3 {
		t.Fatal(got)
	}
	must(t, owner.Exec("UPDATE leadbass.lessons SET is_active=false WHERE id=1").Error)
	must(t, owner.Exec("UPDATE leadbass.practice_menus SET is_active=false WHERE id='first'").Error)
	if got := summary(ta); got.CompletionPercent != 20 || got.CompletedLessons != 2 || got.TotalSeconds != 1 {
		t.Fatal(got)
	}
	var old service.PracticeTime
	statsGet(t, api, ta, period+"&practice_menu_id=first", 200, &old)
	if len(old.ByMenu) != 1 || old.ByMenu[0].DurationSeconds != 1 {
		t.Fatal(old)
	}
	must(t, owner.Exec("UPDATE leadbass.lessons SET is_active=false").Error)
	if got := summary(ta); got.CompletionPercent != 0 || got.ActiveLessons != 0 || got.CompletedLessons != 0 {
		t.Fatal(got)
	}
	assertRecords(t, owner, a, 1, 3, 1)
}

func instant(raw string) time.Time {
	v, err := time.Parse(time.RFC3339Nano, raw)
	if err != nil {
		panic(err)
	}
	return v
}

func TestStatisticsCalendar(t *testing.T) {
	db, owner := connections(t)
	ctx := t.Context()
	s := service.NewStatisticsService(service.NewUserService(db))
	for _, tc := range []struct{ zone, date, to, start, end string }{
		{"Asia/Tokyo", "2024-02-29", "2024-03-01", "2024-02-28T15:00:00Z", "2024-02-29T15:00:00Z"},
		{"Asia/Kathmandu", "2025-01-01", "2025-01-02", "2024-12-31T18:15:00Z", "2025-01-01T18:15:00Z"},
		{"America/New_York", "2024-03-10", "2024-03-11", "2024-03-10T05:00:00Z", "2024-03-11T04:00:00Z"},
		{"America/New_York", "2024-11-03", "2024-11-04", "2024-11-03T04:00:00Z", "2024-11-04T05:00:00Z"},
	} {
		id := fixture(t, owner)
		must(t, owner.Create(&model.User{ID: id}).Error)
		start, end := instant(tc.start), instant(tc.end)
		for i, at := range []time.Time{start.Add(-time.Millisecond), start, end.Add(-time.Millisecond), end} {
			must(t, owner.Create(&model.PracticeSession{UserID: id, ID: uuid.New(), PracticeMenuID: []string{"walk", "first"}[i%2], BPM: 60, DurationSeconds: 1 << i, Status: []string{"completed", "interrupted"}[i%2], StartedAt: at, EndedAt: at.Add(time.Minute)}).Error)
		}
		q := service.PracticeTimeQuery{Timezone: tc.zone, From: tc.date, To: tc.to}
		got, err := s.PracticeTime(ctx, id, q, end)
		must(t, err)
		if len(got.Buckets) != 1 || got.Buckets[0].Totals != (service.Totals{DurationSeconds: 6, SessionCount: 2}) || len(got.ByMenu) != 2 || got.ByMenu[0].Menu != "first" || got.ByMenu[1].DurationSeconds != 4 {
			t.Fatal(tc, got)
		}
		for i, now := range []time.Time{start, end.Add(-time.Millisecond), end, end.AddDate(0, 0, 1).Add(3 * time.Hour), end.AddDate(0, 0, 2).Add(3 * time.Hour)} {
			got, err := s.Summary(ctx, id, tc.zone, now)
			must(t, err)
			if got.TotalSeconds != []int64{3, 7, 15, 15, 15}[i] || got.StreakDays != []int64{2, 2, 3, 3, 0}[i] || got.TodaySeconds != []int64{2, 6, 8, 0, 0}[i] {
				t.Fatal(tc, i, got)
			}
		}
	}
	id := fixture(t, owner)
	must(t, owner.Create(&model.User{ID: id}).Error)
	must(t, owner.Exec(`INSERT INTO leadbass.practice_sessions(user_id,id,practice_menu_id,bpm,duration_seconds,status,started_at,ended_at)
 SELECT ?,gen_random_uuid(),'first',60,10,'completed',ts,ts+interval '15 seconds'
 FROM generate_series('2024-12-29 00:00+00'::timestamptz,'2025-01-06 00:00+00',interval '1 day') ts`, id).Error)
	now := instant("2025-01-06T00:00:00Z")
	snap, err := s.Summary(ctx, id, "UTC", now)
	must(t, err)
	if snap.StreakDays != 9 || snap.WeekSeconds != 10 || snap.MonthSeconds != 60 {
		t.Fatal(snap)
	}
	for unit, want := range map[string][]int64{"week": {10, 70, 10}, "month": {30, 60}} {
		got, err := s.PracticeTime(ctx, id, service.PracticeTimeQuery{From: "2024-12-29", To: "2025-01-07", Timezone: "UTC", Unit: unit}, now)
		must(t, err)
		var seconds []int64
		for _, b := range got.Buckets {
			seconds = append(seconds, b.DurationSeconds)
		}
		if !slices.Equal(seconds, want) || got.Buckets[0].From != "2024-12-29" || got.Buckets[len(want)-1].To != "2025-01-07" {
			t.Fatal(got)
		}
	}
}

func TestStatisticsPlans(t *testing.T) {
	db, owner := connections(t)
	id, other := fixture(t, owner), fixture(t, owner)
	must(t, owner.Exec("INSERT INTO leadbass.users(id) VALUES (?),(?)", id, other).Error)
	must(t, owner.Exec(`INSERT INTO leadbass.practice_sessions(user_id,id,practice_menu_id,bpm,duration_seconds,status,started_at,ended_at)
 SELECT CASE WHEN i<=2000 THEN ?::uuid ELSE ?::uuid END,gen_random_uuid(),CASE WHEN i%10=0 THEN 'walk' ELSE 'first' END,60,5,'completed',ts,ts+interval '5 seconds'
 FROM generate_series(1,20000) i, LATERAL (SELECT timestamptz '2025-01-01 00:00:00+00'+i*interval '1 hour' AS ts) t`, id, other).Error)
	must(t, owner.Exec("ANALYZE leadbass.practice_sessions").Error)
	// Replay the actual generated SELECT and bindings inside the same API transaction.
	must(t, db.Callback().Query().After("gorm:query").Register("test:explain", func(tx *gorm.DB) {
		st := tx.Statement
		if !strings.Contains(st.SQL.String(), "sum(duration_seconds)") {
			return
		}
		var readonly bool
		must(t, st.ConnPool.QueryRowContext(t.Context(), `SELECT current_user='leadbass_api' AND current_setting('transaction_read_only')='on' AND current_setting('transaction_isolation')='repeatable read'`).Scan(&readonly))
		if !readonly {
			t.Fatal("incorrect read transaction")
		}
		rows, err := st.ConnPool.QueryContext(t.Context(), "EXPLAIN (ANALYZE,BUFFERS) "+st.SQL.String(), st.Vars...)
		must(t, err)
		defer rows.Close()
		for rows.Next() {
			var line string
			must(t, rows.Scan(&line))
			if strings.Contains(line, "Scan on") || strings.Contains(line, "Index Scan") || strings.Contains(line, "Execution Time") || strings.Contains(line, "Buffers:") {
				t.Log("STATS PLAN", line)
			}
		}
		must(t, rows.Err())
	}))
	s := service.NewStatisticsService(service.NewUserService(db))
	now := instant("2026-01-01T00:00:00Z")
	got, err := s.Summary(t.Context(), id, "UTC", now)
	must(t, err)
	if got.SessionCount != 2000 {
		t.Fatal(got)
	}
	for _, menu := range []string{"", "walk"} {
		r, err := s.PracticeTime(t.Context(), id, service.PracticeTimeQuery{From: "2025-01-08", To: "2025-01-15", Timezone: "UTC", Menu: menu}, now)
		must(t, err)
		if len(r.Buckets) != 7 || len(r.ByMenu) != map[string]int{"": 2, "walk": 1}[menu] {
			t.Fatal(r)
		}
	}
}

func TestStatisticsCommitFailure(t *testing.T) {
	db, owner := connections(t)
	id := fixture(t, owner)
	api := progressAPI(t, db, "http://localhost:3000")
	must(t, db.Callback().Query().After("gorm:query").Register("test:abort", func(tx *gorm.DB) {
		if strings.Contains(tx.Statement.SQL.String(), "sum(duration_seconds)") {
			_, err := tx.Statement.ConnPool.ExecContext(context.Background(), "SELECT 1/0")
			state(t, err, "22012")
		}
	}))
	statsGet(t, api, api.sign(id, false), "summary", 500, nil)
	statsGet(t, api, api.sign(id, false), "practice-time?from=2024-01-01&to=2024-01-02", 500, nil)
	assertRecords(t, owner, id, 0, 0, 0)
}

func TestStatisticsSnapshot(t *testing.T) {
	db, owner := connections(t)
	id := fixture(t, owner)
	s := service.NewStatisticsService(service.NewUserService(db))
	now := instant("2025-01-02T12:00:00Z")
	ctx := t.Context()
	var once sync.Once
	// Commit both records on another connection between the two summary queries.
	must(t, db.Callback().Query().After("gorm:query").Register("test:snapshot", func(tx *gorm.DB) {
		if !strings.Contains(tx.Statement.SQL.String(), "count(lessons.id)") {
			return
		}
		once.Do(func() {
			must(t, owner.Transaction(func(write *gorm.DB) error {
				if err := write.Create(&model.User{ID: id}).Error; err != nil {
					return err
				}
				if err := write.Create(&model.LessonProgress{UserID: id, LessonID: 1}).Error; err != nil {
					return err
				}
				return write.Create(&model.PracticeSession{UserID: id, ID: uuid.New(), PracticeMenuID: "first", BPM: 60, DurationSeconds: 1, Status: "completed", StartedAt: now.Add(-time.Minute), EndedAt: now}).Error
			}))
		})
	}))
	for _, n := range []int64{0, 1} {
		got, err := s.Summary(ctx, id, "UTC", now)
		must(t, err)
		if got.CompletedLessons != n || got.SessionCount != n {
			t.Fatal("mixed snapshots", got)
		}
	}
	canceled, cancel := context.WithCancel(ctx)
	defer cancel()
	must(t, db.Callback().Query().After("gorm:query").Register("test:cancel", func(tx *gorm.DB) {
		if strings.Contains(tx.Statement.SQL.String(), "sum(duration_seconds)") {
			cancel()
		}
	}))
	got, err := s.Summary(canceled, id, "UTC", now)
	if err == nil || got != (service.Summary{}) {
		t.Fatal("canceled summary succeeded", got)
	}
	assertRecords(t, owner, id, 1, 1, 1)
}
