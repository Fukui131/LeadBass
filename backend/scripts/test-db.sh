#!/bin/sh
set -eu
case "${1:-}" in
    17) TEST_MOUNT=/var/lib/postgresql/data ;;
    18) TEST_MOUNT=/var/lib/postgresql ;;
    *) echo 'Specify PostgreSQL 17 or 18' >&2; exit 1 ;;
esac
export TEST_MOUNT
export TEST_MAJOR="$1" DB_NAME=leadbass_test DB_USER=leadbass
unset DATABASE_URL MIGRATION_DATABASE_URL SUPABASE_URL NEXT_PUBLIC_SUPABASE_URL NEXT_PUBLIC_SUPABASE_PUBLISHABLE_KEY
DB_PASSWORD=$(openssl rand -hex 32)
DB_API_PASSWORD=$(openssl rand -hex 32)
DB_MIGRATOR_PASSWORD=$(openssl rand -hex 32)
export DB_PASSWORD DB_API_PASSWORD DB_MIGRATOR_PASSWORD
CONTENT_IDS=$(node --experimental-strip-types --input-type=module -e '
    import {lessons, phrases} from "./frontend/lib/content.ts";
    // Replacing IDs with display positions would keep the same sorted set.
    for (const [visual, id] of [["pick",8],["two-finger",9],["slap",10]]) {
        if (!lessons.find(lesson => lesson.id === id)?.steps.some(step => step.visual === visual))
            throw new Error("Technique lesson ID was replaced or reassigned");
    }
    console.log(JSON.stringify({lessons: lessons.map(l => l.id), menus: phrases.map(p => p.id)}))')
export CONTENT_IDS
project="leadbass-pg$1-$(openssl rand -hex 5)"
compose() {
    docker compose --env-file /dev/null -p "$project" -f compose.yaml -f compose.test.yaml "$@"
}
cleanup() {
    compose down --timeout 5
    docker image rm "$project-backend" >/dev/null
}
trap cleanup EXIT
trap 'exit 1' INT TERM
compose config --quiet
docker volume create leadbass_phase1_build_cache >/dev/null
compose build backend
compose up -d --wait db
compose run --rm --no-deps -T db-init
compose run --rm --no-deps -T db-init
migrate() {
    compose run --rm -T --no-deps migrate "$@"
}
migrate status
migrate up
migrate up
migrate status
compose run --rm --no-deps -T db-init
assert_no_users() {
    count=$(compose exec -T db psql -XAt -v ON_ERROR_STOP=1 -U leadbass -d leadbass_test -c 'SELECT count(*) FROM leadbass.users')
    test "$count" = 0 || { echo "Unexpected users after $1" >&2; exit 1; }
    echo "users empty: $1"
}
assert_no_users migrations
compose up -d --wait --no-deps backend
assert_no_users startup
compose exec -T backend sh -ec '
    test "$DB_USER" = leadbass_api && test "$DB_HOST:$DB_NAME" = db:leadbass_test
    test -z "${DATABASE_URL:-}${MIGRATION_DATABASE_URL:-}${DB_MIGRATOR_PASSWORD:-}${PGPASSWORD:-}"
    for path in health ready users/me; do
        status=$(curl -sS -o /dev/null -w "%{http_code}" "http://localhost:8080/api/v1/$path")
        echo "$path $status"
        case "$path:$status" in health:200|ready:200|users/me:401) ;; *) exit 1 ;; esac
    done
    test "$(curl -sS -o /dev/null -w "%{http_code}" -H "Authorization: Bearer invalid" http://localhost:8080/api/v1/users/me)" = 401
'
assert_no_users 'health, ready and unauthorized requests'
api_connected=$(compose exec -T db psql -XAt -v ON_ERROR_STOP=1 -U leadbass -d leadbass_test -c "
    SELECT bool_and(usename = 'leadbass_api') FROM pg_stat_activity
    WHERE datname = current_database() AND backend_type = 'client backend' AND client_addr <> inet '127.0.0.1'")
test "$api_connected" = t
compose exec -T backend go test -count=1 ./internal/auth ./internal/router ./internal/handler ./internal/repository ./internal/service
assert_no_users 'repeated users/me with signed test JWT'
compose run --rm -T --no-deps integration
if [ "${PROGRESS_BROWSER:-}" = 1 ]; then
    assert_no_users 'integration fixture cleanup'
    node backend/scripts/progress-browser.mjs "$project"
    assert_no_users 'browser fixture cleanup'
fi
compose stop backend
for step in 1 2 3 4; do migrate down; done
migrate status
compose exec -T db sh -ec '
    count=$(psql -XAt -U leadbass -d leadbass_test -c "SELECT count(*) FROM pg_tables WHERE schemaname=\$\$leadbass\$\$ AND tablename<>\$\$goose_db_version\$\$")
    test "$count" = 0
'
migrate up
compose run --rm -T --no-deps integration
echo "PostgreSQL $1 verified"
