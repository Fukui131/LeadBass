package config

import "testing"

func TestLocalDatabase(t *testing.T) {
	for key, value := range map[string]string{
		"LOCAL_CLUSTER": "leadbass-test-17", "APP_ENV": "development", "DB_HOST": "db", "DB_PORT": "5432",
		"DB_USER": "leadbass_migrator", "DB_PASSWORD": "fixture", "DB_SSLMODE": "disable", "DB_NAME": "leadbass_test",
		"DATABASE_URL": "", "MIGRATION_DATABASE_URL": "", "PGSERVICE": "", "PGSERVICEFILE": "", "PGHOST": "", "PGHOSTADDR": "",
		"PGPORT": "", "PGDATABASE": "", "PGUSER": "", "PGOPTIONS": "",
	} {
		t.Setenv(key, value)
	}
	if _, _, err := LocalDatabase("leadbass_migrator"); err != nil {
		t.Fatal(err)
	}
	for key, value := range map[string]string{
		"LOCAL_CLUSTER": "development", "APP_ENV": "production", "DB_HOST": "external.invalid", "DB_PORT": "5433",
		"DB_USER": "leadbass_api", "DB_PASSWORD": "", "DB_NAME": "postgres", "DATABASE_URL": "external",
		"PGSERVICE": "other", "PGHOSTADDR": "127.0.0.1", "MIGRATION_DATABASE_URL": "external",
	} {
		t.Run(key, func(t *testing.T) {
			t.Setenv(key, value)
			if _, _, err := LocalDatabase("leadbass_migrator"); err == nil {
				t.Fatal("unsafe local configuration accepted")
			}
		})
	}
}
