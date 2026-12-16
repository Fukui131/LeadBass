//go:build integration

package database_test

import (
	"context"
	"database/sql"
	"errors"
	"testing"
	"time"

	"github.com/Fukui131/LeadBass/backend/internal/database"
	"github.com/Fukui131/LeadBass/backend/internal/model"
	"github.com/Fukui131/LeadBass/backend/internal/repository"
	"github.com/Fukui131/LeadBass/backend/internal/service"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

// Minimal fixture writes only. No lesson or practice API is involved.
func saveLesson(lesson int32) func(*gorm.DB, uuid.UUID) error {
	return func(tx *gorm.DB, id uuid.UUID) error {
		return tx.Create(&model.LessonProgress{UserID: id, LessonID: lesson}).Error
	}
}

func assertRecords(t *testing.T, owner *gorm.DB, id uuid.UUID, users, lessons, sessions int) {
	t.Helper()
	check(t, owner, `SELECT (SELECT count(*) FROM leadbass.users WHERE id=?)=?
 AND (SELECT count(*) FROM leadbass.lesson_progress WHERE user_id=?)=?
 AND (SELECT count(*) FROM leadbass.practice_sessions WHERE user_id=?)=?`, id, users, id, lessons, id, sessions)
}

func TestUserFirstSave(t *testing.T) {
	api, owner := connections(t)
	a, b := fixture(t, owner), fixture(t, owner)
	ctx := t.Context()
	users := service.NewUserService(api)
	repo := repository.UserRepository{}
	exists := func(id uuid.UUID, want bool) {
		t.Helper()
		got, err := users.Exists(ctx, id)
		must(t, err)
		if got != want {
			t.Fatalf("exists = %v, want %v", got, want)
		}
	}
	exists(a, false)
	must(t, database.WithUserTransaction(ctx, api, a, func(tx *gorm.DB) error {
		found, err := repo.Exists(ctx, tx, a)
		if err != nil {
			return err
		}
		if found {
			return errors.New("unexpected initial user")
		}
		check(t, tx, `SELECT NOT EXISTS(SELECT 1 FROM leadbass.lesson_progress WHERE user_id=?)
 AND NOT EXISTS(SELECT 1 FROM leadbass.practice_sessions WHERE user_id=?)`, a, a)
		return nil
	}, &sql.TxOptions{ReadOnly: true}))
	assertRecords(t, owner, a, 0, 0, 0)
	validate := func(tx *gorm.DB, id uuid.UUID) error {
		check(t, tx, `SELECT current_user='leadbass_api' AND current_setting('leadbass.user_id')::uuid=?
 AND NOT EXISTS(SELECT id FROM leadbass.users WHERE id=?)
 AND EXISTS(SELECT 1 FROM leadbass.lessons WHERE id=1 AND is_active)`, a, id)
		return nil
	}
	must(t, users.WithRecordSave(ctx, a, validate, saveLesson(1)))
	exists(a, true)
	exists(b, false)
	assertRecords(t, owner, a, 1, 1, 0)
	var created time.Time
	must(t, owner.Raw("SELECT created_at FROM leadbass.users WHERE id=?", a).Row().Scan(&created))
	must(t, users.WithRecordSave(ctx, a, nil, saveLesson(2)))
	check(t, owner, "SELECT created_at=? FROM leadbass.users WHERE id=?", created, a)
	must(t, users.WithRecordSave(ctx, b, nil, func(tx *gorm.DB, id uuid.UUID) error {
		record := practice(id)
		return tx.Create(&record).Error
	}))
	exists(b, true)
	assertRecords(t, owner, a, 1, 2, 0)
	assertRecords(t, owner, b, 1, 0, 1)
	if err := users.WithRecordSave(ctx, uuid.Nil, nil, saveLesson(3)); !errors.Is(err, service.ErrMissingActor) {
		t.Fatal("zero actor accepted")
	}
}

func TestUserRollback(t *testing.T) {
	api, owner := connections(t)
	users := service.NewUserService(api)
	rejected := errors.New("record rejected")
	for _, mode := range []string{"empty", "validation", "lesson", "practice", "after insert", "cancel"} {
		t.Run(mode, func(t *testing.T) {
			id := fixture(t, owner)
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			err := users.WithRecordSave(ctx, id, func(tx *gorm.DB, actor uuid.UUID) error {
				if mode == "validation" {
					return rejected
				}
				return nil
			}, func(tx *gorm.DB, actor uuid.UUID) error {
				check(t, tx, "SELECT EXISTS(SELECT id FROM leadbass.users WHERE id=?)", actor)
				switch mode {
				case "validation":
					t.Fatal("write after rejection")
				case "empty":
					return nil
				case "lesson":
					return saveLesson(99)(tx, actor)
				case "practice":
					s := practice(actor)
					s.DurationSeconds = 0
					return tx.Create(&s).Error
				}
				if err := saveLesson(1)(tx, actor); err != nil {
					return err
				}
				if mode == "cancel" {
					cancel()
					return nil
				}
				return rejected
			})
			switch mode {
			case "lesson":
				state(t, err, "23503")
			case "practice":
				state(t, err, "23514")
			case "empty":
				if !errors.Is(err, service.ErrRecordRequired) {
					t.Fatal(err)
				}
			case "cancel":
				if !errors.Is(err, context.Canceled) {
					t.Fatal(err)
				}
			default:
				if !errors.Is(err, rejected) {
					t.Fatal(err)
				}
			}
			assertRecords(t, owner, id, 0, 0, 0)
		})
	}

	id := fixture(t, owner)
	ctx := t.Context()
	record := practice(id)
	must(t, users.WithRecordSave(ctx, id, nil, saveLesson(1)))
	must(t, users.WithRecordSave(ctx, id, nil, func(tx *gorm.DB, _ uuid.UUID) error { return tx.Create(&record).Error }))
	var created, completed time.Time
	must(t, owner.Raw(`SELECT u.created_at,p.completed_at FROM leadbass.users u
 JOIN leadbass.lesson_progress p ON p.user_id=u.id WHERE u.id=? AND p.lesson_id=1`, id).Row().Scan(&created, &completed))
	err := users.WithRecordSave(ctx, id, nil, func(tx *gorm.DB, actor uuid.UUID) error {
		if err := saveLesson(2)(tx, actor); err != nil {
			return err
		}
		return saveLesson(99)(tx, actor)
	})
	state(t, err, "23503")
	assertRecords(t, owner, id, 1, 1, 1)
	check(t, owner, `SELECT u.created_at=? AND p.completed_at=? AND s.created_at=? AND s.bpm=60
 FROM leadbass.users u JOIN leadbass.lesson_progress p ON p.user_id=u.id
 JOIN leadbass.practice_sessions s ON s.user_id=u.id WHERE u.id=? AND p.lesson_id=1 AND s.id=?`,
		created, completed, record.CreatedAt, id, record.ID)
}

func TestUserRepositoryRLSAndReuse(t *testing.T) {
	api, owner := connections(t)
	ctx := t.Context()
	pool, err := api.DB()
	must(t, err)
	pool.SetMaxOpenConns(1)
	var pid int
	must(t, api.Raw("SELECT pg_backend_pid()").Row().Scan(&pid))
	clean := func() {
		t.Helper()
		check(t, api, `SELECT pg_backend_pid()=? AND NULLIF(current_setting('leadbass.user_id',true),'') IS NULL
 AND NOT EXISTS(SELECT id FROM leadbass.users)`, pid)
	}
	a, b := fixture(t, owner), fixture(t, owner)
	users := service.NewUserService(api)
	repo := repository.UserRepository{}
	must(t, users.WithRecordSave(ctx, a, nil, saveLesson(1)))
	clean()
	must(t, users.WithRecordSave(ctx, b, nil, saveLesson(2)))
	clean()
	state(t, users.WithRecordSave(ctx, a, nil, saveLesson(99)), "23503")
	clean()
	must(t, database.WithUserTransaction(ctx, api, a, func(tx *gorm.DB) error {
		for _, id := range []uuid.UUID{a, b} {
			found, err := repo.Exists(ctx, tx, id)
			if err != nil {
				return err
			}
			if found != (id == a) {
				return errors.New("unexpected visibility")
			}
		}
		return nil
	}))
	clean()
	for _, op := range []func(*gorm.DB) error{
		func(tx *gorm.DB) error { _, err := repo.EnsureExists(ctx, tx, b); return err },
		func(tx *gorm.DB) error { return tx.Exec("SELECT created_at FROM leadbass.users WHERE id=?", a).Error },
		func(tx *gorm.DB) error {
			return tx.Exec("INSERT INTO leadbass.users(id,created_at) VALUES (?,now())", a).Error
		},
	} {
		state(t, database.WithUserTransaction(ctx, api, a, op), "42501")
		clean()
	}
	state(t, api.Transaction(func(tx *gorm.DB) error {
		_, err := repo.EnsureExists(ctx, tx, fixture(t, owner))
		return err
	}), "42501")
	clean()
	canceled, cancel := context.WithCancel(ctx)
	defer cancel()
	err = users.WithRecordSave(canceled, a, nil, func(tx *gorm.DB, actor uuid.UUID) error {
		if err := saveLesson(3)(tx, actor); err != nil {
			return err
		}
		cancel()
		return nil
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	// database/sql may discard the canceled connection.
	must(t, users.WithRecordSave(ctx, b, nil, saveLesson(3)))
	check(t, api, "SELECT NULLIF(current_setting('leadbass.user_id',true),'') IS NULL")
	assertRecords(t, owner, a, 1, 1, 0)
	assertRecords(t, owner, b, 1, 2, 0)
}

func TestUserTransactionFailure(t *testing.T) {
	api, owner := connections(t)
	id := fixture(t, owner)
	users := service.NewUserService(api)
	unexpected := func(*gorm.DB, uuid.UUID) error {
		t.Fatal("business callback after transaction failure")
		return nil
	}
	// Use a read-only setting on this handle to force set_config to fail.
	must(t, api.Callback().Row().Before("gorm:row").Register("test:invalid_setting", func(tx *gorm.DB) {
		tx.Statement.SQL.Reset()
		tx.Statement.SQL.WriteString("SELECT set_config('server_version',$1,true)")
	}))
	state(t, users.WithRecordSave(t.Context(), id, unexpected, unexpected), "55P02")
	pool, err := api.DB()
	must(t, err)
	must(t, pool.Close())
	if err := users.WithRecordSave(t.Context(), id, unexpected, unexpected); err == nil {
		t.Fatal("transaction on closed pool succeeded")
	}
	assertRecords(t, owner, id, 0, 0, 0)
}

func TestUserConcurrentSaves(t *testing.T) {
	api, owner := connections(t)
	users := service.NewUserService(api)
	a, b, c := fixture(t, owner), fixture(t, owner), fixture(t, owner)
	ids := []uuid.UUID{a, b, a, c, b, a, c, a}
	rejected := errors.New("rejected after insert")
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	ready := make(chan struct{}, len(ids))
	start := make(chan struct{})
	done := make(chan error, len(ids))
	for i, id := range ids {
		go func() {
			// Hold all eight transactions after setting their local UUID and before the first INSERT.
			err := users.WithRecordSave(ctx, id, func(tx *gorm.DB, actor uuid.UUID) error {
				ready <- struct{}{}
				select {
				case <-start:
					return nil
				case <-ctx.Done():
					return ctx.Err()
				}
			}, func(tx *gorm.DB, actor uuid.UUID) error {
				if err := saveLesson(int32(i+1))(tx, actor); err != nil {
					return err
				}
				if i == 2 || id == c {
					return rejected
				}
				return nil
			})
			if i == 2 || id == c {
				if errors.Is(err, rejected) {
					err = nil
				} else if err == nil {
					err = errors.New("expected rollback")
				}
			}
			done <- err
		}()
	}
	for range ids {
		select {
		case <-ready:
		case err := <-done:
			t.Fatal("transaction failed before barrier", err)
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		}
	}
	close(start)
	for range ids {
		select {
		case err := <-done:
			if err != nil {
				t.Error(err)
			}
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		}
	}
	assertRecords(t, owner, a, 1, 3, 0)
	assertRecords(t, owner, b, 1, 2, 0)
	assertRecords(t, owner, c, 0, 0, 0)
	for i, id := range ids {
		if i == 2 || id == c {
			continue
		}
		check(t, owner, "SELECT EXISTS(SELECT 1 FROM leadbass.lesson_progress WHERE user_id=? AND lesson_id=?)", id, i+1)
	}
}
