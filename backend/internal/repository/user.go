package repository

import (
	"context"
	"errors"
	"fmt"

	"github.com/Fukui131/LeadBass/backend/internal/model"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

// UserRepository only operates inside the caller's user transaction.
type UserRepository struct{}

func checkUserTx(ctx context.Context, tx *gorm.DB, id uuid.UUID) error {
	if id == uuid.Nil {
		return errors.New("missing user UUID")
	}
	return checkTx(ctx, tx)
}

func checkTx(ctx context.Context, tx *gorm.DB) error {
	if tx == nil || tx.Statement == nil {
		return gorm.ErrInvalidTransaction
	}
	if _, ok := tx.Statement.ConnPool.(gorm.TxCommitter); !ok {
		return gorm.ErrInvalidTransaction
	}
	return ctx.Err()
}

func (UserRepository) Exists(ctx context.Context, tx *gorm.DB, id uuid.UUID) (bool, error) {
	if err := checkUserTx(ctx, tx, id); err != nil {
		return false, err
	}
	result := tx.WithContext(ctx).Select("id").Where("id = ?", id).Find(&model.User{})
	if result.Error != nil {
		return false, fmt.Errorf("check user: %w", result.Error)
	}
	return result.RowsAffected != 0, nil
}

// EnsureExists reports whether this transaction inserted the parent row.
// The caller must save a record in the same transaction before committing.
func (UserRepository) EnsureExists(ctx context.Context, tx *gorm.DB, id uuid.UUID) (bool, error) {
	if err := checkUserTx(ctx, tx, id); err != nil {
		return false, err
	}
	result := tx.WithContext(ctx).Exec("INSERT INTO leadbass.users (id) VALUES (?) ON CONFLICT (id) DO NOTHING", id)
	if result.Error != nil {
		return false, fmt.Errorf("initialize user: %w", result.Error)
	}
	return result.RowsAffected == 1, nil
}

// HasRecords guards against committing a newly inserted user after an empty save.
func (UserRepository) HasRecords(ctx context.Context, tx *gorm.DB, id uuid.UUID) (bool, error) {
	if err := checkUserTx(ctx, tx, id); err != nil {
		return false, err
	}
	var found bool
	err := tx.WithContext(ctx).Raw(`
		SELECT EXISTS (SELECT 1 FROM leadbass.lesson_progress WHERE user_id = ?)
		    OR EXISTS (SELECT 1 FROM leadbass.practice_sessions WHERE user_id = ?)`, id, id).Row().Scan(&found)
	if err != nil {
		return false, fmt.Errorf("check first user record: %w", err)
	}
	return found, nil
}
