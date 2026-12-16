package service

import (
	"context"
	"database/sql"
	"errors"
	"math"
	"regexp"
	"slices"
	"strings"
	"time"
	_ "time/tzdata" // The production scratch image has no zoneinfo files.

	"github.com/Fukui131/LeadBass/backend/internal/repository"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"gorm.io/gorm"
)

var (
	ErrInvalidStatistics = errors.New("invalid statistics query")
	region               = regexp.MustCompile(`^(UTC|[A-Za-z_]+(/[A-Za-z0-9_+-]+)+)$`)
)

type statisticsRepository interface {
	CheckZone(context.Context, *gorm.DB, string) error
	Lessons(context.Context, *gorm.DB, uuid.UUID) (repository.LessonCounts, error)
	Days(context.Context, *gorm.DB, uuid.UUID, string, time.Time, *repository.PracticeRange) ([]repository.DailyTotal, error)
}
type StatisticsService struct {
	users   *UserService
	records statisticsRepository
}

func NewStatisticsService(users *UserService) *StatisticsService {
	return &StatisticsService{users: users, records: repository.StatisticsRepository{}}
}

type Summary struct {
	Timezone          string  `json:"timezone"`
	TotalSeconds      int64   `json:"total_seconds"`
	SessionCount      int64   `json:"session_count"`
	TodaySeconds      int64   `json:"today_seconds"`
	WeekSeconds       int64   `json:"week_seconds"`
	MonthSeconds      int64   `json:"month_seconds"`
	StreakDays        int64   `json:"streak_days"`
	CompletedLessons  int64   `json:"completed_lessons"`
	ActiveLessons     int64   `json:"active_lessons"`
	CompletionPercent float64 `json:"completion_percent"`
}

type PracticeTimeQuery struct{ From, To, Unit, Timezone, Menu string }
type Totals struct {
	DurationSeconds int64 `json:"duration_seconds"`
	SessionCount    int64 `json:"session_count"`
}
type Bucket struct {
	From string `json:"from"`
	To   string `json:"to"`
	Totals
}
type MenuTotal struct {
	Menu string `json:"practice_menu_id"`
	Totals
}
type PracticeTime struct {
	Timezone string      `json:"timezone"`
	From     string      `json:"from"`
	To       string      `json:"to"`
	Unit     string      `json:"unit"`
	Buckets  []Bucket    `json:"buckets"`
	ByMenu   []MenuTotal `json:"by_menu"`
}

func location(name string) (*time.Location, error) {
	if name == "" {
		name = "Asia/Tokyo"
	}
	if len(name) > 64 || !region.MatchString(name) || strings.HasPrefix(name, "Etc/GMT") || strings.HasPrefix(name, "right/") || strings.HasPrefix(name, "posix/") {
		return nil, ErrInvalidStatistics
	}
	loc, err := time.LoadLocation(name)
	if err != nil {
		return nil, ErrInvalidStatistics
	}
	return loc, nil
}

func (s *StatisticsService) read(ctx context.Context, actor uuid.UUID, zone string, fn func(*gorm.DB) error) error {
	if actor == uuid.Nil {
		return ErrMissingActor
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	return s.users.transaction(ctx, actor, func(tx *gorm.DB) error {
		if err := s.records.CheckZone(ctx, tx, zone); err != nil {
			var pg *pgconn.PgError
			if errors.As(err, &pg) && pg.Code == "22023" {
				return ErrInvalidStatistics
			}
			return err
		}
		return fn(tx)
	}, &sql.TxOptions{ReadOnly: true, Isolation: sql.LevelRepeatableRead})
}

// Calendar labels are midnight UTC for arithmetic only, not instants.
func civil(t time.Time) time.Time {
	y, m, d := t.Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}
func monday(d time.Time) time.Time { return d.AddDate(0, 0, -(int(d.Weekday())+6)%7) }

func (s *StatisticsService) Summary(ctx context.Context, actor uuid.UUID, zone string, now time.Time) (Summary, error) {
	loc, err := location(zone)
	if err != nil {
		return Summary{}, err
	}
	result := Summary{Timezone: loc.String()}
	err = s.read(ctx, actor, result.Timezone, func(tx *gorm.DB) error {
		counts, err := s.records.Lessons(ctx, tx, actor)
		if err != nil {
			return err
		}
		result.ActiveLessons, result.CompletedLessons = counts.Active, counts.Completed
		if counts.Active > 0 {
			result.CompletionPercent = math.Round(1000*float64(counts.Completed)/float64(counts.Active)) / 10
		}
		rows, err := s.records.Days(ctx, tx, actor, result.Timezone, now, nil)
		if err != nil {
			return err
		}
		today := civil(now.In(loc))
		week := monday(today)
		month := today.AddDate(0, 0, 1-today.Day())
		practiced := make(map[time.Time]bool, len(rows))
		for _, row := range rows {
			day := civil(row.Day)
			result.TotalSeconds += row.Seconds
			result.SessionCount += row.Sessions
			if day.After(today) {
				continue
			}
			practiced[day] = true
			if day == today {
				result.TodaySeconds += row.Seconds
			}
			if !day.Before(week) {
				result.WeekSeconds += row.Seconds
			}
			if !day.Before(month) {
				result.MonthSeconds += row.Seconds
			}
		}
		d := today
		if !practiced[d] {
			d = d.AddDate(0, 0, -1)
		}
		for ; practiced[d]; d = d.AddDate(0, 0, -1) {
			result.StreakDays++
		}
		return ctx.Err()
	})
	if err != nil {
		return Summary{}, err
	}
	return result, nil
}

// Intersect the local interval with each constant-offset span. A midnight
// can be skipped or occur twice. Keep the enclosing UTC range for the index
// and check the actual civil dates again when filling buckets.
func practiceBounds(from, to time.Time, loc *time.Location) repository.PracticeRange {
	var bounds repository.PracticeRange
	first := true
	for start := from.AddDate(0, 0, -1); start.Before(to.AddDate(0, 0, 1)); {
		local := start.In(loc)
		_, offset := local.Zone()
		_, end := local.ZoneBounds()
		// Some extended zone rules can end at the lookup instant. In that
		// case use a conservative index range and let fill check the dates.
		if !end.IsZero() && !end.After(start) {
			return repository.PracticeRange{From: from.AddDate(0, 0, -1), To: to.AddDate(0, 0, 1)}
		}
		shift := -time.Duration(offset) * time.Second
		lo, hi := from.Add(shift), to.Add(shift)
		if lo.Before(start) {
			lo = start
		}
		if !end.IsZero() && end.Before(hi) {
			hi = end.UTC()
		}
		if lo.Before(hi) {
			if first {
				bounds.From = lo
				first = false
			}
			bounds.To = hi
		}
		if end.IsZero() {
			break
		}
		start = end.UTC()
	}
	return bounds
}

func (s *StatisticsService) PracticeTime(ctx context.Context, actor uuid.UUID, q PracticeTimeQuery, now time.Time) (PracticeTime, error) {
	if q.Unit == "" {
		q.Unit = "day"
	}
	from, e1 := time.Parse(time.DateOnly, q.From)
	to, e2 := time.Parse(time.DateOnly, q.To)
	loc, err := location(q.Timezone)
	if err != nil || e1 != nil || e2 != nil || from.Year() < 1 || !to.After(from) || to.After(from.AddDate(0, 0, 366)) ||
		(q.Unit != "day" && q.Unit != "week" && q.Unit != "month") || q.Menu != "" && !validMenu(q.Menu) {
		return PracticeTime{}, ErrInvalidStatistics
	}
	result := PracticeTime{Timezone: loc.String(), From: q.From, To: q.To, Unit: q.Unit, ByMenu: []MenuTotal{}}
	bounds := practiceBounds(from, to, loc)
	bounds.Menu = q.Menu
	err = s.read(ctx, actor, result.Timezone, func(tx *gorm.DB) error {
		rows, err := s.records.Days(ctx, tx, actor, result.Timezone, now, &bounds)
		if err != nil {
			return err
		}
		result.fill(from, to, rows)
		return ctx.Err()
	})
	if err != nil {
		return PracticeTime{}, err
	}
	return result, nil
}

func (report *PracticeTime) fill(from, to time.Time, rows []repository.DailyTotal) {
	indices := map[time.Time]int{}
	for d := from; d.Before(to); d = d.AddDate(0, 0, 1) {
		if d == from || report.Unit == "day" || report.Unit == "week" && d.Weekday() == time.Monday || report.Unit == "month" && d.Day() == 1 {
			report.Buckets = append(report.Buckets, Bucket{From: d.Format(time.DateOnly)})
		}
		i := len(report.Buckets) - 1
		indices[d] = i
		report.Buckets[i].To = d.AddDate(0, 0, 1).Format(time.DateOnly)
	}
	menus := map[string]Totals{}
	for _, row := range rows {
		i, ok := indices[civil(row.Day)]
		if !ok {
			continue
		}
		report.Buckets[i].DurationSeconds += row.Seconds
		report.Buckets[i].SessionCount += row.Sessions
		m := menus[row.Menu]
		m.DurationSeconds += row.Seconds
		m.SessionCount += row.Sessions
		menus[row.Menu] = m
	}
	for id, m := range menus {
		report.ByMenu = append(report.ByMenu, MenuTotal{Menu: id, Totals: m})
	}
	slices.SortFunc(report.ByMenu, func(a, b MenuTotal) int { return strings.Compare(a.Menu, b.Menu) })
}
