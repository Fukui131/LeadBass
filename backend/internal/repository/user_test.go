package repository

import (
	"database/sql"
	"errors"
	"testing"

	"github.com/google/uuid"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

func TestUserSQL(t *testing.T) {
	db, err := gorm.Open(postgres.Open("host=localhost dbname=leadbass_test sslmode=disable"), &gorm.Config{DryRun: true, DisableAutomaticPing: true})
	if err != nil {
		t.Fatal(err)
	}
	pool, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	id := uuid.New()
	users := UserRepository{}
	for _, op := range []func(*gorm.DB, uuid.UUID) error{
		func(tx *gorm.DB, id uuid.UUID) error { _, err := users.Exists(t.Context(), tx, id); return err },
		func(tx *gorm.DB, id uuid.UUID) error { _, err := users.EnsureExists(t.Context(), tx, id); return err },
		func(tx *gorm.DB, id uuid.UUID) error { _, err := users.HasRecords(t.Context(), tx, id); return err },
	} {
		for _, tx := range []*gorm.DB{nil, db} {
			if !errors.Is(op(tx, id), gorm.ErrInvalidTransaction) {
				t.Fatal("accepted non-transaction")
			}
		}
		if op(db, uuid.Nil) == nil {
			t.Fatal("accepted empty UUID")
		}
	}

	// DryRun keeps the supplied transaction token and never executes a statement.
	tx := &sql.Tx{}
	db.Statement.ConnPool = tx
	var statements []string
	capture := func(op *gorm.DB) {
		if op.Statement.ConnPool != tx || len(op.Statement.Vars) != 1 || op.Statement.Vars[0] != id {
			t.Fatal("wrong transaction or actor binding")
		}
		statements = append(statements, op.Statement.SQL.String())
	}
	if err := db.Callback().Query().After("gorm:query").Register("test:read", capture); err != nil {
		t.Fatal(err)
	}
	if err := db.Callback().Raw().After("gorm:raw").Register("test:write", capture); err != nil {
		t.Fatal(err)
	}
	if _, err := users.Exists(t.Context(), db, id); err != nil {
		t.Fatal(err)
	}
	if _, err := users.EnsureExists(t.Context(), db, id); err != nil {
		t.Fatal(err)
	}
	if len(statements) != 2 || statements[0] != `SELECT "id" FROM "leadbass"."users" WHERE id = $1` ||
		statements[1] != "INSERT INTO leadbass.users (id) VALUES ($1) ON CONFLICT (id) DO NOTHING" {
		t.Fatalf("unexpected SQL: %q", statements)
	}
}
