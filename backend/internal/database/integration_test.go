//go:build integration

package database_test

import (
	"encoding/json"
	"errors"
	"net/url"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/Fukui131/LeadBass/backend/internal/config"
	"github.com/Fukui131/LeadBass/backend/internal/database"
	"github.com/Fukui131/LeadBass/backend/internal/model"
	"github.com/jackc/pgx/v5/pgconn"
	"gorm.io/gorm"
)

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func state(t *testing.T, err error, want string) {
	t.Helper()
	var pg *pgconn.PgError
	if !errors.As(err, &pg) || pg.Code != want {
		t.Fatalf("expected SQLSTATE %s, got %v", want, err)
	}
}

func check(t *testing.T, db *gorm.DB, query string, args ...any) {
	t.Helper()
	var ok bool
	must(t, db.Raw(query, args...).Row().Scan(&ok))
	if !ok {
		t.Fatalf("failed database assertion: %s", query)
	}
}

// Only the throwaway Compose cluster admits this test suite. Check both
// physical identities before even constructing a fixture.
func connections(t *testing.T) (api, owner *gorm.DB) {
	t.Helper()
	target, dsn, err := config.LocalDatabase("leadbass_api")
	if err != nil || target.Database != "leadbass_test" || os.Getenv("TEST_MIGRATOR_PASSWORD") == "" {
		t.Fatal("dedicated test DB configuration required")
	}
	u, err := url.Parse(dsn)
	if err != nil {
		t.Fatal("invalid local settings")
	}
	open := func(role string) *gorm.DB {
		db, err := database.Open(u.String(), false)
		must(t, err)
		pool, err := db.DB()
		must(t, err)
		t.Cleanup(func() { pool.Close() })
		var version string
		err = db.Raw(`SELECT current_setting('server_version') WHERE current_user=? AND session_user=current_user
            AND current_database()='leadbass_test' AND current_setting('cluster_name')=?
            AND current_setting('server_version_num')::integer / 10000=?`, role, target.Cluster, target.Major).Row().Scan(&version)
		if err != nil {
			t.Fatal("test database identity or role check failed")
		}
		t.Log(role, version)
		return db
	}
	api = open("leadbass_api")
	u.User = url.UserPassword("leadbass_migrator", os.Getenv("TEST_MIGRATOR_PASSWORD"))
	owner = open("leadbass_migrator")
	return api, owner
}

func TestSchema(t *testing.T) {
	api, owner := connections(t)
	check(t, owner, "SELECT count(*)=0 FROM leadbass.users")
	check(t, owner, `SELECT count(*)=6 AND bool_and(tableowner='leadbass_migrator')
        FROM pg_tables WHERE schemaname='leadbass'`)
	check(t, owner, `SELECT count(*)=0 FROM pg_tables WHERE schemaname='public'`)
	check(t, owner, `SELECT count(*)=4 FROM leadbass.goose_db_version WHERE version_id>0 AND is_applied`)
	// Ordered columns, including types, nullability, defaults and PK positions.
	tables := map[string]string{
		"users":             "id:uuid:1 created_at:timestamp_with_time_zone:0=now()",
		"lessons":           "id:integer:1 is_active:boolean:0=true",
		"practice_menus":    "id:text:1 is_active:boolean:0=true",
		"lesson_progress":   "user_id:uuid:1 lesson_id:integer:2 completed_at:timestamp_with_time_zone:0=now()",
		"practice_sessions": "user_id:uuid:1 id:uuid:2 practice_menu_id:text:0 bpm:integer:0 duration_seconds:integer:0 status:text:0 started_at:timestamp_with_time_zone:0 ended_at:timestamp_with_time_zone:0 created_at:timestamp_with_time_zone:0=now()",
	}
	for table, want := range tables {
		var got string
		must(t, owner.Raw(`SELECT string_agg(c.column_name || ':' || replace(c.data_type,' ','_') || ':' ||
          coalesce(k.ordinal_position,0)::text || coalesce('=' || c.column_default,''),' ' ORDER BY c.ordinal_position)
          FROM information_schema.columns c LEFT JOIN information_schema.key_column_usage k
            ON k.table_schema=c.table_schema AND k.table_name=c.table_name AND k.column_name=c.column_name
               AND k.constraint_name=c.table_name || '_pkey'
          WHERE c.table_schema='leadbass' AND c.table_name=? AND c.is_nullable='NO'`, table).Row().Scan(&got))
		if got != want {
			t.Fatalf("%s: %s", table, got)
		}
	}
	check(t, owner, `SELECT count(*)=18 FROM information_schema.columns WHERE table_schema='leadbass' AND table_name<>'goose_db_version'`)
	check(t, owner, `SELECT count(*)=4 AND bool_and(confupdtype='r' AND
      CASE WHEN confrelid='leadbass.users'::regclass THEN confdeltype='c' ELSE confdeltype='r' END)
      FROM pg_constraint WHERE connamespace='leadbass'::regnamespace AND contype='f'`)
	check(t, owner, `SELECT count(*)=14 FROM pg_constraint WHERE connamespace='leadbass'::regnamespace AND contype='c'
        AND conrelid<>'leadbass.goose_db_version'::regclass`)
	check(t, owner, `SELECT count(*)=7 AND count(*) FILTER(WHERE indexdef LIKE 'CREATE UNIQUE%')=5
       AND bool_or(indexdef LIKE '%USING btree (user_id, started_at DESC, id DESC)')
       AND bool_or(indexdef LIKE '%USING btree (user_id, practice_menu_id, started_at DESC, id DESC)')
       FROM pg_indexes WHERE schemaname='leadbass' AND tablename<>'goose_db_version'`)
	check(t, owner, `SELECT count(*)=3 AND bool_and(rowsecurity=(tablename in ('users','lesson_progress','practice_sessions')))
        FROM pg_tables WHERE schemaname='leadbass' AND rowsecurity`)
	check(t, owner, `SELECT count(*)=6 AND bool_and(roles='{leadbass_api}'::name[] AND cmd IN ('SELECT','INSERT'))
        FROM pg_policies WHERE schemaname='leadbass'`)
	check(t, api, `SELECT current_user='leadbass_api' AND NOT has_database_privilege(current_database(),'TEMP,CREATE')
        AND has_database_privilege(current_database(),'CONNECT') AND has_schema_privilege('leadbass','USAGE')
        AND NOT has_schema_privilege('leadbass','CREATE') AND NOT has_schema_privilege('public','CREATE,USAGE')
        AND NOT has_table_privilege('leadbass.goose_db_version','SELECT,INSERT,UPDATE,DELETE')
        AND NOT has_column_privilege('leadbass.users','created_at','SELECT,INSERT')
        AND NOT has_column_privilege('leadbass.practice_sessions','created_at','INSERT')
        AND NOT has_column_privilege('leadbass.lesson_progress','completed_at','INSERT')`)
	check(t, owner, `SELECT count(*)=2 AND bool_and(NOT (rolsuper OR rolbypassrls OR rolcreaterole OR rolcreatedb OR rolreplication OR rolinherit)
        AND NOT EXISTS (SELECT FROM pg_auth_members WHERE member=r.oid))
        FROM pg_roles r WHERE rolname IN ('leadbass_api','leadbass_migrator')`)
	check(t, owner, `SELECT nspowner='leadbass_migrator'::regrole FROM pg_namespace WHERE nspname='leadbass'`)
	check(t, owner, `SELECT NOT EXISTS (SELECT FROM pg_class WHERE relowner='leadbass_api'::regrole)`)
	check(t, owner, `SELECT NOT EXISTS (SELECT FROM pg_default_acl a,aclexplode(a.defaclacl) p
      WHERE a.defaclrole=current_user::regrole AND p.grantee<>a.defaclrole)`)
	check(t, owner, `SELECT bool_and(NOT has_table_privilege('leadbass_api',oid,'UPDATE,DELETE,TRUNCATE,TRIGGER,REFERENCES'))
      FROM pg_class WHERE relnamespace='leadbass'::regnamespace AND relkind='r'`)
}

func TestCatalog(t *testing.T) {
	api, owner := connections(t)
	var ids struct {
		Lessons []int32
		Menus   []string
	}
	must(t, json.Unmarshal([]byte(os.Getenv("CONTENT_IDS")), &ids))
	if len(ids.Lessons) != 10 || len(ids.Menus) != 6 {
		t.Fatal("unexpected TS catalog size")
	}
	slices.Sort(ids.Lessons)
	slices.Sort(ids.Menus)
	var lessons []int32
	var menus []string
	must(t, api.Model(&model.Lesson{}).Where("is_active").Order("id").Pluck("id", &lessons).Error)
	must(t, api.Model(&model.PracticeMenu{}).Where("is_active").Order("id").Pluck("id", &menus).Error)
	if !slices.Equal(lessons, ids.Lessons) || !slices.Equal(menus, ids.Menus) {
		t.Fatal("catalog IDs or duplicates differ from TypeScript")
	}
	check(t, owner, "SELECT (SELECT count(*) FROM leadbass.lessons)=10 AND (SELECT count(*) FROM leadbass.practice_menus)=6")
	// Exercise both master models under the owner without leaving rows.
	tx := owner.Begin()
	must(t, tx.Error)
	defer tx.Rollback()
	must(t, tx.Create(&model.Lesson{ID: 99}).Error)
	must(t, tx.Create(&model.PracticeMenu{ID: "fixture"}).Error)
	check(t, tx, "SELECT is_active FROM leadbass.lessons WHERE id=99")
	check(t, tx, "SELECT is_active FROM leadbass.practice_menus WHERE id='fixture'")
	for _, id := range []string{"", "Upper", "two--words", strings.Repeat("x", 65)} {
		state(t, owner.Create(&model.PracticeMenu{ID: id}).Error, "23514")
	}
	state(t, owner.Create(&model.Lesson{ID: 0}).Error, "23514")
}

func TestGrants(t *testing.T) {
	api, _ := connections(t)
	for _, q := range []string{
		"CREATE TABLE leadbass.forbidden(i integer)", "CREATE TEMP TABLE forbidden(i integer)",
		"CREATE TABLE public.forbidden(i integer)", "CREATE ROLE forbidden",
		"ALTER TABLE leadbass.users ADD COLUMN forbidden int", "DROP TABLE leadbass.lesson_progress",
		"TRUNCATE leadbass.practice_sessions", "UPDATE leadbass.users SET id=id",
		"UPDATE leadbass.lesson_progress SET user_id=user_id", "DELETE FROM leadbass.practice_sessions",
		"INSERT INTO leadbass.lessons(id) VALUES(21)", "INSERT INTO leadbass.practice_menus(id) VALUES('denied')",
		"UPDATE leadbass.lessons SET is_active=false", "DELETE FROM leadbass.practice_menus",
		"SET ROLE leadbass_migrator", "SET ROLE leadbass",
		"SELECT * FROM leadbass.goose_db_version", "DELETE FROM leadbass.goose_db_version",
		"ALTER TABLE leadbass.users DISABLE ROW LEVEL SECURITY",
		"DROP POLICY read_own ON leadbass.users",
	} {
		t.Run(q, func(t *testing.T) {
			tx := api.Begin()
			must(t, tx.Error)
			defer tx.Rollback()
			state(t, tx.Exec(q).Error, "42501")
		})
	}
}
