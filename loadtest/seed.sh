#!/bin/sh

set -eu

export PGUSER="${POSTGRES_USER:-goblog}"
export PGPASSWORD="${POSTGRES_PASSWORD:-goblog}"
export PGDATABASE="${POSTGRES_DB:-goblog}"

until psql -c "SELECT 1 FROM users LIMIT 1" >/dev/null 2>&1; do
  sleep 1
done

psql -v ON_ERROR_STOP=1 -f /seed.sql
touch /tmp/seeded

exec tail -f /dev/null
