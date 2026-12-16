package repository

import (
	"context"
	"fmt"
	"time"

	"github.com/Fukui131/LeadBass/backend/internal/model"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

type PracticeSessionRepository struct{}

type SessionBoundary struct {
	StartedAt time.Time
	ID        uuid.UUID
}

const sessionColumns = "id, practice_menu_id, bpm, duration_seconds, status, started_at, ended_at, created_at"

func (PracticeSessionRepository) Find(ctx context.Context, tx *gorm.DB, owner, id uuid.UUID) (model.PracticeSession, bool, error) {
	var row model.PracticeSession
	if err := checkUserTx(ctx, tx, owner); err != nil {
		return row, false, err
	}
	result := tx.WithContext(ctx).Select(sessionColumns).Where("user_id = ? AND id = ?", owner, id).Find(&row)
	if result.Error != nil {
		return row, false, fmt.Errorf("find practice session: %w", result.Error)
	}
	return row, result.RowsAffected == 1, nil
}

func (PracticeSessionRepository) Active(ctx context.Context, tx *gorm.DB, menu string) (bool, error) {
	if err := checkTx(ctx, tx); err != nil {
		return false, err
	}
	var row model.PracticeMenu
	result := tx.WithContext(ctx).Select("id").Where("id = ? AND is_active", menu).Find(&row)
	if result.Error != nil {
		return false, fmt.Errorf("check practice menu: %w", result.Error)
	}
	return result.RowsAffected == 1, nil
}

func (PracticeSessionRepository) Insert(ctx context.Context, tx *gorm.DB, owner uuid.UUID, input model.PracticeSession) (model.PracticeSession, bool, error) {
	var row model.PracticeSession
	if err := checkUserTx(ctx, tx, owner); err != nil {
		return row, false, err
	}
	result := tx.WithContext(ctx).Raw(`INSERT INTO leadbass.practice_sessions
   (user_id, id, practice_menu_id, bpm, duration_seconds, status, started_at, ended_at)
   SELECT ?, ?, id, ?, ?, ?, ?, ? FROM leadbass.practice_menus WHERE id = ? AND is_active
   ON CONFLICT (user_id, id) DO NOTHING RETURNING `+sessionColumns,
		owner, input.ID, input.BPM, input.DurationSeconds, input.Status, input.StartedAt, input.EndedAt, input.PracticeMenuID).Find(&row)
	if result.Error != nil {
		return row, false, fmt.Errorf("insert practice session: %w", result.Error)
	}
	return row, result.RowsAffected == 1, nil
}

func (PracticeSessionRepository) List(ctx context.Context, tx *gorm.DB, owner uuid.UUID, menu string, before *SessionBoundary, limit int) ([]model.PracticeSession, error) {
	if err := checkUserTx(ctx, tx, owner); err != nil {
		return nil, err
	}
	query := tx.WithContext(ctx).Select(sessionColumns).Where("user_id = ?", owner)
	if menu != "" {
		query = query.Where("practice_menu_id = ?", menu)
	}
	if before != nil {
		query = query.Where("(started_at, id) < (?, ?)", before.StartedAt, before.ID)
	}
	var rows []model.PracticeSession
	if err := query.Order("started_at DESC, id DESC").Limit(limit + 1).Find(&rows).Error; err != nil {
		return nil, fmt.Errorf("list practice sessions: %w", err)
	}
	return rows, nil
}
