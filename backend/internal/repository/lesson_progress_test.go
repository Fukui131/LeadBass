package repository

import (
	"database/sql"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

func TestProgressSQL(t *testing.T) {
	db, err := gorm.Open(postgres.Open("host=localhost dbname=leadbass_test sslmode=disable"), &gorm.Config{DryRun: true, DisableAutomaticPing: true})
	if err != nil {
		t.Fatal(err)
	}
	pool, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	r := LessonProgressRepository{}
	id := uuid.New()
	ctx := t.Context()
	if _, err := r.List(ctx, db, id); !errors.Is(err, gorm.ErrInvalidTransaction) {
		t.Fatal("pool accepted")
	}
	tx := &sql.Tx{}
	db.Statement.ConnPool = tx
	const lesson = int32(8)
	want := []struct {
		sql  string
		args []any
	}{
		{`SELECT lesson_id, completed_at FROM "leadbass"."lesson_progress" WHERE user_id = $1 ORDER BY lesson_id ASC`, []any{id}},
		{`SELECT lesson_id, completed_at FROM "leadbass"."lesson_progress" WHERE user_id = $1 AND lesson_id = $2`, []any{id, lesson}},
		{`SELECT "id" FROM "leadbass"."lessons" WHERE id = $1 AND is_active`, []any{lesson}},
		{`INSERT INTO leadbass.lesson_progress (user_id, lesson_id) SELECT $1, id FROM leadbass.lessons WHERE id = $2 AND is_active ON CONFLICT (user_id, lesson_id) DO NOTHING RETURNING lesson_id, completed_at`, []any{id, lesson}},
	}
	if err := db.Callback().Query().After("gorm:query").Register("test:sql", func(op *gorm.DB) {
		s := op.Statement
		sql := strings.Join(strings.Fields(s.SQL.String()), " ")
		if len(want) == 0 || sql != want[0].sql || s.ConnPool != tx || !slices.Equal(s.Vars, want[0].args) {
			t.Fatalf("unexpected SQL or bindings: %s", sql)
		}
		want = want[1:]
		op.RowsAffected = 1
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := r.List(ctx, db, id); err != nil {
		t.Fatal(err)
	}
	if _, ok, err := r.Find(ctx, db, id, lesson); err != nil || !ok {
		t.Fatal("lookup failed", err)
	}
	if ok, err := r.Active(ctx, db, lesson); err != nil || !ok {
		t.Fatal("master failed", err)
	}
	if _, created, err := r.InsertCompleted(ctx, db, id, lesson); err != nil || !created {
		t.Fatal("insert failed", err)
	}
	if len(want) != 0 {
		t.Fatal("missing SQL")
	}
}
