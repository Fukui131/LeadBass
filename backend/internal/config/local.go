package config

import (
	"errors"
	"os"
)

// LocalTarget is an explicit Docker target. No dotenv, external URL, or
// libpq service settings are consulted by migrations and integration tests.
type LocalTarget struct {
	Database string
	Cluster  string
	Major    int
}

func LocalDatabase(role string) (LocalTarget, string, error) {
	var target LocalTarget
	invalid := errors.New("expected an explicit local Docker database and matching role")
	switch os.Getenv("LOCAL_CLUSTER") {
	case "development":
		target = LocalTarget{"leadbass", "", 18}
	case "leadbass-test-17":
		target = LocalTarget{"leadbass_test", "leadbass-test-17", 17}
	case "leadbass-test-18":
		target = LocalTarget{"leadbass_test", "leadbass-test-18", 18}
	default:
		return target, "", invalid
	}
	if os.Getenv("APP_ENV") != "development" || os.Getenv("DB_HOST") != "db" ||
		os.Getenv("DB_PORT") != "5432" || os.Getenv("DB_NAME") != target.Database ||
		os.Getenv("DB_USER") != role || os.Getenv("DB_PASSWORD") == "" ||
		os.Getenv("DB_SSLMODE") != "disable" {
		return target, "", invalid
	}
	for _, key := range []string{"DATABASE_URL", "MIGRATION_DATABASE_URL", "PGSERVICE", "PGSERVICEFILE", "PGHOST", "PGHOSTADDR", "PGPORT", "PGDATABASE", "PGUSER", "PGOPTIONS"} {
		if os.Getenv(key) != "" {
			return target, "", invalid
		}
	}
	dsn, err := databaseURL("development")
	return target, dsn, err
}
