package service

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/Fukui131/LeadBass/backend/internal/database"
	"github.com/Fukui131/LeadBass/backend/internal/repository"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

var (
	ErrMissingActor   = errors.New("verified user UUID required")
	ErrRecordRequired = errors.New("first save requires a user record")
)

type userRepository interface {
	Exists(context.Context, *gorm.DB, uuid.UUID) (bool, error)
	EnsureExists(context.Context, *gorm.DB, uuid.UUID) (bool, error)
	HasRecords(context.Context, *gorm.DB, uuid.UUID) (bool, error)
}

type UserService struct {
	users       userRepository
	transaction func(context.Context, uuid.UUID, func(*gorm.DB) error, ...*sql.TxOptions) error
}

func NewUserService(db *gorm.DB) *UserService {
	return &UserService{
		users: repository.UserRepository{},
		transaction: func(ctx context.Context, id uuid.UUID, fn func(*gorm.DB) error, opts ...*sql.TxOptions) error {
			return database.WithUserTransaction(ctx, db, id, fn, opts...)
		},
	}
}

// Exists checks the verified actor only. Absence is normal before the first save.
func (s *UserService) Exists(ctx context.Context, actor uuid.UUID) (bool, error) {
	if actor == uuid.Nil {
		return false, ErrMissingActor
	}
	if err := ctx.Err(); err != nil {
		return false, err
	}
	var exists bool
	err := s.transaction(ctx, actor, func(tx *gorm.DB) error {
		var err error
		exists, err = s.users.Exists(ctx, tx, actor)
		return err
	}, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return false, fmt.Errorf("read user: %w", err)
	}
	return exists, nil
}

// WithRecordSave is for progress and practice writes only. Pass the verified
// actor, never a request field. Both callbacks must use only tx and the supplied
// owner. Optional DB validation runs before initialization, in the same scope.
func (s *UserService) WithRecordSave(ctx context.Context, actor uuid.UUID, validate, save func(tx *gorm.DB, owner uuid.UUID) error) error {
	if actor == uuid.Nil {
		return ErrMissingActor
	}
	if save == nil {
		return ErrRecordRequired
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	err := s.transaction(ctx, actor, func(tx *gorm.DB) error {
		if validate != nil {
			if err := validate(tx, actor); err != nil {
				return err
			}
			if err := ctx.Err(); err != nil {
				return err
			}
		}
		created, err := s.users.EnsureExists(ctx, tx, actor)
		if err != nil {
			return err
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := save(tx, actor); err != nil {
			return err
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if created {
			found, err := s.users.HasRecords(ctx, tx, actor)
			if err != nil {
				return err
			}
			if !found {
				return ErrRecordRequired
			}
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("save user record: %w", err)
	}
	return nil
}
