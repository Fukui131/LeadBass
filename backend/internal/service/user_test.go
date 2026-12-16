package service

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"testing"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

type testUsers struct {
	step func(string, context.Context, *gorm.DB, uuid.UUID) error
}

func (r testUsers) Exists(ctx context.Context, tx *gorm.DB, id uuid.UUID) (bool, error) {
	return true, r.step("read", ctx, tx, id)
}

func (r testUsers) EnsureExists(ctx context.Context, tx *gorm.DB, id uuid.UUID) (bool, error) {
	return true, r.step("init", ctx, tx, id)
}

func (r testUsers) HasRecords(ctx context.Context, tx *gorm.DB, id uuid.UUID) (bool, error) {
	return true, r.step("check", ctx, tx, id)
}

func TestUserService(t *testing.T) {
	for _, tc := range []struct{ name, fail, steps string }{
		{"read", "", "begin scope read commit"},
		{"read error", "read", "begin scope read"},
		{"success", "", "begin scope validate init save check commit"},
		{"begin error", "begin", "begin"},
		{"setting error", "scope", "begin scope"},
		{"validation error", "validate", "begin scope validate"},
		{"init error", "init", "begin scope validate init"},
		{"save error", "save", "begin scope validate init save"},
		{"postcondition error", "check", "begin scope validate init save check"},
		{"commit error", "commit", "begin scope validate init save check commit"},
		{"cancel after init", "cancel", "begin scope validate init"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			tx := &gorm.DB{}
			actor := uuid.New()
			failure := errors.New("test failure")
			var steps []string
			step := func(name string, c context.Context, db *gorm.DB, id uuid.UUID) error {
				if ctx != c || tx != db || id != actor {
					t.Fatal("wrong context, transaction or owner")
				}
				steps = append(steps, name)
				if tc.fail == name {
					return failure
				}
				if tc.fail == "cancel" && name == "init" {
					cancel()
				}
				return nil
			}
			read := strings.HasPrefix(tc.name, "read")
			transaction := func(c context.Context, id uuid.UUID, fn func(*gorm.DB) error, opts ...*sql.TxOptions) error {
				if read != (len(opts) == 1 && opts[0].ReadOnly) {
					t.Fatal("unexpected read-only mode")
				}
				for _, name := range []string{"begin", "scope"} {
					if err := step(name, c, tx, id); err != nil {
						return err
					}
				}
				if err := fn(tx); err != nil {
					return err
				}
				return step("commit", c, tx, id)
			}
			s := UserService{users: testUsers{step}, transaction: transaction}
			var err error
			if read {
				var ok bool
				ok, err = s.Exists(ctx, actor)
				if ok != (tc.fail == "") {
					t.Fatal("incorrect existence result")
				}
			} else {
				err = s.WithRecordSave(ctx, actor,
					func(db *gorm.DB, id uuid.UUID) error { return step("validate", ctx, db, id) },
					func(db *gorm.DB, id uuid.UUID) error { return step("save", ctx, db, id) })
			}
			want := failure
			switch tc.fail {
			case "":
				want = nil
			case "cancel":
				want = context.Canceled
			}
			if !errors.Is(err, want) || strings.Join(steps, " ") != tc.steps {
				t.Fatalf("steps %v, error %v", steps, err)
			}
		})
	}
}

func TestUserServiceRejectsBeforeTransaction(t *testing.T) {
	s := UserService{}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	save := func(*gorm.DB, uuid.UUID) error { t.Fatal("unexpected write"); return nil }
	for _, tc := range []struct {
		ctx   context.Context
		actor uuid.UUID
		want  error
	}{
		{t.Context(), uuid.Nil, ErrMissingActor}, {ctx, uuid.New(), context.Canceled},
	} {
		if _, err := s.Exists(tc.ctx, tc.actor); !errors.Is(err, tc.want) {
			t.Fatal(err)
		}
		if err := s.WithRecordSave(tc.ctx, tc.actor, nil, save); !errors.Is(err, tc.want) {
			t.Fatal(err)
		}
	}
	if err := s.WithRecordSave(t.Context(), uuid.New(), nil, nil); !errors.Is(err, ErrRecordRequired) {
		t.Fatal(err)
	}
}
