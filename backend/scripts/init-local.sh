#!/bin/sh
# Runs only inside the local postgres client container, never against a URL.
set -eu
: "${PGPASSWORD:?}" "${API_PASSWORD:?}" "${MIGRATOR_PASSWORD:?}"
case "$PGDATABASE:$LOCAL_CLUSTER" in
    leadbass:development|leadbass_test:leadbass-test-17|leadbass_test:leadbass-test-18) ;;
    *) echo 'Unsafe database target' >&2; exit 1 ;;
esac
[ "$PGHOST:$PGPORT:$PGUSER" = db:5432:leadbass ] && [ -z "${DATABASE_URL:-}" ] ||
    { echo 'Unexpected local connection settings' >&2; exit 1; }
[ "$PGPASSWORD" != "$API_PASSWORD" ] && [ "$PGPASSWORD" != "$MIGRATOR_PASSWORD" ] &&
    [ "$API_PASSWORD" != "$MIGRATOR_PASSWORD" ] ||
    { echo 'Use distinct role credentials' >&2; exit 1; }

# psql's password prompt hashes the values client-side, without putting
# cleartext into SQL, command arguments or the statement log.
{
    printf '%s\n' "$MIGRATOR_PASSWORD" "$MIGRATOR_PASSWORD" "$API_PASSWORD" "$API_PASSWORD"
} | psql -X -q -v ON_ERROR_STOP=1 -v target="$PGDATABASE" -v cluster="$LOCAL_CLUSTER" -f /init/roles.sql

# An existing cluster must accept the existing secrets. Never rotate on retry.
PGUSER=leadbass_migrator PGPASSWORD="$MIGRATOR_PASSWORD" psql -X -qAtc 'SELECT current_user'
PGUSER=leadbass_api PGPASSWORD="$API_PASSWORD" psql -X -qAtc 'SELECT current_user'
