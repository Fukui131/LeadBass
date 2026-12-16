package service

import (
	"context"
	"database/sql"
	"errors"
	"testing"
	"time"

	"github.com/Fukui131/LeadBass/backend/internal/model"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

type testProgress struct {
	result model.LessonProgress
	mode   string
	reads  int
	err    error
}

func (p *testProgress) List(context.Context, *gorm.DB, uuid.UUID) ([]model.LessonProgress, error) {
	if p.mode == "empty" {
		return nil, nil
	}
	return []model.LessonProgress{p.result}, nil
}
func (p *testProgress) Find(context.Context, *gorm.DB, uuid.UUID, int32) (model.LessonProgress, bool, error) {
	p.reads++
	return p.result, p.mode == "replay" || p.mode == "race" && p.reads > 1, nil
}
func (p *testProgress) Active(context.Context, *gorm.DB, int32) (bool, error) {
	if p.mode == "replay" {
		return false, errors.New("checked activity before replay")
	}
	return p.mode != "inactive", nil
}
func (p *testProgress) InsertCompleted(context.Context, *gorm.DB, uuid.UUID, int32) (model.LessonProgress, bool, error) {
	if p.mode == "insert error" {
		return model.LessonProgress{}, false, p.err
	}
	return p.result, p.mode == "created" || p.mode == "commit error", nil
}

func TestLessonProgressService(t *testing.T) {
	failure := errors.New("failure")
	for _, tc := range []struct {
		mode string
		want error
	}{
		{"created", nil}, {"replay", nil}, {"race", nil}, {"inactive", ErrLessonNotFound}, {"disabled during save", ErrLessonNotFound},
		{"insert error", failure}, {"commit error", failure}, {"init error", failure}, {"canceled", context.Canceled},
	} {
		t.Run(tc.mode, func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			if tc.mode == "canceled" {
				cancel()
			}
			p := &testProgress{result: model.LessonProgress{LessonID: 8, CompletedAt: time.Now()}, mode: tc.mode, err: failure}
			id := uuid.New()
			var initialized bool
			users := &UserService{
				users: testUsers{func(step string, _ context.Context, _ *gorm.DB, actor uuid.UUID) error {
					if step == "init" {
						initialized = true
					}
					if tc.mode == "init error" {
						return failure
					}
					return nil
				}},
				transaction: func(_ context.Context, actor uuid.UUID, fn func(*gorm.DB) error, opts ...*sql.TxOptions) error {
					if actor != id {
						t.Fatal("wrong owner")
					}
					if err := fn(&gorm.DB{}); err != nil {
						return err
					}
					if tc.mode == "commit error" {
						return failure
					}
					return nil
				},
			}
			s := LessonProgressService{users: users, records: p}
			row, created, err := s.Complete(ctx, id, 8)
			if !errors.Is(err, tc.want) || created != (tc.mode == "created") || initialized != (tc.mode != "inactive" && tc.mode != "canceled") {
				t.Fatalf("created=%t init=%t err=%v", created, initialized, err)
			}
			if err == nil && row != p.result || err != nil && row != (model.LessonProgress{}) {
				t.Fatal("unexpected result")
			}
		})
	}
}

func TestProgressReadOnly(t *testing.T) {
	users := &UserService{transaction: func(_ context.Context, _ uuid.UUID, fn func(*gorm.DB) error, opts ...*sql.TxOptions) error {
		if len(opts) != 1 || !opts[0].ReadOnly {
			t.Fatal("expected read-only")
		}
		return fn(&gorm.DB{})
	}}
	p := &testProgress{mode: "empty"}
	s := LessonProgressService{users: users, records: p}
	if _, err := s.List(t.Context(), uuid.Nil); !errors.Is(err, ErrMissingActor) {
		t.Fatal(err)
	}
	if _, _, err := s.Complete(t.Context(), uuid.New(), 0); !errors.Is(err, ErrInvalidLesson) {
		t.Fatal(err)
	}
	if _, _, err := s.Complete(t.Context(), uuid.Nil, 1); !errors.Is(err, ErrMissingActor) {
		t.Fatal(err)
	}
	for n := range 2 {
		rows, err := s.List(t.Context(), uuid.New())
		if len(rows) != n || err != nil {
			t.Fatal("read failed", err)
		}
		p.mode = "existing"
	}
}
