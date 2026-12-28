#!/usr/bin/env bash
# Copies the newest kakeibo dump off the container onto the Proxmox host (or
# anything that has `pct`). Run on the host that runs the CT, e.g. from cron
# or by hand, then move DEST to the NAS once Discussions/Where backups go decides.
#
#   bash pull-backup.sh --ctid 112 [--dest /home/backups/kakeibo] [--keep 30]
set -euo pipefail
umask 077
CTID=""; DEST="/home/backups/kakeibo"; KEEP=30
while [[ $# -gt 0 ]]; do
  case "$1" in
    --ctid) CTID="$2"; shift 2 ;;
    --dest) DEST="$2"; shift 2 ;;
    --keep) KEEP="$2"; shift 2 ;;
    *) echo "unknown argument: $1" >&2; exit 1 ;;
  esac
done
[ -n "$CTID" ] || { echo "--ctid is required" >&2; exit 1; }
command -v pct >/dev/null || { echo "pct not found - run on the Proxmox host" >&2; exit 1; }
mkdir -p "$DEST"
LATEST=$(pct exec "$CTID" -- bash -c 'ls -1 /var/backups/kakeibo/kakeibo_*.dump 2>/dev/null | sort | tail -n 1' </dev/null)
[ -n "$LATEST" ] || { echo "no dump in CT $CTID:/var/backups/kakeibo - has the timer run?" >&2; exit 1; }
pct pull "$CTID" "$LATEST" "$DEST/$(basename "$LATEST")"
[ -s "$DEST/$(basename "$LATEST")" ] || { echo "copied file is empty" >&2; exit 1; }
echo "Copied $(basename "$LATEST") to $DEST"
ls -1 "$DEST"/kakeibo_*.dump | sort -r | tail -n +"$((KEEP + 1))" | xargs -r rm -f --
