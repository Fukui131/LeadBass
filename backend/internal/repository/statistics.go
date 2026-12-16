package repository

import (
	"context"
	"fmt"
	"time"

	"github.com/Fukui131/LeadBass/backend/internal/model"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

type StatisticsRepository struct{}

type LessonCounts struct{ Active, Completed int64 }

func (StatisticsRepository) Lessons(ctx context.Context, tx *gorm.DB, owner uuid.UUID) (LessonCounts, error) {
	var row LessonCounts
	if err := checkUserTx(ctx, tx, owner); err != nil {
		return row, err
	}
	err := tx.WithContext(ctx).Model(&model.Lesson{}).
		Select("count(lessons.id) AS active, count(p.lesson_id) AS completed").
		Joins("LEFT JOIN leadbass.lesson_progress AS p ON p.lesson_id = lessons.id AND p.user_id = ?", owner).
		Where("lessons.is_active").Find(&row).Error
	if err != nil {
		return LessonCounts{}, fmt.Errorf("count active lessons: %w", err)
	}
	return row, nil
}

type PracticeRange struct {
	From, To time.Time
	Menu     string
}

type DailyTotal struct {
	Day               time.Time
	Menu              string
	Seconds, Sessions int64
}

// A nil period groups the entire history by date only. For a bounded
// report one pass by date and menu supplies both series and breakdown.
func (StatisticsRepository) Days(ctx context.Context, tx *gorm.DB, owner uuid.UUID, zone string, now time.Time, period *PracticeRange) ([]DailyTotal, error) {
	if err := checkUserTx(ctx, tx, owner); err != nil {
		return nil, err
	}
	columns := "timezone(?, started_at)::date AS day, coalesce(sum(duration_seconds), 0) AS seconds, count(*) AS sessions"
	q := tx.WithContext(ctx).Model(&model.PracticeSession{}).
		Where("user_id = ? AND started_at <= ?", owner, now.UTC()).Group("day")
	if period != nil {
		columns += ", practice_menu_id AS menu"
		q = q.Where("started_at >= ? AND started_at < ?", period.From, period.To).Group("practice_menu_id")
		if period.Menu != "" {
			q = q.Where("practice_menu_id = ?", period.Menu)
		}
	}
	var rows []DailyTotal
	if err := q.Select(columns, zone).Find(&rows).Error; err != nil {
		return nil, fmt.Errorf("aggregate practice days: %w", err)
	}
	return rows, nil
}

// Check even on an empty history, when PostgreSQL may skip the projection.
func (StatisticsRepository) CheckZone(ctx context.Context, tx *gorm.DB, zone string) error {
	if err := checkTx(ctx, tx); err != nil {
		return err
	}
	var valid bool
	return tx.WithContext(ctx).Raw("SELECT timezone(?, 'epoch'::timestamptz) IS NOT NULL", zone).Row().Scan(&valid)
}
