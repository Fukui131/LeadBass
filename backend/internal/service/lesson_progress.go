package service

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/Fukui131/LeadBass/backend/internal/model"
	"github.com/Fukui131/LeadBass/backend/internal/repository"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

var (
	ErrInvalidLesson  = errors.New("invalid lesson ID")
	ErrLessonNotFound = errors.New("lesson not found")
)

type progressRepository interface {
	List(context.Context, *gorm.DB, uuid.UUID) ([]model.LessonProgress, error)
	Find(context.Context, *gorm.DB, uuid.UUID, int32) (model.LessonProgress, bool, error)
	Active(context.Context, *gorm.DB, int32) (bool, error)
	InsertCompleted(context.Context, *gorm.DB, uuid.UUID, int32) (model.LessonProgress, bool, error)
}

type LessonProgressService struct {
	users   *UserService
	records progressRepository
}

func NewLessonProgressService(users *UserService) *LessonProgressService {
	return &LessonProgressService{users: users, records: repository.LessonProgressRepository{}}
}

func (s *LessonProgressService) List(ctx context.Context, actor uuid.UUID) ([]model.LessonProgress, error) {
	if actor == uuid.Nil {
		return nil, ErrMissingActor
	}
	var items []model.LessonProgress
	err := s.users.transaction(ctx, actor, func(tx *gorm.DB) error {
		var err error
		items, err = s.records.List(ctx, tx, actor)
		return err
	}, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return nil, fmt.Errorf("read progress: %w", err)
	}
	return items, nil
}

// Complete returns the committed record and whether this call created it.
func (s *LessonProgressService) Complete(ctx context.Context, actor uuid.UUID, lesson int32) (model.LessonProgress, bool, error) {
	var item model.LessonProgress
	if lesson < 1 {
		return item, false, ErrInvalidLesson
	}
	var found, created bool
	validate := func(tx *gorm.DB, owner uuid.UUID) error {
		var err error
		item, found, err = s.records.Find(ctx, tx, owner, lesson)
		if err != nil || found {
			return err
		}
		active, err := s.records.Active(ctx, tx, lesson)
		if err != nil {
			return err
		}
		if !active {
			return ErrLessonNotFound
		}
		return nil
	}
	save := func(tx *gorm.DB, owner uuid.UUID) error {
		if found {
			return nil
		}
		var err error
		item, created, err = s.records.InsertCompleted(ctx, tx, owner, lesson)
		if err != nil || created {
			return err
		}
		// READ COMMITTED needs another statement to see the concurrent winner.
		item, found, err = s.records.Find(ctx, tx, owner, lesson)
		if err != nil {
			return err
		}
		if !found {
			return ErrLessonNotFound
		}
		return nil
	}
	if err := s.users.WithRecordSave(ctx, actor, validate, save); err != nil {
		return model.LessonProgress{}, false, err
	}
	return item, created, nil
}
