package repository

import (
	"database/sql"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Fukui131/LeadBass/backend/internal/model"
	"github.com/google/uuid"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

func TestSessionSQL(t *testing.T) {
	db, err := gorm.Open(postgres.Open("host=localhost dbname=leadbass_test sslmode=disable"), &gorm.Config{DryRun: true, DisableAutomaticPing: true})
	if err != nil {
		t.Fatal(err)
	}
	pool, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	r := PracticeSessionRepository{}
	owner, id := uuid.New(), uuid.New()
	ctx := t.Context()
	if _, err := r.List(ctx, db, owner, "", nil, 20); !errors.Is(err, gorm.ErrInvalidTransaction) {
		t.Fatal("pool accepted")
	}
	tx := &sql.Tx{}
	db.Statement.ConnPool = tx
	at := time.Now().Truncate(time.Millisecond)
	input := model.PracticeSession{UserID: uuid.New(), ID: id, PracticeMenuID: "first", BPM: 30, DurationSeconds: 1, Status: "completed", StartedAt: at, EndedAt: at.Add(time.Second)}
	const fields = "id, practice_menu_id, bpm, duration_seconds, status, started_at, ended_at, created_at"
	const sel = `SELECT ` + fields + ` FROM "leadbass"."practice_sessions" WHERE user_id = $1`
	want := []struct {
		sql  string
		args []any
	}{
		{sel + " ORDER BY started_at DESC, id DESC LIMIT $2", []any{owner, 21}},
		{sel + " AND practice_menu_id = $2 AND (started_at, id) < ($3, $4) ORDER BY started_at DESC, id DESC LIMIT $5", []any{owner, "first", at, id, 101}},
		{sel + " AND id = $2", []any{owner, id}},
		{`SELECT "id" FROM "leadbass"."practice_menus" WHERE id = $1 AND is_active`, []any{"first"}},
		{"INSERT INTO leadbass.practice_sessions (user_id, id, practice_menu_id, bpm, duration_seconds, status, started_at, ended_at) SELECT $1, $2, id, $3, $4, $5, $6, $7 FROM leadbass.practice_menus WHERE id = $8 AND is_active ON CONFLICT (user_id, id) DO NOTHING RETURNING " + fields, []any{owner, id, input.BPM, input.DurationSeconds, input.Status, at, input.EndedAt, "first"}},
	}
	failure := errors.New("test DB failure")
	if err := db.Callback().Query().After("gorm:query").Register("test:session", func(op *gorm.DB) {
		if len(want) == 0 {
			op.AddError(failure)
			return
		}
		s := op.Statement
		sql := strings.Join(strings.Fields(s.SQL.String()), " ")
		if sql != want[0].sql || s.ConnPool != tx || !slices.Equal(s.Vars, want[0].args) {
			t.Fatalf("unexpected SQL or bindings: %s", sql)
		}
		want = want[1:]
		op.RowsAffected = 1
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := r.List(ctx, db, owner, "", nil, 20); err != nil {
		t.Fatal(err)
	}
	if _, err := r.List(ctx, db, owner, "first", &SessionBoundary{at, id}, 100); err != nil {
		t.Fatal(err)
	}
	if _, ok, err := r.Find(ctx, db, owner, id); err != nil || !ok {
		t.Fatal("lookup failed", err)
	}
	if ok, err := r.Active(ctx, db, "first"); err != nil || !ok {
		t.Fatal("master failed", err)
	}
	if _, created, err := r.Insert(ctx, db, owner, input); err != nil || !created {
		t.Fatal("insert failed", err)
	}
	if _, created, err := r.Insert(ctx, db, owner, input); created || !errors.Is(err, failure) {
		t.Fatal("DB failure lost")
	}
}
