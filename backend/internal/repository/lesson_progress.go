package repository

import (
	"context"
	"fmt"

	"github.com/Fukui131/LeadBass/backend/internal/model"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

type LessonProgressRepository struct{}

const progressColumns = "lesson_id, completed_at"

func (LessonProgressRepository) List(ctx context.Context, tx *gorm.DB, owner uuid.UUID) ([]model.LessonProgress, error) {
	if err := checkUserTx(ctx, tx, owner); err != nil {
		return nil, err
	}
	var items []model.LessonProgress
	err := tx.WithContext(ctx).Select(progressColumns).Where("user_id = ?", owner).Order("lesson_id ASC").Find(&items).Error
	if err != nil {
		return nil, fmt.Errorf("list lesson progress: %w", err)
	}
	return items, nil
}

func (LessonProgressRepository) Find(ctx context.Context, tx *gorm.DB, owner uuid.UUID, lesson int32) (model.LessonProgress, bool, error) {
	var item model.LessonProgress
	if err := checkUserTx(ctx, tx, owner); err != nil {
		return item, false, err
	}
	result := tx.WithContext(ctx).Select(progressColumns).Where("user_id = ? AND lesson_id = ?", owner, lesson).Find(&item)
	if result.Error != nil {
		return item, false, fmt.Errorf("find lesson progress: %w", result.Error)
	}
	return item, result.RowsAffected == 1, nil
}

func (LessonProgressRepository) Active(ctx context.Context, tx *gorm.DB, lesson int32) (bool, error) {
	if err := checkTx(ctx, tx); err != nil {
		return false, err
	}
	var row model.Lesson
	result := tx.WithContext(ctx).Select("id").Where("id = ? AND is_active", lesson).Find(&row)
	if result.Error != nil {
		return false, fmt.Errorf("check lesson: %w", result.Error)
	}
	return result.RowsAffected == 1, nil
}

// Eligibility is checked again at the INSERT statement's snapshot. Only a
// newly inserted row has a RETURNING result.
func (LessonProgressRepository) InsertCompleted(ctx context.Context, tx *gorm.DB, owner uuid.UUID, lesson int32) (model.LessonProgress, bool, error) {
	var item model.LessonProgress
	if err := checkUserTx(ctx, tx, owner); err != nil {
		return item, false, err
	}
	result := tx.WithContext(ctx).Raw(`INSERT INTO leadbass.lesson_progress (user_id, lesson_id)
 SELECT ?, id FROM leadbass.lessons WHERE id = ? AND is_active
 ON CONFLICT (user_id, lesson_id) DO NOTHING
 RETURNING lesson_id, completed_at`, owner, lesson).Find(&item)
	if result.Error != nil {
		return item, false, fmt.Errorf("insert lesson progress: %w", result.Error)
	}
	return item, result.RowsAffected == 1, nil
}
