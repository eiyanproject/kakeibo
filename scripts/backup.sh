#!/usr/bin/env bash
# Usage: DATABASE_URL=postgres://... ./scripts/backup.sh [output_dir]
#
# Dumps the database (pg_dump -Fc), checks the dump can be read back, and
# deletes dumps older than the newest KEEP (default 14). Run nightly by
# kakeibo-backup.timer (deploy/), into /var/backups/kakeibo.
set -euo pipefail
umask 077   # the dump holds real financial data
STAMP=$(date +%Y%m%d_%H%M%S)
OUT_DIR="${1:-./backups}"
KEEP="${KEEP:-14}"
mkdir -p "$OUT_DIR"
FINAL="$OUT_DIR/kakeibo_${STAMP}.dump"
TMP="$FINAL.partial"
trap 'rm -f "$TMP"' EXIT

pg_dump "$DATABASE_URL" -F c -f "$TMP"
# A truncated or unreadable dump must fail the run, not sit there as "last night's backup".
pg_restore -l "$TMP" >/dev/null
mv "$TMP" "$FINAL"
echo "Backup written to $FINAL"

# Prune only after a good dump, so a failing database never eats the old ones.
# Names sort by timestamp.
mapfile -t OLD < <(ls -1 "$OUT_DIR"/kakeibo_*.dump 2>/dev/null | sort -r | tail -n +"$((KEEP + 1))")
for f in "${OLD[@]}"; do
  [ -n "$f" ] && rm -f -- "$f" && echo "Pruned $f"
done
exit 0
