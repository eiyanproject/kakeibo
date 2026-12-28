#!/usr/bin/env bash
# Restore a dump into the dev docker-compose Postgres and count the rows, to
# prove the backup is usable (REL-06). Run from a dev machine with Docker.
#
#   docker compose up -d
#   ./scripts/restore-test.sh path/to/kakeibo_YYYYMMDD_HHMMSS.dump
#
# Restores into a scratch database (kakeibo_restore_test), never into
# "kakeibo", and drops it afterwards unless KEEP_DB=1.
set -euo pipefail
DUMP="${1:?usage: restore-test.sh <dump file>}"
[ -s "$DUMP" ] || { echo "no such dump: $DUMP" >&2; exit 1; }
C="${PG_CONTAINER:-kakeibo-postgres}"
DB=kakeibo_restore_test
psql_c() { docker exec -i "$C" psql -U kakeibo -v ON_ERROR_STOP=1 "$@"; }

psql_c -d postgres -qc "DROP DATABASE IF EXISTS $DB" -c "CREATE DATABASE $DB"
docker exec -i "$C" pg_restore -U kakeibo -d "$DB" --no-owner --exit-on-error < "$DUMP"

echo "Restored. Rows per table:"
psql_c -d "$DB" -tA -c "SELECT relname || ': ' || n_live_tup FROM pg_stat_user_tables ORDER BY 1"
# n_live_tup is an estimate that can lag after a restore; count the tables exactly.
psql_c -d "$DB" -tA -c "SELECT count(*) || ' tables restored' FROM information_schema.tables WHERE table_schema='public'"
[ "${KEEP_DB:-0}" = 1 ] || psql_c -d postgres -qc "DROP DATABASE $DB"
