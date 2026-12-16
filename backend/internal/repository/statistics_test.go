package repository

import (
	"database/sql"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

func TestStatisticsSQL(t *testing.T) {
	db, err := gorm.Open(postgres.Open("host=localhost dbname=leadbass_test sslmode=disable"), &gorm.Config{DryRun: true, DisableAutomaticPing: true})
	if err != nil {
		t.Fatal(err)
	}
	pool, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	actor := uuid.New()
	r := StatisticsRepository{}
	ctx := t.Context()
	now := time.Unix(100, 0).UTC()
	period := PracticeRange{From: now.Add(-time.Hour), To: now, Menu: "walk"}
	if _, err := r.Days(ctx, db, actor, "UTC", now, nil); !errors.Is(err, gorm.ErrInvalidTransaction) {
		t.Fatal("accepted pool")
	}
	tx := &sql.Tx{}
	db.Statement.ConnPool = tx
	failure := errors.New("private")
	const projection = "SELECT timezone($1, started_at)::date AS day, coalesce(sum(duration_seconds), 0) AS seconds, count(*) AS sessions"
	const source = ` FROM "leadbass"."practice_sessions" WHERE user_id = $2 AND started_at <= $3`
	want := []struct {
		text string
		args []any
	}{
		{`SELECT count(lessons.id) AS active, count(p.lesson_id) AS completed FROM "leadbass"."lessons" LEFT JOIN leadbass.lesson_progress AS p ON p.lesson_id = lessons.id AND p.user_id = $1 WHERE lessons.is_active`, []any{actor}},
		{projection + source + ` GROUP BY "day"`, []any{"UTC", actor, now}},
		{projection + ", practice_menu_id AS menu" + ` FROM "leadbass"."practice_sessions" WHERE (user_id = $2 AND started_at <= $3) AND (started_at >= $4 AND started_at < $5) AND practice_menu_id = $6 GROUP BY "day","practice_menu_id"`, []any{"Asia/Tokyo", actor, now, period.From, period.To, period.Menu}},
	}
	err = db.Callback().Query().After("gorm:query").Register("test:stats", func(op *gorm.DB) {
		if len(want) == 0 {
			op.AddError(failure)
			return
		}
		s := op.Statement
		got := strings.Join(strings.Fields(s.SQL.String()), " ")
		if s.ConnPool != tx || got != want[0].text || !slices.Equal(s.Vars, want[0].args) {
			t.Fatalf("unexpected statistics SQL or bindings: %s", got)
		}
		want = want[1:]
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := r.Lessons(ctx, db, actor); err != nil {
		t.Fatal(err)
	}
	if _, err := r.Days(ctx, db, actor, "UTC", now, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := r.Days(ctx, db, actor, "Asia/Tokyo", now, &period); err != nil {
		t.Fatal(err)
	}
	if _, err := r.Days(ctx, db, actor, "UTC", now, nil); !errors.Is(err, failure) {
		t.Fatal("lost DB error")
	}
	if _, err := r.Lessons(ctx, db, actor); !errors.Is(err, failure) {
		t.Fatal("lost DB error")
	}
}
