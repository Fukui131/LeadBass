package service

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/Fukui131/LeadBass/backend/internal/repository"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

type statsFake struct {
	rows   []repository.DailyTotal
	counts repository.LessonCounts
	now    time.Time
	fail   error
}

func (f *statsFake) CheckZone(context.Context, *gorm.DB, string) error { return nil }
func (f *statsFake) Lessons(context.Context, *gorm.DB, uuid.UUID) (repository.LessonCounts, error) {
	return f.counts, nil
}
func (f *statsFake) Days(_ context.Context, _ *gorm.DB, _ uuid.UUID, _ string, now time.Time, _ *repository.PracticeRange) ([]repository.DailyTotal, error) {
	f.now = now
	return f.rows, f.fail
}
func TestStatistics(t *testing.T) {
	actor := uuid.New()
	var commit error
	fake := &statsFake{}
	users := &UserService{transaction: func(ctx context.Context, id uuid.UUID, fn func(*gorm.DB) error, opts ...*sql.TxOptions) error {
		if id != actor || len(opts) != 1 || !opts[0].ReadOnly || opts[0].Isolation != sql.LevelRepeatableRead {
			t.Fatal("wrong read scope")
		}
		if err := fn(&gorm.DB{}); err != nil {
			return err
		}
		return commit
	}}
	s := &StatisticsService{users: users, records: fake}
	ctx := t.Context()
	now := time.Date(2026, 12, 13, 15, 0, 0, 0, time.UTC)
	today := civil(now.Add(9 * time.Hour))
	if got, err := s.Summary(ctx, actor, "", now); err != nil || got != (Summary{Timezone: "Asia/Tokyo"}) {
		t.Fatal(got, err)
	}
	fake.counts = repository.LessonCounts{Completed: 3, Active: 11}
	fake.rows = []repository.DailyTotal{
		{Day: today.AddDate(0, 0, -2), Seconds: 30, Sessions: 1, Menu: "walk"},
		{Day: today.AddDate(0, 0, -1), Seconds: 70, Sessions: 2, Menu: "first"},
	}
	want := Summary{Timezone: "Asia/Tokyo", TotalSeconds: 100, MonthSeconds: 100, SessionCount: 3, StreakDays: 2, CompletedLessons: 3, ActiveLessons: 11, CompletionPercent: 27.3}
	if got, err := s.Summary(ctx, actor, "", now); err != nil || got != want || fake.now != now {
		t.Fatal(got, err)
	}
	fake.rows = append(fake.rows, repository.DailyTotal{Day: today, Seconds: 20, Sessions: 1, Menu: "walk"})
	want.TotalSeconds, want.MonthSeconds, want.TodaySeconds, want.WeekSeconds, want.SessionCount, want.StreakDays = 120, 120, 20, 20, 4, 3
	if got, err := s.Summary(ctx, actor, "", now); err != nil || got != want {
		t.Fatal(got, err)
	}
	if got, err := s.Summary(ctx, actor, "", now.AddDate(0, 0, 2)); err != nil || got.StreakDays != 0 {
		t.Fatal(got, err)
	}
	q := PracticeTimeQuery{From: "2026-12-13", To: "2026-12-16"}
	report, err := s.PracticeTime(ctx, actor, q, now)
	if err != nil || report.Unit != "day" || !slices.Equal(report.Buckets, []Bucket{{"2026-12-13", "2026-12-14", Totals{70, 2}}, {"2026-12-14", "2026-12-15", Totals{20, 1}}, {"2026-12-15", "2026-12-16", Totals{}}}) || !slices.Equal(report.ByMenu, []MenuTotal{{"first", Totals{70, 2}}, {"walk", Totals{20, 1}}}) {
		t.Fatal(report, err)
	}
	for _, z := range []string{"Local", "Etc/GMT+4", "America/Unknown", "../etc", "GMT", "posix/Asia/Tokyo", "+09:00"} {
		if _, err := s.Summary(ctx, actor, z, now); !errors.Is(err, ErrInvalidStatistics) {
			t.Fatal(z, err)
		}
	}
	for _, to := range []string{"2026-12-13", "2026-12-12", "2026-02-29", "2027-12-15", "2026-12-14T00:00:00Z"} {
		bad := q
		bad.To = to
		if _, err := s.PracticeTime(ctx, actor, bad, now); !errors.Is(err, ErrInvalidStatistics) {
			t.Fatal(to, err)
		}
	}
	if _, err := s.Summary(ctx, uuid.Nil, "", now); !errors.Is(err, ErrMissingActor) {
		t.Fatal(err)
	}
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := s.Summary(canceled, actor, "", now); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	for _, stage := range []string{"query", "commit"} {
		failure := errors.New(stage)
		fake.fail = nil
		if stage == "query" {
			fake.fail = failure
		} else {
			commit = failure
		}
		if got, err := s.Summary(ctx, actor, "", now); !errors.Is(err, failure) || got != (Summary{}) {
			t.Fatal(got, err)
		}
		if got, err := s.PracticeTime(ctx, actor, q, now); !errors.Is(err, failure) || got.Buckets != nil {
			t.Fatal(got, err)
		}
	}
}
func TestCalendarBounds(t *testing.T) {
	for _, tc := range []struct {
		day, region string
		hours       int
	}{
		{"2024-03-10", "America/New_York", 23}, {"2024-11-03", "America/New_York", 25},
		{"2018-11-04", "America/Sao_Paulo", 23}, {"2024-11-03", "America/Havana", 25},
		{"2011-12-30", "Pacific/Apia", 0}, {"2024-02-29", "Asia/Kathmandu", 24},
	} {
		loc, err := location(tc.region)
		if err != nil {
			t.Fatal(err)
		}
		from, _ := time.Parse(time.DateOnly, tc.day)
		b := practiceBounds(from, from.AddDate(0, 0, 1), loc)
		if b.To.Sub(b.From) != time.Duration(tc.hours)*time.Hour {
			t.Fatal(tc, b)
		}
	}
}
